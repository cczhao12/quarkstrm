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

// streamChunkSize 是服务端代理时向夸克 CDN 分块拉取的块大小（变量便于测试调小）。
// 夸克 CDN 对非会员的单条长连接会限速；每块用一条新连接、有界 Range 请求可以保持高速，
// 再把各块无缝拼成同一个 HTTP 响应发给播放器。
var streamChunkSize int64 = 16 << 20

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

// probeTotal 用封闭范围 GET Range: bytes=pos-pos（只取 1 字节）获取文件总大小。
// 不能用开放式 Range bytes=pos- 代替：夸克 CDN 会把开放式请求当成整文件下载限速到 ~100KB/s
// （实测 0.1MB/s，而封闭范围 ~10MB/s），首块就会卡住；1 字节封闭范围很快返回 206，
// Content-Range 末尾带总大小。pos 越界时上游返回 416（Content-Range: bytes */total），同样能拿到总大小。
func (s *Server) probeTotal(ctx context.Context, fid string, link linkEntry, pos int64) (int64, linkEntry, error) {
	var lastErr error
	for attempt := 0; attempt < chunkOpenAttempts; attempt++ {
		if attempt > 0 {
			if err := sleepCtx(ctx, chunkRetryDelay(attempt)); err != nil {
				return 0, link, err
			}
		}
		hdr := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", pos, pos)}}
		resp, err := s.Quark().DoCDNFresh(ctx, http.MethodGet, link.URL, hdr, link.Cookie)
		var total int64
		var ok bool
		if err == nil {
			switch resp.StatusCode {
			case http.StatusPartialContent:
				if st, sok := parseContentRangeStart(resp.Header.Get("Content-Range")); sok && st == pos {
					total, ok = parseContentRangeTotal(resp.Header.Get("Content-Range"))
				}
			case http.StatusRequestedRangeNotSatisfiable:
				total, ok = parseUnsatisfiedRangeTotal(resp.Header.Get("Content-Range"))
			default:
				lastErr = fmt.Errorf("夸克 CDN 返回异常状态 %d", resp.StatusCode)
			}
			resp.Body.Close()
			if ok && total > 0 {
				return total, link, nil
			}
			if lastErr == nil {
				lastErr = errors.New("无法从夸克 CDN 响应解析文件总大小")
			}
		} else {
			if ctx.Err() != nil {
				return 0, link, ctx.Err()
			}
			lastErr = err
		}
		// 直链可能已过期或上游临时异常：丢弃缓存并换一条新直链再试
		s.links.del(fid)
		nl, ferr := s.fetchLink(ctx, fid, true)
		if ferr != nil {
			if ctx.Err() != nil {
				return 0, link, ctx.Err()
			}
			lastErr = ferr
			continue
		}
		link = nl
	}
	return 0, link, lastErr
}

// openRangeChunk 用一条新连接从夸克 CDN 拉取 [pos, pos+chunk-1] 这一块（不超过 end）。
// end 必须是已知的文件末尾（或客户端请求的结束偏移，且不超过文件末尾）：夸克 CDN 对结束位置
// 超过文件末尾的封闭 Range 会忽略 Range 返回 200 整文件，对开放式 Range（bytes=pos-）则限速到
// ~100KB/s，所以这里只用严格夹在文件内的封闭 Range。
// 网络错误、直链过期（401/403/410）、限流（429/5xx）或返回内容与请求范围不符时，
// 会刷新直链并退避重试，避免偶发一次上游抖动就把正在播放的流截断。
// 返回的 resp 一定是 206（起点与 pos 一致），或是 pos==0 时上游忽略 Range 返回的 200 整文件。
func (s *Server) openRangeChunk(ctx context.Context, fid string, link linkEntry, pos, end int64) (*http.Response, linkEntry, error) {
	if end < 0 {
		return nil, link, errors.New("openRangeChunk 需要已知的结束位置")
	}
	var lastErr error
	for attempt := 0; attempt < chunkOpenAttempts; attempt++ {
		if attempt > 0 {
			if err := sleepCtx(ctx, chunkRetryDelay(attempt)); err != nil {
				return nil, link, err
			}
		}
		chunkEnd := pos + streamChunkSize - 1
		if chunkEnd > end {
			chunkEnd = end
		}
		hdr := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", pos, chunkEnd)}}
		resp, err := s.Quark().DoCDNFresh(ctx, http.MethodGet, link.URL, hdr, link.Cookie)
		if err != nil {
			if ctx.Err() != nil {
				return nil, link, ctx.Err()
			}
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusPartialContent {
			if st, ok := parseContentRangeStart(resp.Header.Get("Content-Range")); ok && st == pos {
				return resp, link, nil
			}
			resp.Body.Close()
			lastErr = fmt.Errorf("夸克 CDN 返回的 Content-Range 与请求起点不符: %s", resp.Header.Get("Content-Range"))
		} else if resp.StatusCode == http.StatusOK && pos == 0 {
			return resp, link, nil
		} else if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			// 416 原样交给调用方处理（首块越界时透传 416 响应）
			return resp, link, nil
		} else {
			resp.Body.Close()
			lastErr = fmt.Errorf("夸克 CDN 返回异常状态 %d", resp.StatusCode)
		}
		// 直链可能已过期或上游临时异常：丢弃缓存并换一条新直链再试
		s.links.del(fid)
		nl, ferr := s.fetchLink(ctx, fid, true)
		if ferr != nil {
			if ctx.Err() != nil {
				return nil, link, ctx.Err()
			}
			lastErr = ferr
			continue
		}
		link = nl
	}
	if lastErr == nil {
		lastErr = errors.New("拉取分块失败")
	}
	return nil, link, lastErr
}

// copyToClient 把上游 body 的 need 字节转发给客户端，并区分是客户端断开还是上游中断。
// 返回 (已写入字节数, 客户端是否已断开, 上游/写入错误)。
func copyToClient(w http.ResponseWriter, body io.Reader, need int64) (int64, bool, error) {
	buf := make([]byte, 64*1024)
	var written int64
	for written < need {
		// 上游可能是开放式 Range（整段剩余内容），每次最多只读到本次需要的字节数，
		// 否则会把超出 Content-Length 的数据写给客户端导致响应被中断。
		rb := buf
		if remain := need - written; int64(len(rb)) > remain {
			rb = buf[:remain]
		}
		nr, rerr := body.Read(rb)
		if nr > 0 {
			nw, werr := w.Write(buf[:nr])
			written += int64(nw)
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

// proxySingle 是单连接透传：用于 bytes=-N 等少见 Range 形式。
func (s *Server) proxySingle(w http.ResponseWriter, r *http.Request, fid, name string, link linkEntry) {
	ctx := r.Context()
	hdr := http.Header{}
	if rg := r.Header.Get("Range"); rg != "" {
		hdr.Set("Range", rg)
	}
	var resp *http.Response
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		resp, err = s.Quark().DoCDNAs(ctx, r.Method, link.URL, hdr, link.Cookie)
		if err != nil {
			http.Error(w, "请求夸克 CDN 失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusGone) && attempt == 0 {
			resp.Body.Close()
			s.links.del(fid)
			link, err = s.fetchLink(ctx, fid, true)
			if err != nil {
				code, msg := quarkErr(err)
				http.Error(w, msg, code)
				return
			}
			continue
		}
		break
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
	for attempt := 0; attempt < 2; attempt++ {
		resp, err := s.Quark().DoCDNFresh(ctx, http.MethodGet, link.URL, http.Header{"Range": {"bytes=0-0"}}, link.Cookie)
		if err != nil {
			http.Error(w, "请求夸克 CDN 失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusGone) && attempt == 0 {
			resp.Body.Close()
			s.links.del(fid)
			link, err = s.fetchLink(ctx, fid, true)
			if err != nil {
				code, msg := quarkErr(err)
				http.Error(w, msg, code)
				return
			}
			continue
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
		return
	}
}

// proxyChunked 是分块代理：按 16MB 一块、每块用新连接并发预取下一块，边收边发给播放器。
// 对外仍然是一个标准的 200/206 响应（带完整 Content-Length / Content-Range），
// 播放器拖动进度条时直接发起新的 Range 请求即可。
func (s *Server) proxyChunked(w http.ResponseWriter, r *http.Request, fid, name string, link linkEntry, rg rangeSpec) {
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
	cur, link, err := s.openRangeChunk(ctx, fid, link, start, end)
	if err != nil {
		log.Printf("代理拉流失败 fid=%s start=%d: %v", fid, start, err)
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}
	if cur.StatusCode != http.StatusPartialContent {
		st := cur.StatusCode
		cur.Body.Close()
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
	if r.Method != http.MethodGet {
		cur.Body.Close()
		return
	}
	sess := s.beginPlay(r, fid, name, "服务端代理", status, start, total, false)

	pos := start
	stalls := 0
	const maxStalls = 6 // 连续无进展的重试上限（有进展就清零）
	for pos <= end {
		need := end - pos + 1
		if need > streamChunkSize {
			need = streamChunkSize
		}
		// 顺序发送当前块；下一块等当前块发完再拉取（每块仍用新连接）。
		// 不做并发预取：夸克对非会员会按账号/IP 限制总带宽，预取会和当前块抢带宽，
		// 反而把正在播放的这一块拖慢一半。
		written, clientGone, cerr := copyToClient(w, cur.Body, need)
		if written > 0 {
			s.playProgress(sess, pos, written)
		}
		cur.Body.Close()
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
		// 上游提前断流或本块读取失败：从已发送到的 pos 继续重新拉取（openRangeChunk 内会重试并刷新直链）
		cur, link, err = s.openRangeChunk(ctx, fid, link, pos, end)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("代理拉流中断 fid=%s 已发送 %d/%d 字节: %v", fid, pos-start, end-start+1, err)
			}
			return
		}
		if cur.StatusCode != http.StatusPartialContent {
			cur.Body.Close()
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
	cfg := s.st.Config()
	mode := cfg.PlayMode
	if m := r.URL.Query().Get("m"); m == "proxy" || m == "redirect" {
		mode = m
	}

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
