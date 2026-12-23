// Package server 提供管理界面、REST API 与 Jellyfin 播放端点。
package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cczhao12/quarkstrm/internal/quark"
	"github.com/cczhao12/quarkstrm/internal/store"
)

//go:embed web
var webFS embed.FS

// Options 是服务启动参数。
type Options struct {
	DataDir         string
	StrmDir         string
	Version         string
	QuarkEndpoints  quark.Endpoints // 可选：覆盖夸克接口域名（测试用）
	DisableAutoSync bool            // 测试用
}

// Server 是 HTTP 服务。
type Server struct {
	opt       Options
	st        *store.Store
	streamKey string // 播放地址签名密钥（固定不变，保证已生成的 .strm 长期可播放）
	mux       *http.ServeMux
	quark     *quark.Client
	quarkMu   sync.RWMutex
	syncMu    sync.Mutex
	syncing   atomic.Bool
	links     *linkCache
	probeMu   sync.Mutex
	probes    map[string]dirProbeEntry
	playMu    sync.Mutex
	plays     map[string]*playSession
	scrapeMu  sync.Mutex
	scraping  atomic.Bool
	scrapeQMu sync.Mutex
	scrapeQ   []pendingScrape
	stop      chan struct{}
	lastKeep  time.Time // 上次 Cookie 保活时间（仅后台协程访问）
}

// New 初始化数据目录、夸克客户端并装配路由。
func New(opt Options) (*Server, error) {
	st, err := store.Open(opt.DataDir, opt.StrmDir)
	if err != nil {
		return nil, err
	}
	s := &Server{
		opt:    opt,
		st:     st,
		mux:    http.NewServeMux(),
		links:  newLinkCache(),
		probes: map[string]dirProbeEntry{},
		plays:  map[string]*playSession{},
		stop:   make(chan struct{}),
	}
	cfg := st.Config()
	if cfg.StreamKey == "" {
		fresh := store.RandomHex(32)
		if err := st.Update(func(c *store.Config) error {
			if c.StreamKey == "" {
				c.StreamKey = fresh
			}
			return nil
		}); err != nil {
			return nil, fmt.Errorf("初始化播放密钥失败: %w", err)
		}
		cfg = st.Config()
	}
	s.streamKey = cfg.StreamKey
	cookie, err := st.Decrypt(cfg.CookieEnc)
	if err != nil {
		log.Printf("解密夸克 Cookie 失败（将视为未登录）: %v", err)
		cookie = ""
	}
	s.quark = s.newQuarkClient(cookie)
	s.routes()
	if !opt.DisableAutoSync {
		go s.autoSyncLoop()
	}
	return s, nil
}

// newQuarkClient 创建夸克客户端；Cookie 被服务端轮换时自动加密落盘。
func (s *Server) newQuarkClient(cookie string) *quark.Client {
	c := quark.NewClient(cookie, func(ck string) {
		s.persistCookie(ck)
	})
	if ep := s.opt.QuarkEndpoints; ep.PC != "" || ep.Pan != "" || ep.UOP != "" {
		c.SetEndpoints(ep)
	}
	return c
}

// Quark 返回当前夸克客户端。
func (s *Server) Quark() *quark.Client {
	s.quarkMu.RLock()
	defer s.quarkMu.RUnlock()
	return s.quark
}

// SetQuarkEndpoints 替换夸克接口域名（测试用）。
func (s *Server) SetQuarkEndpoints(ep quark.Endpoints) {
	s.quarkMu.Lock()
	defer s.quarkMu.Unlock()
	ck := s.quark.Cookie()
	s.opt.QuarkEndpoints = ep
	s.quark = s.newQuarkClient(ck)
}

// Close 停止后台任务。
func (s *Server) Close() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
}

// persistCookie 保存轮换后的 Cookie。
func (s *Server) persistCookie(ck string) {
	enc, err := s.st.Encrypt(quark.NormalizeCookie(ck))
	if err != nil {
		log.Printf("加密保存 Cookie 失败: %v", err)
		return
	}
	_ = s.st.Update(func(c *store.Config) error {
		c.CookieEnc = enc
		return nil
	})
}

func (s *Server) routes() {
	// 静态页面
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServerFS(sub))

	// 自用/局域网服务：不设登录密码；写操作通过自定义请求头做简单的跨站请求防护（见 ServeHTTP）
	s.mux.HandleFunc("GET /api/status", s.handleStatus)
	s.mux.HandleFunc("GET /api/config", s.handleGetConfig)
	s.mux.HandleFunc("PUT /api/config", s.handlePutConfig)
	s.mux.HandleFunc("GET /api/account", s.handleAccount)
	s.mux.HandleFunc("POST /api/account/cookie", s.handleSaveCookie)
	s.mux.HandleFunc("POST /api/account/qr", s.handleQRNew)
	s.mux.HandleFunc("GET /api/account/qr/poll", s.handleQRPoll)
	s.mux.HandleFunc("GET /api/files", s.handleFiles)
	s.mux.HandleFunc("POST /api/files/rename", s.handleFileRename)
	s.mux.HandleFunc("POST /api/files/delete", s.handleFilesDelete)
	s.mux.HandleFunc("POST /api/libraries", s.handleAddLibrary)
	s.mux.HandleFunc("PUT /api/libraries/{id}", s.handleUpdateLibrary)
	s.mux.HandleFunc("POST /api/libraries/reorder", s.handleReorderLibraries)
	s.mux.HandleFunc("DELETE /api/libraries/{id}", s.handleDeleteLibrary)
	s.mux.HandleFunc("POST /api/libraries/{id}/scan", s.handleScanLibrary)
	s.mux.HandleFunc("POST /api/scan", s.handleScanAll)
	s.mux.HandleFunc("GET /api/stream-url", s.handleStreamURL)
	s.mux.HandleFunc("POST /api/rename/preview", s.handleRenamePreview)
	s.mux.HandleFunc("POST /api/rename/apply", s.handleRenameApply)
	s.mux.HandleFunc("GET /api/rename/history", s.handleRenameHistory)
	s.mux.HandleFunc("POST /api/rename/history/clear", s.handleRenameHistoryClear)
	s.mux.HandleFunc("POST /api/rename/undo", s.handleRenameUndo)
	s.mux.HandleFunc("POST /api/plays/clear", s.handlePlaysClear)

	// 内置刮削（TMDB 免费 API；自动刮削默认关闭）
	s.mux.HandleFunc("GET /api/scrape", s.handleScrapeState)
	s.mux.HandleFunc("POST /api/scrape/run", s.handleScrapeRun)
	s.mux.HandleFunc("POST /api/scrape/match", s.handleScrapeMatch)
	s.mux.HandleFunc("POST /api/scrape/refresh", s.handleScrapeRefresh)
	s.mux.HandleFunc("POST /api/scrape/folder", s.handleScrapeFolder)
	s.mux.HandleFunc("POST /api/scrape/folders", s.handleScrapeFolders)
	s.mux.HandleFunc("POST /api/scrape/cleanup", s.handleScrapeCleanup)

	// Jellyfin / 播放器端点（靠签名鉴权）
	s.mux.HandleFunc("GET /s/", s.handleStream)
	s.mux.HandleFunc("HEAD /s/", s.handleStream)
}

// ServeHTTP 带上基础安全头与异常恢复。
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("panic: %v (%s %s)", rec, r.Method, r.URL.Path)
			http.Error(w, "服务器内部错误", http.StatusInternalServerError)
		}
	}()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "same-origin")
	// 无密码模式下的写操作防护：/api/ 下的非只读请求必须带自定义请求头。
	// 浏览器跨站请求带自定义头会先触发 CORS 预检，而本服务不响应跨域预检，从而阻止网页恶意调用局域网接口。
	if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		if r.Header.Get("X-Requested-With") != "quarkstrm" {
			writeErr(w, http.StatusForbidden, "缺少请求标识 X-Requested-With: quarkstrm")
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

// ---------- 通用辅助 ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2<<20))
	if err := dec.Decode(v); err != nil {
		return errors.New("请求内容格式不正确")
	}
	return nil
}

// streamSig 计算播放签名（只依赖 fid 与会话密钥）。
func (s *Server) streamSig(fid string) string {
	mac := hmac.New(sha256.New, []byte(s.streamKey))
	mac.Write([]byte("stream:" + fid))
	return hex.EncodeToString(mac.Sum(nil))[:24]
}

// streamURL 生成写入 .strm 的播放地址。
func (s *Server) streamURL(base, fid, name string) string {
	base = strings.TrimRight(base, "/")
	if name == "" {
		return base + "/s/" + fid + "/" + s.streamSig(fid)
	}
	return base + "/s/" + fid + "/" + s.streamSig(fid) + "/" + url.PathEscape(name)
}

func (s *Server) validSig(fid, sig string) bool {
	want := s.streamSig(fid)
	return hmac.Equal([]byte(strings.ToLower(sig)), []byte(want))
}

// ensureBaseURL 返回公网/局域网可访问的基础地址；若未配置则根据当前请求推断并保存。
func (s *Server) ensureBaseURL(r *http.Request) string {
	cfg := s.st.Config()
	if b := strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/"); b != "" {
		return b
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p == "https" || p == "http" {
		scheme = p
	}
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}
	base := scheme + "://" + host
	if _, err := url.ParseRequestURI(base); err != nil || host == "" {
		return ""
	}
	_ = s.st.Update(func(c *store.Config) error {
		if c.PublicBaseURL == "" {
			c.PublicBaseURL = base
		}
		return nil
	})
	return base
}

func (s *Server) setAccountCache(a *store.AccountInfo) {
	_ = s.st.Update(func(c *store.Config) error {
		c.Account = a
		return nil
	})
}

func humanSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	f := float64(n)
	i := -1
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func cleanPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}
