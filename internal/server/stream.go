package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const linkTTL = 2 * time.Minute

// streamChunkSize 是服务端代理时向夸克 CDN 分块拉取的块大小上限（变量便于测试调小）。
// 夸克 CDN 对非会员的单条长连接会限速；每块用一条新连接、有界 Range 请求可以保持高速，
// 再把各块无缝拼成同一个 HTTP 响应发给播放器。
// 实际每块大小由 nextChunkSize 按上一块的实测吞吐自适应调整（见 proxyChunked）。
var streamChunkSize int64 = 16 << 20

// 分块自适应与慢连接检测参数（变量便于测试调整）。
var (
	chunkStartSize    int64         = 4 << 20          // 首块大小
	chunkMinSize      int64         = 2 << 20          // 自适应下限：再小请求数会暴涨，容易撞限流
	chunkTargetSecs   float64       = 3                // 目标单块传输时长（秒）
	chunkMaxGrow      int64         = 4                // 单次最多放大到上一块的几倍，避免剧烈跳变
	chunkIdleTimeout  time.Duration = 5 * time.Second  // 有数据之后多久没有任何数据视为假死
	chunkFirstByte    time.Duration = 10 * time.Second // 一块开始后多久拿不到第一个字节就放弃
	chunkSlowWindow   time.Duration = 3 * time.Second  // 测速滑动窗口
	chunkSlowMinSpeed int64         = 300 << 10        // 窗口内平均速度低于此值视为被限速（正常约 10MB/s）
	chunkWatchTick    time.Duration = 500 * time.Millisecond
	chunkMaxSlowRuns  int           = 8 // 连续「慢块主动中断」上限：超过说明换连接也救不回来，不再折腾

	// 上游返回 429/503 且带 Retry-After 时优先按它等待；实时播放不能无限等，封顶 30 秒，
	// 超时后按此上限重试（客户端断开则 sleepCtx 会立刻返回）。
	chunkRetryAfterMax time.Duration = 30 * time.Second

	// 分块日志降噪：正常块不再逐块打印，只有「慢连接被主动中断」或「整块均速低于阈值」的块才输出，
	// 避免高峰期每秒刷一行、把 docker 日志撑大。需要完整逐块日志排查时设 QSTRM_STREAM_LOG_ALL=1。
	chunkSlowLogSpeed int64 = int64(envInt("QSTRM_STREAM_SLOW_LOG_KBPS", 800, 0, 102400)) << 10 // 整块均速低于此值才打印（KB/s，0=关闭速度判定）
	chunkLogAll       bool  = envInt("QSTRM_STREAM_LOG_ALL", 0, 0, 1) == 1                      // 1=恢复每块都打印
)

// shouldLogChunk 决定这一块要不要写日志：慢连接被主动中断、整块毫无进展、或整块平均速度低于
// chunkSlowLogSpeed 时才打印；其余正常块静默（QSTRM_STREAM_LOG_ALL=1 时全部打印）。
func shouldLogChunk(written int64, elapsed time.Duration, aborted bool) bool {
	if chunkLogAll || aborted || written <= 0 {
		return true
	}
	if chunkSlowLogSpeed <= 0 || elapsed <= 0 {
		return false
	}
	return float64(written)/elapsed.Seconds() < float64(chunkSlowLogSpeed)
}

// clampChunkSize 把块大小夹在 [下限, 上限] 内（下限不允许超过上限，测试把上限调得很小时仍然成立）。
func clampChunkSize(size int64) int64 {
	max := streamChunkSize
	if max <= 0 {
		max = 1
	}
	min := chunkMinSize
	if min > max {
		min = max
	}
	if size < min {
		return min
	}
	if size > max {
		return max
	}
	return size
}

// initialChunkSize 是首块大小：先用中等大小试出当前链路的真实速度，再自适应。
func initialChunkSize() int64 { return clampChunkSize(chunkStartSize) }

// nextChunkSize 按上一块的实测吞吐算下一块大小：目标是让单块传输耗时约 chunkTargetSecs 秒。
// 被限速时块自动变小（更快换到新连接拿回高速），空闲时放大到上限（减少握手与请求数）。
func nextChunkSize(prev, written int64, elapsed time.Duration) int64 {
	if written <= 0 || elapsed <= 0 {
		return clampChunkSize(chunkMinSize) // 上一块毫无进展：缩到最小，尽快换连接
	}
	speed := float64(written) / elapsed.Seconds()
	size := int64(speed * chunkTargetSecs)
	if prev > 0 && chunkMaxGrow > 0 && size > prev*chunkMaxGrow {
		size = prev * chunkMaxGrow
	}
	return clampChunkSize(size)
}

// chunkWatch 监控单块传输：长时间没有数据（假死）、或滑动窗口内平均速度过低（被限速）时，
// 取消这一块的 context，让阻塞中的 Read 立刻返回；随后 proxyChunked 从已发送位置换新连接续传，
// 不等整块跑完——这是高峰期卡顿的主要修复点。
type chunkWatch struct {
	mu      sync.Mutex
	started time.Time
	last    time.Time
	total   int64
	stop    chan struct{}
	once    sync.Once
	fired   bool
}

func startChunkWatch(cancel context.CancelFunc) *chunkWatch {
	cw := &chunkWatch{started: time.Now(), last: time.Now(), stop: make(chan struct{})}
	go cw.run(cancel)
	return cw
}

func (cw *chunkWatch) add(n int64) {
	if n <= 0 {
		return
	}
	cw.mu.Lock()
	cw.total += n
	cw.last = time.Now()
	cw.mu.Unlock()
}

func (cw *chunkWatch) close() { cw.once.Do(func() { close(cw.stop) }) }

func (cw *chunkWatch) aborted() bool {
	cw.mu.Lock()
	defer cw.mu.Unlock()
	return cw.fired
}

func (cw *chunkWatch) fire(cancel context.CancelFunc) {
	cw.mu.Lock()
	if cw.fired {
		cw.mu.Unlock()
		return
	}
	cw.fired = true
	cw.mu.Unlock()
	cancel()
}

func (cw *chunkWatch) run(cancel context.CancelFunc) {
	ticker := time.NewTicker(chunkWatchTick)
	defer ticker.Stop()
	winStart := time.Now()
	var winBytes int64
	for {
		select {
		case <-cw.stop:
			return
		case now := <-ticker.C:
			cw.mu.Lock()
			last, total := cw.last, cw.total
			cw.mu.Unlock()
			if total > 0 {
				if now.Sub(last) > chunkIdleTimeout {
					cw.fire(cancel)
					return
				}
			} else if now.Sub(cw.started) > chunkFirstByte {
				cw.fire(cancel)
				return
			}
			if now.Sub(winStart) >= chunkSlowWindow {
				speed := float64(total-winBytes) / now.Sub(winStart).Seconds()
				winStart, winBytes = now, total
				if total > 0 && speed < float64(chunkSlowMinSpeed) {
					cw.fire(cancel)
					return
				}
			}
		}
	}
}

type linkEntry struct {
	URL     string
	Cookie  string
	Expires time.Time
}

type linkCache struct {
	mu sync.Mutex
	m  map[string]linkEntry
}

func newLinkCache() *linkCache { return &linkCache{m: map[string]linkEntry{}} }

func (c *linkCache) get(fid string) (linkEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[fid]
	if !ok || time.Now().After(e.Expires) {
		if ok {
			delete(c.m, fid)
		}
		return linkEntry{}, false
	}
	return e, true
}

func (c *linkCache) set(fid string, e linkEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) > 500 {
		now := time.Now()
		for k, v := range c.m {
			if now.After(v.Expires) {
				delete(c.m, k)
			}
		}
	}
	c.m[fid] = e
}

func (c *linkCache) del(fid string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, fid)
}

func (s *Server) fetchLink(ctx context.Context, fid string, fresh bool) (linkEntry, error) {
	if !fresh {
		if e, ok := s.links.get(fid); ok {
			return e, nil
		}
	}
	client := s.Quark()
	u, err := client.DownloadURL(ctx, fid)
	if err != nil {
		return linkEntry{}, err
	}
	e := linkEntry{URL: u, Cookie: client.Cookie(), Expires: time.Now().Add(linkTTL)}
	s.links.set(fid, e)
	return e, nil
}

func mimeByExt(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mkv":
		return "video/x-matroska"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".ts", ".m2ts", ".mts", ".tp", ".trp":
		return "video/mp2t"
	case ".avi", ".divx":
		return "video/x-msvideo"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".flv":
		return "video/x-flv"
	case ".wmv", ".asf":
		return "video/x-ms-wmv"
	case ".mpg", ".mpeg", ".vob":
		return "video/mpeg"
	case ".rmvb", ".rm":
		return "application/vnd.rn-realmedia-vbr"
	case ".3gp":
		return "video/3gpp"
	}
	return "application/octet-stream"
}

// rangeSpec 是解析后的客户端 Range 请求。
type rangeSpec struct {
	hasRange bool
	start    int64
	end      int64 // -1 表示到文件末尾
	fallback bool  // true：不支持分块的形式（如 bytes=-N、多段），走单连接透传
}

func parseRangeHeader(h string) rangeSpec {
	h = strings.TrimSpace(h)
	if h == "" {
		return rangeSpec{end: -1}
	}
	if !strings.HasPrefix(h, "bytes=") {
		return rangeSpec{fallback: true}
	}
	spec := h[len("bytes="):]
	if strings.Contains(spec, ",") {
		return rangeSpec{fallback: true}
	}
	i := strings.Index(spec, "-")
	if i < 0 {
		return rangeSpec{fallback: true}
	}
	a := strings.TrimSpace(spec[:i])
	b := strings.TrimSpace(spec[i+1:])
	if a == "" {
		return rangeSpec{fallback: true}
	}
	start, err := strconv.ParseInt(a, 10, 64)
	if err != nil || start < 0 {
		return rangeSpec{fallback: true}
	}
	rs := rangeSpec{hasRange: true, start: start, end: -1}
	if b != "" {
		end, err := strconv.ParseInt(b, 10, 64)
		if err != nil || end < start {
			return rangeSpec{fallback: true}
		}
		rs.end = end
	}
	return rs
}

// parseContentRangeTotal 从 "bytes 0-1023/12345" 解析总大小。
func parseContentRangeTotal(cr string) (int64, bool) {
	cr = strings.TrimSpace(cr)
	if !strings.HasPrefix(cr, "bytes ") {
		return 0, false
	}
	i := strings.LastIndex(cr, "/")
	if i < 0 || i == len(cr)-1 {
		return 0, false
	}
	total, err := strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64)
	if err != nil || total < 0 {
		return 0, false
	}
	return total, true
}

// parseContentRangeStart 从 "bytes 0-1023/12345" 解析本次响应的起始偏移。
func parseContentRangeStart(cr string) (int64, bool) {
	cr = strings.TrimSpace(cr)
	if !strings.HasPrefix(cr, "bytes ") {
		return 0, false
	}
	rest := strings.TrimPrefix(cr, "bytes ")
	i := strings.Index(rest, "-")
	if i <= 0 {
		return 0, false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(rest[:i]), 10, 64)
	if err != nil || start < 0 {
		return 0, false
	}
	return start, true
}

const chunkOpenAttempts = 5

func chunkRetryDelay(attempt int) time.Duration {
	d := 200 * time.Millisecond << (attempt - 1)
	if d > 2*time.Second {
		d = 2 * time.Second
	}
	return d
}

// parseRetryAfter 解析上游 429/503 响应的 Retry-After 头（支持秒数与 HTTP 时间两种格式）。
// 缺失、非法、非正数或已过期时返回 0，由调用方退回默认退避。
func parseRetryAfter(h string) time.Duration {
	h = strings.TrimSpace(h)
	if h == "" {
		return 0
	}
	if secs, err := strconv.Atoi(h); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// retryDelayFor 决定一次重试前的等待时长：上游给了 Retry-After 就按它（封顶 chunkRetryAfterMax），
// 否则用默认的指数退避 chunkRetryDelay(attempt)。
func retryDelayFor(attempt int, hint time.Duration) time.Duration {
	if hint <= 0 {
		return chunkRetryDelay(attempt)
	}
	if hint > chunkRetryAfterMax {
		return chunkRetryAfterMax
	}
	return hint
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// parseUnsatisfiedRangeTotal 从 416 响应的 "bytes */12345" 解析总大小。
func parseUnsatisfiedRangeTotal(cr string) (int64, bool) {
	cr = strings.TrimSpace(cr)
	if !strings.HasPrefix(cr, "bytes */") {
		return 0, false
	}
	total, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(cr, "bytes */")), 10, 64)
	if err != nil || total <= 0 {
		return 0, false
	}
	return total, true
}

// withLinkRetry 用当前直链执行最多 attempts 次 fn：fn 返回 retry=true 时丢弃缓存直链、
// 换一条新直链并退避后重试；返回 retry=false 时立即结束（成功或无需重试的错误）。
// fn 可同时返回上游给的 Retry-After 建议（0 表示无），下一次退避优先采用它。
func (s *Server) withLinkRetry(ctx context.Context, fid string, link linkEntry, attempts int, fn func(link linkEntry) (retry bool, retryAfter time.Duration, err error)) (linkEntry, error) {
	var lastErr error
	var hint time.Duration
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			if err := sleepCtx(ctx, retryDelayFor(attempt, hint)); err != nil {
				return link, err
			}
			hint = 0
		}
		retry, ra, err := fn(link)
		if !retry {
			return link, err
		}
		if ctx.Err() != nil {
			return link, ctx.Err()
		}
		lastErr = err
		hint = ra
		if attempt == attempts-1 {
			break
		}
		// 直链可能已过期或上游临时异常：丢弃缓存并换一条新直链再试
		s.links.del(fid)
		nl, ferr := s.fetchLink(ctx, fid, true)
		if ferr != nil {
			if ctx.Err() != nil {
				return link, ctx.Err()
			}
			lastErr = ferr
			continue
		}
		link = nl
	}
	if lastErr == nil {
		lastErr = errors.New("拉取失败")
	}
	return link, lastErr
}

// probeTotal 用封闭范围 GET Range: bytes=pos-pos（只取 1 字节）获取文件总大小。
// 不能用开放式 Range bytes=pos- 代替：夸克 CDN 会把开放式请求当成整文件下载限速到 ~100KB/s
// （实测 0.1MB/s，而封闭范围 ~10MB/s），首块就会卡住；1 字节封闭范围很快返回 206，
// Content-Range 末尾带总大小。pos 越界时上游返回 416（Content-Range: bytes */total），同样能拿到总大小。
func (s *Server) probeTotal(ctx context.Context, fid string, link linkEntry, pos int64) (int64, linkEntry, error) {
	var total int64
	link, err := s.withLinkRetry(ctx, fid, link, chunkOpenAttempts, func(l linkEntry) (bool, time.Duration, error) {
		hdr := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", pos, pos)}}
		resp, err := s.Quark().DoCDNFresh(ctx, http.MethodGet, l.URL, hdr, l.Cookie)
		if err != nil {
			return true, 0, err
		}
		defer resp.Body.Close()
		const parseErr = "无法从夸克 CDN 响应解析文件总大小"
		switch resp.StatusCode {
		case http.StatusPartialContent:
			if st, ok := parseContentRangeStart(resp.Header.Get("Content-Range")); ok && st == pos {
				if t, ok := parseContentRangeTotal(resp.Header.Get("Content-Range")); ok && t > 0 {
					total = t
					return false, 0, nil
				}
			}
			return true, 0, errors.New(parseErr)
		case http.StatusRequestedRangeNotSatisfiable:
			if t, ok := parseUnsatisfiedRangeTotal(resp.Header.Get("Content-Range")); ok && t > 0 {
				total = t
				return false, 0, nil
			}
			return true, 0, errors.New(parseErr)
		default:
			return true, parseRetryAfter(resp.Header.Get("Retry-After")), fmt.Errorf("夸克 CDN 返回异常状态 %d", resp.StatusCode)
		}
	})
	if err != nil {
		return 0, link, err
	}
	return total, link, nil
}

// openRangeChunk 用一条新连接从夸克 CDN 拉取 [pos, pos+chunk-1] 这一块（不超过 end）。
// end 必须是已知的文件末尾（或客户端请求的结束偏移，且不超过文件末尾）：夸克 CDN 对结束位置
// 超过文件末尾的封闭 Range 会忽略 Range 返回 200 整文件，对开放式 Range（bytes=pos-）则限速到
// ~100KB/s，所以这里只用严格夹在文件内的封闭 Range。
// 网络错误、直链过期（401/403/410）、限流（429/5xx）、返回 200 整文件或 206 起点与 pos 不符时，
// 会刷新直链并退避重试，避免偶发一次上游抖动就把正在播放的流截断。
// 成功时返回的 resp 一定是 206（起点与 pos 一致）；起点越界时原样返回 416 交给调用方处理。
func (s *Server) openRangeChunk(ctx context.Context, fid string, link linkEntry, pos, end int64) (*http.Response, linkEntry, error) {
	return s.openRangeChunkSized(ctx, fid, link, pos, end, streamChunkSize)
}

// openRangeChunkSized 与 openRangeChunk 相同，但由调用方指定本块大小（自适应分块用）。
func (s *Server) openRangeChunkSized(ctx context.Context, fid string, link linkEntry, pos, end, size int64) (*http.Response, linkEntry, error) {
	if end < 0 {
		return nil, link, errors.New("openRangeChunk 需要已知的结束位置")
	}
	if size <= 0 {
		size = streamChunkSize
	}
	var out *http.Response
	link, err := s.withLinkRetry(ctx, fid, link, chunkOpenAttempts, func(l linkEntry) (bool, time.Duration, error) {
		chunkEnd := pos + size - 1
		if chunkEnd > end {
			chunkEnd = end
		}
		hdr := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", pos, chunkEnd)}}
		resp, err := s.Quark().DoCDNFresh(ctx, http.MethodGet, l.URL, hdr, l.Cookie)
		if err != nil {
			return true, 0, err
		}
		switch resp.StatusCode {
		case http.StatusPartialContent:
			if st, ok := parseContentRangeStart(resp.Header.Get("Content-Range")); ok && st == pos {
				out = resp
				return false, 0, nil
			}
			resp.Body.Close()
			return true, 0, fmt.Errorf("夸克 CDN 返回的 Content-Range 与请求起点不符: %s", resp.Header.Get("Content-Range"))
		case http.StatusRequestedRangeNotSatisfiable:
			out = resp
			return false, 0, nil
		default:
			// 包括 200 整文件（块尾越过文件末尾时上游会忽略 Range）与其他异常状态，均重试；
			// 429/503 等若带 Retry-After 则优先遵守它等待。
			hint := parseRetryAfter(resp.Header.Get("Retry-After"))
			resp.Body.Close()
			return true, hint, fmt.Errorf("夸克 CDN 返回异常状态 %d", resp.StatusCode)
		}
	})
	if err != nil {
		return nil, link, err
	}
	return out, link, nil
}

// openChunkCancelable 用独立的可取消 context 打开一块（慢连接检测要能只掐掉这一块，
// 不影响整个响应）；调用方负责在用完后调用返回的 cancel。
func (s *Server) openChunkCancelable(ctx context.Context, fid string, link linkEntry, pos, end, size int64) (*http.Response, linkEntry, context.CancelFunc, error) {
	cctx, cancel := context.WithCancel(ctx)
	resp, l, err := s.openRangeChunkSized(cctx, fid, link, pos, end, size)
	return resp, l, cancel, err
}

// copyToClient 把上游 body 的 need 字节转发给客户端，并区分是客户端断开还是上游中断。
// 返回 (已写入字节数, 客户端是否已断开, 上游/写入错误)。
func copyToClient(w http.ResponseWriter, body io.Reader, need int64) (int64, bool, error) {
	return copyToClientWatch(w, body, need, nil)
}

// copyToClientWatch 与 copyToClient 相同，但每成功写入一段就回调 onProgress（用于慢连接检测）。
func copyToClientWatch(w http.ResponseWriter, body io.Reader, need int64, onProgress func(int64)) (int64, bool, error) {
	buf := make([]byte, 64*1024)
	var written int64
	for written < need {
		// 每次最多只读到本次需要的字节数，避免把超出 Content-Length 的数据写给客户端导致响应被中断。
		rb := buf
		if remain := need - written; int64(len(rb)) > remain {
			rb = buf[:remain]
		}
		nr, rerr := body.Read(rb)
		if nr > 0 {
			nw, werr := w.Write(buf[:nr])
			written += int64(nw)
			if onProgress != nil {
				onProgress(int64(nw))
			}
			if werr != nil {
				return written, true, werr
			}
			if nw < nr {
				return written, true, io.ErrShortWrite
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				return written, false, io.ErrUnexpectedEOF
			}
			return written, false, rerr
		}
	}
	return written, false, nil
}

// linkExpiredStatus 判断 CDN 状态码是否表示直链过期/失效，值得刷新直链后重试。
func linkExpiredStatus(code int) bool {
	return code == http.StatusForbidden || code == http.StatusUnauthorized || code == http.StatusGone
}

// cdnRequest 发起一次 CDN 请求；返回 401/403/410 时丢弃缓存直链、刷新直链后重试一次。
// 出错时返回的错误既可能是 CDN 网络错误，也可能是刷新直链失败（可用 quarkErr 转成 HTTP 响应）。
func (s *Server) cdnRequest(ctx context.Context, fid string, link *linkEntry, method string, hdr http.Header, fresh bool) (*http.Response, error) {
	for attempt := 0; attempt < 2; attempt++ {
		var (
			resp *http.Response
			err  error
		)
		if fresh {
			resp, err = s.Quark().DoCDNFresh(ctx, method, link.URL, hdr, link.Cookie)
		} else {
			resp, err = s.Quark().DoCDNAs(ctx, method, link.URL, hdr, link.Cookie)
		}
		if err != nil {
			return nil, err
		}
		if attempt == 0 && linkExpiredStatus(resp.StatusCode) {
			resp.Body.Close()
			s.links.del(fid)
			nl, ferr := s.fetchLink(ctx, fid, true)
			if ferr != nil {
				return nil, ferr
			}
			*link = nl
			continue
		}
		return resp, nil
	}
	return nil, errors.New("刷新直链后仍未取到响应")
}

// proxySingle 是单连接透传：用于 bytes=-N 等少见 Range 形式。
func (s *Server) proxySingle(w http.ResponseWriter, r *http.Request, fid, name string, link linkEntry) {
	ctx := r.Context()
	hdr := http.Header{}
	if rg := r.Header.Get("Range"); rg != "" {
		hdr.Set("Range", rg)
	}
	resp, err := s.cdnRequest(ctx, fid, &link, r.Method, hdr, false)
	if err != nil {
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}
	defer resp.Body.Close()
	for _, k := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", mimeByExt(name))
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return
	}
	start := int64(0)
	total := int64(0)
	if v, ok := parseContentRangeTotal(resp.Header.Get("Content-Range")); ok {
		total = v
	} else if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	if v, ok := parseContentRangeStart(resp.Header.Get("Content-Range")); ok {
		start = v
	}
	sess := s.beginPlay(r, fid, name, "服务端代理", resp.StatusCode, start, total, false)
	buf := make([]byte, 64*1024)
	_, _ = io.CopyBuffer(&playProgressWriter{w: w, s: s, sess: sess, pos: start}, resp.Body, buf)
}

// proxyHead 返回文件头（大小、类型、是否支持 Range）。
// 夸克 CDN 对 HEAD 请求直接返回 403，因此改用 GET Range: bytes=0-0 探测：
// 从 206 的 Content-Range 取出总大小，再合成标准的 200 响应头。
func (s *Server) proxyHead(w http.ResponseWriter, r *http.Request, fid, name string, link linkEntry) {
	ctx := r.Context()
	resp, err := s.cdnRequest(ctx, fid, &link, http.MethodGet, http.Header{"Range": {"bytes=0-0"}}, true)
	if err != nil {
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		http.Error(w, fmt.Sprintf("夸克 CDN 返回异常状态 %d", resp.StatusCode), http.StatusBadGateway)
		return
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = mimeByExt(name)
	}
	total := int64(-1)
	if v, ok := parseContentRangeTotal(resp.Header.Get("Content-Range")); ok {
		total = v
	} else if resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	w.Header().Set("Content-Type", ct)
	if total >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(total, 10))
	}
	if v := resp.Header.Get("Last-Modified"); v != "" {
		w.Header().Set("Last-Modified", v)
	}
	if v := resp.Header.Get("ETag"); v != "" {
		w.Header().Set("ETag", v)
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

// proxyChunked 是分块代理：每块用一条新连接顺序拉取，边收边发给播放器。
// 块大小自适应（首块 4MB，按上一块实测吞吐在 2MB–16MB 间调整，目标单块约 3 秒）；
// 块与块之间不并发预取（夸克按账号/IP 限总带宽，预取会与当前块抢带宽）。
// 每块都带慢连接检测：长时间无数据或滑动窗口内速度过低时主动中断该连接，
// 从已发送位置换新连接续传（不丢数据），避免一条被限速/假死的连接把播放拖死。
// 对外仍然是一个标准的 200/206 响应（带完整 Content-Length / Content-Range），
// 播放器拖动进度条时直接发起新的 Range 请求即可。
func (s *Server) proxyChunked(w http.ResponseWriter, r *http.Request, fid, name string, link linkEntry, rg rangeSpec) {
	// QSTRM_STREAM_PARALLEL > 1 时走并行分块（多条连接聚合带宽），否则走下面的顺序分块。
	if streamParallel > 1 {
		s.proxyChunkedParallel(w, r, fid, name, link, rg)
		return
	}
	ctx := r.Context()
	start := int64(0)
	if rg.hasRange {
		start = rg.start
	}
	// 先探测文件总大小（1 字节封闭 Range），再把首块和后续块都严格夹在 [start, end] 内用封闭
	// Range 拉取：夸克 CDN 对开放式 Range（bytes=pos-）会当整文件下载限速到 ~100KB/s，
	// 而对块尾越过文件末尾的封闭 Range 会忽略 Range 返回 200 整文件。
	total, link, err := s.probeTotal(ctx, fid, link, start)
	if err != nil {
		log.Printf("代理拉流失败 fid=%s start=%d: %v", fid, start, err)
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}
	if start >= total {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	end := total - 1
	if rg.hasRange && rg.end >= 0 && rg.end < end {
		end = rg.end
	}
	// 首块用独立的可取消 context：慢连接检测要能只掐掉这一块，不影响整个响应。
	size := initialChunkSize()
	cur, link, chunkCancel, err := s.openChunkCancelable(ctx, fid, link, start, end, size)
	if err != nil {
		chunkCancel()
		log.Printf("代理拉流失败 fid=%s start=%d: %v", fid, start, err)
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}
	if cur.StatusCode != http.StatusPartialContent {
		st := cur.StatusCode
		cur.Body.Close()
		chunkCancel()
		log.Printf("代理拉流失败 fid=%s start=%d: 夸克 CDN 返回异常状态 %d", fid, start, st)
		if st == http.StatusRequestedRangeNotSatisfiable {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
			w.WriteHeader(st)
			return
		}
		http.Error(w, fmt.Sprintf("夸克 CDN 返回异常状态 %d", st), http.StatusBadGateway)
		return
	}

	if ct := cur.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", mimeByExt(name))
	}
	if et := cur.Header.Get("ETag"); et != "" {
		w.Header().Set("ETag", et)
	}
	if lm := cur.Header.Get("Last-Modified"); lm != "" {
		w.Header().Set("Last-Modified", lm)
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if rg.hasRange {
		status = http.StatusPartialContent
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	}
	w.WriteHeader(status)
	sess := s.beginPlay(r, fid, name, "服务端代理", status, start, total, false)

	pos := start
	stalls := 0
	slowRuns := 0
	const maxStalls = 6 // 连续无进展的重试上限（有进展就清零）
	for pos <= end {
		need := end - pos + 1
		if need > size {
			need = size
		}
		// 顺序发送当前块；下一块等当前块发完再拉取（每块仍用新连接）。
		// 不做并发预取：夸克对非会员会按账号/IP 限制总带宽，预取会和当前块抢带宽，
		// 反而把正在播放的这一块拖慢一半。
		// 慢连接检测：连续多次换连接都救不回速度时不再折腾，避免把 CDN 请求打爆。
		var watch *chunkWatch
		var onProgress func(int64)
		if slowRuns < chunkMaxSlowRuns {
			watch = startChunkWatch(chunkCancel)
			onProgress = watch.add
		}
		t0 := time.Now()
		written, clientGone, cerr := copyToClientWatch(w, cur.Body, need, onProgress)
		elapsed := time.Since(t0)
		aborted := false
		if watch != nil {
			aborted = watch.aborted()
			watch.close()
		}
		cur.Body.Close()
		chunkCancel()
		if written > 0 {
			s.playProgress(sess, pos, written)
		}
		speed := float64(0)
		if elapsed > 0 {
			speed = float64(written) / elapsed.Seconds() / (1 << 20)
		}
		// 只打印异常块（慢连接中断 / 整块均速过低 / 整块无进展），正常块静默，避免日志刷屏
		if shouldLogChunk(written, elapsed, aborted) {
			logChunk(fid, pos, written, elapsed, need, aborted, "顺序")
		}
		if aborted {
			slowRuns++
		} else if written > 0 && speed >= float64(chunkSlowMinSpeed)/(1<<20) {
			slowRuns = 0
		}
		pos += written
		if pos > end {
			return
		}
		if clientGone || ctx.Err() != nil {
			return
		}
		if written > 0 {
			stalls = 0
		} else {
			stalls++
			if stalls > maxStalls {
				log.Printf("代理拉流中断 fid=%s 已发送 %d/%d 字节: %v", fid, pos-start, end-start+1, cerr)
				return
			}
			if err := sleepCtx(ctx, chunkRetryDelay(stalls)); err != nil {
				return
			}
		}
		// 按本块实测吞吐决定下一块大小（被限速时变小，空闲时变大）
		size = nextChunkSize(size, written, elapsed)
		// 上游提前断流、慢连接被主动中断或本块读取失败：从已发送到的 pos 继续重新拉取
		// （openRangeChunk 内会重试并刷新直链）
		cur, link, chunkCancel, err = s.openChunkCancelable(ctx, fid, link, pos, end, size)
		if err != nil {
			chunkCancel()
			if ctx.Err() == nil {
				log.Printf("代理拉流中断 fid=%s 已发送 %d/%d 字节: %v", fid, pos-start, end-start+1, err)
			}
			return
		}
		if cur.StatusCode != http.StatusPartialContent {
			cur.Body.Close()
			chunkCancel()
			if ctx.Err() == nil {
				log.Printf("代理拉流中断 fid=%s 已发送 %d/%d 字节: 夸克 CDN 返回异常状态 %d", fid, pos-start, end-start+1, cur.StatusCode)
			}
			return
		}
	}
}

// handleStream 处理 Jellyfin / VLC 的播放请求：按设置做服务端分块代理，或 302 重定向到夸克 CDN。
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	esc := r.URL.EscapedPath()
	rest := strings.TrimPrefix(esc, "/s/")
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 2 {
		http.Error(w, "无效的播放地址", http.StatusNotFound)
		return
	}
	fid, _ := url.PathUnescape(parts[0])
	sig, _ := url.PathUnescape(parts[1])
	name := ""
	if len(parts) == 3 {
		name, _ = url.PathUnescape(parts[2])
	}
	if fid == "" || sig == "" || !s.validSig(fid, sig) {
		http.Error(w, "播放地址无效或签名不匹配", http.StatusForbidden)
		return
	}
	if s.Quark().Cookie() == "" {
		http.Error(w, "夸克账号尚未登录，请在 QuarkStrm 管理界面设置 Cookie", http.StatusServiceUnavailable)
		return
	}

	ctx := r.Context()
	mode := s.st.Config().PlayMode
	log.Printf("播放请求 fid=%s method=%s range=%q ua=%q from=%s", fid, r.Method, r.Header.Get("Range"), r.Header.Get("User-Agent"), r.RemoteAddr)

	link, err := s.fetchLink(ctx, fid, false)
	if err != nil {
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}

	if mode == "redirect" {
		if r.Method == http.MethodGet {
			s.beginPlay(r, fid, name, "302 直连", http.StatusFound, 0, 0, true)
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, link.URL, http.StatusFound)
		return
	}

	if name == "" {
		name = fid
	}
	if r.Method == http.MethodHead {
		s.proxyHead(w, r, fid, name, link)
		return
	}
	rg := parseRangeHeader(r.Header.Get("Range"))
	if rg.fallback {
		s.proxySingle(w, r, fid, name, link)
		return
	}
	s.proxyChunked(w, r, fid, name, link, rg)
}
