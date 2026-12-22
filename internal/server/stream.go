package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cczhao12/quarkstrm/internal/store"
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

func (s *Server) recordPlay(fid, name, mode string, r *http.Request, status int) {
	ua := r.UserAgent()
	if len(ua) > 140 {
		ua = ua[:140]
	}
	s.st.AddPlay(store.PlayRecord{Fid: fid, Name: name, Mode: mode, UA: ua, At: store.NowMS(), Status: status})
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

// fetchRangeChunk 用一条新连接从夸克 CDN 拉取 [pos, pos+chunk-1] 这一块（不超过 end）。
// 直链过期（401/403/410）时自动换一条新直链重试一次，并返回最新直链。
func (s *Server) fetchRangeChunk(ctx context.Context, fid string, link linkEntry, pos, end int64) (*http.Response, linkEntry, error) {
	chunkEnd := pos + streamChunkSize - 1
	if end >= 0 && chunkEnd > end {
		chunkEnd = end
	}
	for attempt := 0; attempt < 2; attempt++ {
		hdr := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", pos, chunkEnd)}}
		resp, err := s.Quark().DoCDNFresh(ctx, http.MethodGet, link.URL, hdr, link.Cookie)
		if err != nil {
			return nil, link, err
		}
		if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusGone) && attempt == 0 {
			resp.Body.Close()
			s.links.del(fid)
			nl, err2 := s.fetchLink(ctx, fid, true)
			if err2 != nil {
				return nil, link, err2
			}
			link = nl
			continue
		}
		return resp, link, nil
	}
	return nil, link, errors.New("拉取分块失败")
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
	defer s.recordPlay(fid, name, "服务端代理", r, resp.StatusCode)
	buf := make([]byte, 64*1024)
	_, _ = io.CopyBuffer(w, resp.Body, buf)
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
	cur, link, err := s.fetchRangeChunk(ctx, fid, link, start, rg.end)
	if err != nil {
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}

	// 非 206：上游忽略 Range 返回 200 整文件，或范围越界返回 416 等，原样透传
	if cur.StatusCode != http.StatusPartialContent {
		defer cur.Body.Close()
		for _, k := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
			if v := cur.Header.Get(k); v != "" {
				w.Header().Set(k, v)
			}
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", mimeByExt(name))
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(cur.StatusCode)
		if r.Method != http.MethodGet || cur.StatusCode != http.StatusOK {
			return
		}
		defer s.recordPlay(fid, name, "服务端代理", r, cur.StatusCode)
		buf := make([]byte, 64*1024)
		_, _ = io.CopyBuffer(w, cur.Body, buf)
		return
	}

	total, ok := parseContentRangeTotal(cur.Header.Get("Content-Range"))
	if !ok || total <= 0 {
		cur.Body.Close()
		http.Error(w, "夸克 CDN 返回了无法解析的 Content-Range", http.StatusBadGateway)
		return
	}
	end := total - 1
	if rg.hasRange && rg.end >= 0 && rg.end < end {
		end = rg.end
	}
	if start >= total || start > end {
		cur.Body.Close()
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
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
	defer s.recordPlay(fid, name, "服务端代理", r, status)

	pos := start
	for {
		need := end - pos + 1
		if need > streamChunkSize {
			need = streamChunkSize
		}
		// 顺序发送当前块；下一块等当前块发完再拉取（每块仍用新连接）。
		// 不做并发预取：夸克对非会员会按账号/IP 限制总带宽，预取会和当前块抢带宽，
		// 反而把正在播放的这一块拖慢一半。
		written, werr := io.CopyN(w, cur.Body, need)
		cur.Body.Close()
		pos += written
		if written < need || werr != nil || pos > end {
			return
		}
		cur, link, err = s.fetchRangeChunk(ctx, fid, link, pos, end)
		if err != nil {
			return
		}
		if cur.StatusCode != http.StatusPartialContent {
			cur.Body.Close()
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
			s.recordPlay(fid, name, "302 直连", r, http.StatusFound)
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
