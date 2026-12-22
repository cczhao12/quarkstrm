package quark

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type mockQuark struct {
	mu         sync.Mutex
	renamed    map[string]string
	downloaded []string
	cookieSeen string
	srv        *httptest.Server
}

func newMockQuark(t *testing.T) *mockQuark {
	t.Helper()
	m := &mockQuark{renamed: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/account/info", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("st") == "TICKET123" {
			http.SetCookie(w, &http.Cookie{Name: "__pus", Value: "qr-login-cookie", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "__puus", Value: "qr-puus", Path: "/"})
		}
		if !strings.Contains(r.Header.Get("Cookie"), "__pus=good") && !strings.Contains(r.Header.Get("Cookie"), "__pus=qr-login-cookie") {
			// 真实接口在无有效登录态时返回 HTTP 200 + 空 data
			_, _ = w.Write([]byte(`{"success":true,"data":{},"code":"OK"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"nickname":"测试用户","avatarUri":"https://example.com/a.png"},"code":"OK"}`))
	})
	mux.HandleFunc("/cas/ajax/getTokenForQrcodeLogin", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("client_id") != "532" {
			t.Errorf("unexpected client_id: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"status":2000000,"message":"ok","data":{"members":{"token":"QRTOKEN"}}}`))
	})
	mux.HandleFunc("/cas/ajax/getServiceTicketByQrcodeToken", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "QRTOKEN" {
			_, _ = w.Write([]byte(`{"status":50004002,"message":"expired"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":2000000,"message":"ok","data":{"members":{"service_ticket":"TICKET123"}}}`))
	})
	checkLogin := func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.Contains(r.Header.Get("Cookie"), "__pus=good") {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":401,"code":401,"message":"require login"}`))
			return false
		}
		return true
	}
	mux.HandleFunc("/1/clouddrive/file/sort", func(w http.ResponseWriter, r *http.Request) {
		if !checkLogin(w, r) {
			return
		}
		if r.URL.Query().Get("pr") != "ucpro" || r.URL.Query().Get("fr") != "pc" {
			t.Errorf("missing common params: %s", r.URL.RawQuery)
		}
		if r.URL.Query().Get("pdir_fid") == "dir1" {
			_, _ = w.Write([]byte(`{"status":200,"code":0,"data":{"list":[{"fid":"f1","file_name":"庆余年 &amp; 第二季.mp4","file":true,"size":100,"updated_at":1700000000000}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":200,"code":0,"data":{"list":[{"fid":"dir1","file_name":"电视剧","file":false,"dir":true},{"fid":"f2","file_name":"movie.mkv","file":true,"size":200}]}}`))
	})
	mux.HandleFunc("/1/clouddrive/file/download", func(w http.ResponseWriter, r *http.Request) {
		if !checkLogin(w, r) {
			return
		}
		var body struct {
			Fids []string `json:"fids"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.mu.Lock()
		m.downloaded = append(m.downloaded, body.Fids...)
		m.cookieSeen = r.Header.Get("Cookie")
		m.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "__puus", Value: "rotated", Path: "/"})
		_, _ = w.Write([]byte(`{"status":200,"code":0,"data":[{"fid":"` + body.Fids[0] + `","download_url":"` + m.srv.URL + `/cdn/` + body.Fids[0] + `?sign=abc"}]}`))
	})
	mux.HandleFunc("/cdn/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "__pus=good; __puus=rotated" {
			t.Errorf("cdn cookie = %q", r.Header.Get("Cookie"))
		}
		if !strings.Contains(r.Header.Get("User-Agent"), "quark-cloud-drive") {
			t.Errorf("cdn ua = %q", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("Range") == "bytes=0-3" {
			w.Header().Set("Content-Range", "bytes 0-3/10")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("0123"))
			return
		}
		http.Redirect(w, r, "/cdn2/file", http.StatusFound)
	})
	mux.HandleFunc("/cdn2/file", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "" {
			t.Errorf("redirect lost cookie")
		}
		_, _ = w.Write([]byte("0123456789"))
	})
	mux.HandleFunc("/1/clouddrive/file/rename", func(w http.ResponseWriter, r *http.Request) {
		if !checkLogin(w, r) {
			return
		}
		var body struct {
			Fid      string `json:"fid"`
			FileName string `json:"file_name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Fid == "bad" {
			_, _ = w.Write([]byte(`{"status":400,"code":31008,"message":"同名文件已存在"}`))
			return
		}
		m.mu.Lock()
		m.renamed[body.Fid] = body.FileName
		m.mu.Unlock()
		_, _ = w.Write([]byte(`{"status":200,"code":0,"data":{}}`))
	})
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	return m
}

func newTestClient(m *mockQuark, cookie string, onCookie func(string)) *Client {
	c := NewClient(cookie, onCookie)
	c.SetEndpoints(Endpoints{PC: m.srv.URL, Pan: m.srv.URL, UOP: m.srv.URL})
	return c
}

func TestNormalizeCookie(t *testing.T) {
	raw := "Cookie: __pus=abc; __kps=def; __puus=old; __puus=new;  badcookie ; =x; __uid=1 "
	got := NormalizeCookie(raw)
	want := "__pus=abc; __kps=def; __puus=new; __uid=1"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestAccountAndList(t *testing.T) {
	m := newMockQuark(t)
	c := newTestClient(m, "__pus=good", nil)
	acc, err := c.Account(context.Background())
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	if acc.Nickname != "测试用户" {
		t.Fatalf("nickname = %q", acc.Nickname)
	}

	// 失效 Cookie
	bad := newTestClient(m, "__pus=expired", nil)
	if _, err := bad.Account(context.Background()); err != ErrUnauthorized {
		t.Fatalf("expected ErrUnauthorized for expired cookie, got %v", err)
	}

	files, err := c.List(context.Background(), "0")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(files) != 2 || !files[0].IsDir() || files[1].IsDir() {
		t.Fatalf("unexpected files: %+v", files)
	}
	files, err = c.List(context.Background(), "dir1")
	if err != nil {
		t.Fatalf("list dir1: %v", err)
	}
	if len(files) != 1 || files[0].FileName != "庆余年 & 第二季.mp4" {
		t.Fatalf("unescape failed: %+v", files)
	}
}

func TestDownloadURLAndCDN(t *testing.T) {
	m := newMockQuark(t)
	var saved string
	c := newTestClient(m, "__pus=good", func(ck string) { saved = ck })
	u, err := c.DownloadURL(context.Background(), "f1")
	if err != nil {
		t.Fatalf("download url: %v", err)
	}
	if !strings.Contains(u, "/cdn/f1") {
		t.Fatalf("url = %q", u)
	}
	// __puus 被轮换，应已合并进本地 Cookie 并回调
	if c.Cookie() != "__pus=good; __puus=rotated" {
		t.Fatalf("cookie = %q", c.Cookie())
	}
	if saved != c.Cookie() {
		t.Fatalf("onCookie = %q", saved)
	}
	resp, err := c.DoCDN(context.Background(), http.MethodGet, u, http.Header{"Range": {"bytes=0-3"}})
	if err != nil {
		t.Fatalf("cdn: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "0123" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, body)
	}
	// 无 Range：跟随重定向并保留 Cookie/UA
	resp, err = c.DoCDN(context.Background(), http.MethodGet, u, nil)
	if err != nil {
		t.Fatalf("cdn redirect: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "0123456789" {
		t.Fatalf("redirect body=%q", body)
	}
}

func TestRename(t *testing.T) {
	m := newMockQuark(t)
	c := newTestClient(m, "__pus=good", nil)
	if err := c.Rename(context.Background(), "f1", "新名字.mp4"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if m.renamed["f1"] != "新名字.mp4" {
		t.Fatalf("renamed = %v", m.renamed)
	}
	err := c.Rename(context.Background(), "bad", "x.mp4")
	if err == nil || !strings.Contains(err.Error(), "同名") {
		t.Fatalf("expected api error, got %v", err)
	}
}

func TestQRLoginFlow(t *testing.T) {
	m := newMockQuark(t)
	c := newTestClient(m, "", nil)
	qr, err := c.QRNew(context.Background())
	if err != nil {
		t.Fatalf("qr new: %v", err)
	}
	if qr.Token != "QRTOKEN" || !strings.Contains(qr.URL, "token=QRTOKEN") {
		t.Fatalf("qr = %+v", qr)
	}
	res, err := c.QRPoll(context.Background(), qr.Token)
	if err != nil || res.Status != "ok" {
		t.Fatalf("poll = %+v, %v", res, err)
	}
	if !strings.Contains(c.Cookie(), "__pus=qr-login-cookie") {
		t.Fatalf("cookie after qr = %q", c.Cookie())
	}
	res, err = c.QRPoll(context.Background(), "other")
	if err != nil || res.Status != "expired" {
		t.Fatalf("expired poll = %+v, %v", res, err)
	}
}
