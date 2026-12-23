package scrape

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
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
var strictEpRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:s[0-9]{1,2}[ ._-]*e[0-9]{1,3}|ep?[ ._-]?[0-9]{1,3})(?:[^a-z0-9]|$)|第[ ]*[0-9零〇一二两三四五六七八九十百]+[ ]*[集话話回期]`)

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
	out := listStrm(dir)
	if depth >= maxDepth {
		return out
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, ent := range ents {
		if ent.IsDir() {
			out = append(out, collectStrm(filepath.Join(dir, ent.Name()), depth+1, maxDepth)...)
		}
	}
	sort.Strings(out)
	return out
}

// anyEpisodeName 判断文件是否带明确的剧集标记（S01E01 / 第1集 / EP01 / E01）。
// 不用 rename.ParseEpisode 的纯数字兜底：电影文件名里的年份/编码数字不应被当成集数。
func anyEpisodeName(files []string) bool {
	for _, f := range files {
		stem := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		if strictEpRe.MatchString(stem) {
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

func safeRel(root, rel string) (string, bool) {
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
		return "", false
	}
	abs := filepath.Join(root, filepath.FromSlash(clean))
	rootClean := filepath.Clean(root) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(abs)+string(os.PathSeparator), rootClean) {
		return "", false
	}
	return abs, true
}

// writeIfMissing 只在目标文件不存在时写入；返回是否真的写入。已存在（如 TMM 生成）一律不覆盖。
func (e *Engine) writeIfMissing(rel string, data []byte, rec *store.ScrapeRecord) (bool, error) {
	if len(data) == 0 {
		return false, errors.New("内容为空")
	}
	abs, ok := safeRel(e.StrmRoot, rel)
	if !ok {
		return false, errors.New("非法路径: " + rel)
	}
	if _, err := os.Stat(abs); err == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return false, err
	}
	tmp := abs + ".qstrm-tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, abs); err != nil {
		_ = os.Remove(abs)
		if err2 := os.Rename(tmp, abs); err2 != nil {
			_ = os.Remove(tmp)
			return false, err2
		}
	}
	rec.Files = append(rec.Files, rel)
	return true, nil
}

func (e *Engine) downloadImageCtx(ctx context.Context, relForErr, filePath string, rec *store.ScrapeRecord, warns *[]string) {
	if filePath == "" {
		return
	}
	abs, ok := safeRel(e.StrmRoot, relForErr)
	if !ok {
		return
	}
	if _, err := os.Stat(abs); err == nil {
		return
	}
	b, err := e.TMDB.Download(ctx, filePath, maxImageBytes)
	if err != nil {
		*warns = append(*warns, fmt.Sprintf("%s 下载失败: %v", path.Base(relForErr), err))
		return
	}
	if _, err := e.writeIfMissing(relForErr, b, rec); err != nil {
		*warns = append(*warns, fmt.Sprintf("%s 写入失败: %v", path.Base(relForErr), err))
	}
}

func (e *Engine) removeRecordFiles(rec *store.ScrapeRecord) int {
	n := 0
	for _, rel := range rec.Files {
		abs, ok := safeRel(e.StrmRoot, rel)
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

func year4(date string) string { return yearOf(date) }

type resolved struct {
	ID      int
	Title   string
	Year    string
	Status  string // "" 表示成功
	Message string
}

func (e *Engine) resolveTV(ctx context.Context, c candidate, manualID int) resolved {
	if manualID > 0 {
		d, err := e.TMDB.TVDetails(ctx, manualID)
		if err != nil {
			return resolved{ID: manualID, Status: StatusError, Message: "按指定 TMDB ID 获取剧集失败: " + err.Error()}
		}
		return resolved{ID: manualID, Title: d.Name, Year: yearOf(d.FirstAirDate)}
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
			if year4(r.FirstAirDate) == c.Year {
				byYear = append(byYear, r)
			}
		}
		if len(byYear) == 1 {
			exact = byYear
		}
	}
	if len(exact) == 1 {
		return resolved{ID: exact[0].ID, Title: exact[0].Name, Year: year4(exact[0].FirstAirDate)}
	}
	if len(exact) == 0 && len(results) == 1 {
		return resolved{ID: results[0].ID, Title: results[0].Name, Year: year4(results[0].FirstAirDate)}
	}
	if len(results) == 0 {
		return resolved{Status: StatusNotFound, Message: "TMDB 未搜索到「" + c.Query + "」，可手动指定 TMDB ID"}
	}
	return resolved{Status: StatusAmbiguous, Message: fmt.Sprintf("TMDB 返回 %d 个候选（%s），无法确定是哪一部，请手动指定 TMDB ID", len(results), sampleTitlesTV(results))}
}

func sampleTitlesTV(rs []TVSearchResult) string {
	var parts []string
	for i, r := range rs {
		if i >= 3 {
			break
		}
		y := year4(r.FirstAirDate)
		if y != "" {
			parts = append(parts, fmt.Sprintf("%s (%s) #%d", r.Name, y, r.ID))
		} else {
			parts = append(parts, fmt.Sprintf("%s #%d", r.Name, r.ID))
		}
	}
	return strings.Join(parts, "、")
}

func (e *Engine) resolveMovie(ctx context.Context, c candidate, manualID int) resolved {
	if manualID > 0 {
		d, err := e.TMDB.MovieDetails(ctx, manualID)
		if err != nil {
			return resolved{ID: manualID, Status: StatusError, Message: "按指定 TMDB ID 获取电影失败: " + err.Error()}
		}
		return resolved{ID: manualID, Title: d.Title, Year: yearOf(d.ReleaseDate)}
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
			if year4(r.ReleaseDate) == c.Year {
				byYear = append(byYear, r)
			}
		}
		if len(byYear) == 1 {
			exact = byYear
		}
	}
	if len(exact) == 1 {
		return resolved{ID: exact[0].ID, Title: exact[0].Title, Year: year4(exact[0].ReleaseDate)}
	}
	if len(exact) == 0 && len(results) == 1 {
		return resolved{ID: results[0].ID, Title: results[0].Title, Year: year4(results[0].ReleaseDate)}
	}
	if len(results) == 0 {
		return resolved{Status: StatusNotFound, Message: "TMDB 未搜索到「" + c.Query + "」，可手动指定 TMDB ID"}
	}
	return resolved{Status: StatusAmbiguous, Message: fmt.Sprintf("TMDB 返回 %d 个同名/近似候选（%s），无法确定是哪一部，请手动指定 TMDB ID", len(results), sampleTitlesMovie(results))}
}

func sampleTitlesMovie(rs []MovieSearchResult) string {
	var parts []string
	for i, r := range rs {
		if i >= 3 {
			break
		}
		y := year4(r.ReleaseDate)
		if y != "" {
			parts = append(parts, fmt.Sprintf("%s (%s) #%d", r.Title, y, r.ID))
		} else {
			parts = append(parts, fmt.Sprintf("%s #%d", r.Title, r.ID))
		}
	}
	return strings.Join(parts, "、")
}

// ---------- 刮削主流程 ----------

type keyFilter func(key string) bool

// RunLibrary 刮削一个媒体库的条目；onlyKey 非空时只处理该键或其子条目（仅补缺，不覆盖已有文件）。
func (e *Engine) RunLibrary(ctx context.Context, lib store.Library, onlyKey string, force bool) []store.ScrapeRecord {
	filter := keyFilter(func(string) bool { return true })
	if onlyKey != "" {
		filter = func(k string) bool { return k == onlyKey || strings.HasPrefix(k, onlyKey+"/") }
	}
	return e.run(ctx, []store.Library{lib}, filter, onlyKey, force)
}

// RunAll 刮削全部媒体库的条目。
func (e *Engine) RunAll(ctx context.Context, libs []store.Library, onlyKey string, force bool) []store.ScrapeRecord {
	filter := keyFilter(func(string) bool { return true })
	if onlyKey != "" {
		filter = func(k string) bool { return k == onlyKey || strings.HasPrefix(k, onlyKey+"/") }
	}
	return e.run(ctx, libs, filter, onlyKey, force)
}

func (e *Engine) run(ctx context.Context, libs []store.Library, filter keyFilter, onlyKey string, force bool) []store.ScrapeRecord {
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
			if !filter(c.Key) {
				continue
			}
			rec := e.scrapeOne(ctx, c, force)
			records = append(records, rec)
		}
	}
	return records
}

func (e *Engine) scrapeOne(ctx context.Context, c candidate, force bool) store.ScrapeRecord {
	prev, hasPrev := e.St.GetScrape(c.Key)
	rec := store.ScrapeRecord{
		Key:      c.Key,
		Kind:     c.Kind,
		Query:    c.Query,
		ManualID: prev.ManualID,
		Files:    prev.Files,
	}
	if !hasPrev {
		rec.Files = nil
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
		d, err := e.TMDB.TVDetails(ctx, res.ID)
		if err != nil {
			rec.Status = StatusError
			rec.Message = "获取剧集详情失败: " + err.Error()
			return finish()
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
		d, err := e.TMDB.MovieDetails(ctx, res.ID)
		if err != nil {
			rec.Status = StatusError
			rec.Message = "获取电影详情失败: " + err.Error()
			return finish()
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

func (e *Engine) applyTV(ctx context.Context, c candidate, d *TVDetails, rec *store.ScrapeRecord, warns *[]string) string {
	now := e.nowStr()
	// 剧集级文件
	if _, err := e.writeIfMissing(path.Join(c.DirRel, "tvshow.nfo"), BuildTVShowNFO(d, now), rec); err != nil {
		*warns = append(*warns, "写入 tvshow.nfo 失败: "+err.Error())
	}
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
			baseRel := strings.TrimSuffix(lf.Rel, filepath.Ext(lf.Rel))
			if _, err := e.writeIfMissing(baseRel+".nfo", BuildEpisodeNFO(d, lf.Season, ep, now), rec); err != nil {
				*warns = append(*warns, fmt.Sprintf("%s.nfo 写入失败: %v", lf.Stem, err))
			}
			if ep.StillPath != "" {
				e.downloadImageCtx(ctx, baseRel+".jpg", ep.StillPath, rec, warns)
			}
		}
	}
	if len(*warns) > hadWarnBefore {
		return StatusPartial
	}
	return StatusOK
}

func (e *Engine) applyMovie(ctx context.Context, c candidate, d *MovieDetails, rec *store.ScrapeRecord, warns *[]string) string {
	now := e.nowStr()
	stem := strings.TrimSuffix(filepath.Base(c.MovieStrm), filepath.Ext(c.MovieStrm))
	if _, err := e.writeIfMissing(path.Join(c.DirRel, stem+".nfo"), BuildMovieNFO(d, now), rec); err != nil {
		*warns = append(*warns, "写入电影 NFO 失败: "+err.Error())
	}
	e.downloadImageCtx(ctx, path.Join(c.DirRel, stem+"-poster.jpg"), d.PosterPath, rec, warns)
	e.downloadImageCtx(ctx, path.Join(c.DirRel, stem+"-fanart.jpg"), d.BackdropPath, rec, warns)
	if logo := pickLogo(d.Images.Logos); logo != "" {
		e.downloadImageCtx(ctx, path.Join(c.DirRel, stem+"-clearlogo.png"), logo, rec, warns)
	}
	if len(*warns) > 0 {
		return StatusPartial
	}
	return StatusOK
}
