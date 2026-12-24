package scrape

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cczhao12/quarkstrm/internal/rename"
	"github.com/cczhao12/quarkstrm/internal/store"
	"github.com/cczhao12/quarkstrm/internal/strm"
)

const (
	KindTV    = "tv"
	KindMovie = "movie"

	StatusOK        = "ok"
	StatusPartial   = "partial"
	StatusAmbiguous = "ambiguous"
	StatusNotFound  = "notfound"
	StatusError     = "error"
)

const maxImageBytes = 32 << 20

var yearInNameRe = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)[0-9]{2})(?:[^0-9]|$)`)

// Engine 负责目录识别、TMDB 匹配、只补缺写入与清理。
type Engine struct {
	TMDB     *TMDB
	StrmRoot string
	St       *store.Store
	Now      func() time.Time
}

// NewEngine 创建刮削引擎。
func NewEngine(tmdb *TMDB, strmRoot string, st *store.Store) *Engine {
	return &Engine{TMDB: tmdb, StrmRoot: strmRoot, St: st, Now: time.Now}
}

func (e *Engine) nowStr() string { return e.Now().Format("2006-01-02 15:04:05") }

type epFile struct {
	Abs     string
	Rel     string // .strm 相对 STRM 根目录的路径（斜杠分隔）
	Stem    string
	Season  int
	Episode int
}

type candidate struct {
	Key       string // 相对 STRM 根目录的目录/条目键（斜杠分隔）
	DirRel    string // 元数据写入的目录（相对 STRM 根目录）
	AbsDir    string
	Kind      string
	Query     string
	Year      string
	Episodes  []epFile
	MovieStrm string // 影视条目选用的 .strm 绝对路径
	Warnings  []string
}

// ---------- 目录识别 ----------

func listStrm(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, ent := range ents {
		if ent.IsDir() || !strings.EqualFold(filepath.Ext(ent.Name()), ".strm") {
			continue
		}
		out = append(out, filepath.Join(dir, ent.Name()))
	}
	sort.Strings(out)
	return out
}

func collectStrm(dir string, depth, maxDepth int) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, ent := range ents {
		if ent.IsDir() {
			if depth < maxDepth {
				out = append(out, collectStrm(filepath.Join(dir, ent.Name()), depth+1, maxDepth)...)
			}
			continue
		}
		if strings.EqualFold(filepath.Ext(ent.Name()), ".strm") {
			out = append(out, filepath.Join(dir, ent.Name()))
		}
	}
	sort.Strings(out)
	return out
}

// anyEpisodeName 判断文件是否带明确的剧集标记（S01E01 / 第1集 / EP01 等，与重命名共用同一套规则）。
// 不用 rename.ParseEpisode 的纯数字兜底：电影文件名里的年份/编码数字不应被当成集数。
func anyEpisodeName(files []string) bool {
	for _, f := range files {
		if rename.HasEpisodeMarker(f) {
			return true
		}
	}
	return false
}

func allChildrenSeasonDirs(dirs []os.DirEntry) bool {
	if len(dirs) == 0 {
		return false
	}
	for _, d := range dirs {
		if !d.IsDir() {
			return false
		}
		if _, s := rename.SeriesFromFolder(d.Name()); s <= 0 {
			return false
		}
	}
	return true
}

func yearInName(name string) string {
	if m := yearInNameRe.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return ""
}

// Discover 扫描一个媒体库的本地 STRM 目录，返回所有可刮削的剧集/电影条目。
func Discover(strmRoot string, lib store.Library) []candidate {
	sub := strm.SanitizeSegment(lib.LocalSubdir)
	scanRoot := filepath.Join(strmRoot, filepath.FromSlash(sub))
	if st, err := os.Stat(scanRoot); err != nil || !st.IsDir() {
		return nil
	}
	var out []candidate
	discoverDir(strmRoot, scanRoot, sub, scanRoot, 0, &out)
	return out
}

func discoverDir(strmRoot, dir, key, scanRoot string, depth int, out *[]candidate) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var subdirs []os.DirEntry
	for _, ent := range ents {
		if ent.IsDir() {
			subdirs = append(subdirs, ent)
		}
	}
	direct := listStrm(dir)

	// 目录本身直接放着 .strm
	if len(direct) > 0 {
		if anyEpisodeName(direct) {
			files := collectStrm(dir, 0, 3)
			if c, ok := buildTVCandidate(strmRoot, dir, key, files); ok {
				*out = append(*out, c)
			}
			return
		}
		// 媒体库根目录下的散装电影：每个 .strm 各自是一部电影
		if filepath.Clean(dir) == filepath.Clean(scanRoot) {
			for _, f := range direct {
				stem := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
				k := path.Join(key, stem)
				name := stem
				if t, _ := rename.SeriesFromFolder(stem); t != "" && t != "未命名剧集" {
					name = t
				}
				*out = append(*out, candidate{
					Key: k, DirRel: key, AbsDir: dir, Kind: KindMovie,
					Query: name, Year: yearInName(stem), MovieStrm: f,
				})
			}
			return
		}
		// 子目录里多个 .strm 且不是剧集：视为多版本电影，只刮削第一个
		c := candidate{
			Key: key, DirRel: key, AbsDir: dir, Kind: KindMovie,
			Query: dirQuery(dir), Year: yearInName(filepath.Base(dir)), MovieStrm: direct[0],
		}
		if len(direct) > 1 {
			c.Warnings = append(c.Warnings, fmt.Sprintf("目录内有 %d 个视频，仅刮削「%s」，其余版本跳过", len(direct), filepath.Base(direct[0])))
		}
		*out = append(*out, c)
		return
	}
	if depth >= 4 || len(subdirs) == 0 {
		return
	}
	// 剧集目录下按季分文件夹（Season 1 / 第二季）：合并为该剧的一个条目
	all := collectStrm(dir, 0, 4)
	if len(all) > 0 && anyEpisodeName(all) && allChildrenSeasonDirs(subdirs) {
		if c, ok := buildTVCandidate(strmRoot, dir, key, all); ok {
			*out = append(*out, c)
		}
		return
	}
	for _, d := range subdirs {
		discoverDir(strmRoot, filepath.Join(dir, d.Name()), path.Join(key, d.Name()), scanRoot, depth+1, out)
	}
}

func dirQuery(dir string) string {
	base := filepath.Base(dir)
	if t, _ := rename.SeriesFromFolder(base); t != "" && t != "未命名剧集" {
		return t
	}
	return base
}

func buildTVCandidate(strmRoot, dir, key string, files []string) (candidate, bool) {
	base := filepath.Base(dir)
	title, folderSeason := rename.SeriesFromFolder(base)
	if title == "" || title == "未命名剧集" {
		title = base
	}
	c := candidate{
		Key: key, DirRel: key, AbsDir: dir, Kind: KindTV,
		Query: title, Year: yearInName(base),
	}
	defaultSeason := folderSeason
	if defaultSeason <= 0 {
		defaultSeason = 1
	}
	seen := map[string]bool{}
	for _, f := range files {
		rel, err := filepath.Rel(strmRoot, f)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		stem := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		season, ep, ok := rename.ParseEpisode(stem)
		if !ok || ep <= 0 {
			continue
		}
		if season <= 0 {
			season = defaultSeason
			// 季子目录名里带季号时以子目录为准
			if pd := filepath.Base(filepath.Dir(f)); filepath.Clean(filepath.Dir(f)) != filepath.Clean(dir) {
				if _, s := rename.SeriesFromFolder(pd); s > 0 {
					season = s
				}
			}
		}
		dupKey := fmt.Sprintf("%d-%d", season, ep)
		if seen[dupKey] {
			c.Warnings = append(c.Warnings, fmt.Sprintf("S%02dE%02d 有多个文件，仅处理第一个", season, ep))
			continue
		}
		seen[dupKey] = true
		c.Episodes = append(c.Episodes, epFile{Abs: f, Rel: rel, Stem: stem, Season: season, Episode: ep})
	}
	if len(c.Episodes) == 0 {
		return c, false
	}
	sort.SliceStable(c.Episodes, func(i, j int) bool {
		if c.Episodes[i].Season != c.Episodes[j].Season {
			return c.Episodes[i].Season < c.Episodes[j].Season
		}
		return c.Episodes[i].Episode < c.Episodes[j].Episode
	})
	return c, true
}

// ---------- 文件读写 ----------

func addRecFile(rec *store.ScrapeRecord, rel string) {
	for _, f := range rec.Files {
		if f == rel {
			return
		}
	}
	rec.Files = append(rec.Files, rel)
}

// isOlderOwnNFO 判断已有文件是否为本程序旧格式写出的 NFO：只认带 QuarkStrm 标记且不含当前格式版本的文件，
// 这类文件允许原地升级；TMM、手工文件（无标记）与当前版本文件一律不动。
func isOlderOwnNFO(existing, newData []byte) bool {
	if !bytes.Contains(newData, []byte(nfoFormatMarker)) {
		return false // 非 NFO（图片等）不升级
	}
	if bytes.Contains(existing, []byte(nfoFormatMarker)) {
		return false // 已是当前格式
	}
	return bytes.Contains(existing, []byte("generated by QuarkStrm"))
}

// writeNewFile 原子写入文件并记入 rec.Files。目标已存在时：非本程序的旧 NFO（如 TMM 生成）一律跳过不覆盖；
// 本程序旧格式写出的 NFO 会原地升级为当前格式；其余已存在文件保持原样。
func (e *Engine) writeNewFile(abs, rel string, data []byte, rec *store.ScrapeRecord) (bool, error) {
	if len(data) == 0 {
		return false, errors.New("内容为空")
	}
	if b, err := os.ReadFile(abs); err == nil {
		if bytes.Contains(data, []byte(nfoFormatMarker)) && isOwnGeneratedNFO(b) && bytes.Contains(b, []byte(nfoFormatMarker)) {
			// 已是当前格式的 QS 自有 NFO：按字段补缺合并，不动用户已有的非占位内容
			merged, changed, merr := mergeOwnNFO(b, data)
			if merr != nil || !changed {
				return false, nil // 解析异常保守跳过；无缺失则不重写（保留原时间戳与 dateadded）
			}
			if err := writeFileAtomic(abs, merged); err != nil {
				return false, err
			}
			addRecFile(rec, rel)
			return true, nil
		}
		if !isOlderOwnNFO(b, data) {
			return false, nil // 非 QS 文件（TMM/手工）或普通图片已存在，保持不动
		}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return false, err
	}
	if err := writeFileAtomic(abs, data); err != nil {
		return false, err
	}
	addRecFile(rec, rel)
	return true, nil
}

func writeFileAtomic(abs string, data []byte) error {
	tmp := abs + ".qstrm-tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, abs); err != nil {
		_ = os.Remove(abs)
		if err2 := os.Rename(tmp, abs); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

// writeIfMissing 只在相对路径 rel（相对 STRM 根目录）不存在时写入。
func (e *Engine) writeIfMissing(rel string, data []byte, rec *store.ScrapeRecord) (bool, error) {
	abs, ok := strm.SafeJoin(e.StrmRoot, rel)
	if !ok {
		return false, errors.New("非法路径: " + rel)
	}
	return e.writeNewFile(abs, rel, data, rec)
}

func (e *Engine) downloadImageCtx(ctx context.Context, relForErr, filePath string, rec *store.ScrapeRecord, warns *[]string) {
	if filePath == "" {
		return
	}
	abs, ok := strm.SafeJoin(e.StrmRoot, relForErr)
	if !ok {
		return
	}
	if _, err := os.Stat(abs); err == nil {
		return // 已存在，不下载不覆盖
	}
	b, err := e.TMDB.Download(ctx, filePath, maxImageBytes)
	if err != nil {
		*warns = append(*warns, fmt.Sprintf("%s 下载失败: %v", path.Base(relForErr), err))
		return
	}
	if _, err := e.writeNewFile(abs, relForErr, b, rec); err != nil {
		*warns = append(*warns, fmt.Sprintf("%s 写入失败: %v", path.Base(relForErr), err))
	}
}

func (e *Engine) removeRecordFiles(rec *store.ScrapeRecord) int {
	n := 0
	for _, rel := range rec.Files {
		abs, ok := strm.SafeJoin(e.StrmRoot, rel)
		if !ok {
			continue
		}
		if err := os.Remove(abs); err == nil {
			n++
		}
	}
	rec.Files = nil
	return n
}

// CleanupKey 删除指定条目由本程序生成的文件（不碰用户/TMM 的文件）并移除记录。
func (e *Engine) CleanupKey(key string) (int, error) {
	rec, ok := e.St.GetScrape(key)
	if !ok {
		return 0, errors.New("未找到该刮削记录")
	}
	n := e.removeRecordFiles(&rec)
	return n, e.St.DeleteScrape(key)
}

// CleanupAll 清理全部由本程序生成的刮削文件。
func (e *Engine) CleanupAll() (int, error) {
	all := e.St.Scrapes()
	n := 0
	for k, rec := range all {
		n += e.removeRecordFiles(&rec)
		if err := e.St.DeleteScrape(k); err != nil {
			return n, err
		}
	}
	return n, nil
}

// ---------- 匹配 ----------

func normTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "·", "")
	s = strings.ReplaceAll(s, "：", "")
	s = strings.ReplaceAll(s, ":", "")
	return s
}

type resolved struct {
	ID      int
	Title   string
	Year    string
	Status  string // "" 表示成功
	Message string
	TV      *TVDetails    // 手动指定 ID 时已取到的详情，供 scrapeOne 复用，避免重复请求
	Movie   *MovieDetails // 同上
}

// searchSample 是搜索候选的展示信息（剧集/电影共用同一套候选摘要格式）。
type searchSample struct {
	title string
	date  string
	id    int
}

func sampleTitles(items []searchSample) string {
	var parts []string
	for i, it := range items {
		if i >= 3 {
			break
		}
		if y := yearOf(it.date); y != "" {
			parts = append(parts, fmt.Sprintf("%s (%s) #%d", it.title, y, it.id))
		} else {
			parts = append(parts, fmt.Sprintf("%s #%d", it.title, it.id))
		}
	}
	return strings.Join(parts, "、")
}

func (e *Engine) resolveTV(ctx context.Context, c candidate, manualID int) resolved {
	if manualID > 0 {
		d, err := e.TMDB.TVDetails(ctx, manualID)
		if err != nil {
			return resolved{ID: manualID, Status: StatusError, Message: "按指定 TMDB ID 获取剧集失败: " + err.Error()}
		}
		return resolved{ID: manualID, Title: d.Name, Year: yearOf(d.FirstAirDate), TV: d}
	}
	results, err := e.TMDB.SearchTV(ctx, c.Query, c.Year)
	if err != nil {
		return resolved{Status: StatusError, Message: err.Error()}
	}
	if len(results) == 0 && c.Year != "" {
		results, err = e.TMDB.SearchTV(ctx, c.Query, "")
		if err != nil {
			return resolved{Status: StatusError, Message: err.Error()}
		}
	}
	var exact []TVSearchResult
	q := normTitle(c.Query)
	for _, r := range results {
		if normTitle(r.Name) == q || normTitle(r.OriginalName) == q {
			exact = append(exact, r)
		}
	}
	if c.Year != "" && len(exact) > 1 {
		var byYear []TVSearchResult
		for _, r := range exact {
			if yearOf(r.FirstAirDate) == c.Year {
				byYear = append(byYear, r)
			}
		}
		if len(byYear) == 1 {
			exact = byYear
		}
	}
	if len(exact) == 1 {
		return resolved{ID: exact[0].ID, Title: exact[0].Name, Year: yearOf(exact[0].FirstAirDate)}
	}
	if len(exact) == 0 && len(results) == 1 {
		return resolved{ID: results[0].ID, Title: results[0].Name, Year: yearOf(results[0].FirstAirDate)}
	}
	if len(results) == 0 {
		return resolved{Status: StatusNotFound, Message: "TMDB 未搜索到「" + c.Query + "」，可手动指定 TMDB ID"}
	}
	var samples []searchSample
	for _, r := range results {
		samples = append(samples, searchSample{title: r.Name, date: r.FirstAirDate, id: r.ID})
	}
	return resolved{Status: StatusAmbiguous, Message: fmt.Sprintf("TMDB 返回 %d 个候选（%s），无法确定是哪一部，请手动指定 TMDB ID", len(results), sampleTitles(samples))}
}

func (e *Engine) resolveMovie(ctx context.Context, c candidate, manualID int) resolved {
	if manualID > 0 {
		d, err := e.TMDB.MovieDetails(ctx, manualID)
		if err != nil {
			return resolved{ID: manualID, Status: StatusError, Message: "按指定 TMDB ID 获取电影失败: " + err.Error()}
		}
		return resolved{ID: manualID, Title: d.Title, Year: yearOf(d.ReleaseDate), Movie: d}
	}
	results, err := e.TMDB.SearchMovie(ctx, c.Query, c.Year)
	if err != nil {
		return resolved{Status: StatusError, Message: err.Error()}
	}
	if len(results) == 0 && c.Year != "" {
		results, err = e.TMDB.SearchMovie(ctx, c.Query, "")
		if err != nil {
			return resolved{Status: StatusError, Message: err.Error()}
		}
	}
	var exact []MovieSearchResult
	q := normTitle(c.Query)
	for _, r := range results {
		if normTitle(r.Title) == q || normTitle(r.OriginalTitle) == q {
			exact = append(exact, r)
		}
	}
	if c.Year != "" && len(exact) > 1 {
		var byYear []MovieSearchResult
		for _, r := range exact {
			if yearOf(r.ReleaseDate) == c.Year {
				byYear = append(byYear, r)
			}
		}
		if len(byYear) == 1 {
			exact = byYear
		}
	}
	if len(exact) == 1 {
		return resolved{ID: exact[0].ID, Title: exact[0].Title, Year: yearOf(exact[0].ReleaseDate)}
	}
	if len(exact) == 0 && len(results) == 1 {
		return resolved{ID: results[0].ID, Title: results[0].Title, Year: yearOf(results[0].ReleaseDate)}
	}
	if len(results) == 0 {
		return resolved{Status: StatusNotFound, Message: "TMDB 未搜索到「" + c.Query + "」，可手动指定 TMDB ID"}
	}
	var samples []searchSample
	for _, r := range results {
		samples = append(samples, searchSample{title: r.Title, date: r.ReleaseDate, id: r.ID})
	}
	return resolved{Status: StatusAmbiguous, Message: fmt.Sprintf("TMDB 返回 %d 个同名/近似候选（%s），无法确定是哪一部，请手动指定 TMDB ID", len(results), sampleTitles(samples))}
}

// ---------- 刮削主流程 ----------

// RunAll 刮削给定媒体库的条目；onlyKey 非空时只处理该键或其子条目（仅补缺，不覆盖已有文件）。
func (e *Engine) RunAll(ctx context.Context, libs []store.Library, onlyKey string, force bool) []store.ScrapeRecord {
	var records []store.ScrapeRecord
	for _, lib := range libs {
		if ctx.Err() != nil {
			break
		}
		cands := Discover(e.StrmRoot, lib)
		for _, c := range cands {
			if ctx.Err() != nil {
				break
			}
			if onlyKey != "" && c.Key != onlyKey && !strings.HasPrefix(c.Key, onlyKey+"/") {
				continue
			}
			rec := e.scrapeOne(ctx, c, force)
			records = append(records, rec)
		}
	}
	return records
}

func (e *Engine) scrapeOne(ctx context.Context, c candidate, force bool) store.ScrapeRecord {
	prev, _ := e.St.GetScrape(c.Key)
	rec := store.ScrapeRecord{
		Key:      c.Key,
		Kind:     c.Kind,
		Query:    c.Query,
		ManualID: prev.ManualID,
		Files:    prev.Files,
	}
	if force {
		e.removeRecordFiles(&rec)
	}
	rec.UpdatedAt = e.Now().UnixMilli()

	finish := func() store.ScrapeRecord {
		rec.UpdatedAt = e.Now().UnixMilli()
		// 去重保持顺序
		if len(rec.Files) > 0 {
			seen := map[string]bool{}
			var uniq []string
			for _, f := range rec.Files {
				if !seen[f] {
					seen[f] = true
					uniq = append(uniq, f)
				}
			}
			rec.Files = uniq
		}
		_ = e.St.PutScrape(rec)
		return rec
	}

	warns := append([]string(nil), c.Warnings...)
	switch c.Kind {
	case KindTV:
		res := e.resolveTV(ctx, c, rec.ManualID)
		rec.MatchedID = res.ID
		rec.Title = res.Title
		rec.Year = res.Year
		if res.Status != "" {
			rec.Status = res.Status
			rec.Message = res.Message
			return finish()
		}
		d := res.TV
		if d == nil {
			var err error
			d, err = e.TMDB.TVDetails(ctx, res.ID)
			if err != nil {
				rec.Status = StatusError
				rec.Message = "获取剧集详情失败: " + err.Error()
				return finish()
			}
		}
		rec.Title = d.Name
		rec.Year = yearOf(d.FirstAirDate)
		status := e.applyTV(ctx, c, d, &rec, &warns)
		rec.Status = status
		rec.Message = strings.Join(warns, "；")
		return finish()
	case KindMovie:
		res := e.resolveMovie(ctx, c, rec.ManualID)
		rec.MatchedID = res.ID
		rec.Title = res.Title
		rec.Year = res.Year
		if res.Status != "" {
			rec.Status = res.Status
			rec.Message = res.Message
			return finish()
		}
		d := res.Movie
		if d == nil {
			var err error
			d, err = e.TMDB.MovieDetails(ctx, res.ID)
			if err != nil {
				rec.Status = StatusError
				rec.Message = "获取电影详情失败: " + err.Error()
				return finish()
			}
		}
		rec.Title = d.Title
		rec.Year = yearOf(d.ReleaseDate)
		status := e.applyMovie(ctx, c, d, &rec, &warns)
		rec.Status = status
		rec.Message = strings.Join(warns, "；")
		return finish()
	}
	rec.Status = StatusError
	rec.Message = "未知条目类型"
	return finish()
}

// fillTVFromEnglish 用 en-US 详情补齐 zh-CN 为空的剧集简介/标语/分季简介，并记录英文剧名（与 TMM 一致）。
func fillTVFromEnglish(d, en *TVDetails) {
	if en == nil {
		return
	}
	if d.Overview == "" {
		d.Overview = en.Overview
	}
	if d.Tagline == "" {
		d.Tagline = en.Tagline
	}
	if en.Name != "" && en.Name != d.Name {
		d.EnglishTitle = en.Name
	}
	if len(d.Videos.Results) == 0 {
		d.Videos = en.Videos // zh-CN 常不返回预告片，用 en-US 的补上
	}
	if len(en.Seasons) > 0 {
		enSeason := map[int]seasonBrief{}
		for _, s := range en.Seasons {
			enSeason[s.SeasonNumber] = s
		}
		for i := range d.Seasons {
			if d.Seasons[i].Overview == "" {
				if s, ok := enSeason[d.Seasons[i].SeasonNumber]; ok {
					d.Seasons[i].Overview = s.Overview
				}
			}
		}
	}
}

// fillEpisodeFromEnglish 用 en-US 同集数据补齐 zh-CN 为空的标题/简介，并记录英文标题。
func fillEpisodeFromEnglish(ep *Episode, en Episode) {
	if ep.Name == "" {
		ep.Name = en.Name
	}
	if ep.Overview == "" {
		ep.Overview = en.Overview
	}
	if en.Name != "" && en.Name != ep.Name {
		ep.EnglishTitle = en.Name
	}
}

func (e *Engine) applyTV(ctx context.Context, c candidate, d *TVDetails, rec *store.ScrapeRecord, warns *[]string) string {
	now := e.nowStr()
	// TMDB 的 zh-CN 分集标题/简介大量为空：额外取一次 en-US 作为回退与英文标题来源（失败不影响主流程）
	if en, err := e.TMDB.TVDetailsIn(ctx, d.ID, "en-US"); err == nil {
		fillTVFromEnglish(d, en)
	}
	// 剧集级文件（tvshow.nfo 在季数据读取后再写，以便 episode_run_time 为空时用单集时长回填）
	e.downloadImageCtx(ctx, path.Join(c.DirRel, "poster.jpg"), d.PosterPath, rec, warns)
	e.downloadImageCtx(ctx, path.Join(c.DirRel, "backdrop.jpg"), d.BackdropPath, rec, warns)
	if logo := pickLogo(d.Images.Logos); logo != "" {
		e.downloadImageCtx(ctx, path.Join(c.DirRel, "clearlogo.png"), logo, rec, warns)
	}

	// 按季分组
	seasonEps := map[int][]epFile{}
	var seasonOrder []int
	for _, ep := range c.Episodes {
		if _, ok := seasonEps[ep.Season]; !ok {
			seasonOrder = append(seasonOrder, ep.Season)
		}
		seasonEps[ep.Season] = append(seasonEps[ep.Season], ep)
	}
	sort.Ints(seasonOrder)

	seasonPoster := map[int]string{}
	for _, s := range d.Seasons {
		seasonPoster[s.SeasonNumber] = s.PosterPath
	}
	hadWarnBefore := len(*warns)
	firstRuntime := 0
	var diagNotes []string
	for _, sn := range seasonOrder {
		if ctx.Err() != nil {
			*warns = append(*warns, "已取消")
			break
		}
		sd, err := e.TMDB.SeasonDetails(ctx, d.ID, sn)
		if err != nil {
			*warns = append(*warns, fmt.Sprintf("第 %d 季详情获取失败: %v", sn, err))
			continue
		}
		enByNum := map[int]Episode{}
		if enSD, err := e.TMDB.SeasonDetailsIn(ctx, d.ID, sn, "en-US"); err == nil {
			for _, ep := range enSD.Episodes {
				enByNum[ep.EpisodeNumber] = ep
			}
		}
		if sn > 0 {
			if pp, ok := seasonPoster[sn]; ok {
				e.downloadImageCtx(ctx, path.Join(c.DirRel, fmt.Sprintf("season%02d-poster.jpg", sn)), pp, rec, warns)
			}
		}
		byNum := map[int]Episode{}
		for _, ep := range sd.Episodes {
			byNum[ep.EpisodeNumber] = ep
		}
		for _, lf := range seasonEps[sn] {
			ep, ok := byNum[lf.Episode]
			if !ok {
				*warns = append(*warns, fmt.Sprintf("S%02dE%02d 在 TMDB 中没有对应集，已跳过", lf.Season, lf.Episode))
				continue
			}
			if firstRuntime == 0 && ep.Runtime > 0 {
				firstRuntime = ep.Runtime
			}
			// still_path 为空时回退查询单集剧照库（网页显示有图但主剧照字段常为空）；失败静默忽略不影响主流程
			if ep.StillPath == "" {
				if still, ok := e.fallbackEpisodeStill(ctx, d.ID, sn, lf.Episode); ok {
					ep.StillPath = still
				}
			}
			// 季列表接口给的标题为占位时，查单集全部翻译回退中文正式标题，并留存原始对比摘要到 rec.Diag
			if isPlaceholderEpTitle(ep.Name) {
				if info := e.fillFromEpisodeTranslations(ctx, d.ID, sn, lf.Episode, &ep); info != "" {
					diagNotes = append(diagNotes, fmt.Sprintf("S%02dE%02d %s", sn, lf.Episode, info))
				}
			}
			if enEp, ok := enByNum[lf.Episode]; ok {
				fillEpisodeFromEnglish(&ep, enEp)
			}
			baseRel := strings.TrimSuffix(lf.Rel, filepath.Ext(lf.Rel))
			if _, err := e.writeIfMissing(baseRel+".nfo", BuildEpisodeNFO(d, lf.Season, ep, now), rec); err != nil {
				*warns = append(*warns, fmt.Sprintf("%s.nfo 写入失败: %v", lf.Stem, err))
			}
			if ep.StillPath != "" {
				e.downloadImageCtx(ctx, baseRel+".jpg", ep.StillPath, rec, warns)
			}
		}
	}
	if len(d.EpisodeRunTime) == 0 && firstRuntime > 0 {
		d.EpisodeRunTime = []int{firstRuntime}
	}
	if _, err := e.writeIfMissing(path.Join(c.DirRel, "tvshow.nfo"), BuildTVShowNFO(d, now), rec); err != nil {
		*warns = append(*warns, "写入 tvshow.nfo 失败: "+err.Error())
	}
	rec.Diag = strings.Join(diagNotes, " | ")
	if len(*warns) > hadWarnBefore {
		return StatusPartial
	}
	return StatusOK
}

// fillFromEpisodeTranslations 用单集翻译列表补齐占位的标题（优先中文 zh 的非占位名），返回原始字段诊断摘要。
func (e *Engine) fillFromEpisodeTranslations(ctx context.Context, tvID, season, episode int, ep *Episode) string {
	ex, err := e.TMDB.EpisodeDetailsExtra(ctx, tvID, season, episode)
	if err != nil || ex == nil {
		return "detail+translations 请求失败: " + errString(err)
	}
	trs, rawClip := ex.ParseTranslations()
	var zhBest *EpisodeTranslation
	zhRank := func(code string) int {
		switch strings.ToUpper(code) {
		case "CN":
			return 0
		case "SG":
			return 1
		case "":
			return 2
		}
		return 3
	}
	var summary []string
	for i := range trs {
		t := &trs[i]
		tag := t.ISO6391 + "-" + t.ISO31661
		summary = append(summary, tag+"="+strconv.Quote(t.Title()))
		if strings.EqualFold(t.ISO6391, "zh") {
			title := strings.TrimSpace(t.Title())
			if !isPlaceholderEpTitle(title) {
				if zhBest == nil || zhRank(t.ISO31661) < zhRank(zhBest.ISO31661) {
					zhBest = t
				}
			}
		}
	}
	if isPlaceholderEpTitle(ep.Name) {
		if dn := strings.TrimSpace(ex.Name); !isPlaceholderEpTitle(dn) {
			ep.Name = dn
		} else if zhBest != nil {
			ep.Name = strings.TrimSpace(zhBest.Title())
		}
	}
	if ep.Overview == "" {
		for _, t := range trs {
			if strings.EqualFold(t.ISO6391, "zh") && strings.TrimSpace(t.Plot()) != "" {
				ep.Overview = t.Plot()
				break
			}
		}
	}
	if ep.StillPath == "" && ex.StillPath != "" {
		ep.StillPath = ex.StillPath
	}
	return fmt.Sprintf("detail接口name=%q still=%q, 翻译列表=[%s], raw=%s, 采用后title=%q", ex.Name, ex.StillPath, strings.Join(summary, ","), rawClip, ep.Name)
}

func errString(err error) string {
	if err == nil {
		return "空响应"
	}
	return err.Error()
}

func (e *Engine) fallbackEpisodeStill(ctx context.Context, tvID, season, episode int) (string, bool) {
	res, err := e.TMDB.EpisodeImages(ctx, tvID, season, episode)
	if err != nil || res == nil {
		return "", false
	}
	for _, s := range res.Stills {
		if s.FilePath != "" && s.ISO6391 == "" {
			return s.FilePath, true
		}
	}
	for _, s := range res.Stills {
		if s.FilePath != "" {
			return s.FilePath, true
		}
	}
	return "", false
}

func (e *Engine) applyMovie(ctx context.Context, c candidate, d *MovieDetails, rec *store.ScrapeRecord, warns *[]string) string {
	now := e.nowStr()
	if en, err := e.TMDB.MovieDetailsIn(ctx, d.ID, "en-US"); err == nil && en != nil {
		if d.Overview == "" {
			d.Overview = en.Overview
		}
		if d.Tagline == "" {
			d.Tagline = en.Tagline
		}
		if en.Title != "" && en.Title != d.Title {
			d.EnglishTitle = en.Title
		}
		if len(d.Videos.Results) == 0 {
			d.Videos = en.Videos
		}
	}
	hadWarnBefore := len(*warns) // 只按本阶段新增的警告判“部分完成”，目录识别阶段的提醒（如多版本跳过）不算
	stem := strings.TrimSuffix(filepath.Base(c.MovieStrm), filepath.Ext(c.MovieStrm))
	if _, err := e.writeIfMissing(path.Join(c.DirRel, stem+".nfo"), BuildMovieNFO(d, now), rec); err != nil {
		*warns = append(*warns, "写入电影 NFO 失败: "+err.Error())
	}
	e.downloadImageCtx(ctx, path.Join(c.DirRel, stem+"-poster.jpg"), d.PosterPath, rec, warns)
	e.downloadImageCtx(ctx, path.Join(c.DirRel, stem+"-fanart.jpg"), d.BackdropPath, rec, warns)
	if logo := pickLogo(d.Images.Logos); logo != "" {
		e.downloadImageCtx(ctx, path.Join(c.DirRel, stem+"-clearlogo.png"), logo, rec, warns)
	}
	if len(*warns) > hadWarnBefore {
		return StatusPartial
	}
	return StatusOK
}
