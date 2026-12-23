package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cczhao12/quarkstrm/internal/quark"
	"github.com/cczhao12/quarkstrm/internal/store"
	"github.com/cczhao12/quarkstrm/internal/strm"
)

type scanResult struct {
	LibraryID string            `json:"library_id"`
	Name      string            `json:"name"`
	Summary   store.ScanSummary `json:"summary"`
}

// findLibrary 返回 id 对应的媒体库副本；不存在返回 nil。
func (s *Server) findLibrary(id string) *store.Library {
	for _, l := range s.st.Config().Libraries {
		if l.ID == id {
			ll := l
			return &ll
		}
	}
	return nil
}

// beginSync 尝试占用同步任务（同一时刻只允许一个扫描/生成任务）。
// 成功时返回释放函数，调用方必须 defer release()；已被占用时 ok 为 false。
func (s *Server) beginSync() (release func(), ok bool) {
	if !s.syncMu.TryLock() {
		return nil, false
	}
	s.syncing.Store(true)
	return func() {
		s.syncing.Store(false)
		s.syncMu.Unlock()
	}, true
}

// doScan 执行一次同步并回写媒体库状态。调用方需持有同步锁。
func (s *Server) doScan(ctx context.Context, lib store.Library, force bool, base string) store.ScanSummary {
	sum := strm.SyncLibrary(ctx, s.Quark(), s.st, lib, force, func(fid, name string) string {
		return s.streamURL(base, fid, name)
	})
	_ = s.st.Update(func(c *store.Config) error {
		for i := range c.Libraries {
			if c.Libraries[i].ID == lib.ID {
				cp := sum
				c.Libraries[i].LastScan = &cp
				if sum.Error == "" {
					c.Libraries[i].FileCount = sum.Total
				}
				break
			}
		}
		return nil
	})
	// 仅在 STRM 有增删改且自动刮削已开启时，后台自动补齐缺失的元数据
	if sum.Error == "" && sum.Added+sum.Updated+sum.Removed > 0 {
		s.triggerScrape(lib, "")
	}
	return sum
}

// scanOne 扫描单个媒体库（同步执行）。
func (s *Server) scanOne(w http.ResponseWriter, r *http.Request, id string, force bool) {
	base := s.ensureBaseURL(r)
	if base == "" {
		writeErr(w, http.StatusBadRequest, "无法确定访问地址，请先在设置中填写基础地址")
		return
	}
	if s.Quark().Cookie() == "" {
		writeErr(w, http.StatusPreconditionFailed, "尚未设置夸克 Cookie，请先在设置中登录")
		return
	}
	lib := s.findLibrary(id)
	if lib == nil {
		writeErr(w, http.StatusNotFound, "媒体库不存在")
		return
	}
	release, ok := s.beginSync()
	if !ok {
		writeErr(w, http.StatusConflict, "已有同步任务在进行中，请稍候")
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	sum := s.doScan(ctx, *lib, force, base)
	writeJSON(w, http.StatusOK, scanResult{LibraryID: lib.ID, Name: lib.Name, Summary: sum})
}

// POST /api/libraries/{id}/scan
func (s *Server) handleScanLibrary(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Force bool `json:"force"`
	}
	if err := readJSON(r, &in); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.scanOne(w, r, r.PathValue("id"), in.Force)
}

// scanSubtree 只生成某个媒体库下某个子目录（如某部剧集文件夹）的 STRM，不更新整库的上次生成摘要。
func (s *Server) scanSubtree(w http.ResponseWriter, r *http.Request, libID, subFID, subName string, force bool) {
	base := s.ensureBaseURL(r)
	if base == "" {
		writeErr(w, http.StatusBadRequest, "无法确定访问地址，请先在设置中填写基础地址")
		return
	}
	if s.Quark().Cookie() == "" {
		writeErr(w, http.StatusPreconditionFailed, "尚未设置夸克 Cookie，请先在设置中登录")
		return
	}
	if subFID == "" || subName == "" {
		writeErr(w, http.StatusBadRequest, "缺少子目录信息")
		return
	}
	lib := s.findLibrary(libID)
	if lib == nil {
		writeErr(w, http.StatusNotFound, "媒体库不存在")
		return
	}
	release, ok := s.beginSync()
	if !ok {
		writeErr(w, http.StatusConflict, "已有同步任务在进行中，请稍候")
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	sum := strm.SyncSubtree(ctx, s.Quark(), s.st, *lib, subFID, subName, force, func(fid, name string) string {
		return s.streamURL(base, fid, name)
	})
	if sum.Error == "" && sum.Added+sum.Updated+sum.Removed > 0 {
		s.triggerScrape(*lib, strm.SubtreeRel(lib.LocalSubdir, subName))
	}
	showName := subName
	if i := strings.LastIndex(subName, "/"); i >= 0 {
		showName = subName[i+1:]
	}
	writeJSON(w, http.StatusOK, scanResult{LibraryID: lib.ID, Name: showName, Summary: sum})
}

// POST /api/scan
func (s *Server) handleScanAll(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Force      bool     `json:"force"`
		LibraryID  string   `json:"library_id"`
		LibraryIDs []string `json:"library_ids"`
		SubFID     string   `json:"sub_fid"`
		SubName    string   `json:"sub_name"`
	}
	if err := readJSON(r, &in); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.LibraryID != "" {
		if in.SubFID != "" {
			s.scanSubtree(w, r, in.LibraryID, in.SubFID, in.SubName, in.Force)
		} else {
			s.scanOne(w, r, in.LibraryID, in.Force)
		}
		return
	}
	base := s.ensureBaseURL(r)
	if base == "" {
		writeErr(w, http.StatusBadRequest, "无法确定访问地址，请先在设置中填写基础地址")
		return
	}
	if s.Quark().Cookie() == "" {
		writeErr(w, http.StatusPreconditionFailed, "尚未设置夸克 Cookie，请先在设置中登录")
		return
	}
	release, ok := s.beginSync()
	if !ok {
		writeErr(w, http.StatusConflict, "已有同步任务在进行中，请稍候")
		return
	}
	defer release()
	cfg := s.st.Config()
	// 传了 library_ids 时只生成这些媒体库（不要求启用，供网盘按目录批量生成使用）；否则生成全部已启用的媒体库。
	only := make(map[string]bool, len(in.LibraryIDs))
	for _, id := range in.LibraryIDs {
		if id != "" {
			only[id] = true
		}
	}
	results := make([]scanResult, 0, len(cfg.Libraries))
	for _, lib := range cfg.Libraries {
		if len(only) > 0 {
			if !only[lib.ID] {
				continue
			}
		} else if !lib.Enabled {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
		sum := s.doScan(ctx, lib, in.Force, base)
		cancel()
		results = append(results, scanResult{LibraryID: lib.ID, Name: lib.Name, Summary: sum})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// autoSyncLoop 定时扫描已到期的媒体库。
func (s *Server) autoSyncLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.keepAliveOnce()
			s.autoSyncOnce()
		}
	}
}

func (s *Server) autoSyncOnce() {
	cfg := s.st.Config()
	if cfg.ScanIntervalMin <= 0 {
		return
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	if base == "" || s.Quark().Cookie() == "" {
		return
	}
	interval := time.Duration(cfg.ScanIntervalMin) * time.Minute
	for _, lib := range cfg.Libraries {
		select {
		case <-s.stop:
			return
		default:
		}
		if !lib.Enabled {
			continue
		}
		if lib.LastScan != nil && time.Since(time.UnixMilli(lib.LastScan.At)) < interval {
			continue
		}
		release, ok := s.beginSync()
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		_ = s.doScan(ctx, lib, false, base)
		cancel()
		release()
	}
}

// keepAliveOnce 每 3 小时调用一次账号接口：夸克会在响应里轮换 __puus 等 Cookie，
// 客户端收到后自动合并并落盘，从而保持登录态长期有效（原理同 OpenList 等项目的续期方式）。
func (s *Server) keepAliveOnce() {
	if s.Quark().Cookie() == "" {
		return
	}
	if time.Since(s.lastKeep) < 3*time.Hour {
		return
	}
	s.lastKeep = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	acc, err := s.Quark().Account(ctx)
	if err != nil {
		if errors.Is(err, quark.ErrNoCookie) {
			return
		}
		msg := "夸克登录已失效，请重新设置 Cookie"
		if !errors.Is(err, quark.ErrUnauthorized) {
			// 网络抖动等临时错误不覆盖账号状态
			return
		}
		cur := s.st.Config().Account
		if cur == nil || cur.OK || cur.Error != msg {
			s.setAccountCache(&store.AccountInfo{OK: false, Error: msg, CheckedAt: store.NowMS()})
		}
		return
	}
	s.setAccountCache(&store.AccountInfo{Nickname: acc.Nickname, Avatar: acc.Avatar, OK: true, CheckedAt: store.NowMS()})
}

// rescanAfterChange 在网盘文件被删除/改名后，后台刷新所有启用的媒体库，让 .strm 及时同步。
func (s *Server) rescanAfterChange() {
	cfg := s.st.Config()
	base := strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	if base == "" || s.Quark().Cookie() == "" {
		return
	}
	release, ok := s.beginSync()
	if !ok {
		return // 已有扫描在跑时会读取最新目录，这里不重复
	}
	defer release()
	for _, lib := range cfg.Libraries {
		if !lib.Enabled {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		_ = s.doScan(ctx, lib, false, base)
		cancel()
	}
}
