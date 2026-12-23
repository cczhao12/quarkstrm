package server

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cczhao12/quarkstrm/internal/scrape"
	"github.com/cczhao12/quarkstrm/internal/store"
	"github.com/cczhao12/quarkstrm/internal/strm"
)

func validateProxyURL(p string) error {
	u, err := url.ParseRequestURI(p)
	if err != nil || u.Host == "" {
		return errors.New("代理地址格式不正确，应类似 http://192.168.6.4:7890")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return nil
	}
	return errors.New("代理仅支持 http://、https:// 或 socks5:// 地址")
}

type pendingScrape struct {
	libs []store.Library
	key  string
}

// queueScrape 记录一次待执行的自动刮削（同一媒体库+子目录去重）。
func (s *Server) queueScrape(lib store.Library, key string) {
	s.scrapeQMu.Lock()
	defer s.scrapeQMu.Unlock()
	for _, p := range s.scrapeQ {
		if len(p.libs) == 1 && p.libs[0].ID == lib.ID && p.key == key {
			return
		}
	}
	if len(s.scrapeQ) >= 64 {
		return
	}
	s.scrapeQ = append(s.scrapeQ, pendingScrape{libs: []store.Library{lib}, key: key})
}

func (s *Server) popPendingScrape() (pendingScrape, bool) {
	s.scrapeQMu.Lock()
	defer s.scrapeQMu.Unlock()
	if len(s.scrapeQ) == 0 {
		return pendingScrape{}, false
	}
	p := s.scrapeQ[0]
	s.scrapeQ = s.scrapeQ[1:]
	return p, true
}

// startScrape 在后台启动一次刮削任务；已有任务在进行或未填 API Key 时返回 false。
func (s *Server) startScrape(libs []store.Library, onlyKey string, force bool, reason string) bool {
	if !s.scrapeMu.TryLock() {
		return false
	}
	cfg := s.st.Config()
	if strings.TrimSpace(cfg.ScrapeAPIKey) == "" {
		s.scrapeMu.Unlock()
		return false
	}
	tmdb, err := scrape.NewTMDB(cfg.ScrapeAPIKey, cfg.ScrapeProxy)
	if err != nil {
		s.scrapeMu.Unlock()
		log.Printf("初始化 TMDB 客户端失败: %v", err)
		return false
	}
	strmRoot := s.st.StrmDir()
	eng := scrape.NewEngine(tmdb, strmRoot, s.st)
	s.scraping.Store(true)
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			recs := eng.RunAll(ctx, libs, onlyKey, force)
			cancel()
			log.Printf("刮削完成（%s）：处理 %d 个条目", reason, len(recs))
			// 处理运行期间排队的自动刮削任务
			next, ok := s.popPendingScrape()
			if !ok {
				s.scraping.Store(false)
				s.scrapeMu.Unlock()
				return
			}
			libs, onlyKey, force, reason = next.libs, next.key, false, "自动补刮"
		}
	}()
	return true
}

// triggerScrape 在 STRM 发生变化后自动刮削（仅当自动刮削已开启并填写了 Key）。
func (s *Server) triggerScrape(lib store.Library, onlyKey string) {
	cfg := s.st.Config()
	if !cfg.ScrapeEnabled || strings.TrimSpace(cfg.ScrapeAPIKey) == "" {
		return
	}
	if !s.startScrape([]store.Library{lib}, onlyKey, false, "自动") {
		// 已有任务在跑：排队，等当前任务结束后继续，避免一次「全部生成STRM」漏掉后面的媒体库
		s.queueScrape(lib, onlyKey)
	}
}

// scrapeKeyForSubtree 计算网盘子目录对应的刮削条目键前缀（与 strm 生成使用的相对路径一致）。
func scrapeKeyForSubtree(lib store.Library, subName string) string {
	segs := []string{strm.SanitizeSegment(lib.LocalSubdir)}
	for _, seg := range strings.Split(subName, "/") {
		if seg != "" && seg != "." {
			segs = append(segs, strm.SanitizeSegment(seg))
		}
	}
	return strings.Join(segs, "/")
}

// libForScrapeKey 找到键所属的媒体库。
func (s *Server) libForScrapeKey(key string) *store.Library {
	cfg := s.st.Config()
	for _, l := range cfg.Libraries {
		sub := strm.SanitizeSegment(l.LocalSubdir)
		if key == sub || strings.HasPrefix(key, sub+"/") {
			ll := l
			return &ll
		}
	}
	return nil
}

type scrapeItemBrief struct {
	Key       string `json:"key"`
	Kind      string `json:"kind"`
	Query     string `json:"query,omitempty"`
	ManualID  int    `json:"manual_id,omitempty"`
	MatchedID int    `json:"matched_id,omitempty"`
	Title     string `json:"title,omitempty"`
	Year      string `json:"year,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
	Files     int    `json:"files"`
	UpdatedAt int64  `json:"updated_at"`
}

// GET /api/scrape
func (s *Server) handleScrapeState(w http.ResponseWriter, r *http.Request) {
	cfg := s.st.Config()
	all := s.st.Scrapes()
	items := make([]scrapeItemBrief, 0, len(all))
	for _, rec := range all {
		items = append(items, scrapeItemBrief{
			Key: rec.Key, Kind: rec.Kind, Query: rec.Query,
			ManualID: rec.ManualID, MatchedID: rec.MatchedID,
			Title: rec.Title, Year: rec.Year, Status: rec.Status, Message: rec.Message,
			Files: len(rec.Files), UpdatedAt: rec.UpdatedAt,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	writeJSON(w, http.StatusOK, map[string]any{
		"running": s.scraping.Load(),
		"enabled": cfg.ScrapeEnabled,
		"key_set": strings.TrimSpace(cfg.ScrapeAPIKey) != "",
		"proxy":   cfg.ScrapeProxy,
		"items":   items,
	})
}

// POST /api/scrape/run  {library_id?: string}
func (s *Server) handleScrapeRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LibraryID string `json:"library_id"`
	}
	if err := readJSON(r, &in); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := s.st.Config()
	if strings.TrimSpace(cfg.ScrapeAPIKey) == "" {
		writeErr(w, http.StatusPreconditionFailed, "请先在「设置」中填写 TMDB API Key")
		return
	}
	var libs []store.Library
	if id := strings.TrimSpace(in.LibraryID); id != "" {
		found := false
		for _, l := range cfg.Libraries {
			if l.ID == id {
				libs = append(libs, l)
				found = true
				break
			}
		}
		if !found {
			writeErr(w, http.StatusNotFound, "媒体库不存在")
			return
		}
	} else {
		libs = cfg.Libraries
	}
	if len(libs) == 0 {
		writeErr(w, http.StatusBadRequest, "还没有媒体库，请先生成 STRM")
		return
	}
	if !s.startScrape(libs, "", false, "手动") {
		writeErr(w, http.StatusConflict, "已有刮削任务在进行中，请稍候")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true})
}

// POST /api/scrape/match  {key, tmdb_id}  人工指定/纠正 TMDB ID（0 表示恢复自动匹配），并重新刮削该条目
func (s *Server) handleScrapeMatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key    string `json:"key"`
		TmdbID int    `json:"tmdb_id"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		writeErr(w, http.StatusBadRequest, "缺少目录标识")
		return
	}
	if in.TmdbID < 0 {
		writeErr(w, http.StatusBadRequest, "TMDB ID 不正确")
		return
	}
	if strings.TrimSpace(s.st.Config().ScrapeAPIKey) == "" {
		writeErr(w, http.StatusPreconditionFailed, "请先在「设置」中填写 TMDB API Key")
		return
	}
	if s.scraping.Load() {
		writeErr(w, http.StatusConflict, "已有刮削任务在进行中，请稍候")
		return
	}
	lib := s.libForScrapeKey(key)
	if lib == nil {
		writeErr(w, http.StatusNotFound, "未找到该目录所属的媒体库")
		return
	}
	prev, existed := s.st.GetScrape(key)
	rec := prev
	if !existed {
		rec = store.ScrapeRecord{Key: key}
	}
	rec.ManualID = in.TmdbID
	if err := s.st.PutScrape(rec); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存匹配失败: "+err.Error())
		return
	}
	if !s.startScrape([]store.Library{*lib}, key, true, "指定 TMDB ID") {
		// 启动失败（并发任务刚被占用）：恢复原记录
		if existed {
			_ = s.st.PutScrape(prev)
		} else {
			_ = s.st.DeleteScrape(key)
		}
		writeErr(w, http.StatusConflict, "已有刮削任务在进行中，请稍候")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true})
}

// POST /api/scrape/refresh  {key}  按当前匹配（自动或手动指定的 TMDB ID）重新刮削该目录
func (s *Server) handleScrapeRefresh(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		writeErr(w, http.StatusBadRequest, "缺少目录标识")
		return
	}
	if strings.TrimSpace(s.st.Config().ScrapeAPIKey) == "" {
		writeErr(w, http.StatusPreconditionFailed, "请先在「设置 → 自动刮削」中填写 TMDB API Key")
		return
	}
	if s.scraping.Load() {
		writeErr(w, http.StatusConflict, "已有刮削任务在进行中，请稍候")
		return
	}
	lib := s.libForScrapeKey(key)
	if lib == nil {
		writeErr(w, http.StatusNotFound, "未找到该目录所属的媒体库")
		return
	}
	if !s.startScrape([]store.Library{*lib}, key, true, "重新刮削") {
		writeErr(w, http.StatusConflict, "已有刮削任务在进行中，请稍候")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true})
}

// dirHasStrm 判断目录（含最多 depth 层子目录）内是否存在 .strm 文件。
func dirHasStrm(dir string, depth int) bool {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, ent := range ents {
		if !ent.IsDir() && strings.EqualFold(filepath.Ext(ent.Name()), ".strm") {
			return true
		}
	}
	if depth <= 0 {
		return false
	}
	for _, ent := range ents {
		if ent.IsDir() && dirHasStrm(filepath.Join(dir, ent.Name()), depth-1) {
			return true
		}
	}
	return false
}

// POST /api/scrape/folder  {library_id, sub_name?}  手动刮削网盘某个文件夹对应的本地 STRM 目录
func (s *Server) handleScrapeFolder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LibraryID string `json:"library_id"`
		SubName   string `json:"sub_name"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(s.st.Config().ScrapeAPIKey) == "" {
		writeErr(w, http.StatusPreconditionFailed, "请先在「设置 → 自动刮削」中填写 TMDB API Key")
		return
	}
	if s.scraping.Load() {
		writeErr(w, http.StatusConflict, "已有刮削任务在进行中，请稍候")
		return
	}
	libID := strings.TrimSpace(in.LibraryID)
	var lib *store.Library
	for _, l := range s.st.Config().Libraries {
		if l.ID == libID {
			ll := l
			lib = &ll
			break
		}
	}
	if lib == nil {
		writeErr(w, http.StatusNotFound, "未找到该目录所属的媒体库")
		return
	}
	subName := strings.Trim(strings.TrimSpace(in.SubName), "/")
	key := scrapeKeyForSubtree(*lib, subName)
	if !dirHasStrm(filepath.Join(s.st.StrmDir(), filepath.FromSlash(key)), 4) {
		writeErr(w, http.StatusBadRequest, "该目录还没有生成 STRM，请先点「生成STRM」")
		return
	}
	if !s.startScrape([]store.Library{*lib}, key, false, "目录刮削") {
		writeErr(w, http.StatusConflict, "已有刮削任务在进行中，请稍候")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true, "key": key})
}

// POST /api/scrape/cleanup  {key?: string, all?: bool}  删除本程序生成的 NFO/图片（不碰 TMM 或手工文件）
func (s *Server) handleScrapeCleanup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key         string `json:"key"`
		All         bool   `json:"all"`
		RecordsOnly bool   `json:"records_only"`
	}
	if err := readJSON(r, &in); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.scraping.Load() {
		writeErr(w, http.StatusConflict, "刮削任务进行中，请稍候再清理")
		return
	}
	if in.RecordsOnly {
		n, err := s.st.ClearScrapes()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cleared": n})
		return
	}
	eng := scrape.NewEngine(nil, s.st.StrmDir(), s.st)
	var removed int
	var err error
	if in.All {
		removed, err = eng.CleanupAll()
	} else {
		key := strings.TrimSpace(in.Key)
		if key == "" {
			writeErr(w, http.StatusBadRequest, "缺少目录标识")
			return
		}
		removed, err = eng.CleanupKey(key)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": removed})
}
