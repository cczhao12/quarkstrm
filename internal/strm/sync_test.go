package strm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cczhao12/quarkstrm/internal/quark"
	"github.com/cczhao12/quarkstrm/internal/store"
)

type fakeLister struct {
	dirs map[string][]quark.File
	errs map[string]error
}

func (f *fakeLister) List(ctx context.Context, dirFid string) ([]quark.File, error) {
	if err := f.errs[dirFid]; err != nil {
		return nil, err
	}
	return f.dirs[dirFid], nil
}

func file(fid, name string) quark.File {
	return quark.File{Fid: fid, FileName: name, File: true, Size: 123}
}
func dir(fid, name string) quark.File {
	return quark.File{Fid: fid, FileName: name, File: false, Dir: true}
}
func buildURL(fid, name string) string { return "http://nas:28090/s/" + fid + "/sig/" + name }
func newEnv(t *testing.T) (*store.Store, string) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "data"), filepath.Join(root, "strm"))
	if err != nil {
		t.Fatal(err)
	}
	return st, filepath.Join(root, "strm")
}

func TestSyncLibraryLifecycle(t *testing.T) {
	st, strmDir := newEnv(t)
	fl := &fakeLister{dirs: map[string][]quark.File{
		"root": {
			dir("d1", "庆余年"),
			file("f0", "说明.txt"),
			file("f1", "电影: 测试?.mkv"),
		},
		"d1": {
			dir("d2", "Season 1"),
			file("f2", "01.mp4"),
		},
		"d2": {file("f3", "02.mp4")},
	}}
	lib := store.Library{ID: "lib1", Name: "剧集", RemoteFID: "root", LocalSubdir: "剧集"}

	sum := SyncLibrary(context.Background(), fl, st, lib, false, buildURL)
	if sum.Error != "" || sum.Added != 3 || sum.Removed != 0 || sum.Total != 3 || sum.At == 0 {
		t.Fatalf("first sync summary = %+v", sum)
	}
	// 校验生成路径与内容：选中目录的“内容”直接落在本地子目录下
	p1 := filepath.Join(strmDir, "剧集", "电影_ 测试_.strm")
	b, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read %s: %v", p1, err)
	}
	if strings.TrimSpace(string(b)) != "http://nas:28090/s/f1/sig/电影: 测试?.mkv" {
		t.Errorf("content = %q", b)
	}
	p2 := filepath.Join(strmDir, "剧集", "庆余年", "01.strm")
	if _, err := os.Stat(p2); err != nil {
		t.Errorf("missing nested strm: %v", err)
	}
	p3 := filepath.Join(strmDir, "剧集", "庆余年", "Season 1", "02.strm")
	if _, err := os.Stat(p3); err != nil {
		t.Errorf("missing deep strm: %v", err)
	}
	if _, err := os.Stat(filepath.Join(strmDir, "剧集", "说明.strm")); err == nil {
		t.Errorf("non-video should not produce strm")
	}

	// 第二次：全部 unchanged
	sum = SyncLibrary(context.Background(), fl, st, lib, false, buildURL)
	if sum.Added != 0 || sum.Updated != 0 || sum.Unchanged != 3 || sum.Removed != 0 {
		t.Fatalf("second sync summary = %+v", sum)
	}

	// 增加一个文件 + 删除 d2 整目录
	fl.dirs["d1"] = append(fl.dirs["d1"], file("f4", "03.mp4"))
	delete(fl.dirs, "d2")
	sum = SyncLibrary(context.Background(), fl, st, lib, false, buildURL)
	// 只删 1 个（未触发熔断）
	if sum.Added != 1 || sum.Removed != 1 || sum.Total != 3 {
		t.Fatalf("third sync summary = %+v", sum)
	}
	if _, err := os.Stat(filepath.Join(strmDir, "剧集", "庆余年", "Season 1")); !os.IsNotExist(err) {
		t.Errorf("empty dir should be pruned, err=%v", err)
	}

	// 根目录读取失败：报错且不删除任何文件
	fl.errs = map[string]error{"root": errors.New("cookie expired")}
	sum = SyncLibrary(context.Background(), fl, st, lib, false, buildURL)
	if sum.Error == "" {
		t.Fatalf("expected error")
	}
	if _, err := os.Stat(p1); err != nil {
		t.Errorf("file removed on error: %v", err)
	}
}

func TestSyncLibraryCircuitBreaker(t *testing.T) {
	st, strmDir := newEnv(t)
	var files []quark.File
	for i := 0; i < 30; i++ {
		files = append(files, file(fmt.Sprintf("f%d", i), fmt.Sprintf("ep%02d.mp4", i)))
	}
	fl := &fakeLister{dirs: map[string][]quark.File{"root": files}}
	lib := store.Library{ID: "lib1", Name: "剧集", RemoteFID: "root", LocalSubdir: "剧集"}
	sum := SyncLibrary(context.Background(), fl, st, lib, false, buildURL)
	if sum.Added != 30 || sum.Error != "" {
		t.Fatalf("initial summary = %+v", sum)
	}

	// 网盘里只剩 1 个文件（比如被误删）：触发熔断
	fl.dirs["root"] = files[:1]
	sum = SyncLibrary(context.Background(), fl, st, lib, false, buildURL)
	if sum.Removed != 0 || sum.Warning == "" || !strings.Contains(sum.Warning, "批量删除保护") {
		t.Fatalf("expected circuit breaker, got %+v", sum)
	}
	entries, _ := os.ReadDir(filepath.Join(strmDir, "剧集"))
	if len(entries) != 30 {
		t.Fatalf("files should be kept, got %d", len(entries))
	}

	// 强制扫描：真正清理
	sum = SyncLibrary(context.Background(), fl, st, lib, true, buildURL)
	if sum.Removed != 29 {
		t.Fatalf("force summary = %+v", sum)
	}
	entries, _ = os.ReadDir(filepath.Join(strmDir, "剧集"))
	if len(entries) != 1 {
		t.Fatalf("remaining files = %d", len(entries))
	}
}

func TestSyncSubtreeKeepsSiblings(t *testing.T) {
	st, strmDir := newEnv(t)
	fl := &fakeLister{dirs: map[string][]quark.File{
		"root": {dir("d1", "爱情有烟火"), dir("d2", "繁花")},
		"d1":   {file("a1", "爱情有烟火.S01E01.mp4"), file("a2", "爱情有烟火.S01E02.mp4")},
		"d2":   {file("b1", "繁花.S01E01.mp4")},
	}}
	lib := store.Library{ID: "lib1", Name: "TVs", RemoteFID: "root", LocalSubdir: "TVs"}
	sum := SyncLibrary(context.Background(), fl, st, lib, false, buildURL)
	if sum.Added != 3 || sum.Error != "" {
		t.Fatalf("initial sync = %+v", sum)
	}

	// 只对 d1 做子目录生成：新增 1 集、删掉 1 集
	fl.dirs["d1"] = []quark.File{file("a1", "爱情有烟火.S01E01.mp4"), file("a3", "爱情有烟火.S01E03.mp4")}
	sum = SyncSubtree(context.Background(), fl, st, lib, "d1", "爱情有烟火", false, buildURL)
	if sum.Error != "" || sum.Added != 1 || sum.Removed != 1 || sum.Total != 2 {
		t.Fatalf("subtree sync = %+v", sum)
	}
	if _, err := os.Stat(filepath.Join(strmDir, "TVs", "爱情有烟火", "爱情有烟火.S01E03.strm")); err != nil {
		t.Fatalf("new episode strm missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(strmDir, "TVs", "爱情有烟火", "爱情有烟火.S01E02.strm")); !os.IsNotExist(err) {
		t.Fatalf("removed episode strm should be gone, err=%v", err)
	}
	// 兄弟目录的 .strm 和清单条目必须保留
	if _, err := os.Stat(filepath.Join(strmDir, "TVs", "繁花", "繁花.S01E01.strm")); err != nil {
		t.Fatalf("sibling strm should be kept: %v", err)
	}
	m := st.Manifest("lib1")
	if len(m) != 3 {
		t.Fatalf("manifest should have 3 entries, got %v", m)
	}
	if _, ok := m["TVs/繁花/繁花.S01E01.strm"]; !ok {
		t.Fatalf("sibling manifest entry lost: %v", m)
	}
	if _, ok := m["TVs/爱情有烟火/爱情有烟火.S01E02.strm"]; ok {
		t.Fatalf("stale subtree manifest entry kept: %v", m)
	}
}

func TestSyncSubtreeNestedPathKeepsSiblings(t *testing.T) {
	st, strmDir := newEnv(t)
	fl := &fakeLister{dirs: map[string][]quark.File{
		"root": {dir("dm", "电影"), dir("da", "动画系列")},
		"dm":   {dir("d1", "熊出没")},
		"d1":   {file("a1", "熊出没.S01E01.mp4")},
		"da":   {dir("d2", "萌鸡小队")},
		"d2":   {file("b1", "萌鸡小队.S01E01.mp4")},
	}}
	lib := store.Library{ID: "lib1", Name: "RY", RemoteFID: "root", LocalSubdir: "RY"}
	if sum := SyncLibrary(context.Background(), fl, st, lib, false, buildURL); sum.Added != 2 || sum.Error != "" {
		t.Fatalf("initial sync = %+v", sum)
	}
	// 多套一层的媒体库：对「电影/熊出没」做子目录生成，新增一集
	fl.dirs["d1"] = []quark.File{file("a1", "熊出没.S01E01.mp4"), file("a2", "熊出没.S01E02.mp4")}
	sum := SyncSubtree(context.Background(), fl, st, lib, "d1", "电影/熊出没", false, buildURL)
	if sum.Error != "" || sum.Added != 1 || sum.Removed != 0 || sum.Total != 2 {
		t.Fatalf("nested subtree sync = %+v", sum)
	}
	if _, err := os.Stat(filepath.Join(strmDir, "RY", "电影", "熊出没", "熊出没.S01E02.strm")); err != nil {
		t.Fatalf("nested strm missing: %v", err)
	}
	m := st.Manifest("lib1")
	if len(m) != 3 {
		t.Fatalf("manifest = %v", m)
	}
	for _, rel := range []string{"RY/电影/熊出没/熊出没.S01E01.strm", "RY/电影/熊出没/熊出没.S01E02.strm", "RY/动画系列/萌鸡小队/萌鸡小队.S01E01.strm"} {
		if _, ok := m[rel]; !ok {
			t.Fatalf("manifest missing %s: %v", rel, m)
		}
	}
}

func TestSanitizeSegment(t *testing.T) {
	cases := map[string]string{
		"正常名字":           "正常名字",
		"a/b\\c:d*e?f":   "a_b_c_d_e_f",
		"  trailing. . ": "trailing",
		"..":             "_",
		"":               "_",
		"CON":            "CON",
	}
	for in, want := range cases {
		if got := SanitizeSegment(in); got != want {
			t.Errorf("SanitizeSegment(%q) = %q, want %q", in, got, want)
		}
	}
}
