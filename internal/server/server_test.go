package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cczhao12/quarkstrm/internal/quark"
	"github.com/cczhao12/quarkstrm/internal/store"
)

type mockQ struct {
	mu       sync.Mutex
	renamed  map[string]string
	deleted  map[string]bool
	validCK  string
	cdns     []string
	cdnRange string
	cdnHook  func(w http.ResponseWriter, r *http.Request, a, b int) bool // 测试注入上游故障；返回 true 表示已接管响应
	srv      *httptest.Server
}

func newMockQ(t *testing.T) *mockQ {
	t.Helper()
	m := &mockQ{renamed: map[string]string{}, deleted: map[string]bool{}, validCK: "__pus=good"}
	mux := http.NewServeMux()
	authed := func(r *http.Request) bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return strings.Contains(r.Header.Get("Cookie"), m.validCK)
	}
	mux.HandleFunc("/account/info", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			_, _ = w.Write([]byte(`{"success":true,"data":{},"code":"OK"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"nickname":"楠哥的夸克"},"code":"OK"}`))
	})
	mux.HandleFunc("/1/clouddrive/file/sort", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":401,"code":401,"message":"require login"}`))
			return
		}
		var list []map[string]any
		f := func(fid, name string, size int64) map[string]any {
			return map[string]any{"fid": fid, "file_name": name, "file": true, "size": size}
		}
		d := func(fid, name string) map[string]any {
			return map[string]any{"fid": fid, "file_name": name, "file": false, "dir": true}
		}
		switch r.URL.Query().Get("pdir_fid") {
		case "0":
			list = []map[string]any{d("d1", "电视剧"), d("d2", "电影"), f("fx", "readme.txt", 10)}
		case "d1":
			list = []map[string]any{d("d3", "庆余年"), d("d4", "繁花")}
		case "d2":
			list = []map[string]any{f("f4", "流浪地球.mkv", 5000)}
		case "d3":
			list = []map[string]any{f("f1", "01.mp4", 1000), f("f2", "02.mp4", 2000), f("f3", "note.txt", 5)}
		case "d4":
			list = []map[string]any{f("f5", "繁花.S01E01.2160p.mp4", 3000)}
		case "d7":
			list = []map[string]any{d("d8", "剧集")}
		case "d8":
			list = []map[string]any{d("d9", "某剧")}
		case "d9":
			list = []map[string]any{f("f9", "某剧.S01E01.mp4", 100)}
		}
		m.mu.Lock()
		kept := make([]map[string]any, 0, len(list))
		for _, it := range list {
			if fid, _ := it["fid"].(string); !m.deleted[fid] {
				kept = append(kept, it)
			}
		}
		m.mu.Unlock()
		resp := map[string]any{"status": 200, "code": 0, "data": map[string]any{"list": kept}}
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/1/clouddrive/file/download", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":401,"code":401,"message":"require login"}`))
			return
		}
		var body struct {
			Fids []string `json:"fids"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		u := m.srv.URL + "/cdn/" + body.Fids[0]
		resp := map[string]any{"status": 200, "code": 0, "data": []map[string]any{{"fid": body.Fids[0], "download_url": u}}}
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/cdn/", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.cdns = append(m.cdns, r.URL.Path)
		m.mu.Unlock()
		if !strings.Contains(r.Header.Get("User-Agent"), "quark-cloud-drive") {
			t.Errorf("CDN missing quark UA: %q", r.Header.Get("User-Agent"))
		}
		// 真实夸克 CDN 对 HEAD 直接返回 403，HEAD 探测必须走 GET Range: bytes=0-0
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		payload := []byte("0123456789abcdefghij")
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		if rg := r.Header.Get("Range"); strings.HasPrefix(rg, "bytes=") {
			spec := strings.TrimPrefix(rg, "bytes=")
			parts := strings.SplitN(spec, "-", 2)
			a, b := 0, len(payload)-1
			hasEnd := false
			if parts[0] == "" {
				// 后缀范围 bytes=-N
				n := atoi(parts[1])
				a = len(payload) - n
				if a < 0 {
					a = 0
				}
			} else {
				a = atoi(parts[0])
				if len(parts) == 2 && parts[1] != "" {
					b = atoi(parts[1])
					hasEnd = true
				}
			}
			if a >= len(payload) || (hasEnd && b < a) {
				// 起点越界（含封闭范围起点已超出文件）→ 416，与真实夸克 CDN 一致
				w.Header().Set("Content-Range", "bytes */"+itoa(len(payload)))
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			if hasEnd && b >= len(payload) {
				// 模拟真实夸克 CDN（OSS）的行为：起点有效但封闭范围的结束位置超过文件末尾时，
				// 不按 RFC 截断到 EOF，而是忽略整个 Range 返回 200 整文件（从 0 开始）。
				w.Header().Set("Content-Length", itoa(len(payload)))
				if r.Method == http.MethodGet {
					_, _ = w.Write(payload)
				}
				return
			}
			if b >= len(payload) {
				b = len(payload) - 1
			}
			m.mu.Lock()
			hook := m.cdnHook
			m.mu.Unlock()
			if hook != nil && hook(w, r, a, b) {
				return
			}
			w.Header().Set("Content-Range", "bytes "+itoa(a)+"-"+itoa(b)+"/"+itoa(len(payload)))
			w.Header().Set("Content-Length", itoa(b-a+1))
			w.WriteHeader(http.StatusPartialContent)
			if r.Method == http.MethodGet {
				_, _ = w.Write(payload[a : b+1])
			}
			return
		}
		w.Header().Set("Content-Length", itoa(len(payload)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(payload)
		}
	})
	mux.HandleFunc("/1/clouddrive/file/delete", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":401,"code":401,"message":"require login"}`))
			return
		}
		var body struct {
			ActionType int      `json:"action_type"`
			Filelist   []string `json:"filelist"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.ActionType != 2 || len(body.Filelist) == 0 {
			_, _ = w.Write([]byte(`{"status":400,"code":31009,"message":"参数不正确"}`))
			return
		}
		m.mu.Lock()
		for _, fid := range body.Filelist {
			m.deleted[fid] = true
		}
		m.mu.Unlock()
		_, _ = w.Write([]byte(`{"status":200,"code":0,"data":{}}`))
	})
	mux.HandleFunc("/1/clouddrive/file/rename", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":401,"code":401,"message":"require login"}`))
			return
		}
		var body struct {
			Fid      string `json:"fid"`
			FileName string `json:"file_name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.Contains(body.FileName, "FAIL") {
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

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

type testEnv struct {
	t       *testing.T
	app     *Server
	srv     *httptest.Server
	mock    *mockQ
	client  *http.Client
	baseURL string
	noRedir *http.Client
	anon    *http.Client
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	m := newMockQ(t)
	root := t.TempDir()
	app, err := New(Options{
		DataDir:         filepath.Join(root, "data"),
		StrmDir:         filepath.Join(root, "strm"),
		Version:         "test",
		QuarkEndpoints:  quark.Endpoints{PC: m.srv.URL, Pan: m.srv.URL, UOP: m.srv.URL},
		DisableAutoSync: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &testEnv{
		t:       t,
		app:     app,
		srv:     srv,
		mock:    m,
		client:  &http.Client{Jar: jar, Timeout: 30 * time.Second},
		baseURL: srv.URL,
		noRedir: &http.Client{Jar: jar, Timeout: 30 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }},
		anon:    &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func (e *testEnv) do(method, path string, body any, client *http.Client) (int, map[string]any, http.Header) {
	e.t.Helper()
	if client == nil {
		client = e.client
	}
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.baseURL+path, rdr)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("X-Requested-With", "quarkstrm")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, resp.Header
}

func TestFullFlow(t *testing.T) {
	oldChunk := streamChunkSize
	streamChunkSize = 6 // 让 20 字节的 mock 文件跨越多个分块
	defer func() { streamChunkSize = oldChunk }()
	e := newTestEnv(t)

	// 1. 无密码模式：直接可读配置；但写请求缺少 X-Requested-With 会被拒绝（防跨站调用）
	code, _, _ := e.do("GET", "/api/config", nil, e.anon)
	if code != 200 {
		t.Fatalf("config without password should be 200, got %d", code)
	}
	reqG, _ := http.NewRequest("POST", e.baseURL+"/api/scan", strings.NewReader("{}"))
	reqG.Header.Set("Content-Type", "application/json")
	respG, errG := e.anon.Do(reqG)
	if errG != nil {
		t.Fatal(errG)
	}
	respG.Body.Close()
	if respG.StatusCode != 403 {
		t.Fatalf("write API without X-Requested-With should be 403, got %d", respG.StatusCode)
	}
	// 4. Cookie 无效
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=bad"}, nil); code != 400 {
		t.Fatalf("bad cookie should be 400, got %d", code)
	}
	// 5. Cookie 有效
	code, res, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "Cookie: __pus=good; __kps=x"}, nil)
	if code != 200 || res["ok"] != true {
		t.Fatalf("save cookie = %d %v", code, res)
	}
	code, res, _ = e.do("GET", "/api/account", nil, nil)
	if code != 200 || res["ok"] != true {
		t.Fatalf("account = %v", res)
	}
	// 6. 浏览文件
	code, res, _ = e.do("GET", "/api/files?fid=0", nil, nil)
	if code != 200 {
		t.Fatalf("files = %d %v", code, res)
	}
	entries := res["entries"].([]any)
	if len(entries) != 3 {
		t.Fatalf("entries = %v", entries)
	}
	first := entries[0].(map[string]any)
	if first["dir"] != true || first["name"] != "电影" {
		t.Fatalf("first entry should be dir 电影, got %v", first)
	}
	code, res, _ = e.do("GET", "/api/files?fid=d3", nil, nil)
	if code != 200 || len(res["entries"].([]any)) != 3 {
		t.Fatalf("files d3 = %d %v", code, res)
	}
	// 目录层级判定（level2）：子文件夹直接含视频 → true；子文件夹只含分类/子目录 → false
	if res["level2"] != false {
		t.Fatalf("d3 (contains videos directly) level2 = %v", res["level2"])
	}
	if _, r0, _ := e.do("GET", "/api/files?fid=0", nil, nil); r0["level2"] != true {
		t.Fatalf("root level2 (电影 directly has video) = %v", r0["level2"])
	}
	if _, r1, _ := e.do("GET", "/api/files?fid=d1", nil, nil); r1["level2"] != true {
		t.Fatalf("d1 level2 (庆余年/繁花 directly have videos) = %v", r1["level2"])
	}
	if _, r2, _ := e.do("GET", "/api/files?fid=d2", nil, nil); r2["level2"] != false {
		t.Fatalf("d2 (videos directly, no subdirs) level2 = %v", r2["level2"])
	}
	if _, r7, _ := e.do("GET", "/api/files?fid=d7", nil, nil); r7["level2"] != false {
		t.Fatalf("d7 level2 (only category subdirs) = %v", r7["level2"])
	}
	if _, r8, _ := e.do("GET", "/api/files?fid=d8", nil, nil); r8["level2"] != true {
		t.Fatalf("d8 level2 (子目录 d9 直接含视频) = %v", r8["level2"])
	}
	if _, r9p, _ := e.do("GET", "/api/files?fid=d9", nil, nil); r9p["level2"] != false {
		t.Fatalf("d9 (videos directly) level2 = %v", r9p["level2"])
	}
	// 7. 添加媒体库
	code, lib, _ := e.do("POST", "/api/libraries", map[string]any{"fid": "d1", "path": "/电视剧", "trail": []map[string]any{{"fid": "d1", "name": "电视剧"}}}, nil)
	if code != 201 || lib["local_subdir"] != "电视剧" || lib["name"] != "电视剧" {
		t.Fatalf("add library = %d %v", code, lib)
	}
	if tr, _ := lib["trail"].([]any); len(tr) != 1 || tr[0].(map[string]any)["fid"] != "d1" {
		t.Fatalf("library trail = %v", lib["trail"])
	}
	libID := lib["id"].(string)
	if code, _, _ := e.do("POST", "/api/libraries", map[string]any{"fid": "d1", "path": "/电视剧"}, nil); code != 409 {
		t.Fatalf("duplicate library should be 409, got %d", code)
	}
	// 手动排序：追加第二个库，按 ids 调整顺序后再移除第二个库
	code, lib2, _ := e.do("POST", "/api/libraries", map[string]any{"fid": "d2", "path": "/电影"}, nil)
	if code != 201 {
		t.Fatalf("add second library = %d %v", code, lib2)
	}
	lib2ID := lib2["id"].(string)
	libOrder := func() []string {
		_, cfgO, _ := e.do("GET", "/api/config", nil, nil)
		var ids []string
		for _, it := range cfgO["libraries"].([]any) {
			ids = append(ids, it.(map[string]any)["id"].(string))
		}
		return ids
	}
	if code, res, _ := e.do("POST", "/api/libraries/reorder", map[string]any{"ids": []string{lib2ID, libID}}, nil); code != 200 || res["ok"] != true {
		t.Fatalf("reorder = %d %v", code, res)
	}
	if ids := libOrder(); len(ids) != 2 || ids[0] != lib2ID || ids[1] != libID {
		t.Fatalf("order after reorder = %v", ids)
	}
	if code, _, _ := e.do("POST", "/api/libraries/reorder", map[string]any{"ids": []string{}}, nil); code != 400 {
		t.Fatalf("empty reorder should be 400, got %d", code)
	}
	// 未列出的库保持原顺序补在后面
	if code, _, _ := e.do("POST", "/api/libraries/reorder", map[string]any{"ids": []string{libID, "no-such-id"}}, nil); code != 200 {
		t.Fatalf("partial reorder failed: %d", code)
	}
	if ids := libOrder(); len(ids) != 2 || ids[0] != libID || ids[1] != lib2ID {
		t.Fatalf("order after partial reorder = %v", ids)
	}
	if code, _, _ := e.do("DELETE", "/api/libraries/"+lib2ID, nil, nil); code != 200 {
		t.Fatalf("delete second library = %d", code)
	}
	// 8. 扫描
	code, res, _ = e.do("POST", "/api/libraries/"+libID+"/scan", map[string]any{}, nil)
	if code != 200 {
		t.Fatalf("scan = %d %v", code, res)
	}
	sum := res["summary"].(map[string]any)
	if sum["added"].(float64) != 3 || sum["error"] != nil {
		t.Fatalf("scan summary = %v", sum)
	}
	// 只生成某个子目录（某部剧）的 STRM：其它剧不受影响
	code, res, _ = e.do("POST", "/api/scan", map[string]any{"library_id": libID, "sub_fid": "d3", "sub_name": "庆余年"}, nil)
	if code != 200 {
		t.Fatalf("subtree scan = %d %v", code, res)
	}
	subSum := res["summary"].(map[string]any)
	if subSum["error"] != nil || subSum["total"].(float64) != 2 || subSum["unchanged"].(float64) != 2 {
		t.Fatalf("subtree scan summary = %v", subSum)
	}
	strmDir := e.app.st.StrmDir()
	p1 := filepath.Join(strmDir, "电视剧", "庆余年", "01.strm")
	b, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read strm: %v", err)
	}
	streamURL := strings.TrimSpace(string(b))
	if !strings.HasPrefix(streamURL, e.baseURL+"/s/f1/") || !strings.HasSuffix(streamURL, "/01.mp4") {
		t.Fatalf("strm content = %q", streamURL)
	}
	// 配置里的 public_base_url 应已自动写入
	code, cfg, _ := e.do("GET", "/api/config", nil, nil)
	if code != 200 || cfg["public_base_url"] != e.baseURL || cfg["strm_count"].(float64) != 3 {
		t.Fatalf("config = %v", cfg)
	}

	// 9. 代理播放（带 Range，匿名访问）
	req, _ := http.NewRequest("GET", streamURL, nil)
	req.Header.Set("Range", "bytes=0-4")
	resp, err := e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 206 || string(body) != "01234" || !strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes 0-4/20") {
		t.Fatalf("proxy range: status=%d body=%q hdr=%v", resp.StatusCode, body, resp.Header)
	}
	// HEAD 请求
	req, _ = http.NewRequest("HEAD", streamURL, nil)
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Length") != "20" {
		t.Fatalf("proxy head: %d %v", resp.StatusCode, resp.Header)
	}
	// 无 Range 的完整 GET：应分 4 块（6+6+6+2）拼接成完整内容，返回 200 + 完整 Content-Length
	req, _ = http.NewRequest("GET", streamURL, nil)
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "0123456789abcdefghij" || resp.Header.Get("Content-Length") != "20" {
		t.Fatalf("chunked full GET: status=%d body=%q cl=%q", resp.StatusCode, body, resp.Header.Get("Content-Length"))
	}
	// 后缀范围 bytes=-5：走单连接透传，应返回最后 5 个字节
	req, _ = http.NewRequest("GET", streamURL, nil)
	req.Header.Set("Range", "bytes=-5")
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 206 || string(body) != "fghij" {
		t.Fatalf("suffix range: status=%d body=%q", resp.StatusCode, body)
	}
	// 越界起始位置应返回 416 或与上游一致的非 206
	req, _ = http.NewRequest("GET", streamURL, nil)
	req.Header.Set("Range", "bytes=100-200")
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 416 {
		t.Fatalf("out of range should be 416, got %d", resp.StatusCode)
	}
	// 篡改签名 → 403
	badURL := strings.Replace(streamURL, "/s/f1/", "/s/f1/000000000000000000000000/", 1)
	req, _ = http.NewRequest("GET", badURL, nil)
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("bad sig should be 403, got %d", resp.StatusCode)
	}

	// 10. 302 直连模式
	code, res, _ = e.do("PUT", "/api/config", map[string]any{"public_base_url": e.baseURL, "play_mode": "redirect", "scan_interval_min": 30}, nil)
	if code != 200 || res["play_mode"] != "redirect" {
		t.Fatalf("put config = %d %v", code, res)
	}
	req, _ = http.NewRequest("GET", streamURL, nil)
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 302 || !strings.HasPrefix(resp.Header.Get("Location"), e.mock.srv.URL+"/cdn/f1") {
		t.Fatalf("302: status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	// 切回代理
	e.do("PUT", "/api/config", map[string]any{"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30}, nil)

	// 11. 重命名预览
	code, res, _ = e.do("POST", "/api/rename/preview", map[string]any{"fid": "d3", "folder_name": "庆余年", "folder_path": "/电视剧/庆余年"}, nil)
	if code != 200 {
		t.Fatalf("preview = %d %v", code, res)
	}
	plan := res["plan"].(map[string]any)
	if plan["series"] != "庆余年" || plan["renameable"].(float64) != 2 {
		t.Fatalf("plan = %v", plan)
	}
	pitems := plan["items"].([]any)
	var applyItems []map[string]any
	for _, it := range pitems {
		m := it.(map[string]any)
		if m["status"] != "rename" {
			t.Fatalf("unexpected status: %v", m)
		}
		applyItems = append(applyItems, map[string]any{"fid": m["fid"], "dir_fid": m["dir_fid"], "old_name": m["old_name"], "new_name": m["new_name"]})
	}
	// 12. 应用重命名
	code, res, _ = e.do("POST", "/api/rename/apply", map[string]any{"folder_fid": "d3", "folder_path": "/电视剧/庆余年", "series": "庆余年", "items": applyItems}, nil)
	if code != 200 || res["ok"].(float64) != 2 || res["failed"].(float64) != 0 {
		t.Fatalf("apply = %d %v", code, res)
	}
	batchID := res["batch_id"].(string)
	if e.mock.renamed["f1"] != "庆余年.S01E01.mp4" || e.mock.renamed["f2"] != "庆余年.S01E02.mp4" {
		t.Fatalf("mock renamed = %v", e.mock.renamed)
	}
	// 13. 历史
	code, res, _ = e.do("GET", "/api/rename/history", nil, nil)
	if code != 200 || len(res["batches"].([]any)) != 1 {
		t.Fatalf("history = %d %v", code, res)
	}
	// 14. 非法名称校验
	code, res, _ = e.do("POST", "/api/rename/apply", map[string]any{"folder_fid": "d3", "items": []map[string]any{
		{"fid": "f1", "dir_fid": "d3", "old_name": "01.mp4", "new_name": "a/b.mp4"},
		{"fid": "f2", "dir_fid": "d3", "old_name": "02.mp4", "new_name": "bad.txt"},
	}}, nil)
	if code != 200 || res["failed"].(float64) != 2 || res["ok"].(float64) != 0 {
		t.Fatalf("invalid apply = %d %v", code, res)
	}
	// 15. 撤销
	code, res, _ = e.do("POST", "/api/rename/undo", map[string]any{"id": batchID}, nil)
	if code != 200 || res["ok"].(float64) != 2 || res["failed"].(float64) != 0 {
		t.Fatalf("undo = %d %v", code, res)
	}
	if e.mock.renamed["f1"] != "01.mp4" || e.mock.renamed["f2"] != "02.mp4" {
		t.Fatalf("after undo = %v", e.mock.renamed)
	}
	// 重复撤销拒绝
	if code, _, _ := e.do("POST", "/api/rename/undo", map[string]any{"id": batchID}, nil); code != 400 {
		t.Fatalf("double undo should be 400")
	}

	// 16. 播放地址接口
	code, res, _ = e.do("GET", "/api/stream-url?fid=f4&name=%E6%B5%81%E6%B5%AA%E5%9C%B0%E7%90%83.mkv", nil, nil)
	if code != 200 || !strings.HasPrefix(res["url"].(string), e.baseURL+"/s/f4/") {
		t.Fatalf("stream-url = %d %v", code, res)
	}

	// 16b. 网盘直接重命名（文件夹 / 文件）
	code, res, _ = e.do("POST", "/api/files/rename", map[string]any{"fid": "d4", "old_name": "繁花", "new_name": "繁花 (2023)", "is_dir": true}, nil)
	if code != 200 || e.mock.renamed["d4"] != "繁花 (2023)" {
		t.Fatalf("rename folder = %d %v %v", code, res, e.mock.renamed)
	}
	if code, _, _ = e.do("POST", "/api/files/rename", map[string]any{"fid": "f5", "old_name": "繁花.S01E01.2160p.mp4", "new_name": "没有扩展名", "is_dir": false}, nil); code != 400 {
		t.Fatalf("rename video without ext should be 400, got %d", code)
	}
	if code, _, _ = e.do("POST", "/api/files/rename", map[string]any{"fid": "f5", "old_name": "x.mp4", "new_name": "a/b.mp4", "is_dir": false}, nil); code != 400 {
		t.Fatalf("rename with slash should be 400, got %d", code)
	}
	code, res, _ = e.do("POST", "/api/files/rename", map[string]any{"fid": "f5", "old_name": "繁花.S01E01.2160p.mp4", "new_name": "繁花 (2023).S01E01.mp4", "is_dir": false}, nil)
	if code != 200 || e.mock.renamed["f5"] != "繁花 (2023).S01E01.mp4" {
		t.Fatalf("rename file = %d %v", code, res)
	}

	// 16c. 批量删除 + 后台自动清理对应 .strm
	pD4 := filepath.Join(strmDir, "电视剧", "繁花", "繁花.S01E01.2160p.strm")
	if _, err := os.Stat(pD4); err != nil {
		t.Fatalf("expected strm before delete: %v", err)
	}
	if code, _, _ = e.do("POST", "/api/files/delete", map[string]any{"fids": []string{}}, nil); code != 400 {
		t.Fatalf("delete empty should be 400, got %d", code)
	}
	code, res, _ = e.do("POST", "/api/files/delete", map[string]any{"fids": []string{"f5"}}, nil)
	if code != 200 || res["count"].(float64) != 1 {
		t.Fatalf("delete = %d %v", code, res)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(pD4); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("strm for deleted file was not cleaned up by background rescan")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// 17. 自定义 STRM 输出目录：修改后清单清空，重新扫描在新目录生成
	newDir := filepath.Join(t.TempDir(), "nas-strm")
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30, "strm_dir": "relative/path"}, nil); code != 400 {
		t.Fatalf("relative strm_dir should be 400, got %d", code)
	}
	code, res, _ = e.do("PUT", "/api/config", map[string]any{"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30, "strm_dir": newDir}, nil)
	if code != 200 || res["strm_dir"] != newDir {
		t.Fatalf("set strm_dir = %d %v", code, res["strm_dir"])
	}
	if res["strm_count"].(float64) != 0 {
		t.Fatalf("manifest should be cleared after strm_dir change, strm_count=%v", res["strm_count"])
	}
	code, res, _ = e.do("POST", "/api/scan", map[string]any{}, nil)
	if code != 200 {
		t.Fatalf("scan after strm_dir change = %d %v", code, res)
	}
	if _, err := os.Stat(filepath.Join(newDir, "电视剧", "庆余年", "01.strm")); err != nil {
		t.Fatalf("strm not generated in new dir: %v", err)
	}
	// 只生成指定 library_ids 的媒体库
	code, res, _ = e.do("POST", "/api/scan", map[string]any{"library_ids": []string{libID}}, nil)
	if code != 200 {
		t.Fatalf("scan by ids = %d %v", code, res)
	}
	if rs, _ := res["results"].([]any); len(rs) != 1 {
		t.Fatalf("scan by ids results = %v", res)
	}
	code, res, _ = e.do("POST", "/api/scan", map[string]any{"library_ids": []string{"no-such-id"}}, nil)
	if code != 200 {
		t.Fatalf("scan unknown ids = %d %v", code, res)
	}
	if rs, _ := res["results"].([]any); len(rs) != 0 {
		t.Fatalf("scan unknown ids results = %v", res)
	}

	// 18. 夸克 Cookie 失效时给出明确提示
	e.mock.mu.Lock()
	e.mock.validCK = "__pus=changed"
	e.mock.mu.Unlock()
	code, res, _ = e.do("GET", "/api/account", nil, nil)
	if code != 200 || res["ok"] != false || !strings.Contains(res["error"].(string), "失效") {
		t.Fatalf("expired account = %d %v", code, res)
	}
	// 改密码不会影响已生成 .strm 的播放签名（旧地址仍然有效，但需要重新取直链的新文件会提示登录失效）
	code, fresh, _ := e.do("GET", "/api/stream-url?fid=f5&name=x.mp4", nil, nil)
	if code != 200 {
		t.Fatalf("stream-url f5 = %d %v", code, fresh)
	}
	req, _ = http.NewRequest("GET", fresh["url"].(string), nil)
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("stream with expired cookie should be 412, got %d", resp.StatusCode)
	}
}

// TestProxyChunkRetriesAndResume 验证分块代理在遇到上游限流/直链失效、Content-Range 异常、
// 以及分块传输中途断流时，会自动刷新直链或从断点续传，最终仍向客户端交付完整内容
// （而不是像旧实现那样静默提前结束响应，导致 VLC 进度条闪一下就没反应）。
func TestProxyChunkRetriesAndResume(t *testing.T) {
	oldChunk := streamChunkSize
	streamChunkSize = 6 // 20 字节的 mock 文件分成 0-5 / 6-11 / 12-17 / 18-19 四块
	defer func() { streamChunkSize = oldChunk }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}

	var mu sync.Mutex
	attempts := map[string]int{}
	e.mock.mu.Lock()
	e.mock.cdnHook = func(w http.ResponseWriter, r *http.Request, a, b int) bool {
		key := itoa(a) + "-" + itoa(b)
		mu.Lock()
		attempts[key]++
		n := attempts[key]
		mu.Unlock()
		switch {
		case a == 0 && n <= 2:
			// 探测总大小的 bytes=0-0 与首块 bytes=0-5 各连续两次 503：都应在写出响应头之前重试成功
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		case a == 6 && n == 1:
			// 第二块首次返回 403（模拟直链过期/被拒）：应刷新直链重试
			w.WriteHeader(http.StatusForbidden)
			return true
		case a == 12 && n == 1:
			// 第三块写到一半上游断开：应保留已收到的 2 字节并从偏移 14 续传
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Range", "bytes 12-17/20")
			w.Header().Set("Content-Length", "6")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("cd"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			panic(http.ErrAbortHandler)
		case a == 14 && n == 1:
			// 续传时上游返回起点不符的 Content-Range：应识别并重试
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Range", "bytes 0-1/20")
			w.Header().Set("Content-Length", "2")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("01"))
			return true
		}
		return false
	}
	e.mock.mu.Unlock()

	url := e.app.streamURL(e.baseURL, "f1", "多喜一家人.S01E02.mp4")
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Range", "bytes=0-")
	resp, err := e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, rerr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if rerr != nil {
		t.Fatalf("read stream: %v", rerr)
	}
	if resp.StatusCode != http.StatusPartialContent || string(body) != "0123456789abcdefghij" {
		t.Fatalf("status=%d body=%q CR=%q", resp.StatusCode, body, resp.Header.Get("Content-Range"))
	}
	if resp.Header.Get("Content-Length") != "20" {
		t.Fatalf("Content-Length = %q", resp.Header.Get("Content-Length"))
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts["0-0"] != 3 {
		t.Fatalf("size probe attempts = %d, want 3", attempts["0-0"])
	}
	if attempts["0-5"] != 3 {
		t.Fatalf("first chunk attempts = %d, want 3", attempts["0-5"])
	}
	if attempts["6-11"] != 2 {
		t.Fatalf("second chunk attempts = %d, want 2", attempts["6-11"])
	}
	if attempts["12-17"] != 1 {
		t.Fatalf("partial third chunk attempts = %d, want 1", attempts["12-17"])
	}
	if attempts["14-19"] != 2 {
		t.Fatalf("resume chunk attempts = %d, want 2", attempts["14-19"])
	}
}

// TestProxyOpenEndedRangeNearEOF 回归《多喜一家人》S01E02 无法播放的问题：
// VLC 定位到文件末尾附近（如 moov 在末尾）时会发开放式 Range（bytes=start-），
// 而夸克 CDN 对“封闭块尾越过文件末尾”的请求会忽略 Range 返回 200 整文件（旧实现因此失败），
// 对开放式 Range 又限速到 ~100KB/s（v0.1.13 因此非常卡）。代理必须先发 1 字节封闭范围探测总大小，
// 后续所有块都用严格夹在文件内的封闭范围拉取。
func TestProxyOpenEndedRangeNearEOF(t *testing.T) {
	oldChunk := streamChunkSize
	streamChunkSize = 6 // mock 文件 20 字节
	defer func() { streamChunkSize = oldChunk }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	var mu sync.Mutex
	var sentRanges []string
	e.mock.mu.Lock()
	e.mock.cdnHook = func(w http.ResponseWriter, r *http.Request, a, b int) bool {
		mu.Lock()
		sentRanges = append(sentRanges, r.Header.Get("Range"))
		mu.Unlock()
		return false
	}
	e.mock.mu.Unlock()

	url := e.app.streamURL(e.baseURL, "f1", "多喜一家人.S01E02.mp4")

	// 1. 末尾附近开放式请求 bytes=18-：只剩 2 字节，16MB 块尾必然越过 EOF
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Range", "bytes=18-")
	resp, err := e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "ij" || resp.Header.Get("Content-Range") != "bytes 18-19/20" {
		t.Fatalf("near-EOF status=%d body=%q CR=%q", resp.StatusCode, body, resp.Header.Get("Content-Range"))
	}

	// 2. 封闭范围但结束位置超过 EOF（bytes=14-999）：也不应被 CDN 的 200 带偏
	req, _ = http.NewRequest("GET", url, nil)
	req.Header.Set("Range", "bytes=14-999")
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "efghij" || resp.Header.Get("Content-Range") != "bytes 14-19/20" {
		t.Fatalf("closed-over-EOF status=%d body=%q CR=%q", resp.StatusCode, body, resp.Header.Get("Content-Range"))
	}

	// 3. 中段开放式请求 bytes=6-：应分块拉完剩余 14 字节（6-11 / 12-17 / 18-19），每块都不越过 EOF
	req, _ = http.NewRequest("GET", url, nil)
	req.Header.Set("Range", "bytes=6-")
	resp, err = e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "6789abcdefghij" || resp.Header.Get("Content-Range") != "bytes 6-19/20" {
		t.Fatalf("mid status=%d body=%q CR=%q", resp.StatusCode, body, resp.Header.Get("Content-Range"))
	}

	mu.Lock()
	defer mu.Unlock()
	probes := map[string]bool{}
	for _, rg := range sentRanges {
		if strings.HasSuffix(rg, "-") {
			t.Fatalf("代理不应向夸克发开放式 Range（会被限速到 ~100KB/s）: %q", rg)
		}
		if rg == "bytes=18-18" || rg == "bytes=14-14" || rg == "bytes=6-6" {
			probes[rg] = true
		}
	}
	if len(probes) != 3 {
		t.Fatalf("应先用 1 字节封闭范围探测总大小，实际请求: %v", sentRanges)
	}
}

func doPlayRequest(t *testing.T, e *testEnv, url, ua, rng string) (int, string) {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := e.anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, rerr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if rerr != nil {
		t.Fatalf("read body: %v", rerr)
	}
	return resp.StatusCode, string(b)
}

func TestPlayRecordDedupSingleViewing(t *testing.T) {
	oldChunk := streamChunkSize
	streamChunkSize = 6
	defer func() { streamChunkSize = oldChunk }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	url := e.app.streamURL(e.baseURL, "f1", "疾风劲草.S01E11.mp4")

	// 同一次观看：Lavf 探测片尾 moov、okhttp 起播、拖动快进、暂停/缓冲后续传、重复请求
	steps := []struct{ ua, rng, want string }{
		{"Lavf/62.12.103", "bytes=18-19", "ij"},
		{"okhttp/5.3.2", "bytes=0-5", "012345"},
		{"okhttp/5.3.2", "bytes=0-5", "012345"},   // 重复上报
		{"okhttp/5.3.2", "bytes=12-17", "cdefgh"}, // 快进/拖动
		{"okhttp/5.3.2", "bytes=6-11", "6789ab"},  // 缓冲/续传补齐
		{"okhttp/5.3.2", "bytes=12-19", "cdefghij"},
	}
	for i, st := range steps {
		code, body := doPlayRequest(t, e, url, st.ua, st.rng)
		if code != http.StatusPartialContent || body != st.want {
			t.Fatalf("step %d: code=%d body=%q want %q", i, code, body, st.want)
		}
	}
	plays := e.app.st.Plays()
	if len(plays) != 1 {
		t.Fatalf("expected 1 play record for one viewing, got %d: %+v", len(plays), plays)
	}
	if plays[0].Fid != "f1" || plays[0].Name != "疾风劲草.S01E11.mp4" || plays[0].UA != "Lavf/62.12.103" {
		t.Fatalf("unexpected record: %+v", plays[0])
	}
	if !plays[0].Completed {
		t.Fatalf("expected completed after covering 90%% of file: %+v", plays[0])
	}
}

func TestPlayRecordSeekAndTailProbeNotNewOrComplete(t *testing.T) {
	oldChunk := streamChunkSize
	streamChunkSize = 6
	defer func() { streamChunkSize = oldChunk }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	url := e.app.streamURL(e.baseURL, "f1", "疾风劲草.S01E11.mp4")

	// 片尾 moov 探测只读了末尾 2 字节，不能判定为看完
	if code, body := doPlayRequest(t, e, url, "Lavf/62.12.103", "bytes=18-19"); code != 206 || body != "ij" {
		t.Fatalf("tail probe: code=%d body=%q", code, body)
	}
	if plays := e.app.st.Plays(); len(plays) != 1 || plays[0].Completed {
		t.Fatalf("tail probe should create 1 incomplete record: %+v", plays)
	}
	// 快进到中间再拖回开头、再拖到结尾：仍是一条记录
	for _, rng := range []string{"bytes=10-13", "bytes=0-3", "bytes=14-17"} {
		if code, _ := doPlayRequest(t, e, url, "okhttp/5.3.2", rng); code != 206 {
			t.Fatalf("range %s code=%d", rng, code)
		}
	}
	plays := e.app.st.Plays()
	if len(plays) != 1 {
		t.Fatalf("seek/duplicate requests created extra records: %+v", plays)
	}
	// 已覆盖 0-3、10-13、14-17、18-19 = 4+4+4+2=14 字节（70%），未看完
	if plays[0].Completed {
		t.Fatalf("70%% coverage should not be completed: %+v", plays[0])
	}
}

func TestPlayRecordEpisodeSwitchAndRewatch(t *testing.T) {
	oldGrace, oldGap := playCompleteGrace, playRestartGap
	playCompleteGrace = 10 * time.Millisecond
	playRestartGap = 20 * time.Millisecond
	defer func() { playCompleteGrace, playRestartGap = oldGrace, oldGap }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	u1 := e.app.streamURL(e.baseURL, "f1", "疾风劲草.S01E11.mp4")
	u2 := e.app.streamURL(e.baseURL, "f2", "疾风劲草.S01E12.mp4")

	if code, _ := doPlayRequest(t, e, u1, "okhttp/5.3.2", "bytes=0-"); code != 206 {
		t.Fatalf("play ep11 code=%d", code)
	}
	if plays := e.app.st.Plays(); len(plays) != 1 || !plays[0].Completed {
		t.Fatalf("ep11 should be 1 completed record: %+v", plays)
	}
	// 正常切到下一集：必须新建一条记录
	if code, _ := doPlayRequest(t, e, u2, "okhttp/5.3.2", "bytes=0-"); code != 206 {
		t.Fatalf("play ep12 code=%d", code)
	}
	plays := e.app.st.Plays()
	if len(plays) != 2 || plays[0].Fid != "f2" || plays[1].Fid != "f1" {
		t.Fatalf("episode switch records: %+v", plays)
	}
	// 看完后重新从开头播放同一集（超过极短收尾保护期）→ 新的一次观看
	time.Sleep(25 * time.Millisecond)
	if code, _ := doPlayRequest(t, e, u1, "okhttp/5.3.2", "bytes=0-"); code != 206 {
		t.Fatalf("replay ep11 code=%d", code)
	}
	plays = e.app.st.Plays()
	if len(plays) != 3 || plays[0].Fid != "f1" || !plays[0].Completed {
		t.Fatalf("rewatch records: %+v", plays)
	}
}

func TestPlayRecordPauseResumeLongGapSameSession(t *testing.T) {
	oldGap, oldIdle := playRestartGap, playIdleTimeout
	playRestartGap = 20 * time.Millisecond
	playIdleTimeout = 2 * time.Second
	defer func() { playRestartGap, playIdleTimeout = oldGap, oldIdle }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	url := e.app.streamURL(e.baseURL, "f1", "疾风劲草.S01E11.mp4")
	if code, _ := doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=0-3"); code != 206 {
		t.Fatalf("first code=%d", code)
	}
	// 暂停超过 restartGap 后从中间位置继续：仍属于同一次观看
	time.Sleep(30 * time.Millisecond)
	if code, _ := doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=4-7"); code != 206 {
		t.Fatalf("resume code=%d", code)
	}
	if plays := e.app.st.Plays(); len(plays) != 1 {
		t.Fatalf("pause/resume created extra record: %+v", plays)
	}
	// 但空闲超时后（哪怕从中断处继续）视为新的观看
	time.Sleep(25 * time.Millisecond)
	playIdleTimeout = 10 * time.Millisecond
	if code, _ := doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=8-11"); code != 206 {
		t.Fatalf("after idle code=%d", code)
	}
	if plays := e.app.st.Plays(); len(plays) != 2 {
		t.Fatalf("idle timeout should start new record: %+v", plays)
	}
}

func TestPlayRecordRestartFromBeginningAfterGap(t *testing.T) {
	oldGap := playRestartGap
	playRestartGap = 20 * time.Millisecond
	defer func() { playRestartGap = oldGap }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	url := e.app.streamURL(e.baseURL, "f1", "疾风劲草.S01E11.mp4")
	if code, _ := doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=0-3"); code != 206 {
		t.Fatalf("first code=%d", code)
	}
	time.Sleep(30 * time.Millisecond)
	// 没看完但静默一段时间后又从开头点开 → 新的一次观看
	if code, _ := doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=0-3"); code != 206 {
		t.Fatalf("second code=%d", code)
	}
	if plays := e.app.st.Plays(); len(plays) != 2 {
		t.Fatalf("restart from beginning should create new record: %+v", plays)
	}
}

func TestPlayRecordRedirectDedup(t *testing.T) {
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{"public_base_url": e.baseURL, "play_mode": "redirect", "scan_interval_min": 30}, nil); code != 200 {
		t.Fatalf("put config failed: %d", code)
	}
	u1 := e.app.streamURL(e.baseURL, "f1", "疾风劲草.S01E11.mp4")
	u2 := e.app.streamURL(e.baseURL, "f2", "疾风劲草.S01E12.mp4")
	if code, _ := doPlayRequest(t, e, u1, "Lavf/62.12.103", ""); code != http.StatusFound {
		t.Fatalf("redirect probe code=%d", code)
	}
	if code, _ := doPlayRequest(t, e, u1, "okhttp/5.3.2", ""); code != http.StatusFound {
		t.Fatalf("redirect play code=%d", code)
	}
	if plays := e.app.st.Plays(); len(plays) != 1 {
		t.Fatalf("redirect probe+play should be 1 record: %+v", plays)
	}
	if code, _ := doPlayRequest(t, e, u2, "okhttp/5.3.2", ""); code != http.StatusFound {
		t.Fatalf("redirect ep12 code=%d", code)
	}
	if plays := e.app.st.Plays(); len(plays) != 2 {
		t.Fatalf("redirect episode switch should be 2 records: %+v", plays)
	}
}

func TestScrapeConfigAndAPI(t *testing.T) {
	e := newTestEnv(t)

	// 代理格式校验
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{
		"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30, "scrape_proxy": "not a url",
	}, nil); code != 400 {
		t.Fatalf("invalid proxy should be 400, got %d", code)
	}
	// 保存配置：开启刮削 + Key + 代理；响应不得回传 Key 明文
	code, cfg, _ := e.do("PUT", "/api/config", map[string]any{
		"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30,
		"scrape_enabled": true, "scrape_api_key": "secret-tmdb-key", "scrape_proxy": "http://127.0.0.1:7890",
	}, nil)
	if code != 200 || cfg["scrape_enabled"] != true || cfg["scrape_key_set"] != true || cfg["scrape_proxy"] != "http://127.0.0.1:7890" {
		t.Fatalf("put scrape config = %d %v", code, cfg)
	}
	for k, v := range cfg {
		if s, ok := v.(string); ok && strings.Contains(s, "secret-tmdb-key") {
			t.Fatalf("config response leaks api key in %s", k)
		}
	}
	// 空 Key 表示保持不变
	if code, cfg, _ = e.do("PUT", "/api/config", map[string]any{
		"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30, "scrape_api_key": "", "scrape_enabled": true,
	}, nil); code != 200 || cfg["scrape_key_set"] != true {
		t.Fatalf("empty key should keep saved key: %d %v", code, cfg)
	}
	if got := e.app.st.Config().ScrapeAPIKey; got != "secret-tmdb-key" {
		t.Fatalf("saved key mismatch: %q", got)
	}

	// 刮削记录列表
	if err := e.app.st.PutScrape(store.ScrapeRecord{Key: "TVs/某剧", Kind: "tv", Query: "某剧", Status: "ambiguous", Message: "多个候选"}); err != nil {
		t.Fatal(err)
	}
	code, stRes, _ := e.do("GET", "/api/scrape", nil, nil)
	if code != 200 || stRes["enabled"] != true || stRes["key_set"] != true || stRes["running"] != false {
		t.Fatalf("scrape state = %d %v", code, stRes)
	}
	items, _ := stRes["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("scrape items = %v", items)
	}
	it := items[0].(map[string]any)
	if it["key"] != "TVs/某剧" || it["status"] != "ambiguous" || it["kind"] != "tv" || it["files"] != float64(0) {
		t.Fatalf("scrape item = %v", it)
	}

	// 参数校验
	if code, _, _ := e.do("POST", "/api/scrape/match", map[string]any{"key": "TVs/某剧", "tmdb_id": -1}, nil); code != 400 {
		t.Fatalf("negative tmdb id should be 400, got %d", code)
	}
	if code, _, _ := e.do("POST", "/api/scrape/match", map[string]any{"key": "Other/不存在", "tmdb_id": 1}, nil); code != 404 {
		t.Fatalf("unknown library key should be 404, got %d", code)
	}
	if code, _, _ := e.do("POST", "/api/scrape/cleanup", map[string]any{}, nil); code != 400 {
		t.Fatalf("cleanup without key should be 400, got %d", code)
	}
	if code, res, _ := e.do("POST", "/api/scrape/cleanup", map[string]any{"records_only": true}, nil); code != 200 || res["ok"] != true || res["cleared"] != float64(1) {
		t.Fatalf("clear records = %d %v", code, res)
	}
	if _, ok := e.app.st.GetScrape("TVs/某剧"); ok {
		t.Fatalf("records_only should delete scrape records")
	}
	if err := e.app.st.PutScrape(store.ScrapeRecord{Key: "TVs/某剧", Kind: "tv", Query: "某剧", Status: "ambiguous", Message: "多个候选"}); err != nil {
		t.Fatal(err)
	}
	if code, res, _ := e.do("POST", "/api/scrape/cleanup", map[string]any{"all": true}, nil); code != 200 || res["ok"] != true {
		t.Fatalf("cleanup all = %d %v", code, res)
	}
	if _, ok := e.app.st.GetScrape("TVs/某剧"); ok {
		t.Fatalf("cleanup all should delete scrape records")
	}
	// 没有媒体库时手动刮削给出提示
	if code, _, _ := e.do("POST", "/api/scrape/run", map[string]any{}, nil); code != 400 {
		t.Fatalf("scrape run without libraries should be 400, got %d", code)
	}

	// 清除 Key
	if code, cfg, _ = e.do("PUT", "/api/config", map[string]any{
		"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30, "scrape_clear_key": true,
	}, nil); code != 200 || cfg["scrape_key_set"] != false {
		t.Fatalf("clear key = %d %v", code, cfg)
	}
	if code, _, _ := e.do("POST", "/api/scrape/run", map[string]any{}, nil); code != http.StatusPreconditionFailed {
		t.Fatalf("scrape run without key should be 412, got %d", code)
	}
}

func TestScrapeRefreshAndFolderAPI(t *testing.T) {
	e := newTestEnv(t)
	// 未配置 Key
	if code, _, _ := e.do("POST", "/api/scrape/refresh", map[string]any{"key": "test/x"}, nil); code != http.StatusPreconditionFailed {
		t.Fatalf("refresh without key should be 412, got %d", code)
	}
	if code, _, _ := e.do("POST", "/api/scrape/folder", map[string]any{"library_id": "x", "sub_name": "某剧"}, nil); code != http.StatusPreconditionFailed {
		t.Fatalf("folder without key should be 412, got %d", code)
	}
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{
		"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30,
		"scrape_api_key": "secret-tmdb-key", "scrape_proxy": "http://127.0.0.1:1",
	}, nil); code != 200 {
		t.Fatalf("put config = %d", code)
	}
	// 参数校验
	if code, _, _ := e.do("POST", "/api/scrape/refresh", map[string]any{}, nil); code != 400 {
		t.Fatalf("refresh without key should be 400, got %d", code)
	}
	if code, _, _ := e.do("POST", "/api/scrape/refresh", map[string]any{"key": "Other/不存在"}, nil); code != 404 {
		t.Fatalf("refresh unknown lib should be 404, got %d", code)
	}
	if code, _, _ := e.do("POST", "/api/scrape/folder", map[string]any{"library_id": "no-such", "sub_name": "某剧"}, nil); code != 404 {
		t.Fatalf("folder unknown lib should be 404, got %d", code)
	}
	// 添加媒体库 test：未生成 STRM 的目录应提示先生成
	const libID = "testlib"
	if err := e.app.st.Update(func(c *store.Config) error {
		c.Libraries = append(c.Libraries, store.Library{ID: libID, Name: "test", LocalSubdir: "test", RemoteFID: "d1"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := e.do("POST", "/api/scrape/folder", map[string]any{"library_id": libID, "sub_name": "心诉"}, nil); code != 400 {
		t.Fatalf("folder without strm should be 400, got %d", code)
	}
	subDir := filepath.Join(e.app.st.StrmDir(), "test", "心诉")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "心诉.S01E01.strm"), []byte("http://x/1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 目录有 STRM 时可以启动；代理指向不可达地址让后台请求立即失败，避免测试触网
	code, res, _ := e.do("POST", "/api/scrape/folder", map[string]any{"library_id": libID, "sub_name": "心诉"}, nil)
	if code != 200 || res["key"] != "test/心诉" || res["started"] != true {
		t.Fatalf("folder scrape = %d %v", code, res)
	}
	deadline := time.Now().Add(8 * time.Second)
	for e.app.scraping.Load() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	// 记录存在后，重新刮削应能启动
	rec, ok := e.app.st.GetScrape("test/心诉")
	if !ok {
		t.Fatalf("folder scrape should persist record")
	}
	rec.ManualID = 12345
	if err := e.app.st.PutScrape(rec); err != nil {
		t.Fatal(err)
	}
	code, res, _ = e.do("POST", "/api/scrape/refresh", map[string]any{"key": "test/心诉"}, nil)
	if code != 200 || res["started"] != true {
		t.Fatalf("refresh = %d %v", code, res)
	}
	deadline = time.Now().Add(8 * time.Second)
	for e.app.scraping.Load() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	// 重新刮削不改变手动指定的 ID
	if rec2, _ := e.app.st.GetScrape("test/心诉"); rec2.ManualID != 12345 {
		t.Fatalf("refresh should keep manual id, got %d", rec2.ManualID)
	}
}

func TestScrapeFoldersBatchAPI(t *testing.T) {
	e := newTestEnv(t)
	// 未配置 Key
	if code, _, _ := e.do("POST", "/api/scrape/folders", map[string]any{"items": []map[string]any{{"library_id": "x", "sub_name": "某剧"}}}, nil); code != http.StatusPreconditionFailed {
		t.Fatalf("batch scrape without key should be 412, got %d", code)
	}
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{
		"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30,
		"scrape_api_key": "secret-tmdb-key", "scrape_proxy": "http://127.0.0.1:1",
	}, nil); code != 200 {
		t.Fatalf("put config = %d", code)
	}
	const libID = "batchlib"
	if err := e.app.st.Update(func(c *store.Config) error {
		c.Libraries = append(c.Libraries, store.Library{ID: libID, Name: "batch", LocalSubdir: "batch"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// 参数校验
	if code, _, _ := e.do("POST", "/api/scrape/folders", map[string]any{"items": []map[string]any{}}, nil); code != 400 {
		t.Fatalf("batch scrape with empty items should be 400, got %d", code)
	}
	if code, _, _ := e.do("POST", "/api/scrape/folders", map[string]any{"items": []map[string]any{{"library_id": "no-such", "sub_name": "心诉"}}}, nil); code != 404 {
		t.Fatalf("batch scrape unknown lib should be 404, got %d", code)
	}
	for _, sub := range []string{"心诉", "隐谜之事"} {
		dir := filepath.Join(e.app.st.StrmDir(), "batch", sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, sub+".S01E01.strm"), []byte("http://x/1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 任一目录未生成 STRM 时整体拒绝，不启动半截任务
	code, res, _ := e.do("POST", "/api/scrape/folders", map[string]any{"items": []map[string]any{
		{"library_id": libID, "sub_name": "心诉"},
		{"library_id": libID, "sub_name": "没有生成"},
	}}, nil)
	if code != 400 || !strings.Contains(res["error"].(string), "还没有生成 STRM") {
		t.Fatalf("batch with missing strm should be 400, got %d %v", code, res)
	}
	if e.app.scraping.Load() {
		t.Fatalf("rejected batch should not start scraping")
	}
	// 正常批量：重复项去重，只启动两个目录
	code, res, _ = e.do("POST", "/api/scrape/folders", map[string]any{"items": []map[string]any{
		{"library_id": libID, "sub_name": "心诉"},
		{"library_id": libID, "sub_name": "隐谜之事"},
		{"library_id": libID, "sub_name": "/心诉/"},
	}}, nil)
	if code != 200 || res["started"] != true || res["count"] != float64(2) {
		t.Fatalf("batch scrape = %d %v", code, res)
	}
	deadline := time.Now().Add(8 * time.Second)
	for e.app.scraping.Load() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if e.app.scraping.Load() {
		t.Fatalf("batch scrape did not finish in time")
	}
	for _, key := range []string{"batch/心诉", "batch/隐谜之事"} {
		if _, ok := e.app.st.GetScrape(key); !ok {
			t.Fatalf("batch scrape should persist record %s", key)
		}
	}
	// 任务锁被占用时返回 409
	e.app.scrapeMu.Lock()
	code, _, _ = e.do("POST", "/api/scrape/folders", map[string]any{"items": []map[string]any{{"library_id": libID, "sub_name": "心诉"}}}, nil)
	e.app.scrapeMu.Unlock()
	if code != http.StatusConflict {
		t.Fatalf("batch scrape while task lock held should be 409, got %d", code)
	}
}

func TestClearPlaysAndRenameHistory(t *testing.T) {
	e := newTestEnv(t)
	e.app.st.AddPlay(store.PlayRecord{Fid: "f1", Name: "第1集.mkv", Mode: "proxy", At: 100, Status: 206})
	e.app.st.AddPlay(store.PlayRecord{Fid: "f2", Name: "第2集.mkv", Mode: "proxy", At: 200, Status: 206})
	if err := e.app.st.AddRenameBatch(store.RenameBatch{ID: "b1", At: 100, Series: "某剧", Items: []store.RenameItem{{Fid: "a", OldName: "1", NewName: "E01", OK: true}}}); err != nil {
		t.Fatal(err)
	}
	if err := e.app.st.AddRenameBatch(store.RenameBatch{ID: "b2", At: 200, Series: "某剧2"}); err != nil {
		t.Fatal(err)
	}
	code, res, _ := e.do("POST", "/api/plays/clear", map[string]any{}, nil)
	if code != 200 || res["ok"] != true || res["cleared"] != float64(2) {
		t.Fatalf("clear plays = %d %v", code, res)
	}
	if got := e.app.st.Plays(); len(got) != 0 {
		t.Fatalf("plays should be empty, got %v", got)
	}
	code, res, _ = e.do("POST", "/api/rename/history/clear", map[string]any{}, nil)
	if code != 200 || res["ok"] != true || res["cleared"] != float64(2) {
		t.Fatalf("clear renames = %d %v", code, res)
	}
	if got := e.app.st.Renames(); len(got) != 0 {
		t.Fatalf("renames should be empty, got %v", got)
	}
	// 再清一次返回 0
	if code, res, _ = e.do("POST", "/api/plays/clear", map[string]any{}, nil); code != 200 || res["cleared"] != float64(0) {
		t.Fatalf("clear empty plays = %d %v", code, res)
	}
	if code, res, _ = e.do("POST", "/api/rename/history/clear", map[string]any{}, nil); code != 200 || res["cleared"] != float64(0) {
		t.Fatalf("clear empty renames = %d %v", code, res)
	}
}

func TestConfigPartialUpdate(t *testing.T) {
	e := newTestEnv(t)
	// 先保存基础地址与 302 直连
	if code, res, _ := e.do("PUT", "/api/config", map[string]any{
		"public_base_url": "http://192.168.6.4:28090/", "play_mode": "redirect", "scan_interval_min": 15,
	}, nil); code != 200 || res["public_base_url"] != "http://192.168.6.4:28090" || res["play_mode"] != "redirect" {
		t.Fatalf("save base config = %d %v", code, res)
	}
	// 只保存自动刮削字段：未提交的字段保持不变，不会被重置
	code, res, _ := e.do("PUT", "/api/config", map[string]any{
		"scrape_enabled": true, "scrape_proxy": "http://127.0.0.1:7890",
	}, nil)
	if code != 200 || res["public_base_url"] != "http://192.168.6.4:28090" || res["play_mode"] != "redirect" ||
		res["scan_interval_min"] != float64(15) || res["scrape_enabled"] != true {
		t.Fatalf("partial update should keep other fields: %d %v", code, res)
	}
	// 只清除 Key 也不影响其它字段
	if code, res, _ = e.do("PUT", "/api/config", map[string]any{"scrape_clear_key": true}, nil); code != 200 ||
		res["public_base_url"] != "http://192.168.6.4:28090" || res["scrape_proxy"] != "http://127.0.0.1:7890" {
		t.Fatalf("clear key should keep other fields: %d %v", code, res)
	}
	// 显式传空的基础地址仍然允许清空
	if code, res, _ = e.do("PUT", "/api/config", map[string]any{"public_base_url": ""}, nil); code != 200 || res["public_base_url"] != "" {
		t.Fatalf("explicit empty base url = %d %v", code, res)
	}
	// 非法播放方式仍会被拒绝
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{"play_mode": "bad"}, nil); code != 400 {
		t.Fatalf("invalid play mode should be 400, got %d", code)
	}
}

func TestJellyfinNotifyConfigAndBatchScrapeOnce(t *testing.T) {
	e := newTestEnv(t)

	// 未填地址/Key 时不能开启通知
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{"jellyfin_notify": true}, nil); code != 400 {
		t.Fatalf("notify without url/key should be 400, got %d", code)
	}
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{"jellyfin_url": "not a url"}, nil); code != 400 {
		t.Fatalf("invalid jellyfin url should be 400, got %d", code)
	}

	var mu sync.Mutex
	refreshes := 0
	var gotMethod, gotPath, gotToken string
	jf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		refreshes++
		gotMethod, gotPath, gotToken = r.Method, r.URL.Path, r.Header.Get("X-Emby-Token")
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer jf.Close()

	// 保存 Jellyfin 地址 + Key + 开关；响应不回传 Key 明文
	code, cfg, _ := e.do("PUT", "/api/config", map[string]any{
		"public_base_url": e.baseURL, "play_mode": "proxy", "scan_interval_min": 30,
		"scrape_api_key": "secret-tmdb-key", "scrape_proxy": "http://127.0.0.1:1",
		"jellyfin_url": jf.URL + "/", "jellyfin_api_key": "secret-jf-key", "jellyfin_notify": true,
	}, nil)
	if code != 200 || cfg["jellyfin_url"] != jf.URL || cfg["jellyfin_key_set"] != true || cfg["jellyfin_notify"] != true {
		t.Fatalf("put jellyfin config = %d %v", code, cfg)
	}
	for k, v := range cfg {
		if s, ok := v.(string); ok && strings.Contains(s, "secret-jf-key") {
			t.Fatalf("config response leaks jellyfin key in %s", k)
		}
	}
	// 空 Key 保持原值
	if code, cfg, _ = e.do("PUT", "/api/config", map[string]any{"jellyfin_api_key": ""}, nil); code != 200 || cfg["jellyfin_key_set"] != true {
		t.Fatalf("empty jellyfin key should keep saved key: %d %v", code, cfg)
	}

	const libID = "jflib"
	if err := e.app.st.Update(func(c *store.Config) error {
		c.Libraries = append(c.Libraries, store.Library{ID: libID, Name: "jf", LocalSubdir: "jf"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"剧A", "剧B"} {
		dir := filepath.Join(e.app.st.StrmDir(), "jf", sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, sub+".S01E01.strm"), []byte("http://x/1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 批量刮削两个目录：全部结束后只通知 Jellyfin 一次
	code, res, _ := e.do("POST", "/api/scrape/folders", map[string]any{"items": []map[string]any{
		{"library_id": libID, "sub_name": "剧A"},
		{"library_id": libID, "sub_name": "剧B"},
	}}, nil)
	if code != 200 || res["started"] != true {
		t.Fatalf("batch scrape = %d %v", code, res)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := refreshes
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	// 等一小段时间确认不会重复通知
	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	n, method, path, token := refreshes, gotMethod, gotPath, gotToken
	mu.Unlock()
	if n != 1 {
		t.Fatalf("batch scrape should notify jellyfin exactly once after all jobs, got %d", n)
	}
	if method != http.MethodPost || path != "/Library/Refresh" || token != "secret-jf-key" {
		t.Fatalf("jellyfin request = %s %s token=%q", method, path, token)
	}

	// 关闭开关后不再通知
	if code, _, _ := e.do("PUT", "/api/config", map[string]any{"jellyfin_notify": false}, nil); code != 200 {
		t.Fatalf("disable notify = %d", code)
	}
	code, res, _ = e.do("POST", "/api/scrape/folder", map[string]any{"library_id": libID, "sub_name": "剧A"}, nil)
	if code != 200 || res["started"] != true {
		t.Fatalf("single folder scrape = %d %v", code, res)
	}
	waitFor(t, 8*time.Second, func() bool { return !e.app.scraping.Load() })
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	n = refreshes
	mu.Unlock()
	if n != 1 {
		t.Fatalf("notify disabled should not call jellyfin again, got %d", n)
	}
}

// TestProxyParallelChunks 并行分块（QSTRM_STREAM_PARALLEL>1）必须按位置顺序拼出完整响应，
// 且不越界、不重复（每块各自夹在自己的 [pos, pos+size-1] 内）。
func TestProxyParallelChunks(t *testing.T) {
	oldChunk := streamChunkSize
	oldPar := streamParallel
	streamChunkSize = 6 // mock 文件 20 字节
	streamParallel = 2
	defer func() { streamChunkSize = oldChunk; streamParallel = oldPar }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	url := e.app.streamURL(e.baseURL, "f1", "并行分块.S01E01.mp4")
	code, body := doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=0-")
	if code != http.StatusPartialContent || body != "0123456789abcdefghij" {
		t.Fatalf("parallel chunks: code=%d body=%q", code, body)
	}
	// 中段 Range 也应完整
	code, body = doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=6-17")
	if code != http.StatusPartialContent || body != "6789abcdefgh" {
		t.Fatalf("parallel mid range: code=%d body=%q", code, body)
	}
}

// TestShouldLogChunk 分块日志降噪：只有「慢连接被主动中断」「整块无进展」「整块均速低于阈值」
// 的块才写日志，正常块静默；QSTRM_STREAM_LOG_ALL=1 时恢复全部打印。
func TestShouldLogChunk(t *testing.T) {
	oldSpeed, oldAll := chunkSlowLogSpeed, chunkLogAll
	defer func() { chunkSlowLogSpeed, chunkLogAll = oldSpeed, oldAll }()

	chunkLogAll = false
	chunkSlowLogSpeed = 800 << 10
	if !shouldLogChunk(1<<20, time.Second, true) {
		t.Fatal("慢连接中断的块必须打印")
	}
	if shouldLogChunk(4<<20, time.Second, false) {
		t.Fatal("正常块不应打印")
	}
	if !shouldLogChunk(500<<10, time.Second, false) {
		t.Fatal("整块均速低于阈值的块应打印")
	}
	if !shouldLogChunk(0, time.Second, false) {
		t.Fatal("整块毫无进展应打印")
	}

	chunkSlowLogSpeed = 0 // 关闭速度判定：只剩中断/无进展才打印
	if shouldLogChunk(100<<10, time.Second, false) {
		t.Fatal("关闭速度判定后不应再因速度打印")
	}

	chunkLogAll = true
	if !shouldLogChunk(4<<20, time.Second, false) {
		t.Fatal("QSTRM_STREAM_LOG_ALL=1 时应全部打印")
	}
}

// TestParseRetryAfterAndDelay 验证 Retry-After 头解析（秒数 / HTTP 时间 / 非法 / 过期）
// 与退避时长计算（有 Retry-After 优先采用并封顶，否则退回默认指数退避）。
func TestParseRetryAfterAndDelay(t *testing.T) {
	if d := parseRetryAfter("3"); d != 3*time.Second {
		t.Fatalf("parseRetryAfter(3) = %v", d)
	}
	if d := parseRetryAfter(" 2 "); d != 2*time.Second {
		t.Fatalf("parseRetryAfter( 2 ) = %v", d)
	}
	for _, bad := range []string{"", "0", "-5", "abc", "1.5", "Mon, 02 Jan 2006 15:04:05 GMT"} {
		if d := parseRetryAfter(bad); d != 0 {
			t.Fatalf("parseRetryAfter(%q) = %v, want 0", bad, d)
		}
	}
	future := time.Now().Add(5 * time.Second).UTC().Format(http.TimeFormat)
	if d := parseRetryAfter(future); d < 3*time.Second || d > 6*time.Second {
		t.Fatalf("parseRetryAfter(future date) = %v", d)
	}
	oldMax := chunkRetryAfterMax
	chunkRetryAfterMax = 30 * time.Second
	defer func() { chunkRetryAfterMax = oldMax }()
	if d := retryDelayFor(2, 0); d != 400*time.Millisecond {
		t.Fatalf("default delay = %v, want 400ms", d)
	}
	if d := retryDelayFor(2, 5*time.Second); d != 5*time.Second {
		t.Fatalf("hint delay = %v, want 5s", d)
	}
	if d := retryDelayFor(2, time.Hour); d != 30*time.Second {
		t.Fatalf("capped delay = %v, want 30s", d)
	}
}

// TestProxyHonorsRetryAfter 验证上游返回 429 + Retry-After: 1 时，代理会等待至少 1 秒再重试，
// 最终仍交付完整内容。
func TestProxyHonorsRetryAfter(t *testing.T) {
	oldChunk := streamChunkSize
	streamChunkSize = 6 // mock 文件 20 字节
	defer func() { streamChunkSize = oldChunk }()
	e := newTestEnv(t)
	if code, _, _ := e.do("POST", "/api/account/cookie", map[string]any{"cookie": "__pus=good"}, nil); code != 200 {
		t.Fatalf("save cookie failed: %d", code)
	}
	var mu sync.Mutex
	calls := map[string]int{}
	e.mock.mu.Lock()
	e.mock.cdnHook = func(w http.ResponseWriter, r *http.Request, a, b int) bool {
		key := itoa(a) + "-" + itoa(b)
		mu.Lock()
		calls[key]++
		n := calls[key]
		mu.Unlock()
		if a == 6 && b == 11 && n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return true
		}
		return false
	}
	e.mock.mu.Unlock()

	url := e.app.streamURL(e.baseURL, "f1", "限流重试.S01E01.mp4")
	start := time.Now()
	code, body := doPlayRequest(t, e, url, "okhttp/5.3.2", "bytes=0-")
	elapsed := time.Since(start)
	if code != http.StatusPartialContent || body != "0123456789abcdefghij" {
		t.Fatalf("code=%d body=%q", code, body)
	}
	if elapsed < 900*time.Millisecond {
		t.Fatalf("Retry-After: 1 未被遵守，耗时仅 %v", elapsed)
	}
	mu.Lock()
	n := calls["6-11"]
	mu.Unlock()
	if n != 2 {
		t.Fatalf("chunk 6-11 attempts = %d, want 2", n)
	}
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", d)
}
