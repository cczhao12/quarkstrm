package server

import (
	"context"
	"time"

	"github.com/cczhao12/quarkstrm/internal/rename"
)

const (
	dirProbeTTL = 5 * time.Minute
	// 单次打开目录最多探测的子文件夹数，避免一次打开触发过多夸克请求。
	dirProbeLimit = 12
)

// dirProbeEntry 缓存某个文件夹下是否「直接」放着视频文件。
type dirProbeEntry struct {
	hasVideo bool
	at       time.Time
}

func (s *Server) cachedDirHasVideo(fid string) (bool, bool) {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	e, ok := s.probes[fid]
	if !ok || time.Since(e.at) > dirProbeTTL {
		return false, false
	}
	return e.hasVideo, true
}

func (s *Server) storeDirHasVideo(fid string, has bool) {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	if len(s.probes) > 1000 {
		now := time.Now()
		for k, v := range s.probes {
			if now.Sub(v.at) > dirProbeTTL {
				delete(s.probes, k)
			}
		}
	}
	s.probes[fid] = dirProbeEntry{hasVideo: has, at: time.Now()}
}

// isLevel2Dir 判断当前网盘目录是否为「第 2 级目录」：
// 直接装着视频的文件夹是第 1 级；它的上一级（子文件夹中直接含视频文件）是第 2 级。
// 第 2 级目录以子文件夹为行 → 显示「刮削」「生成STRM」，不显示「设为媒体库」；
// 第 3 级及以上（子文件夹都只是分类/季目录，不直接含视频）→ 显示「设为媒体库」「生成STRM」。
// 不依赖「当前目录是否为已登记媒体库」，所以多套一层目录的媒体库也不会错位。
func (s *Server) isLevel2Dir(ctx context.Context, entries []fileEntry) bool {
	hasDir := false
	for _, e := range entries {
		if !e.Dir && e.IsVideo {
			return false // 当前目录本身就是第 1 级
		}
		if e.Dir {
			hasDir = true
		}
	}
	if !hasDir {
		return false
	}
	probed := 0
	for _, e := range entries {
		if !e.Dir {
			continue
		}
		if has, ok := s.cachedDirHasVideo(e.Fid); ok {
			if has {
				return true
			}
			continue
		}
		if probed >= dirProbeLimit || ctx.Err() != nil {
			break
		}
		probed++
		files, err := s.Quark().List(ctx, e.Fid)
		if err != nil {
			continue
		}
		has := false
		for _, f := range files {
			if !f.IsDir() && f.File && rename.IsVideo(f.FileName) {
				has = true
				break
			}
		}
		s.storeDirHasVideo(e.Fid, has)
		if has {
			return true
		}
	}
	return false
}
