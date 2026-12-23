package rename

import (
	"testing"
)

func TestSeriesFromFolder(t *testing.T) {
	cases := []struct {
		in     string
		title  string
		season int
	}{
		{"庆余年 第二季 (2024) 4K", "庆余年", 2},
		{"繁花 (2023) 全集", "繁花", 0},
		{"Some.Show.S02.1080p.WEB-DL", "Some Show", 2},
		{"The.Last.of.Us.S01.2160p", "The Last of Us", 1},
		{"三体 [2023] 1080p", "三体", 0},
		{"琅琊榜", "琅琊榜", 0},
		{"《狂飙》", "狂飙", 0},
		{"[字幕组] 狂飙 [全39集]", "狂飙", 0},
		{"请回答1988", "请回答1988", 0},
		{"9号秘事 第1季", "9号秘事", 1},
		{"Show Name (US) Season 2", "Show Name", 2},
		{"庆余年S02", "庆余年", 2},
		{"", "未命名剧集", 0},
	}
	for _, c := range cases {
		title, season := SeriesFromFolder(c.in)
		if title != c.title || season != c.season {
			t.Errorf("SeriesFromFolder(%q) = (%q, %d), want (%q, %d)", c.in, title, season, c.title, c.season)
		}
	}
}

func TestParseNumber(t *testing.T) {
	cases := map[string]int{"23": 23, "零": 0, "一": 1, "十": 10, "十一": 11, "二十": 20, "二十三": 23, "一百零一": 101, "两": 2}
	for in, want := range cases {
		got, ok := parseNumber(in)
		if !ok || got != want {
			t.Errorf("parseNumber(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
}

func TestParseEpisode(t *testing.T) {
	cases := []struct {
		base       string
		ok         bool
		season, ep int
		end        int
	}{
		{"Show.S01E02.1080p", true, 1, 2, 0},
		{"Show.s1e2", true, 1, 2, 0},
		{"Show S01E01E02", true, 1, 1, 2},
		{"Show.S01E01-E02", true, 1, 1, 2},
		{"Show.S01E01-02", true, 1, 1, 2},
		{"Show.S01E01.1080p", true, 1, 1, 0},
		{"庆余年 第二十三集", true, 0, 23, 0},
		{"庆余年 第三集", true, 0, 3, 0},
		{"剧名 EP05", true, 0, 5, 0},
		{"剧名 Ep.5", true, 0, 5, 0},
		{"剧名 E05", true, 0, 5, 0},
		{"剧名 E01-E03", true, 0, 1, 3},
		{"[字幕组][剧名][07][1080p]", true, 0, 7, 0},
		{"【08】剧名", true, 0, 8, 0},
		{"剧名 - 09", true, 0, 9, 0},
		{"10", true, 0, 10, 0},
		{"剧名 11 1080p", true, 0, 11, 0},
		{"11 4K 50FPS", true, 0, 11, 0},
		{"12 4K 50FPS", true, 0, 12, 0},
		{"13 4K 50 FPS", true, 0, 13, 0},
		{"14 4K 50帧", true, 0, 14, 0},
		{"剧名 15 2160p 60fps 10bit", true, 0, 15, 0},
		{"剧名 HDR10 16", true, 0, 16, 0},
		{"剧名 2024 1080p", false, 0, 0, 0},
		{"20240101", false, 0, 0, 0},
		{"Movie 2024 5.1", false, 0, 0, 0},
		{"剧名", false, 0, 0, 0},
		{"剧名 x264 10bit", false, 0, 0, 0},
	}
	for _, c := range cases {
		info, ok := parseEpisode(c.base)
		if ok != c.ok || info.season != c.season || info.ep != c.ep || info.end != c.end {
			t.Errorf("parseEpisode(%q) = %+v, %v; want season=%d ep=%d end=%d ok=%v", c.base, info, ok, c.season, c.ep, c.end, c.ok)
		}
	}
}

func TestBuildPlanBasic(t *testing.T) {
	plan := BuildPlan("庆余年 第二季 (2024) 4K", []Item{
		{Fid: "a", Name: "01.mp4"},
		{Fid: "b", Name: "02.mp4"},
		{Fid: "c", Name: "说明.txt"},
		{Fid: "d", Name: "花絮.mp4"},
	}, Options{})
	if plan.Series != "庆余年" || plan.Season != 2 {
		t.Fatalf("series/season = %q/%d", plan.Series, plan.Season)
	}
	want := []struct {
		fid, name, status string
	}{
		{"a", "庆余年.S02E01.mp4", StatusRename},
		{"b", "庆余年.S02E02.mp4", StatusRename},
		{"c", "", StatusSkip},
		{"d", "", StatusSkip},
	}
	for i, w := range want {
		e := plan.Items[i]
		if e.Fid != w.fid || e.NewName != w.name || e.Status != w.status {
			t.Errorf("item %d = %+v, want %+v", i, e, w)
		}
	}
	if plan.Renameable != 2 || plan.Skipped != 2 {
		t.Errorf("counts = %+v", plan)
	}
}

func TestBuildPlanNumberedWithNoise(t *testing.T) {
	plan := BuildPlan("心诉", []Item{
		{Fid: "a", Name: "11 4K 50FPS.mp4"},
		{Fid: "b", Name: "12 4K 50FPS.mp4"},
		{Fid: "c", Name: "心诉.S01E10.mp4"},
	}, Options{})
	want := map[string]string{
		"a": "心诉.S01E11.mp4",
		"b": "心诉.S01E12.mp4",
		"c": "心诉.S01E10.mp4",
	}
	for _, e := range plan.Items {
		if e.NewName != want[e.Fid] {
			t.Errorf("fid %s: got %q want %q (status=%s reason=%s)", e.Fid, e.NewName, want[e.Fid], e.Status, e.Reason)
		}
	}
	if plan.Conflicts != 0 || plan.Renameable != 2 || plan.Unchanged != 1 {
		t.Errorf("counts = %+v", plan)
	}
}

func TestBuildPlanConflicts(t *testing.T) {
	// 两个文件对应同一集 → 都标记冲突
	plan := BuildPlan("某剧", []Item{
		{Fid: "a", Name: "01.mp4"},
		{Fid: "b", Name: "EP01.mp4"},
	}, Options{})
	for _, e := range plan.Items {
		if e.Status != StatusConflict {
			t.Errorf("expected conflict, got %+v", e)
		}
	}
	if plan.Conflicts != 2 || plan.Renameable != 0 {
		t.Errorf("counts = %+v", plan)
	}

	// 已有正确命名的文件 + 重复文件 → 正确的保持 same，重复的冲突
	plan = BuildPlan("某剧", []Item{
		{Fid: "a", Name: "某剧.S01E01.mp4"},
		{Fid: "b", Name: "01.mp4"},
	}, Options{})
	if plan.Items[0].Status != StatusSame || plan.Items[1].Status != StatusConflict {
		t.Errorf("unexpected: %+v", plan.Items)
	}
	if plan.Unchanged != 1 || plan.Conflicts != 1 {
		t.Errorf("counts = %+v", plan)
	}

	// 已全部正确命名
	plan = BuildPlan("繁花", []Item{{Fid: "a", Name: "繁花.S01E01.mp4"}}, Options{})
	if plan.Items[0].Status != StatusSame {
		t.Errorf("expected same: %+v", plan.Items[0])
	}
}

func TestBuildPlanNestedSeasons(t *testing.T) {
	plan := BuildPlan("某剧 (2024)", []Item{
		{Fid: "a", DirFid: "d1", DirName: "Season 1", Name: "01.mp4"},
		{Fid: "b", DirFid: "d2", DirName: "Season 2", Name: "01.mkv"},
		{Fid: "c", DirFid: "d2", DirName: "Season 2", Name: "02.mkv"},
		{Fid: "d", DirFid: "d3", DirName: "花絮", Name: "03.mp4"},
	}, Options{})
	want := map[string]string{
		"a": "某剧.S01E01.mp4",
		"b": "某剧.S02E01.mkv",
		"c": "某剧.S02E02.mkv",
		"d": "某剧.S01E03.mp4",
	}
	for _, e := range plan.Items {
		if e.NewName != want[e.Fid] {
			t.Errorf("fid %s: got %q want %q (status=%s reason=%s)", e.Fid, e.NewName, want[e.Fid], e.Status, e.Reason)
		}
	}
	if plan.Renameable != 4 || plan.Conflicts != 0 {
		t.Errorf("counts = %+v", plan)
	}
}

func TestBuildPlanOverrides(t *testing.T) {
	plan := BuildPlan("繁花 (2023)", []Item{
		{Fid: "a", Name: "繁花.S01E01.2160p.WEB-DL.H265.mp4"},
		{Fid: "b", Name: "繁花.S01E02.2160p.WEB-DL.H265.mp4"},
	}, Options{Series: "繁花（沪语版）", Season: 1})
	if plan.Series != "繁花（沪语版）" {
		t.Fatalf("series = %q", plan.Series)
	}
	if plan.Items[0].NewName != "繁花（沪语版）.S01E01.mp4" || plan.Items[1].NewName != "繁花（沪语版）.S01E02.mp4" {
		t.Errorf("items = %+v", plan.Items)
	}
}

func TestParseEpisodeExported(t *testing.T) {
	cases := []struct {
		in      string
		season  int
		episode int
		ok      bool
	}{
		{"疾风劲草.S01E12.strm", 1, 12, true},
		{"疾风劲草.S01E12", 1, 12, true},
		{"某剧.S02E03.mp4", 2, 3, true},
		{"某剧.第5集.scn", 0, 5, true},
		{"Odyssey.4k.strm", 0, 0, false},
	}
	for _, c := range cases {
		s, e, ok := ParseEpisode(c.in)
		if s != c.season || e != c.episode || ok != c.ok {
			t.Errorf("ParseEpisode(%q) = (%d,%d,%v), want (%d,%d,%v)", c.in, s, e, ok, c.season, c.episode, c.ok)
		}
	}
}
