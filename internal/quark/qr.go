package quark

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

// QRCode 是扫码登录二维码信息。
type QRCode struct {
	Token     string `json:"token"`
	URL       string `json:"url"`
	ExpiresIn int    `json:"expires_in"`
}

// QRPollResult 是扫码状态轮询结果。
type QRPollResult struct {
	Status  string   `json:"status"` // ok | waiting | expired | canceled | error
	Message string   `json:"message,omitempty"`
	Account *Account `json:"account,omitempty"`
}

func asInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	}
	return 0
}

func nested(m map[string]any, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[k]
		if cur == nil {
			return nil
		}
	}
	return cur
}

func nestedStr(m map[string]any, keys ...string) string {
	if v, ok := nested(m, keys...).(string); ok {
		return v
	}
	return ""
}

func (c *Client) uopGet(ctx context.Context, path string, q url.Values) (map[string]any, error) {
	c.mu.RLock()
	base := c.ep.UOP
	c.mu.RUnlock()
	u := base + path + "?" + q.Encode()
	c.waitTurn()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", DefaultUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://pan.quark.cn/")
	resp, err := c.api.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求夸克登录服务失败: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("夸克登录服务返回异常 (HTTP %d)", resp.StatusCode)
	}
	return m, nil
}

// QRNew 申请一个登录二维码（用夸克 App 扫码）。
func (c *Client) QRNew(ctx context.Context) (*QRCode, error) {
	q := url.Values{
		"client_id":  {"532"},
		"v":          {"1.2"},
		"request_id": {newUUID()},
	}
	m, err := c.uopGet(ctx, "/cas/ajax/getTokenForQrcodeLogin", q)
	if err != nil {
		return nil, err
	}
	if asInt(m["status"]) != 2000000 {
		return nil, fmt.Errorf("获取二维码失败: %v", m["message"])
	}
	token := nestedStr(m, "data", "members", "token")
	if token == "" {
		return nil, errors.New("获取二维码失败: 未返回 token")
	}
	qb := "S:custom|OPT:SAREA@0|OPT:IMMERSIVE@1|OPT:BACK_BTN_STYLE@0"
	qrURL := "https://su.quark.cn/4_eMHBJ?token=" + url.QueryEscape(token) +
		"&client_id=532&ssb=weblogin&uc_param_str=&uc_biz_str=" + url.QueryEscape(qb)
	return &QRCode{Token: token, URL: qrURL, ExpiresIn: 300}, nil
}

// QRPoll 查询扫码状态。扫码成功后会换取 Cookie、校验并保存，返回 status=ok。
func (c *Client) QRPoll(ctx context.Context, token string) (*QRPollResult, error) {
	if token == "" {
		return nil, errors.New("缺少 token")
	}
	q := url.Values{
		"client_id":  {"532"},
		"v":          {"1.2"},
		"token":      {token},
		"request_id": {newUUID()},
	}
	m, err := c.uopGet(ctx, "/cas/ajax/getServiceTicketByQrcodeToken", q)
	if err != nil {
		return nil, err
	}
	status := asInt(m["status"])
	msg := fmt.Sprint(m["message"])
	ticket := nestedStr(m, "data", "members", "service_ticket")
	if status == 2000000 && ticket != "" {
		old := c.Cookie()
		cookie, err := c.cookieFromTicket(ctx, ticket)
		if err != nil {
			return &QRPollResult{Status: "error", Message: err.Error()}, nil
		}
		c.SetCookie(cookie)
		acc, err := c.Account(ctx)
		if err != nil {
			// 新 Cookie 不可用则回滚，避免把原本可用的登录态弄丢
			c.SetCookie(old)
			return &QRPollResult{Status: "error", Message: "扫码成功但换取登录态失败: " + err.Error()}, nil
		}
		return &QRPollResult{Status: "ok", Message: "登录成功", Account: acc}, nil
	}
	switch status {
	case 50004002:
		return &QRPollResult{Status: "expired", Message: "二维码已过期，请刷新"}, nil
	case 50004003:
		return &QRPollResult{Status: "error", Message: "登录失败，请重试"}, nil
	case 50004004:
		return &QRPollResult{Status: "canceled", Message: "已取消登录"}, nil
	case 50004001:
		return &QRPollResult{Status: "waiting", Message: "等待扫码"}, nil
	}
	if strings.Contains(msg, "过期") || strings.Contains(msg, "expire") {
		return &QRPollResult{Status: "expired", Message: "二维码已过期，请刷新"}, nil
	}
	return &QRPollResult{Status: "waiting", Message: msg}, nil
}

// cookieFromTicket 用 service ticket 访问账号信息接口，从 Set-Cookie 中收集登录 Cookie。
func (c *Client) cookieFromTicket(ctx context.Context, ticket string) (string, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return "", err
	}
	hc := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	c.mu.RLock()
	pan := c.ep.Pan
	c.mu.RUnlock()
	u := pan + "/account/info?st=" + url.QueryEscape(ticket) + "&lw=scan"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", DefaultUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	resp, err := hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("换取登录态失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))

	var order []string
	vals := map[string]string{}
	add := func(name, val string) {
		if name == "" || val == "" {
			return
		}
		if _, ok := vals[name]; !ok {
			order = append(order, name)
		}
		vals[name] = val
	}
	for _, ck := range resp.Cookies() {
		add(ck.Name, ck.Value)
	}
	for _, host := range []string{pan, strings.Replace(pan, "pan.quark.cn", "drive-pc.quark.cn", 1), "https://drive.quark.cn/"} {
		if hu, err := url.Parse(host); err == nil {
			for _, ck := range jar.Cookies(hu) {
				add(ck.Name, ck.Value)
			}
		}
	}
	if len(order) == 0 {
		return "", errors.New("夸克未返回登录 Cookie")
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		parts = append(parts, name+"="+vals[name])
	}
	return strings.Join(parts, "; "), nil
}
