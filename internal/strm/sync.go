// Package strm 负责把夸克网盘中的视频文件映射为本地 .strm 文件，并做安全清理。
package strm

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/cczhao12/quarkstrm/internal/quark"
	"github.com/cczhao12/quarkstrm/internal/rename"
	"github.com/cczhao12/quarkstrm/internal/store"
)

// Lister 是列目录接口（*quark.Client 实现了它，测试时可替换）。
type Lister interface {
	List(ctx context.Context, dirFid string) ([]quark.File, error)
}

const (
	maxDirs  = 5000
	maxFiles = 200000
)

var badChars = map[rune]bool{'<': true, '>': true, ':': true, '"': true, '/': true, '\\': true, '|': true, '?': true, '*': true}

// IsInvalidNameRune 判断字符是否是 Windows/Linux 文件名非法字符（控制字符或 \ / : * ? " < > |）。
func IsInvalidNameRune(r rune) bool { return r < 32 || badChars[r] }

// SanitizeSegment 把网盘名称转成 Windows/Linux 都合法的单级路径名。
func SanitizeSegment(name string) string {
	var b strings.Builder
	for _, r := range name {
		if IsInvalidNameRune(r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	out = strings.TrimRight(out, ". ")
	if out == "" || out == "." || out == ".." {
		return "_"
	}
	rs := []rune(out)
	if len(rs) > 120 {
		out = string(rs[:120])
	}
	return out
}

// SubtreeRel 返回媒体库下某个子目录相对 STRM 根目录的路径（斜杠分隔，各级已清洗）。
// 生成 STRM 与刮削条目键共用它，保证两边算出的路径一致。
func SubtreeRel(localSubdir, subName string) string {
	segs := []string{SanitizeSegment(localSubdir)}
	for _, seg := range strings.Split(subName, "/") {
		if seg != "" && seg != "." {
			segs = append(segs, SanitizeSegment(seg))
		}
	}
	return path.Join(segs...)
}

// BuildURL 根据文件 fid 与文件名生成播放地址（由 server 注入签名逻辑）。
type BuildURL func(fid, name string) string

// SyncLibrary 扫描一个媒体库：生成/更新缺失的 .strm，清理已不存在的条目。
// force=true 时跳过「批量删除熔断」保护。
func SyncLibrary(ctx context.Context, lister Lister, st *store.Store, lib store.Library, force bool, buildURL BuildURL) store.ScanSummary {
	return syncRange(ctx, lister, st, lib, lib.RemoteFID, "", false, force, buildURL)
}

// SyncSubtree 只生成媒体库下某个子目录（例如某部剧）的 .strm，不影响其它子目录的 .strm 和清单。
func SyncSubtree(ctx context.Context, lister Lister, st *store.Store, lib store.Library, subFID, subName string, force bool, buildURL BuildURL) store.ScanSummary {
	return syncRange(ctx, lister, st, lib, subFID, subName, true, force, buildURL)
}

func syncRange(ctx context.Context, lister Lister, st *store.Store, lib store.Library, startFID, startRel string, subtree, force bool, buildURL BuildURL) (sum store.ScanSummary) {
	start := time.Now()
	defer func() {
		sum.At = time.Now().UnixMilli()
		sum.DurationMS = time.Since(start).Milliseconds()
	}()

	sub := SanitizeSegment(lib.LocalSubdir)
	strmRoot := st.StrmDir()
	libDir := filepath.Join(strmRoot, sub)

	type job struct{ fid, rel string }
	queue := []job{{fid: startFID, rel: startRel}}
	seen := map[string]bool{}
	newManifest := map[string]store.ManifestEntry{}
	dirCount, fileCount := 0, 0
	var warnings []string

	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			sum.Error = "生成已取消: " + err.Error()
			return sum
		}
		j := queue[0]
		queue = queue[1:]
		if seen[j.fid] {
			continue
		}
		seen[j.fid] = true
		entries, err := lister.List(ctx, j.fid)
		if err != nil {
			if j.fid == startFID {
				sum.Error = "读取夸克目录失败: " + err.Error()
				return sum
			}
			warnings = append(warnings, fmt.Sprintf("跳过子目录（读取失败）: %s", err.Error()))
			continue
		}
		for _, f := range entries {
			name := f.FileName
			if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
				continue
			}
			if f.IsDir() || !f.File {
				// 兼容接口字段：file=true 才是文件
				if !f.File {
					dirCount++
					if dirCount > maxDirs {
						warnings = append(warnings, fmt.Sprintf("目录数超过上限 %d，已停止展开", maxDirs))
						queue = nil
						break
					}
					queue = append(queue, job{fid: f.Fid, rel: path.Join(j.rel, name)})
				}
				continue
			}
			if !rename.IsVideo(name) {
				continue
			}
			fileCount++
			if fileCount > maxFiles {
				sum.Error = fmt.Sprintf("视频文件数超过上限 %d，已中止", maxFiles)
				return sum
			}
			ext := path.Ext(name)
			stem := strings.TrimSuffix(name, ext)
			parts := []string{sub}
			if j.rel != "" && j.rel != "." {
				for _, seg := range strings.Split(j.rel, "/") {
					parts = append(parts, SanitizeSegment(seg))
				}
			}
			parts = append(parts, SanitizeSegment(stem)+".strm")
			rel := path.Join(parts...)
			// 如果清理后重名，保留先出现的
			if _, exists := newManifest[rel]; !exists {
				newManifest[rel] = store.ManifestEntry{Fid: f.Fid, Name: name, Size: f.Size, UpdatedAt: f.UpdatedAt}
			}
		}
	}

	// 生成/更新 .strm
	for rel, ent := range newManifest {
		abs, ok := SafeJoin(strmRoot, rel)
		if !ok {
			warnings = append(warnings, "非法路径已跳过: "+rel)
			delete(newManifest, rel)
			continue
		}
		content := buildURL(ent.Fid, ent.Name) + "\n"
		old, readErr := os.ReadFile(abs)
		existed := readErr == nil
		if existed && string(old) == content {
			sum.Unchanged++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			warnings = append(warnings, "创建目录失败: "+err.Error())
			delete(newManifest, rel)
			continue
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			warnings = append(warnings, "写入 .strm 失败: "+err.Error())
			delete(newManifest, rel)
			continue
		}
		if existed {
			sum.Updated++
		} else {
			sum.Added++
		}
	}

	// 清理旧清单里不再存在的条目（子目录模式只检查该子目录范围，清单其它部分保持不变）
	oldManifest := st.Manifest(lib.ID)
	scopedOld := oldManifest
	prefix := ""
	if subtree {
		prefix = SubtreeRel(lib.LocalSubdir, startRel) + "/"
		scopedOld = map[string]store.ManifestEntry{}
		for rel, ent := range oldManifest {
			if strings.HasPrefix(rel, prefix) {
				scopedOld[rel] = ent
			}
		}
	}
	var stale []string
	for rel := range scopedOld {
		if _, ok := newManifest[rel]; !ok {
			stale = append(stale, rel)
		}
	}
	if len(stale) > 0 {
		// 批量删除熔断：一次删太多（>20 个且超过旧清单 30%）时拒绝，除非强制
		if !force && len(stale) > 20 && len(stale)*10 > len(scopedOld)*3 {
			warnings = append(warnings, fmt.Sprintf("检测到 %d/%d 个文件将消失，已触发批量删除保护，本次未清理（确认无误后可强制生成）", len(stale), len(scopedOld)))
			for _, rel := range stale {
				if ent, ok := oldManifest[rel]; ok {
					newManifest[rel] = ent
				}
			}
		} else {
			for _, rel := range stale {
				abs, ok := SafeJoin(strmRoot, rel)
				if !ok {
					continue
				}
				if err := os.Remove(abs); err == nil || os.IsNotExist(err) {
					sum.Removed++
					pruneEmptyDirs(filepath.Dir(abs), libDir)
				} else {
					warnings = append(warnings, "删除 .strm 失败: "+err.Error())
					newManifest[rel] = oldManifest[rel]
				}
			}
		}
	}

	if subtree {
		merged := make(map[string]store.ManifestEntry, len(oldManifest)+len(newManifest))
		for rel, ent := range oldManifest {
			if !strings.HasPrefix(rel, prefix) {
				merged[rel] = ent
			}
		}
		for rel, ent := range newManifest {
			merged[rel] = ent
		}
		newManifest = merged
	}

	sum.Total = fileCount
	if len(warnings) > 0 {
		if len(warnings) > 5 {
			warnings = append(warnings[:5], fmt.Sprintf("…等共 %d 条提醒", len(warnings)))
		}
		sum.Warning = strings.Join(warnings, "；")
	}
	if err := st.SetManifest(lib.ID, newManifest); err != nil {
		sum.Warning = strings.TrimPrefix(sum.Warning+"；"+"保存清单失败: "+err.Error(), "；")
	}
	return sum
}

// SafeJoin 拼接相对路径并确认结果仍位于 rootDir 之内，防止路径穿越。
func SafeJoin(rootDir, rel string) (string, bool) {
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
		return "", false
	}
	abs := filepath.Join(rootDir, filepath.FromSlash(clean))
	root := filepath.Clean(rootDir) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(abs)+string(os.PathSeparator), root) {
		return "", false
	}
	return abs, true
}

// pruneEmptyDirs 清理删除 .strm 后留下的空目录（不会删除 libDir 本身）。
func pruneEmptyDirs(dir, libDir string) {
	libClean := filepath.Clean(libDir)
	for {
		d := filepath.Clean(dir)
		if d == libClean || !strings.HasPrefix(d, libClean+string(os.PathSeparator)) {
			return
		}
		if err := os.Remove(d); err != nil {
			return // 非空或失败即停止
		}
		dir = filepath.Dir(dir)
	}
}
