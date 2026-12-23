package server

import (
	"net/http"
	"sort"
	"time"

	"github.com/cczhao12/quarkstrm/internal/store"
)

// 播放会话去重参数（变量便于测试缩短时间）。
var (
	// playIdleTimeout：同一集超过这么久没有任何请求/传输活动，视为上一次观看已结束。
	playIdleTimeout = 6 * time.Hour
	// playRestartGap：未看完的会话静默超过这么久后，又从接近开头的位置请求，视为重新观看。
	// 播放中拖动/回顾开头通常紧接着上一条请求，间隔远小于该值，不会新建记录；
	// 暂停后从中间位置继续则无论间隔多久（未超过 playIdleTimeout）都归入同一次观看。
	playRestartGap = 30 * time.Minute
	// playCompleteRatio：本次观看累计传输到的字节覆盖整文件的比例达到该值即视为看完。
	// 用“已覆盖的字节区间”而非“最大偏移”判定，避免片尾 moov 探测、拖动到结尾等少量请求被误判为看完。
	playCompleteRatio = 0.90
	// playCompleteGrace：看完后极短时间内的重复请求仍归入原会话，超过后才允许从开头开始新的一次观看。
	playCompleteGrace = 2 * time.Second
)

type byteSpan struct {
	start int64
	end   int64 // [start, end)
}

// playSession 是内存中的一次观看会话。同一集（fid）在一次观看过程中只对应一条 PlayRecord。
type playSession struct {
	fid          string
	name         string
	mode         string
	ua           string
	atMS         int64
	startedAt    time.Time
	lastActivity time.Time
	completed    bool
	completedAt  time.Time
	total        int64
	covered      int64
	spans        []byteSpan
}

// beginPlay 在流真正开始向客户端发送（已写出成功响应头）时调用：
// 首次播放创建一条记录；后续的快进/拖动、暂停继续、缓冲重试、重复请求都归入同一会话。
func (s *Server) beginPlay(r *http.Request, fid, name, mode string, status int, start, total int64, redirect bool) *playSession {
	now := time.Now()
	ua := truncateUA(r.UserAgent())
	nearStart := start >= 0 && start <= nearStartTolerance(total)

	s.playMu.Lock()
	defer s.playMu.Unlock()
	if s.plays == nil {
		s.plays = map[string]*playSession{}
	}
	for k, ps := range s.plays {
		if now.Sub(ps.lastActivity) > playIdleTimeout+playRestartGap {
			delete(s.plays, k)
		}
	}
	cur := s.plays[fid]
	if cur == nil {
		cur = s.adoptPersistedPlayLocked(fid, now)
	}
	if cur != nil && s.sameWatchSessionLocked(cur, now, nearStart, redirect) {
		cur.lastActivity = now
		if cur.total <= 0 && total > 0 {
			cur.total = total
		}
		if cur.name == "" && name != "" {
			cur.name = name
		}
		s.plays[fid] = cur
		return cur
	}

	at := now.UnixMilli()
	s.st.AddPlay(store.PlayRecord{Fid: fid, Name: name, Mode: mode, UA: ua, At: at, Status: status})
	ps := &playSession{
		fid:          fid,
		name:         name,
		mode:         mode,
		ua:           ua,
		atMS:         at,
		startedAt:    now,
		lastActivity: now,
		total:        total,
	}
	s.plays[fid] = ps
	return ps
}

// sameWatchSessionLocked 判断当前请求是否仍属于上一次观看。
// 注意：fast-forward/seek 只是新的 Range 请求，不是新的观看；只有看完后重新从开头播放、
// 静默很久后从头重看、或超过空闲超时，才会开启新会话。
func (s *Server) sameWatchSessionLocked(ps *playSession, now time.Time, nearStart, redirect bool) bool {
	idle := now.Sub(ps.lastActivity)
	if idle < 0 {
		idle = 0
	}
	if idle > playIdleTimeout {
		return false
	}
	// 已看完且不是 302（302 无法感知完成）：从开头重新播放算新的一次观看；
	// 刚看完的极短时间内重复上报（playCompleteGrace）仍归原会话，避免收尾请求造成重复记录。
	if ps.completed && !redirect && nearStart {
		if ps.completedAt.IsZero() || now.Sub(ps.completedAt) > playCompleteGrace {
			return false
		}
	}
	// 未看完但静默较久后又从头开始 → 用户重新点开了这一集
	if nearStart && idle > playRestartGap {
		return false
	}
	return true
}

// adoptPersistedPlayLocked 在服务重启后，用内存中尚未恢复的同 fid 最近记录接续会话，避免重启造成重复记录。
func (s *Server) adoptPersistedPlayLocked(fid string, now time.Time) *playSession {
	for _, rec := range s.st.Plays() {
		if rec.Fid != fid {
			continue
		}
		at := time.UnixMilli(rec.At)
		idle := now.Sub(at)
		if idle < 0 {
			idle = 0
		}
		if idle > playIdleTimeout {
			return nil
		}
		ps := &playSession{
			fid:          fid,
			name:         rec.Name,
			mode:         rec.Mode,
			ua:           rec.UA,
			atMS:         rec.At,
			startedAt:    at,
			lastActivity: at,
			completed:    rec.Completed,
		}
		if rec.Completed {
			ps.completedAt = at
		}
		return ps
	}
	return nil
}

// nearStartTolerance 判断请求起点是否算“从头开始”。总大小未知时只认恰好从 0 开始。
func nearStartTolerance(total int64) int64 {
	if total <= 0 {
		return 0
	}
	tol := total / 100 // 文件开头 1%
	if max := int64(64 << 10); tol > max {
		tol = max
	}
	return tol
}

// playProgress 记录本次请求实际向客户端写出的字节区间 [pos, pos+n)。
// 同时刷新会话活跃时间，并在累计覆盖足够多内容时判定本次观看已完成。
func (s *Server) playProgress(ps *playSession, pos, n int64) {
	if ps == nil || n <= 0 || pos < 0 {
		return
	}
	now := time.Now()
	completedNow := false
	s.playMu.Lock()
	ps.lastActivity = now
	ps.addSpan(pos, pos+n)
	if !ps.completed && ps.total > 0 && float64(ps.covered) >= float64(ps.total)*playCompleteRatio {
		ps.completed = true
		ps.completedAt = now
		completedNow = true
	}
	fid, at := ps.fid, ps.atMS
	s.playMu.Unlock()
	if completedNow {
		s.st.MarkPlayCompleted(fid, at)
	}
}

// addSpan 合并已传输的字节区间并累计覆盖长度。
func (ps *playSession) addSpan(a, b int64) {
	if b <= a {
		return
	}
	if len(ps.spans) == 0 {
		ps.spans = append(ps.spans, byteSpan{a, b})
		ps.covered = b - a
		return
	}
	ps.spans = append(ps.spans, byteSpan{a, b})
	sort.Slice(ps.spans, func(i, j int) bool {
		if ps.spans[i].start == ps.spans[j].start {
			return ps.spans[i].end < ps.spans[j].end
		}
		return ps.spans[i].start < ps.spans[j].start
	})
	merged := ps.spans[:0]
	var covered int64
	for _, sp := range ps.spans {
		if len(merged) == 0 || sp.start > merged[len(merged)-1].end {
			merged = append(merged, sp)
		} else if sp.end > merged[len(merged)-1].end {
			merged[len(merged)-1].end = sp.end
		}
	}
	ps.spans = merged
	for _, sp := range ps.spans {
		covered += sp.end - sp.start
	}
	ps.covered = covered
}

func truncateUA(ua string) string {
	if len(ua) > 140 {
		return ua[:140]
	}
	return ua
}

// playProgressWriter 包装 ResponseWriter，把成功写出的字节回报给播放会话（用于单连接透传）。
type playProgressWriter struct {
	w    http.ResponseWriter
	s    *Server
	sess *playSession
	pos  int64
}

func (p *playProgressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if n > 0 {
		p.s.playProgress(p.sess, p.pos, int64(n))
		p.pos += int64(n)
	}
	return n, err
}
