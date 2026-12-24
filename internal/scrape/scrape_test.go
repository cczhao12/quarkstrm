package scrape

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cczhao12/quarkstrm/internal/store"
)

func fakeTMDB(t *testing.T) (*httptest.Server, *TMDB) {
	t.Helper()
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	img := func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("IMG:" + r.URL.Path))
	}
	mux.HandleFunc("/t/p/original/", img)
	mux.HandleFunc("/3/search/tv", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		switch q {
		case "疾风劲草":
			writeJSON(w, map[string]any{"results": []map[string]any{
				{"id": 300451, "name": "疾风劲草", "original_name": "Clandestine Mission", "first_air_date": "2026-12-04"},
			}})
		case "歧义剧":
			writeJSON(w, map[string]any{"results": []map[string]any{
				{"id": 1, "name": "歧义剧", "first_air_date": "2020-01-01"},
				{"id": 2, "name": "歧义剧", "first_air_date": "2022-01-01"},
			}})
		default:
			writeJSON(w, map[string]any{"results": []any{}})
		}
	})
	mux.HandleFunc("/3/tv/300451", func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("language")
		name, overview := "疾风劲草", "剧情简介"
		if lang == "en-US" {
			name, overview = "Clandestine Mission", "English overview"
		}
		writeJSON(w, map[string]any{
			"id": 300451, "name": name, "original_name": "Clandestine Mission",
			"overview": overview, "tagline": "", "vote_average": 6.78, "vote_count": 4,
			"first_air_date": "2026-12-04", "status": "Ended",
			"poster_path": "/poster.jpg", "backdrop_path": "/backdrop.jpg",
			"episode_run_time":     []int{42},
			"genres":               []map[string]any{{"name": "剧情"}},
			"networks":             []map[string]any{{"name": "Youku"}},
			"production_companies": []map[string]any{{"name": "Laoyou Pictures"}},
			"origin_country":       []string{"CN"},
			"seasons": []map[string]any{
				{"season_number": 1, "name": "第 1 季", "overview": "第一季简介", "poster_path": "/season1.jpg", "episode_count": 2},
			},
			"external_ids": map[string]any{"imdb_id": "tt46080257", "tvdb_id": 486044},
			"aggregate_credits": map[string]any{
				"cast": []map[string]any{
					{"id": 1353688, "name": "郭京飞", "profile_path": "/g.jpg", "roles": []map[string]any{{"character": "Yuan Jun"}}},
				},
				"crew": []map[string]any{{"id": 1399721, "name": "郑晓龙", "job": "Director", "profile_path": "/director.jpg"}},
			},
			"credits":         map[string]any{"cast": []any{}, "crew": []any{}},
			"content_ratings": map[string]any{"results": []map[string]any{{"iso_3166_1": "US", "rating": "TV-14"}}},
			"images":          map[string]any{"logos": []map[string]any{{"file_path": "/logo_en.png", "iso_639_1": "en"}, {"file_path": "/logo_zh.png", "iso_639_1": "zh"}}},
			"keywords":        map[string]any{"results": []map[string]any{{"name": "悬疑"}}},
			"videos": map[string]any{"results": []map[string]any{
				{"key": "teaser1", "site": "YouTube", "type": "Teaser", "official": false},
				{"key": "trailer1", "site": "YouTube", "type": "Trailer", "official": true},
			}},
		})
	})
	mux.HandleFunc("/3/tv/300451/season/1", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("language") == "en-US" {
			writeJSON(w, map[string]any{
				"season_number": 1, "name": "Season 1",
				"episodes": []map[string]any{
					{"id": 6522796, "episode_number": 1, "name": "Episode 1", "overview": "English episode 1 overview"},
					{"id": 6522797, "episode_number": 2, "name": "Episode 2", "overview": "English episode 2 overview"},
				},
			})
			return
		}
		writeJSON(w, map[string]any{
			"season_number": 1, "name": "第 1 季", "poster_path": "/season1.jpg",
			"episodes": []map[string]any{
				{"id": 6522796, "episode_number": 1, "season_number": 1, "name": "第一集", "overview": "第一集简介", "air_date": "2026-12-04", "still_path": "/e1.jpg", "runtime": 42, "vote_average": 8.26, "vote_count": 12, "crew": []map[string]any{{"id": 1399721, "name": "郑晓龙", "job": "Director"}}},
				{"id": 6522797, "episode_number": 2, "season_number": 1, "name": "", "overview": "", "air_date": "2026-12-05", "still_path": "/e2.jpg", "runtime": 43},
			},
		})
	})
	mux.HandleFunc("/3/search/movie", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		switch q {
		case "奥德赛":
			writeJSON(w, map[string]any{"results": []map[string]any{
				{"id": 1368337, "title": "奥德赛", "original_title": "The Odyssey", "release_date": "2026-07-15", "popularity": 100},
				{"id": 999001, "title": "奥德赛", "release_date": "2016-01-01"},
				{"id": 999002, "title": "奥德赛", "release_date": "2004-01-01"},
			}})
		case "流浪地球":
			writeJSON(w, map[string]any{"results": []map[string]any{
				{"id": 535167, "title": "流浪地球", "release_date": "2019-02-05"},
			}})
		default:
			writeJSON(w, map[string]any{"results": []any{}})
		}
	})
	mux.HandleFunc("/3/movie/535167", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"id": 535167, "title": "流浪地球", "original_title": "流浪地球",
			"overview": "太阳即将毁灭", "runtime": 125, "release_date": "2019-02-05",
			"vote_average": 6.9, "vote_count": 100, "poster_path": "/p.jpg", "backdrop_path": "/b.jpg",
		})
	})
	mux.HandleFunc("/3/movie/1368337", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"id": 1368337, "title": "奥德赛", "original_title": "The Odyssey",
			"overview": "归乡之旅", "tagline": "违抗神明", "runtime": 173,
			"release_date": "2026-07-15", "vote_average": 8.046, "vote_count": 6263,
			"poster_path": "/mposter.jpg", "backdrop_path": "/mbackdrop.jpg",
			"imdb_id":              "tt33764258",
			"genres":               []map[string]any{{"name": "冒险"}},
			"production_companies": []map[string]any{{"name": "Universal Pictures"}},
			"origin_country":       []string{"GB", "US"},
			"credits": map[string]any{
				"cast": []map[string]any{
					{"id": 1892, "name": "马特·达蒙", "character": "Odysseus", "profile_path": "/matt.jpg"},
					{"id": 1813, "name": "安妮·海瑟薇", "character": "Penelope"},
				},
				"crew": []map[string]any{
					{"id": 525, "name": "克里斯托弗·诺兰", "job": "Director", "department": "Directing"},
					{"id": 525, "name": "克里斯托弗·诺兰", "job": "Writer", "department": "Writing"},
					{"id": 9812, "name": "荷马", "job": "Writer", "department": "Writing"},
				},
			},
			"keywords":      map[string]any{"keywords": []map[string]any{{"name": "ship"}, {"name": "trojan war"}}},
			"release_dates": map[string]any{"results": []map[string]any{{"iso_3166_1": "US", "release_dates": []map[string]any{{"certification": "R", "type": 3}}}}},
			"images":        map[string]any{"logos": []map[string]any{{"file_path": "/mlogo.png", "iso_639_1": "zh"}}},
			"external_ids":  map[string]any{"imdb_id": "tt33764258"},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	tmdb, err := NewTMDB("test-key", "")
	if err != nil {
		t.Fatal(err)
	}
	tmdb.SetEndpoints(srv.URL+"/3", srv.URL+"/t/p/original")
	return srv, tmdb
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return string(b)
}

func newTestEngine(t *testing.T) (*Engine, *store.Store, string) {
	t.Helper()
	_, tmdb := fakeTMDB(t)
	strmRoot := t.TempDir()
	dataDir := t.TempDir()
	st, err := store.Open(dataDir, strmRoot)
	if err != nil {
		t.Fatal(err)
	}
	return NewEngine(tmdb, strmRoot, st), st, strmRoot
}

func TestDiscoverSeasonSubfolders(t *testing.T) {
	eng, _, root := newTestEngine(t)
	_ = eng
	writeFile(t, filepath.Join(root, "TV", "某剧", "Season 1", "某剧.S01E01.strm"), "http://x/1\n")
	writeFile(t, filepath.Join(root, "TV", "某剧", "Season 2", "某剧.S02E01.strm"), "http://x/2\n")
	cands := Discover(root, store.Library{LocalSubdir: "TV"})
	if len(cands) != 1 {
		t.Fatalf("期望 1 个剧集条目，实际 %d: %+v", len(cands), cands)
	}
	c := cands[0]
	if c.Kind != KindTV || c.Key != "TV/某剧" || c.Query != "某剧" {
		t.Fatalf("剧集条目识别异常: %+v", c)
	}
	if len(c.Episodes) != 2 || c.Episodes[0].Season != 1 || c.Episodes[1].Season != 2 {
		t.Fatalf("分季集数识别异常: %+v", c.Episodes)
	}
}

func TestScrapeTVOnlyFillMissing(t *testing.T) {
	eng, st, root := newTestEngine(t)
	dir := filepath.Join(root, "TV", "疾风劲草")
	writeFile(t, filepath.Join(dir, "疾风劲草.S01E01.strm"), "http://x/1\n")
	writeFile(t, filepath.Join(dir, "疾风劲草.S01E02.strm"), "http://x/2\n")
	// 已存在的自定义海报不得被覆盖
	writeFile(t, filepath.Join(dir, "poster.jpg"), "USER-POSTER")

	lib := store.Library{LocalSubdir: "TV"}
	recs := eng.RunAll(context.Background(), []store.Library{lib}, "", false)
	if len(recs) != 1 {
		t.Fatalf("期望 1 条记录，实际 %d", len(recs))
	}
	rec := recs[0]
	if rec.Status != StatusOK || rec.MatchedID != 300451 || rec.Title != "疾风劲草" || rec.Kind != KindTV {
		t.Fatalf("刮削结果异常: %+v", rec)
	}
	if got := readFile(t, filepath.Join(dir, "poster.jpg")); got != "USER-POSTER" {
		t.Fatalf("已有 poster.jpg 被覆盖: %q", got)
	}
	for _, f := range rec.Files {
		if strings.HasSuffix(f, "/poster.jpg") {
			t.Fatalf("已有 poster.jpg 不应被记入生成文件: %v", rec.Files)
		}
	}
	tvNFO := readFile(t, filepath.Join(dir, "tvshow.nfo"))
	for _, want := range []string{
		"<tvshow>", "<title>疾风劲草</title>", "<originaltitle>Clandestine Mission</originaltitle>",
		"<value>6.8</value>", "<votes>4</votes>", `name="themoviedb"`,
		"<tmdbid>300451</tmdbid>", "<id>486044</id>", "<imdbid>tt46080257</imdbid>",
		`<uniqueid default="true" type="tvdb">486044</uniqueid>`,
		"<name>郭京飞</name>", "<role>Yuan Jun</role>", `<director tmdbid="1399721">郑晓龙</director>`,
		"https://image.tmdb.org/t/p/original/logo_zh.png",
		`<thumb aspect="poster" season="1" type="season">https://image.tmdb.org/t/p/original/season1.jpg</thumb>`,
		"<country>中国</country>", "<studio>Youku</studio>", "<genre>剧情</genre>",
		"<episodeguide>", "<english_title>Clandestine Mission</english_title>",
		"<trailer>https://www.youtube.com/watch?v=trailer1</trailer>",
		`<role subrole="Director">DIRECTOR</role>`, "https://image.tmdb.org/t/p/h632/director.jpg",
		"https://www.themoviedb.org/person/1399721",
	} {
		if !strings.Contains(tvNFO, want) {
			t.Errorf("tvshow.nfo 缺少 %q\n%s", want, tvNFO)
		}
	}
	if strings.Contains(tvNFO, "logo_en.png") {
		t.Errorf("应优先选择中文 clearlogo")
	}
	ep1 := readFile(t, filepath.Join(dir, "疾风劲草.S01E01.nfo"))
	for _, want := range []string{
		"<episodedetails>", "<title>第一集</title>", "<showtitle>疾风劲草</showtitle>",
		"<season>1</season>", "<episode>1</episode>", "https://image.tmdb.org/t/p/original/e1.jpg",
		`<uniqueid default="true" type="tmdb">6522796</uniqueid>`, "<id>6522796</id>", "郑晓龙",
		"<english_title>Episode 1</english_title>", `<role subrole="Director">DIRECTOR</role>`,
		`<rating default="true" max="10" name="themoviedb">`, "<value>8.3</value>", "<votes>12</votes>",
		"<plot>第一集简介</plot>",
	} {
		if !strings.Contains(ep1, want) {
			t.Errorf("单集 NFO 缺少 %q\n%s", want, ep1)
		}
	}
	// 单集演员/导演只来自分集自身数据：E1 有分集导演郑晓龙但不写剧集级主演郭京飞；E2 分集无导演则不写导演与演员
	if strings.Contains(ep1, "<actor>") || strings.Contains(ep1, "<name>郭京飞</name>") {
		t.Errorf("单集 NFO 不应写入剧集级泛化主演:\n%s", ep1)
	}
	if strings.Contains(ep1, "<originaltitle>") {
		t.Errorf("单集 NFO 不应输出与 title 重复的 originaltitle:\n%s", ep1)
	}
	// zh-CN 分集标题/简介为空时用 en-US 回退
	ep2 := readFile(t, filepath.Join(dir, "疾风劲草.S01E02.nfo"))
	for _, want := range []string{"<title>Episode 2</title>", "<plot>English episode 2 overview</plot>"} {
		if !strings.Contains(ep2, want) {
			t.Errorf("zh-CN 为空时应用 en-US 回退，缺少 %q\n%s", want, ep2)
		}
	}
	if strings.Contains(ep2, "<director") || strings.Contains(ep2, "<actor>") {
		t.Errorf("分集无导演/演员数据时不应回退写剧集级人员:\n%s", ep2)
	}
	for _, f := range []string{"backdrop.jpg", "clearlogo.png", "season01-poster.jpg", "疾风劲草.S01E01.jpg", "疾风劲草.S01E02.jpg"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("缺少文件 %s: %v", f, err)
		}
	}
	if got := readFile(t, filepath.Join(dir, "backdrop.jpg")); got != "IMG:/t/p/original/backdrop.jpg" {
		t.Errorf("backdrop.jpg 内容异常: %q", got)
	}

	// 第二次运行：全部已存在，不重复写入、不覆盖
	recs2 := eng.RunAll(context.Background(), []store.Library{lib}, "", false)
	if len(recs2) != 1 || recs2[0].Status != StatusOK {
		t.Fatalf("第二次结果异常: %+v", recs2)
	}
	if len(recs2[0].Files) != len(rec.Files) {
		t.Errorf("第二次运行不应重复累积生成文件: %d vs %d", len(recs2[0].Files), len(rec.Files))
	}
	saved, ok := st.GetScrape("TV/疾风劲草")
	if !ok || len(saved.Files) == 0 {
		t.Fatalf("记录未持久化: %+v", saved)
	}
}

func TestScrapeUpgradesOwnOldNFOButKeepsTMM(t *testing.T) {
	eng, _, root := newTestEngine(t)
	dir := filepath.Join(root, "TV", "疾风劲草")
	writeFile(t, filepath.Join(dir, "疾风劲草.S01E01.strm"), "http://x/1\n")
	// 本程序 v0.1.20 的旧格式 NFO：应原地升级
	writeFile(t, filepath.Join(dir, "tvshow.nfo"), "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!--generated by QuarkStrm-->\n<tvshow><title>OLD</title></tvshow>\n")
	// TMM 生成的单集 NFO：不得覆盖
	tmm := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!--created by tinyMediaManager-->\n<episodedetails><title>TMM-KEEP</title></episodedetails>\n"
	writeFile(t, filepath.Join(dir, "疾风劲草.S01E01.nfo"), tmm)

	recs := eng.RunAll(context.Background(), []store.Library{{LocalSubdir: "TV"}}, "", false)
	if len(recs) != 1 || recs[0].Status != StatusOK {
		t.Fatalf("刮削结果异常: %+v", recs)
	}
	tvNFO := readFile(t, filepath.Join(dir, "tvshow.nfo"))
	if !strings.Contains(tvNFO, nfoFormatMarker) || !strings.Contains(tvNFO, "<title>疾风劲草</title>") {
		t.Fatalf("旧格式 tvshow.nfo 未被升级:\n%s", tvNFO)
	}
	if got := readFile(t, filepath.Join(dir, "疾风劲草.S01E01.nfo")); got != tmm {
		t.Fatalf("TMM 生成的分集 NFO 被覆盖:\n%s", got)
	}
	hasTV, hasEp := false, false
	for _, f := range recs[0].Files {
		if strings.HasSuffix(f, "/tvshow.nfo") {
			hasTV = true
		}
		if strings.HasSuffix(f, "/疾风劲草.S01E01.nfo") {
			hasEp = true
		}
	}
	if !hasTV {
		t.Errorf("升级后的 tvshow.nfo 应记入生成文件: %v", recs[0].Files)
	}
	if hasEp {
		t.Errorf("TMM 的 NFO 不应记入生成文件: %v", recs[0].Files)
	}
}

func TestScrapeTVAmbiguousNeedsManualID(t *testing.T) {
	eng, st, root := newTestEngine(t)
	dir := filepath.Join(root, "TV", "歧义剧")
	writeFile(t, filepath.Join(dir, "歧义剧.S01E01.strm"), "http://x/1\n")
	recs := eng.RunAll(context.Background(), []store.Library{{LocalSubdir: "TV"}}, "", false)
	if len(recs) != 1 || recs[0].Status != StatusAmbiguous || recs[0].MatchedID != 0 {
		t.Fatalf("同名多候选应标记 ambiguous: %+v", recs)
	}
	if _, err := os.Stat(filepath.Join(dir, "tvshow.nfo")); err == nil {
		t.Fatalf("ambiguous 时不应写入 NFO")
	}
	// 指定 ID 后强制重刮（指向一个不存在的 ID → error，不 panic）
	rec := recs[0]
	rec.ManualID = 1
	_ = st.PutScrape(rec)
	recs2 := eng.RunAll(context.Background(), []store.Library{{LocalSubdir: "TV"}}, "", true)
	if len(recs2) != 1 || recs2[0].Status != StatusError || recs2[0].ManualID != 1 {
		t.Fatalf("无效 TMDB ID 应报错并保留 ManualID: %+v", recs2)
	}
}

func TestScrapeMovieAmbiguousOverrideCleanup(t *testing.T) {
	eng, st, root := newTestEngine(t)
	dir := filepath.Join(root, "Movies", "奥德赛")
	writeFile(t, filepath.Join(dir, "Odyssey.4k.strm"), "http://x/a\n")
	writeFile(t, filepath.Join(dir, "增亮 增饱和度 2026.2160p.iMAX.strm"), "http://x/b\n")
	lib := store.Library{LocalSubdir: "Movies"}

	recs := eng.RunAll(context.Background(), []store.Library{lib}, "", false)
	if len(recs) != 1 || recs[0].Status != StatusAmbiguous {
		t.Fatalf("奥德赛同名多候选应判为 ambiguous: %+v", recs)
	}
	if _, err := os.Stat(filepath.Join(dir, "Odyssey.4k.nfo")); err == nil {
		t.Fatalf("ambiguous 时不应生成电影 NFO")
	}

	// 人工指定 TMDB 1368337 后重刮
	rec := recs[0]
	rec.ManualID = 1368337
	if err := st.PutScrape(rec); err != nil {
		t.Fatal(err)
	}
	recs2 := eng.RunAll(context.Background(), []store.Library{lib}, "", true)
	if len(recs2) != 1 {
		t.Fatalf("期望 1 条记录，实际 %d", len(recs2))
	}
	// 多版本跳过只是目录识别阶段的提醒（记入 Message），不算本阶段写入失败，状态仍为完成
	r := recs2[0]
	if r.Status != StatusOK || r.MatchedID != 1368337 || r.Title != "奥德赛" {
		t.Fatalf("指定 ID 后刮削结果异常: %+v", r)
	}
	if !strings.Contains(r.Message, "仅刮削") {
		t.Errorf("多版本目录应提示只刮削第一个: %q", r.Message)
	}
	movieNFO := readFile(t, filepath.Join(dir, "Odyssey.4k.nfo"))
	for _, want := range []string{
		"<movie>", "<title>奥德赛</title>", "<originaltitle>The Odyssey</originaltitle>",
		"<value>8.0</value>", "<votes>6263</votes>", `name="themoviedb"`,
		"<tmdbid>1368337</tmdbid>", "<id>tt33764258</id>", "<imdbid>tt33764258</imdbid>",
		`<uniqueid default="true" type="imdb">tt33764258</uniqueid>`,
		"<country>英国</country>", "<country>美国</country>", "<studio>Universal Pictures</studio>",
		"<name>马特·达蒙</name>", "<role>Odysseus</role>", `<director tmdbid="525">克里斯托弗·诺兰</director>`,
		`<credits tmdbid="9812">荷马</credits>`, "<tag>trojan war</tag>", "<mpaa>R</mpaa>",
		"https://image.tmdb.org/t/p/original/mlogo.png",
	} {
		if !strings.Contains(movieNFO, want) {
			t.Errorf("电影 NFO 缺少 %q\n%s", want, movieNFO)
		}
	}
	for _, f := range []string{"Odyssey.4k-poster.jpg", "Odyssey.4k-fanart.jpg", "Odyssey.4k-clearlogo.png"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("缺少文件 %s: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "增亮 增饱和度 2026.2160p.iMAX.nfo")); err == nil {
		t.Errorf("多版本目录中的第二个版本不应被刮削")
	}

	// 手工放入的文件不属于本程序，清理时必须保留
	writeFile(t, filepath.Join(dir, "user-extra.jpg"), "KEEP")

	n, err := eng.CleanupKey("Movies/奥德赛")
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Errorf("期望清理 4 个本程序生成的文件，实际 %d", n)
	}
	for _, f := range []string{"Odyssey.4k.nfo", "Odyssey.4k-poster.jpg", "Odyssey.4k-fanart.jpg", "Odyssey.4k-clearlogo.png"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("清理后仍存在 %s", f)
		}
	}
	for _, f := range []string{"Odyssey.4k.strm", "user-extra.jpg"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("不应删除 %s: %v", f, err)
		}
	}
	if _, ok := st.GetScrape("Movies/奥德赛"); ok {
		t.Errorf("清理后记录应被删除")
	}
	if _, err := os.Stat(filepath.Join(dir, "Odyssey.4k.strm")); err != nil {
		t.Errorf("STRM 文件不应被清理删除")
	}
}

func TestScrapeRootLevelMovies(t *testing.T) {
	eng, _, root := newTestEngine(t)
	writeFile(t, filepath.Join(root, "Movies", "流浪地球.strm"), "http://x/a\n")
	writeFile(t, filepath.Join(root, "Movies", "未知影片 (2020).strm"), "http://x/b\n")
	recs := eng.RunAll(context.Background(), []store.Library{{LocalSubdir: "Movies"}}, "", false)
	if len(recs) != 2 {
		t.Fatalf("媒体库根目录散装电影应各自识别，实际 %+v", recs)
	}
	byKey := map[string]store.ScrapeRecord{}
	for _, r := range recs {
		byKey[r.Key] = r
	}
	if r := byKey["Movies/流浪地球"]; r.Status != StatusOK || r.MatchedID != 535167 || r.Kind != KindMovie {
		t.Fatalf("流浪地球识别异常: %+v", r)
	}
	if r := byKey["Movies/未知影片 (2020)"]; r.Status != StatusNotFound || r.Kind != KindMovie {
		t.Fatalf("未知影片应标记 notfound: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(root, "Movies", "流浪地球.nfo")); err != nil {
		t.Errorf("应生成 流浪地球.nfo: %v", err)
	}
}

func TestMovieNFOYearAndRatingFormat(t *testing.T) {
	// 验证评分格式为一位小数，且年份取 release_date 前 4 位
	d := &MovieDetails{ID: 1, Title: "测试", ReleaseDate: "2026-07-15", VoteAverage: 7.0, VoteCount: 10}
	b := BuildMovieNFO(d, "2026-01-01 00:00:00")
	s := string(b)
	if !strings.Contains(s, "<year>2026</year>") || !strings.Contains(s, "<value>7.0</value>") {
		t.Fatalf("年份或评分格式异常:\n%s", s)
	}
	if !strings.HasPrefix(s, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`) {
		t.Fatalf("XML 头异常: %q", fmt.Sprintf("%.60s", s))
	}
}
