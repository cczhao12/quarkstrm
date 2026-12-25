package server

import (
	"context"
	"errors"
	"fmt"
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

// 刮削启动相关错误：调用方用 errors.Is 区分状态码与提示文案。
var (
	errScrapeBusy  = errors.New("已有刮削任务在进行中，请稍候")
	errScrapeNoKey = errors.New("请先在「设置 → 自动刮削」中填写 TMDB API Key")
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

// scrapePrecheck 做一次快速预检（未填 Key / 已有任务）；真正的并发互斥由 startScrape 在锁内保证。
func (s *Server) scrapePrecheck() error {
	if strings.TrimSpace(s.st.Config().ScrapeAPIKey) == "" {
		return errScrapeNoKey
	}
	if s.scraping.Load() {
		return errScrapeBusy
	}
	return nil
}

func writeScrapeStartErr(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, errScrapeBusy):
		code = http.StatusConflict
	case errors.Is(err, errScrapeNoKey):
		code = http.StatusPreconditionFailed
	}
	writeErr(w, code, err.Error())
}

// scrapeJob 是一次顺序执行的刮削任务：扫描 libs 中 onlyKey 对应的目录。
type scrapeJob struct {
	libs    []store.Library
	onlyKey string
	force   bool
	reason  string
}

// startScrape 在后台启动一次刮削任务。
// 获取任务锁、校验 Key、初始化客户端与执行 prepare（如保存手动指定的 TMDB ID）都在同一把锁内完成，
// 任一环节失败时不会留下半截状态；成功返回 nil。
func (s *Server) startScrape(libs []store.Library, onlyKey string, force bool, reason string, prepare func() error) error {
	return s.startScrapeJobs([]scrapeJob{{libs: libs, onlyKey: onlyKey, force: force, reason: reason}}, prepare)
}

// startScrapeJobs 在后台按顺序执行一组刮削任务（批量目录刮削共用同一把任务锁）。
func (s *Server) startScrapeJobs(jobs []scrapeJob, prepare func() error) error {
	if !s.scrapeMu.TryLock() {
		return errScrapeBusy
	}
	cfg := s.st.Config()
	if strings.TrimSpace(cfg.ScrapeAPIKey) == "" {
		s.scrapeMu.Unlock()
		return errScrapeNoKey
	}
	tmdb, err := scrape.NewTMDB(cfg.ScrapeAPIKey, cfg.ScrapeProxy)
	if err != nil {
		s.scrapeMu.Unlock()
		log.Printf("初始化 TMDB 客户端失败: %v", err)
		return fmt.Errorf("初始化 TMDB 客户端失败: %w", err)
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			s.scrapeMu.Unlock()
			return err
		}
	}
	strmRoot := s.st.StrmDir()
	eng := scrape.NewEngine(tmdb, strmRoot, s.st)
	s.scraping.Store(true)
	go func() {
		for {
			for _, j := range jobs {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
				recs := eng.RunAll(ctx, j.libs, j.onlyKey, j.force)
				cancel()
				log.Printf("刮削完成（%s）：处理 %d 个条目", j.reason, len(recs))
			}
			// 处理运行期间排队的自动刮削任务（含批量任务的全部目录）
			next, ok := s.popPendingScrape()
			if !ok {
				s.scraping.Store(false)
				s.scrapeMu.Unlock()
				// 所有刮削任务结束后再通知 Jellyfin 扫盘，批量刮削不会每个目录扫一次
				s.notifyJellyfin()
				return
			}
			jobs = []scrapeJob{{libs: next.libs, onlyKey: next.key, force: false, reason: "自动补刮"}}
		}
	}()
	return nil
}

// triggerScrape 在 STRM 发生变化后自动刮削（仅当自动刮削已开启并填写了 Key）。
func (s *Server) triggerScrape(lib store.Library, onlyKey string) {
	cfg := s.st.Config()
	if !cfg.ScrapeEnabled || strings.TrimSpace(cfg.ScrapeAPIKey) == "" {
		return
	}
	if err := s.startScrape([]store.Library{lib}, onlyKey, false, "自动", nil); errors.Is(err, errScrapeBusy) {
		// 已有任务在跑：排队，等当前任务结束后继续，避免一次「全部生成STRM」漏掉后面的媒体库
		s.queueScrape(lib, onlyKey)
	}
}

// libForScrapeKey 找到键所属的媒体库。
func (s *Server) libForScrapeKey(key string) *store.Library {
	for _, l := range s.st.Config().Libraries {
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
	Diag      string `json:"diag,omitempty"`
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
			Files: len(rec.Files), Diag: rec.Diag, UpdatedAt: rec.UpdatedAt,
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
	if err := s.scrapePrecheck(); err != nil {
		writeScrapeStartErr(w, err)
		return
	}
	var libs []store.Library
	if id := strings.TrimSpace(in.LibraryID); id != "" {
		lib := s.findLibrary(id)
		if lib == nil {
			writeErr(w, http.StatusNotFound, "媒体库不存在")
			return
		}
		libs = append(libs, *lib)
	} else {
		libs = s.st.Config().Libraries
	}
	if len(libs) == 0 {
		writeErr(w, http.StatusBadRequest, "还没有媒体库，请先生成 STRM")
		return
	}
	if err := s.startScrape(libs, "", false, "手动", nil); err != nil {
		writeScrapeStartErr(w, err)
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
	if err := s.scrapePrecheck(); err != nil {
		writeScrapeStartErr(w, err)
		return
	}
	lib := s.libForScrapeKey(key)
	if lib == nil {
		writeErr(w, http.StatusNotFound, "未找到该目录所属的媒体库")
		return
	}
	// 手动 ID 在任务锁内写入：启动失败不会改动已有记录，也无需回滚
	prepare := func() error {
		rec, _ := s.st.GetScrape(key)
		rec.Key = key
		rec.ManualID = in.TmdbID
		if err := s.st.PutScrape(rec); err != nil {
			return fmt.Errorf("保存匹配失败: %w", err)
		}
		return nil
	}
	if err := s.startScrape([]store.Library{*lib}, key, true, "指定 ID", prepare); err != nil {
		writeScrapeStartErr(w, err)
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
	if err := s.scrapePrecheck(); err != nil {
		writeScrapeStartErr(w, err)
		return
	}
	lib := s.libForScrapeKey(key)
	if lib == nil {
		writeErr(w, http.StatusNotFound, "未找到该目录所属的媒体库")
		return
	}
	if err := s.startScrape([]store.Library{*lib}, key, true, "重新刮削", nil); err != nil {
		writeScrapeStartErr(w, err)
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
	if err := s.scrapePrecheck(); err != nil {
		writeScrapeStartErr(w, err)
		return
	}
	lib := s.findLibrary(strings.TrimSpace(in.LibraryID))
	if lib == nil {
		writeErr(w, http.StatusNotFound, "未找到该目录所属的媒体库")
		return
	}
	subName := strings.Trim(strings.TrimSpace(in.SubName), "/")
	key := strm.SubtreeRel(lib.LocalSubdir, subName)
	if !dirHasStrm(filepath.Join(s.st.StrmDir(), filepath.FromSlash(key)), 4) {
		writeErr(w, http.StatusBadRequest, "该目录还没有生成 STRM，请先点「生成STRM」")
		return
	}
	if err := s.startScrape([]store.Library{*lib}, key, false, "目录刮削", nil); err != nil {
		writeScrapeStartErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true, "key": key})
}

// POST /api/scrape/folders  {items: [{library_id, sub_name?}], force?: bool}
// 批量刮削网盘二级目录勾选的多个文件夹：校验通过后在同一个后台任务里按顺序逐个刮削。
// force=true 表示「批量重新刮削」：全量覆盖式重刮（等同 /api/scrape/refresh，先删本程序写过的文件再重写）。
func (s *Server) handleScrapeFolders(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items []struct {
			LibraryID string `json:"library_id"`
			SubName   string `json:"sub_name"`
		} `json:"items"`
		Force bool `json:"force"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.scrapePrecheck(); err != nil {
		writeScrapeStartErr(w, err)
		return
	}
	if len(in.Items) == 0 {
		writeErr(w, http.StatusBadRequest, "没有选择要刮削的目录")
		return
	}
	if len(in.Items) > 200 {
		writeErr(w, http.StatusBadRequest, "单次最多刮削 200 个目录")
		return
	}
	seen := map[string]bool{}
	jobs := make([]scrapeJob, 0, len(in.Items))
	for _, it := range in.Items {
		lib := s.findLibrary(strings.TrimSpace(it.LibraryID))
		if lib == nil {
			writeErr(w, http.StatusNotFound, "未找到该目录所属的媒体库")
			return
		}
		subName := strings.Trim(strings.TrimSpace(it.SubName), "/")
		key := strm.SubtreeRel(lib.LocalSubdir, subName)
		dedupe := lib.ID + "\x00" + key
		if seen[dedupe] {
			continue
		}
		seen[dedupe] = true
		if !dirHasStrm(filepath.Join(s.st.StrmDir(), filepath.FromSlash(key)), 4) {
			label := subName
			if label == "" {
				label = lib.Name
			}
			writeErr(w, http.StatusBadRequest, "「"+label+"」还没有生成 STRM，请先点「生成STRM」")
			return
		}
		reason := "批量刮削"
		if in.Force {
			reason = "批量重新刮削"
		}
		jobs = append(jobs, scrapeJob{
			libs:    []store.Library{*lib},
			onlyKey: key,
			force:   in.Force,
			reason:  reason,
		})
	}
	if len(jobs) == 0 {
		writeErr(w, http.StatusBadRequest, "没有可刮削的目录")
		return
	}
	if err := s.startScrapeJobs(jobs, nil); err != nil {
		writeScrapeStartErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true, "count": len(jobs)})
}

// POST /api/scrape/cleanup  {key?: string, all?: bool, records_only?: bool}
// 删除本程序生成的 NFO/图片（不碰 TMM 或手工文件）；records_only 只清空记录。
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
	// 用任务锁保证清理与刮削不会同时进行
	if !s.scrapeMu.TryLock() {
		writeErr(w, http.StatusConflict, "刮削任务进行中，请稍候再清理")
		return
	}
	defer s.scrapeMu.Unlock()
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
