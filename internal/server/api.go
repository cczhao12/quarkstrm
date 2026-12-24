package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cczhao12/quarkstrm/internal/quark"
	"github.com/cczhao12/quarkstrm/internal/rename"
	"github.com/cczhao12/quarkstrm/internal/store"
	"github.com/cczhao12/quarkstrm/internal/strm"
)

// 媒体库相关的哨兵错误：调用方用 errors.Is 区分状态码，不依赖错误文案。
var (
	errLibExists   = errors.New("该文件夹已经添加为媒体库")
	errLibNotFound = errors.New("媒体库不存在")
)

// quarkErr 把夸克客户端错误转成合适的 HTTP 状态码与提示。
func quarkErr(err error) (int, string) {
	switch {
	case errors.Is(err, quark.ErrNoCookie):
		return http.StatusPreconditionFailed, "尚未设置夸克 Cookie，请先在设置中登录"
	case errors.Is(err, quark.ErrUnauthorized):
		return http.StatusPreconditionFailed, "夸克登录已失效，请重新获取 Cookie 或扫码登录"
	}
	var ae *quark.APIError
	if errors.As(err, &ae) {
		return http.StatusBadGateway, "夸克接口返回错误: " + ae.Message
	}
	return http.StatusBadGateway, "请求夸克失败: " + err.Error()
}

func (s *Server) writeQuarkErr(w http.ResponseWriter, err error) {
	code, msg := quarkErr(err)
	writeErr(w, code, msg)
}

// ---------- 配置 ----------

type renameBrief struct {
	ID         string `json:"id"`
	At         int64  `json:"at"`
	FolderPath string `json:"folder_path"`
	Series     string `json:"series"`
	OK         int    `json:"ok"`
	Failed     int    `json:"failed"`
	Undone     bool   `json:"undone"`
}

func (s *Server) buildConfigResp() map[string]any {
	cfg := s.st.Config()
	strmCount := 0
	for _, lib := range cfg.Libraries {
		strmCount += len(s.st.Manifest(lib.ID))
	}
	renames := s.st.Renames()
	briefs := make([]renameBrief, 0, 8)
	for i, b := range renames {
		if i >= 8 {
			break
		}
		okN, failN := 0, 0
		for _, it := range b.Items {
			if it.OK {
				okN++
			} else {
				failN++
			}
		}
		briefs = append(briefs, renameBrief{ID: b.ID, At: b.At, FolderPath: b.FolderPath, Series: b.Series, OK: okN, Failed: failN, Undone: b.Undone})
	}
	libs := cfg.Libraries
	if libs == nil {
		libs = []store.Library{}
	}
	plays := s.st.Plays()
	if plays == nil {
		plays = []store.PlayRecord{}
	}
	return map[string]any{
		"version":           s.opt.Version,
		"public_base_url":   cfg.PublicBaseURL,
		"play_mode":         cfg.PlayMode,
		"scan_interval_min": cfg.ScanIntervalMin,
		"libraries":         libs,
		"strm_dir":          s.st.StrmDir(),
		"data_dir":          s.st.DataDir(),
		"cookie_set":        strings.TrimSpace(s.Quark().Cookie()) != "",
		"account":           cfg.Account,
		"strm_count":        strmCount,
		"syncing":           s.syncing.Load(),
		"recent_plays":      plays,
		"recent_renames":    briefs,
		"scrape_enabled":    cfg.ScrapeEnabled,
		"scrape_key_set":    strings.TrimSpace(cfg.ScrapeAPIKey) != "",
		"scrape_proxy":      cfg.ScrapeProxy,
		"jellyfin_url":      cfg.JellyfinURL,
		"jellyfin_key_set":  strings.TrimSpace(cfg.JellyfinAPIKey) != "",
		"jellyfin_notify":   cfg.JellyfinNotify,
	}
}

// GET /api/config
func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.buildConfigResp())
}

// PUT /api/config 支持部分更新：只有请求里出现的字段才会被修改，
// 避免某个保存入口漏传字段时把基础地址、播放方式等重置。
func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PublicBaseURL   *string `json:"public_base_url"`
		PlayMode        *string `json:"play_mode"`
		ScanIntervalMin *int    `json:"scan_interval_min"`
		StrmDir         *string `json:"strm_dir"`
		ScrapeEnabled   *bool   `json:"scrape_enabled"`
		ScrapeAPIKey    *string `json:"scrape_api_key"`
		ScrapeProxy     *string `json:"scrape_proxy"`
		ScrapeClearKey  bool    `json:"scrape_clear_key"`
		JellyfinURL     *string `json:"jellyfin_url"`
		JellyfinAPIKey  *string `json:"jellyfin_api_key"`
		JellyfinNotify  *bool   `json:"jellyfin_notify"`
		JellyfinClear   bool    `json:"jellyfin_clear_key"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var base string
	if in.PublicBaseURL != nil {
		base = strings.TrimRight(strings.TrimSpace(*in.PublicBaseURL), "/")
		if base != "" {
			u, err := url.ParseRequestURI(base)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				writeErr(w, http.StatusBadRequest, "基础地址格式不正确，应类似 http://192.168.1.10:28090")
				return
			}
		}
	}
	var mode string
	if in.PlayMode != nil {
		mode = *in.PlayMode
		if mode == "" {
			mode = "proxy"
		}
		if mode != "proxy" && mode != "redirect" {
			writeErr(w, http.StatusBadRequest, "播放方式只能是 proxy（服务端代理）或 redirect（302 直连）")
			return
		}
	}
	if in.ScanIntervalMin != nil && (*in.ScanIntervalMin < 0 || *in.ScanIntervalMin > 1440) {
		writeErr(w, http.StatusBadRequest, "自动生成间隔需在 0~1440 分钟之间")
		return
	}
	scrapeProxy := ""
	if in.ScrapeProxy != nil {
		scrapeProxy = strings.TrimSpace(*in.ScrapeProxy)
		if scrapeProxy != "" {
			if err := validateProxyURL(scrapeProxy); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		}
	}

	var jfURL string
	if in.JellyfinURL != nil {
		jfURL = strings.TrimRight(strings.TrimSpace(*in.JellyfinURL), "/")
		if jfURL != "" {
			u, err := url.ParseRequestURI(jfURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				writeErr(w, http.StatusBadRequest, "Jellyfin 地址格式不正确，应类似 http://192.168.6.4:18096")
				return
			}
		}
	}
	curCfg := s.st.Config()
	effJFURL := curCfg.JellyfinURL
	if in.JellyfinURL != nil {
		effJFURL = jfURL
	}
	effJFKey := strings.TrimSpace(curCfg.JellyfinAPIKey)
	if in.JellyfinClear {
		effJFKey = ""
	} else if in.JellyfinAPIKey != nil {
		if k := strings.TrimSpace(*in.JellyfinAPIKey); k != "" {
			effJFKey = k
		}
	}
	if in.JellyfinNotify != nil && *in.JellyfinNotify {
		if effJFURL == "" || effJFKey == "" {
			writeErr(w, http.StatusBadRequest, "开启「刮削后通知 Jellyfin 扫盘」前请先填写 Jellyfin 地址和 API Key")
			return
		}
	}

	// 先处理 STRM 目录变更：目录需存在/可创建且可写
	oldStrmDir := s.st.StrmDir()
	strmChanged := false
	if in.StrmDir != nil {
		newDir := strings.TrimSpace(*in.StrmDir)
		if newDir != "" && newDir != oldStrmDir {
			if err := s.st.SetStrmDir(newDir); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			strmChanged = true
		}
	}

	if err := s.st.Update(func(c *store.Config) error {
		if in.PublicBaseURL != nil {
			c.PublicBaseURL = base
		}
		if in.PlayMode != nil {
			c.PlayMode = mode
		}
		if in.ScanIntervalMin != nil {
			c.ScanIntervalMin = *in.ScanIntervalMin
		}
		if in.ScrapeEnabled != nil {
			c.ScrapeEnabled = *in.ScrapeEnabled
		}
		if in.ScrapeProxy != nil {
			c.ScrapeProxy = scrapeProxy
		}
		if in.ScrapeClearKey {
			c.ScrapeAPIKey = ""
		} else if in.ScrapeAPIKey != nil {
			if k := strings.TrimSpace(*in.ScrapeAPIKey); k != "" {
				c.ScrapeAPIKey = k
			}
		}
		if in.JellyfinURL != nil {
			c.JellyfinURL = jfURL
		}
		if in.JellyfinClear {
			c.JellyfinAPIKey = ""
			c.JellyfinNotify = false
		} else if in.JellyfinAPIKey != nil {
			if k := strings.TrimSpace(*in.JellyfinAPIKey); k != "" {
				c.JellyfinAPIKey = k
			}
		}
		if in.JellyfinNotify != nil {
			c.JellyfinNotify = *in.JellyfinNotify
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 更换目录后旧清单不再有效：清空各媒体库清单，下次扫描在新目录重新生成（旧目录里的 .strm 需手动清理）
	if strmChanged {
		for _, lib := range s.st.Config().Libraries {
			_ = s.st.DropManifest(lib.ID)
		}
	}
	writeJSON(w, http.StatusOK, s.buildConfigResp())
}

// ---------- 夸克账号 ----------

// GET /api/account 实时校验账号状态
func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	acc, err := s.Quark().Account(ctx)
	if err != nil {
		msg := "夸克登录已失效，请重新设置 Cookie"
		if errors.Is(err, quark.ErrNoCookie) {
			msg = "尚未设置夸克 Cookie"
		} else if !errors.Is(err, quark.ErrUnauthorized) {
			msg = "检查账号失败: " + err.Error()
		}
		s.setAccountCache(&store.AccountInfo{OK: false, Error: msg, CheckedAt: store.NowMS()})
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
		return
	}
	info := &store.AccountInfo{Nickname: acc.Nickname, Avatar: acc.Avatar, OK: true, CheckedAt: store.NowMS()}
	s.setAccountCache(info)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "account": info})
}

// POST /api/account/cookie 保存并验证用户粘贴的 Cookie
func (s *Server) handleSaveCookie(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cookie string `json:"cookie"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ck := quark.NormalizeCookie(in.Cookie)
	if ck == "" {
		writeErr(w, http.StatusBadRequest, "Cookie 为空或格式不正确")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	client := s.newQuarkClient(ck)
	acc, err := client.Account(ctx)
	if err != nil {
		if errors.Is(err, quark.ErrUnauthorized) {
			writeErr(w, http.StatusBadRequest, "Cookie 无效或已过期，请确认复制的是已登录状态下完整的 Cookie")
			return
		}
		writeErr(w, http.StatusBadGateway, "验证 Cookie 时请求夸克失败: "+err.Error())
		return
	}
	s.quarkMu.Lock()
	s.quark = client
	s.quarkMu.Unlock()
	s.persistCookie(client.Cookie())
	info := &store.AccountInfo{Nickname: acc.Nickname, Avatar: acc.Avatar, OK: true, CheckedAt: store.NowMS()}
	s.setAccountCache(info)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "account": info})
}

// POST /api/account/qr 生成扫码登录二维码（实验性）
func (s *Server) handleQRNew(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	qr, err := s.Quark().QRNew(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "获取二维码失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, qr)
}

// GET /api/account/qr/poll?token=xxx
func (s *Server) handleQRPoll(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		writeErr(w, http.StatusBadRequest, "缺少 token")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	res, err := s.Quark().QRPoll(ctx, token)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "查询扫码状态失败: "+err.Error())
		return
	}
	if res.Status == "ok" {
		s.persistCookie(s.Quark().Cookie())
		if res.Account != nil {
			s.setAccountCache(&store.AccountInfo{Nickname: res.Account.Nickname, Avatar: res.Account.Avatar, OK: true, CheckedAt: store.NowMS()})
		}
	}
	writeJSON(w, http.StatusOK, res)
}

// ---------- 网盘浏览 ----------

type fileEntry struct {
	Fid       string `json:"fid"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Dir       bool   `json:"dir"`
	IsVideo   bool   `json:"is_video"`
	UpdatedAt int64  `json:"updated_at"`
}

// GET /api/files?fid=0
func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	fid := r.URL.Query().Get("fid")
	if fid == "" {
		fid = "0"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	files, err := s.Quark().List(ctx, fid)
	if err != nil {
		s.writeQuarkErr(w, err)
		return
	}
	entries := make([]fileEntry, 0, len(files))
	for _, f := range files {
		entries = append(entries, fileEntry{
			Fid:       f.Fid,
			Name:      f.FileName,
			Size:      f.Size,
			Dir:       f.IsDir(),
			IsVideo:   !f.IsDir() && rename.IsVideo(f.FileName),
			UpdatedAt: f.UpdatedAt,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	level2 := false
	if r.URL.Query().Get("probe") != "0" {
		level2 = s.isLevel2Dir(ctx, entries)
	}
	writeJSON(w, http.StatusOK, map[string]any{"fid": fid, "entries": entries, "level2": level2})
}

// ---------- 媒体库 ----------

// POST /api/libraries
func (s *Server) handleAddLibrary(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fid   string            `json:"fid"`
		Path  string            `json:"path"`
		Name  string            `json:"name"`
		Trail []store.TrailItem `json:"trail"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Fid = strings.TrimSpace(in.Fid)
	if in.Fid == "" {
		writeErr(w, http.StatusBadRequest, "缺少文件夹 fid")
		return
	}
	p := cleanPath(in.Path)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = pathBase(p)
	}
	if name == "" || name == "/" {
		name = "媒体库"
	}
	sub := sanitizeSubdir(pathBase(p))
	if sub == "" {
		sub = sanitizeSubdir(name)
	}
	if sub == "" {
		sub = "library"
	}
	// 规范化面包屑路径：偶尔最多 16 级，末级必须是所选文件夹自身
	var trail []store.TrailItem
	for _, t := range in.Trail {
		t.Fid = strings.TrimSpace(t.Fid)
		t.Name = strings.TrimSpace(t.Name)
		if t.Fid == "" || t.Name == "" || len(trail) >= 16 {
			continue
		}
		trail = append(trail, t)
	}
	if len(trail) > 0 && trail[len(trail)-1].Fid != in.Fid {
		trail = nil
	}
	var created store.Library
	err := s.st.Update(func(c *store.Config) error {
		for _, l := range c.Libraries {
			if l.RemoteFID == in.Fid {
				return errLibExists
			}
		}
		sub = uniqueSubdir(c.Libraries, sub, "")
		created = store.Library{
			ID:          store.RandomHex(4),
			Name:        name,
			RemoteFID:   in.Fid,
			RemotePath:  p,
			Trail:       trail,
			LocalSubdir: sub,
			Enabled:     true,
		}
		c.Libraries = append(c.Libraries, created)
		return nil
	})
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, errLibExists) {
			code = http.StatusConflict
		}
		writeErr(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func pathBase(p string) string {
	p = strings.TrimRight(strings.TrimSpace(p), "/")
	if p == "" {
		return ""
	}
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return p
	}
	return p[i+1:]
}

func sanitizeSubdir(name string) string {
	s := strings.TrimSpace(name)
	if s == "" || s == "/" || s == "." || s == ".." {
		return ""
	}
	return strings.TrimSuffix(strm.SanitizeSegment(s), ".strm")
}

func uniqueSubdir(libs []store.Library, sub, selfID string) string {
	exists := func(s string) bool {
		for _, l := range libs {
			if l.ID != selfID && strings.EqualFold(l.LocalSubdir, s) {
				return true
			}
		}
		return false
	}
	if !exists(sub) {
		return sub
	}
	for i := 2; i < 1000; i++ {
		cand := fmt.Sprintf("%s-%d", sub, i)
		if !exists(cand) {
			return cand
		}
	}
	return sub + "-" + store.RandomHex(2)
}

// PUT /api/libraries/{id}
func (s *Server) handleUpdateLibrary(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name        *string `json:"name"`
		LocalSubdir *string `json:"local_subdir"`
		Enabled     *bool   `json:"enabled"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var updated store.Library
	err := s.st.Update(func(c *store.Config) error {
		for i := range c.Libraries {
			l := &c.Libraries[i]
			if l.ID != id {
				continue
			}
			if in.Name != nil {
				if n := strings.TrimSpace(*in.Name); n != "" {
					l.Name = n
				}
			}
			if in.LocalSubdir != nil {
				sub := sanitizeSubdir(*in.LocalSubdir)
				if sub == "" {
					return errors.New("本地子目录名不合法")
				}
				l.LocalSubdir = uniqueSubdir(c.Libraries, sub, id)
			}
			if in.Enabled != nil {
				l.Enabled = *in.Enabled
			}
			updated = *l
			return nil
		}
		return errLibNotFound
	})
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, errLibNotFound) {
			code = http.StatusNotFound
		}
		writeErr(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// POST /api/libraries/reorder 按传入的 id 顺序重排媒体库（未列出的保持原顺序排在后面）。
func (s *Server) handleReorderLibraries(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "缺少排序列表")
		return
	}
	err := s.st.Update(func(c *store.Config) error {
		byID := make(map[string]store.Library, len(c.Libraries))
		for _, l := range c.Libraries {
			byID[l.ID] = l
		}
		seen := map[string]bool{}
		out := make([]store.Library, 0, len(c.Libraries))
		for _, id := range in.IDs {
			if l, ok := byID[id]; ok && !seen[id] {
				out = append(out, l)
				seen[id] = true
			}
		}
		for _, l := range c.Libraries {
			if !seen[l.ID] {
				out = append(out, l)
			}
		}
		c.Libraries = out
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// DELETE /api/libraries/{id} 仅移除映射，不删除已生成的 .strm 文件
func (s *Server) handleDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	found := false
	err := s.st.Update(func(c *store.Config) error {
		out := c.Libraries[:0]
		for _, l := range c.Libraries {
			if l.ID == id {
				found = true
				continue
			}
			out = append(out, l)
		}
		c.Libraries = out
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "媒体库不存在")
		return
	}
	_ = s.st.DropManifest(id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// GET /api/stream-url?fid=xxx&name=xxx 生成单个文件的播放地址（调试/复制链接用）
func (s *Server) handleStreamURL(w http.ResponseWriter, r *http.Request) {
	fid := strings.TrimSpace(r.URL.Query().Get("fid"))
	if fid == "" {
		writeErr(w, http.StatusBadRequest, "缺少 fid")
		return
	}
	base := s.ensureBaseURL(r)
	if base == "" {
		writeErr(w, http.StatusBadRequest, "无法确定访问地址，请先在设置中填写基础地址")
		return
	}
	name := r.URL.Query().Get("name")
	writeJSON(w, http.StatusOK, map[string]any{"url": s.streamURL(base, fid, name)})
}

// ---------- 智能重命名 ----------

type renamePreviewReq struct {
	Fid        string `json:"fid"`
	FolderName string `json:"folder_name"`
	FolderPath string `json:"folder_path"`
	Series     string `json:"series"`
	Season     int    `json:"season"`
}

// POST /api/rename/preview
func (s *Server) handleRenamePreview(w http.ResponseWriter, r *http.Request) {
	var in renamePreviewReq
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Fid = strings.TrimSpace(in.Fid)
	if in.Fid == "" {
		writeErr(w, http.StatusBadRequest, "缺少文件夹 fid")
		return
	}
	folderName := strings.TrimSpace(in.FolderName)
	if folderName == "" {
		folderName = pathBase(cleanPath(in.FolderPath))
	}
	if folderName == "" {
		folderName = "未命名剧集"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	var (
		items    []rename.Item
		warnings []string
		listed   int
	)
	const maxListedDirs = 80
	var collect func(dirFid, dirName string, depth int)
	collect = func(dirFid, dirName string, depth int) {
		if listed >= maxListedDirs {
			return
		}
		listed++
		files, err := s.Quark().List(ctx, dirFid)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("读取子目录 %s 失败: %v", dirName, err))
			return
		}
		for _, f := range files {
			if !f.IsDir() {
				if rename.IsVideo(f.FileName) {
					items = append(items, rename.Item{Fid: f.Fid, Name: f.FileName, DirFid: dirFid, DirName: dirName})
				}
				continue
			}
			if depth < 2 {
				collect(f.Fid, f.FileName, depth+1)
			}
		}
	}
	collect(in.Fid, folderName, 0)
	if len(items) == 0 && len(warnings) > 0 {
		// 根目录都读不了
		writeErr(w, http.StatusBadGateway, strings.Join(warnings, "；"))
		return
	}
	if listed >= maxListedDirs {
		warnings = append(warnings, fmt.Sprintf("子目录过多，仅处理了前 %d 个目录", maxListedDirs))
	}
	plan := rename.BuildPlan(folderName, items, rename.Options{Series: strings.TrimSpace(in.Series), Season: in.Season})
	writeJSON(w, http.StatusOK, map[string]any{
		"plan":    plan,
		"folder":  map[string]string{"fid": in.Fid, "name": folderName, "path": cleanPath(in.FolderPath)},
		"warning": strings.Join(warnings, "；"),
	})
}

type renameApplyItem struct {
	Fid     string `json:"fid"`
	DirFid  string `json:"dir_fid"`
	OldName string `json:"old_name"`
	NewName string `json:"new_name"`
}

type renameApplyReq struct {
	FolderFid  string            `json:"folder_fid"`
	FolderPath string            `json:"folder_path"`
	FolderName string            `json:"folder_name"`
	Series     string            `json:"series"`
	Items      []renameApplyItem `json:"items"`
}

func validateNewName(oldName, newName string) error {
	name := strings.TrimSpace(newName)
	if name == "" {
		return errors.New("新名称为空")
	}
	if len([]rune(name)) > 180 {
		return errors.New("新名称过长")
	}
	for _, r := range name {
		if strm.IsInvalidNameRune(r) {
			return errors.New("新名称包含非法字符")
		}
	}
	if !rename.IsVideo(name) {
		return errors.New("新名称必须保留视频扩展名")
	}
	if !strings.EqualFold(filepath.Ext(name), filepath.Ext(oldName)) {
		return errors.New("不能修改扩展名")
	}
	return nil
}

// POST /api/rename/apply
func (s *Server) handleRenameApply(w http.ResponseWriter, r *http.Request) {
	var in renameApplyReq
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Items) == 0 {
		writeErr(w, http.StatusBadRequest, "没有需要重命名的文件")
		return
	}
	if len(in.Items) > 500 {
		writeErr(w, http.StatusBadRequest, "单次最多重命名 500 个文件")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()

	pending := make([]bool, len(in.Items))
	results := make([]store.RenameItem, len(in.Items))
	seen := map[string]int{}
	for i, it := range in.Items {
		it.NewName = strings.TrimSpace(it.NewName)
		it.OldName = strings.TrimSpace(it.OldName)
		ri := store.RenameItem{Fid: it.Fid, DirFid: it.DirFid, OldName: it.OldName, NewName: it.NewName}
		switch {
		case it.Fid == "":
			ri.Message = "缺少 fid"
		case it.NewName == it.OldName:
			ri.OK = true
			ri.Message = "名称未变化，已跳过"
		default:
			if err := validateNewName(it.OldName, it.NewName); err != nil {
				ri.Message = err.Error()
				break
			}
			key := it.DirFid + "|" + strings.ToLower(it.NewName)
			if prev, dup := seen[key]; dup && pending[prev] {
				ri.Message = "批次内目标名称重复"
				break
			}
			seen[key] = i
			pending[i] = true
		}
		results[i] = ri
	}

	client := s.Quark()
	abortMsg := ""
	okCount, failCount := 0, 0
	for i, it := range in.Items {
		if !pending[i] {
			continue
		}
		if abortMsg != "" {
			results[i].Message = abortMsg
			continue
		}
		if err := ctx.Err(); err != nil {
			abortMsg = "操作超时，剩余文件未处理"
			results[i].Message = abortMsg
			continue
		}
		it.NewName = strings.TrimSpace(it.NewName)
		if err := client.Rename(ctx, it.Fid, it.NewName); err != nil {
			msg := err.Error()
			var ae *quark.APIError
			if errors.As(err, &ae) {
				msg = ae.Message
			}
			if quark.IsAuthError(err) {
				abortMsg = "夸克登录已失效，请重新登录后重试"
				results[i].Message = abortMsg
				continue
			}
			results[i].Message = msg
			continue
		}
		results[i].OK = true
		results[i].Message = "重命名成功"
		okCount++
	}
	for i := range results {
		if !results[i].OK {
			failCount++
		}
	}

	batchID := ""
	if okCount > 0 {
		batchID = store.RandomHex(6)
		batch := store.RenameBatch{
			ID:         batchID,
			At:         store.NowMS(),
			FolderFid:  in.FolderFid,
			FolderPath: in.FolderPath,
			Series:     in.Series,
			Items:      results,
		}
		if err := s.st.AddRenameBatch(batch); err != nil {
			log.Printf("保存重命名记录失败: %v", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch_id": batchID,
		"results":  results,
		"ok":       okCount,
		"failed":   failCount,
	})
}

// GET /api/rename/history
func (s *Server) handleRenameHistory(w http.ResponseWriter, r *http.Request) {
	all := s.st.Renames()
	if len(all) > 20 {
		all = all[:20]
	}
	if all == nil {
		all = []store.RenameBatch{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"batches": all})
}

// POST /api/plays/clear  清空最近播放记录（并重置内存中的观看会话）
func (s *Server) handlePlaysClear(w http.ResponseWriter, r *http.Request) {
	n, err := s.st.ClearPlays()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.playMu.Lock()
	s.plays = map[string]*playSession{}
	s.playMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cleared": n})
}

// POST /api/rename/history/clear
func (s *Server) handleRenameHistoryClear(w http.ResponseWriter, r *http.Request) {
	n, err := s.st.ClearRenames()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cleared": n})
}

// POST /api/rename/undo
func (s *Server) handleRenameUndo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var batch *store.RenameBatch
	for _, b := range s.st.Renames() {
		if b.ID == in.ID {
			bb := b
			batch = &bb
			break
		}
	}
	if batch == nil {
		writeErr(w, http.StatusNotFound, "未找到该重命名记录")
		return
	}
	if batch.Undone {
		writeErr(w, http.StatusBadRequest, "该批次已经撤销过了")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	client := s.Quark()
	okN, failN := 0, 0
	firstErr := ""
	for i := len(batch.Items) - 1; i >= 0; i-- {
		it := batch.Items[i]
		if !it.OK || it.OldName == it.NewName {
			continue
		}
		if err := client.Rename(ctx, it.Fid, it.OldName); err != nil {
			failN++
			if firstErr == "" {
				firstErr = err.Error()
				var ae *quark.APIError
				if errors.As(err, &ae) {
					firstErr = ae.Message
				}
			}
			continue
		}
		okN++
	}
	if err := s.st.UpdateRenameBatch(in.ID, func(b *store.RenameBatch) error {
		b.Undone = true
		b.UndoneAt = store.NowMS()
		b.UndoOK = okN
		b.UndoFail = failN
		return nil
	}); err != nil {
		log.Printf("更新重命名记录失败: %v", err)
	}
	resp := map[string]any{"ok": okN, "failed": failN}
	if firstErr != "" {
		resp["message"] = "部分文件撤销失败: " + firstErr
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------- 网盘文件直接操作（重命名 / 删除） ----------

// validateCloudName 校验夸克网盘中的文件/文件夹名称。
func validateCloudName(name string) error {
	if name == "" {
		return errors.New("名称不能为空")
	}
	if name == "." || name == ".." {
		return errors.New("名称不合法")
	}
	if len([]rune(name)) > 200 {
		return errors.New("名称过长")
	}
	for _, r := range name {
		if r < 32 || r == '/' || r == 92 {
			return errors.New("名称不能包含斜杠或控制字符")
		}
	}
	return nil
}

// POST /api/files/rename  {fid, old_name, new_name, is_dir}
func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fid     string `json:"fid"`
		OldName string `json:"old_name"`
		NewName string `json:"new_name"`
		IsDir   bool   `json:"is_dir"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Fid = strings.TrimSpace(in.Fid)
	in.NewName = strings.TrimSpace(in.NewName)
	in.OldName = strings.TrimSpace(in.OldName)
	if in.Fid == "" {
		writeErr(w, http.StatusBadRequest, "缺少 fid")
		return
	}
	if err := validateCloudName(in.NewName); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.NewName == in.OldName {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "new_name": in.NewName})
		return
	}
	if !in.IsDir && rename.IsVideo(in.OldName) && !rename.IsVideo(in.NewName) {
		writeErr(w, http.StatusBadRequest, "请保留视频扩展名（如 .mp4 / .mkv），否则媒体库无法识别")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.Quark().Rename(ctx, in.Fid, in.NewName); err != nil {
		s.writeQuarkErr(w, err)
		return
	}
	// 若改的是媒体库映射的目录名，不影响 fid 映射；.strm 在下次扫描时按新名称重建
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "new_name": in.NewName})
}

// POST /api/files/delete  {fids: []}
// 删除后进入夸克回收站，并异步重新扫描媒体库以清理对应的 .strm。
func (s *Server) handleFilesDelete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fids []string `json:"fids"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	seen := map[string]bool{}
	var fids []string
	for _, f := range in.Fids {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		fids = append(fids, f)
	}
	if len(fids) == 0 {
		writeErr(w, http.StatusBadRequest, "没有选择要删除的文件")
		return
	}
	if len(fids) > 200 {
		writeErr(w, http.StatusBadRequest, "单次最多删除 200 项")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if err := s.Quark().Delete(ctx, fids); err != nil {
		s.writeQuarkErr(w, err)
		return
	}
	// 异步刷新媒体库：清理已删除文件对应的 .strm（不阻塞当前请求）
	go s.rescanAfterChange()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(fids)})
}
