// Package quark 封装夸克网盘 Web 端接口（登录信息、列目录、取下载直链、重命名、扫码登录）。
//
// 这些接口并非夸克官方开放 API，而是网页版/PC 客户端使用的内部接口，
// 可能随夸克改版而变化；所有请求都集中在 client.go / qr.go 内，便于单独维护。
package quark

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultPCBase  = "https://drive-pc.quark.cn"
	DefaultPanBase = "https://pan.quark.cn"
	DefaultUOPBase = "https://uop.quark.cn"

	// DefaultUA 是 PC 客户端 UA。取下载直链与下载 CDN 文件时必须使用同一个 UA，
	// 否则夸克 CDN 可能返回 403。
	DefaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) quark-cloud-drive/3.14.2 Chrome/112.0.5615.165 Electron/24.1.3.8 Safari/537.36 Channel/pckk_other_ch"

	apiThrottle = 120 * time.Millisecond
)

var (
	ErrNoCookie     = errors.New("未设置夸克 Cookie")
	ErrUnauthorized = errors.New("夸克登录已失效，请重新获取 Cookie")
)

// APIError 表示夸克接口返回的业务错误。
type APIError struct {
	Status  int
	Code    int
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("夸克接口错误: %s (status=%d, code=%d)", e.Message, e.Status, e.Code)
	}
	return fmt.Sprintf("夸克接口错误 (status=%d, code=%d)", e.Status, e.Code)
}

// IsAuthError 判断错误是否属于登录态失效：未设置 Cookie、Unauthorized，或上游业务错误提示需要登录。
func IsAuthError(err error) bool {
	if errors.Is(err, ErrNoCookie) || errors.Is(err, ErrUnauthorized) {
		return true
	}
	var ae *APIError
	return errors.As(err, &ae) && strings.Contains(ae.Message, "登录")
}

// Endpoints 允许覆盖接口域名（测试时指向 mock 服务）。
type Endpoints struct {
	PC  string
	Pan string
	UOP string
}

// DefaultEndpoints 返回默认域名，可用环境变量覆盖（供本地 mock 测试使用）。
func DefaultEndpoints() Endpoints {
	ep := Endpoints{PC: DefaultPCBase, Pan: DefaultPanBase, UOP: DefaultUOPBase}
	if v := strings.TrimRight(os.Getenv("QUARK_PC_BASE"), "/"); v != "" {
		ep.PC = v
	}
	if v := strings.TrimRight(os.Getenv("QUARK_PAN_BASE"), "/"); v != "" {
		ep.Pan = v
	}
	if v := strings.TrimRight(os.Getenv("QUARK_UOP_BASE"), "/"); v != "" {
		ep.UOP = v
	}
	return ep
}

// Client 是夸克网盘客户端，可被多个 goroutine 并发使用。
type Client struct {
	mu   sync.RWMutex
	ep   Endpoints
	ua   string
	cook string

	throttleMu sync.Mutex
	nextCall   time.Time

	api      *http.Client
	cdn      *http.Client
	cdnFresh *http.Client // 每次新建连接（不复用），用于分块拉流避开 CDN 对长连接的持续限速

	onCookie func(string) // Cookie 被服务端轮换（__puus 等）时回调，用于持久化
}

// NewClient 创建客户端。onCookie 可为 nil。
func NewClient(cookie string, onCookie func(string)) *Client {
	apiTransport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 25 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	}
	cdnTransport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	}
	cdnFreshTransport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DisableKeepAlives:     true,
		ResponseHeaderTimeout: 30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
	}
	return &Client{
		ep:       DefaultEndpoints(),
		ua:       DefaultUA,
		cook:     NormalizeCookie(cookie),
		api:      &http.Client{Transport: apiTransport, Timeout: 30 * time.Second},
		cdn:      &http.Client{Transport: cdnTransport},
		cdnFresh: &http.Client{Transport: cdnFreshTransport},
		onCookie: onCookie,
	}
}

// SetEndpoints 覆盖接口域名（测试用）。
func (c *Client) SetEndpoints(ep Endpoints) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ep.PC != "" {
		c.ep.PC = strings.TrimRight(ep.PC, "/")
	}
	if ep.Pan != "" {
		c.ep.Pan = strings.TrimRight(ep.Pan, "/")
	}
	if ep.UOP != "" {
		c.ep.UOP = strings.TrimRight(ep.UOP, "/")
	}
}

// Cookie 返回当前 Cookie。
func (c *Client) Cookie() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cook
}

// SetCookie 替换整个 Cookie（自动规范化）。
func (c *Client) SetCookie(cookie string) {
	c.mu.Lock()
	c.cook = NormalizeCookie(cookie)
	c.mu.Unlock()
}

// UA 返回当前使用的 User-Agent。
func (c *Client) UA() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ua
}

// NormalizeCookie 清理用户粘贴的 Cookie：去掉 "Cookie:" 前缀、换行，按名称去重（后者覆盖前者）。
func NormalizeCookie(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "Cookie:")
	s = strings.TrimPrefix(s, "cookie:")
	// 换行统一替换为分号，便于后续按分号切分
	s = strings.Map(func(r rune) rune {
		if r == 13 || r == 10 {
			return ';'
		}
		return r
	}, s)
	var order []string
	vals := map[string]string{}
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		i := strings.Index(part, "=")
		if i <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:i])
		val := strings.TrimSpace(part[i+1:])
		bad := name == ""
		for _, r := range name {
			if r == ' ' || r == 9 {
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		if _, ok := vals[name]; !ok {
			order = append(order, name)
		}
		vals[name] = val
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		parts = append(parts, name+"="+vals[name])
	}
	return strings.Join(parts, "; ")
}

// mergeSetCookie 把响应里的 Set-Cookie 合并进旧 Cookie（处理 __puus 轮换和删除）。
func mergeSetCookie(old string, cookies []*http.Cookie) string {
	if len(cookies) == 0 {
		return old
	}
	var order []string
	vals := map[string]string{}
	add := func(k, v string) {
		if _, ok := vals[k]; !ok {
			order = append(order, k)
		}
		vals[k] = v
	}
	for _, part := range strings.Split(old, ";") {
		part = strings.TrimSpace(part)
		if i := strings.Index(part, "="); i > 0 {
			add(strings.TrimSpace(part[:i]), strings.TrimSpace(part[i+1:]))
		}
	}
	for _, ck := range cookies {
		if ck.Name == "" {
			continue
		}
		if ck.MaxAge < 0 || (ck.Value == "" && ck.MaxAge == 0 && !ck.Expires.IsZero() && ck.Expires.Before(time.Now())) {
			delete(vals, ck.Name)
			continue
		}
		if ck.Value == "" {
			continue
		}
		add(ck.Name, ck.Value)
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		v, ok := vals[name]
		if !ok {
			continue
		}
		parts = append(parts, name+"="+v)
	}
	return strings.Join(parts, "; ")
}

// waitTurn 做简单的客户端限速，避免短时间内打太多请求触发风控。
func (c *Client) waitTurn() {
	c.throttleMu.Lock()
	now := time.Now()
	wait := time.Duration(0)
	if c.nextCall.After(now) {
		wait = c.nextCall.Sub(now)
		c.nextCall = c.nextCall.Add(apiThrottle)
	} else {
		c.nextCall = now.Add(apiThrottle)
	}
	c.throttleMu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
}

func (c *Client) updateCookieFromResp(resp *http.Response) {
	if len(resp.Cookies()) == 0 {
		return
	}
	var changed bool
	var updated string
	c.mu.Lock()
	merged := mergeSetCookie(c.cook, resp.Cookies())
	if merged != c.cook {
		c.cook = merged
		changed = true
	}
	updated = merged
	c.mu.Unlock()
	if changed && c.onCookie != nil {
		c.onCookie(updated)
	}
}

type apiEnvelope struct {
	Status   int             `json:"status"`
	Code     int             `json:"code"`
	Message  string          `json:"message"`
	Data     json.RawMessage `json:"data"`
	Metadata json.RawMessage `json:"metadata"`
}

func (c *Client) doAPI(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, error) {
	c.mu.RLock()
	base := c.ep.PC
	c.mu.RUnlock()
	u, err := url.Parse(base + "/1/clouddrive" + path)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("pr", "ucpro")
	q.Set("fr", "pc")
	q.Set("uc_param_str", "")
	for k, vs := range query {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()

	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	return c.doRequest(ctx, method, u.String(), rdr, true, 32<<20)
}

// doRequest 发送请求并解析夸克统一响应壳。jsonBody 为 true 时设置 Content-Type 并为 POST。
func (c *Client) doRequest(ctx context.Context, method, rawURL string, body io.Reader, jsonBody bool, maxBytes int64) (json.RawMessage, error) {
	if c.Cookie() == "" {
		return nil, ErrNoCookie
	}
	c.waitTurn()
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	cookie := c.cook
	ua := c.ua
	c.mu.RUnlock()
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", c.referer())
	if jsonBody || body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.api.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求夸克接口失败: %w", err)
	}
	defer resp.Body.Close()
	c.updateCookieFromResp(resp)

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, fmt.Errorf("读取夸克响应失败: %w", err)
	}

	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, ErrUnauthorized
		}
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 120 {
			snippet = snippet[:120]
		}
		return nil, &APIError{Status: resp.StatusCode, Code: -1, Message: "响应不是 JSON: " + snippet}
	}
	if resp.StatusCode == http.StatusUnauthorized || env.Status == http.StatusUnauthorized || env.Code == 401 {
		return nil, ErrUnauthorized
	}
	if env.Code != 0 {
		msg := env.Message
		if msg == "" {
			msg = fmt.Sprintf("code=%d", env.Code)
		}
		if strings.Contains(msg, "登录") && (env.Code == 31001 || env.Status == 401) {
			return nil, ErrUnauthorized
		}
		return nil, &APIError{Status: env.Status, Code: env.Code, Message: msg}
	}
	if env.Status >= 400 {
		msg := env.Message
		if msg == "" {
			msg = fmt.Sprintf("status=%d", env.Status)
		}
		return nil, &APIError{Status: env.Status, Code: env.Code, Message: msg}
	}
	return env.Data, nil
}

func (c *Client) referer() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ep.Pan + "/"
}

// Account 获取账号信息。Cookie 失效时返回 ErrUnauthorized。
func (c *Client) Account(ctx context.Context) (*Account, error) {
	c.mu.RLock()
	pan := c.ep.Pan
	c.mu.RUnlock()
	u := pan + "/account/info?fr=pc&platform=pc"
	if c.Cookie() == "" {
		return nil, ErrNoCookie
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	req.Header.Set("Cookie", c.cook)
	req.Header.Set("User-Agent", c.ua)
	c.mu.RUnlock()
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", pan+"/")

	resp, err := c.api.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求夸克账号信息失败: %w", err)
	}
	defer resp.Body.Close()
	c.updateCookieFromResp(resp)
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrUnauthorized
	}
	// 账号接口有两种返回格式：
	//   新版：{"success":true,"data":{...},"code":"OK"}（无有效登录态时 HTTP 200 且 data 为 {}）
	//   旧版：{"status":200,"code":0,"data":{...}}
	var env struct {
		Status  int             `json:"status"`
		Code    json.RawMessage `json:"code"`
		Success *bool           `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, &APIError{Status: resp.StatusCode, Code: -1, Message: "账号接口返回异常"}
	}
	if env.Status == http.StatusUnauthorized || env.Status == http.StatusForbidden {
		return nil, ErrUnauthorized
	}
	if env.Success != nil && !*env.Success {
		low := strings.ToLower(env.Message)
		if env.Message == "" || strings.Contains(env.Message, "登录") || strings.Contains(low, "login") {
			return nil, ErrUnauthorized
		}
		return nil, &APIError{Status: env.Status, Code: -1, Message: env.Message}
	}
	codeStr := strings.Trim(strings.TrimSpace(string(env.Code)), "\"")
	if codeStr != "" && codeStr != "0" && !strings.EqualFold(codeStr, "OK") {
		if env.Message == "" {
			env.Message = "账号接口返回 code=" + codeStr
		}
		return nil, &APIError{Status: env.Status, Code: -1, Message: env.Message}
	}
	var d map[string]any
	if err := json.Unmarshal(env.Data, &d); err != nil || len(d) == 0 {
		return nil, ErrUnauthorized
	}
	acc := &Account{}
	if v, ok := d["nickname"].(string); ok {
		acc.Nickname = v
	}
	for _, k := range []string{"avatarUri", "avatar_uri", "avatar"} {
		if v, ok := d[k].(string); ok && v != "" {
			acc.Avatar = v
			break
		}
	}
	for _, k := range []string{"uid", "userId", "user_id"} {
		if v, ok := d[k].(string); ok && v != "" {
			acc.UID = v
			break
		}
	}
	if acc.Nickname == "" {
		acc.Nickname = "夸克用户"
	}
	return acc, nil
}

// List 列出目录下的全部条目（自动翻页）。
func (c *Client) List(ctx context.Context, dirFid string) ([]File, error) {
	if dirFid == "" {
		dirFid = "0"
	}
	const pageSize = 100
	var out []File
	for page := 1; page <= 500; page++ {
		q := url.Values{
			"pdir_fid":             {dirFid},
			"_page":                {strconv.Itoa(page)},
			"_size":                {strconv.Itoa(pageSize)},
			"_fetch_total":         {"1"},
			"_fetch_sub_dirs":      {"0"},
			"_sort":                {"file_type:asc,updated_at:desc"},
			"fetch_all_file":       {"1"},
			"fetch_risk_file_name": {"1"},
		}
		data, err := c.doAPI(ctx, http.MethodGet, "/file/sort", q, nil)
		if err != nil {
			return nil, err
		}
		var d struct {
			List []File `json:"list"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, fmt.Errorf("解析目录列表失败: %w", err)
		}
		for _, f := range d.List {
			f.FileName = html.UnescapeString(f.FileName)
			out = append(out, f)
		}
		if len(d.List) < pageSize {
			break
		}
	}
	return out, nil
}

// DownloadURL 获取文件的下载地址。该地址时效较短且与请求时的 UA/Cookie 绑定。
func (c *Client) DownloadURL(ctx context.Context, fid string) (string, error) {
	if fid == "" {
		return "", errors.New("fid 为空")
	}
	data, err := c.doAPI(ctx, http.MethodPost, "/file/download", nil, map[string]any{"fids": []string{fid}})
	if err != nil {
		return "", err
	}
	var d []struct {
		Fid         string `json:"fid"`
		DownloadURL string `json:"download_url"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return "", fmt.Errorf("解析下载地址失败: %w", err)
	}
	if len(d) == 0 || d[0].DownloadURL == "" {
		return "", errors.New("夸克未返回下载地址（可能文件被限制或需要会员）")
	}
	return d[0].DownloadURL, nil
}

// Rename 重命名文件或文件夹。
func (c *Client) Rename(ctx context.Context, fid, newName string) error {
	if fid == "" || newName == "" {
		return errors.New("fid 或新名称为空")
	}
	_, err := c.doAPI(ctx, http.MethodPost, "/file/rename", nil, map[string]any{
		"fid":       fid,
		"file_name": newName,
	})
	return err
}

// Delete 删除文件/文件夹（进入夸克回收站，可在夸克 App 内恢复）。
func (c *Client) Delete(ctx context.Context, fids []string) error {
	if len(fids) == 0 {
		return errors.New("fids 为空")
	}
	_, err := c.doAPI(ctx, http.MethodPost, "/file/delete", nil, map[string]any{
		"action_type":  2,
		"filelist":     fids,
		"exclude_fids": []string{},
	})
	return err
}

// DoCDN 发起 CDN 请求（播放在服务端代理时使用），调用方负责关闭响应体。
// 会自动携带 Cookie / Referer / UA，并跟随最多 5 次重定向（重定向时保留这些请求头）。
func (c *Client) DoCDN(ctx context.Context, method, rawURL string, hdr http.Header) (*http.Response, error) {
	return c.doCDN(ctx, method, rawURL, hdr, "", false)
}

// DoCDNAs 与 DoCDN 相同，但可指定取直链时的 Cookie 快照（cookie 为空时用当前 Cookie）。
func (c *Client) DoCDNAs(ctx context.Context, method, rawURL string, hdr http.Header, cookie string) (*http.Response, error) {
	return c.doCDN(ctx, method, rawURL, hdr, cookie, false)
}

// DoCDNFresh 与 DoCDNAs 相同，但每次都使用全新连接（不复用）。
// 夸克 CDN 对非会员的单条长连接会很快降速（实测持续 ~100KB/s），
// 而新建连接请求有界 Range 可跑到 20MB/s 以上，因此分块拉流时每块都用新连接。
func (c *Client) DoCDNFresh(ctx context.Context, method, rawURL string, hdr http.Header, cookie string) (*http.Response, error) {
	return c.doCDN(ctx, method, rawURL, hdr, cookie, true)
}

func (c *Client) doCDN(ctx context.Context, method, rawURL string, hdr http.Header, cookie string, fresh bool) (*http.Response, error) {
	c.mu.RLock()
	curCookie := c.cook
	ua := c.ua
	referer := c.ep.Pan + "/"
	c.mu.RUnlock()
	if cookie == "" {
		cookie = curCookie
	}

	var redirects int
	base := c.cdn
	if fresh {
		base = c.cdnFresh
	}
	client := *base
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		redirects++
		if redirects > 5 {
			return errors.New("重定向次数过多")
		}
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Referer", referer)
		for k, vs := range hdr {
			for _, v := range vs {
				req.Header.Set(k, v)
			}
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", referer)
	req.Header.Set("Accept-Encoding", "identity")
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Set(k, v)
		}
	}
	return client.Do(req)
}

// newUUID 生成随机 UUID v4（扫码登录的 request_id 用）。
func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}
