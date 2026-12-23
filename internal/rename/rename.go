// Package rename 实现「智能批量重命名」：根据剧集文件夹与文件名推断剧名、季、集，
// 生成「剧名 S01E01.ext」格式的目标名称，并标记跳过/重名冲突等状态。
package rename

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// 状态常量
const (
	StatusRename   = "rename"   // 将重命名
	StatusSame     = "same"     // 已是目标名称
	StatusSkip     = "skip"     // 跳过（非视频/无法识别集数）
	StatusConflict = "conflict" // 重名冲突，跳过
)

// VideoExts 是参与媒体库与重命名的视频扩展名（小写）。
var VideoExts = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".mov": true, ".wmv": true, ".flv": true,
	".ts": true, ".m2ts": true, ".mts": true, ".rmvb": true, ".rm": true, ".webm": true,
	".mpg": true, ".mpeg": true, ".m4v": true, ".vob": true, ".3gp": true, ".f4v": true,
	".asf": true, ".divx": true, ".ogm": true, ".tp": true, ".trp": true,
}

// IsVideo 判断文件名是否为视频。
func IsVideo(name string) bool {
	return VideoExts[strings.ToLower(filepath.Ext(name))]
}

// Item 是待处理的网盘文件。
type Item struct {
	Fid     string `json:"fid"`
	Name    string `json:"name"`
	DirFid  string `json:"dir_fid,omitempty"`
	DirName string `json:"dir_name,omitempty"`
}

// Options 是用户覆盖项：Series 非空时强制使用；Season>0 时作为默认季。
type Options struct {
	Series string `json:"series"`
	Season int    `json:"season"`
}

// Entry 是单个文件的重命名建议。
type Entry struct {
	Fid        string `json:"fid"`
	DirFid     string `json:"dir_fid,omitempty"`
	OldName    string `json:"old_name"`
	NewName    string `json:"new_name"`
	Season     int    `json:"season,omitempty"`
	Episode    int    `json:"episode,omitempty"`
	EpisodeEnd int    `json:"episode_end,omitempty"`
	Status     string `json:"status"`
	Reason     string `json:"reason,omitempty"`
}

// Plan 是一次预览的结果。
type Plan struct {
	FolderName string  `json:"folder_name"`
	Series     string  `json:"series"`
	Season     int     `json:"season"`
	Items      []Entry `json:"items"`
	Renameable int     `json:"renameable"`
	Skipped    int     `json:"skipped"`
	Conflicts  int     `json:"conflicts"`
	Unchanged  int     `json:"unchanged"`
}

var (
	sxeRe         = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s([0-9]{1,2})[ ._-]*e([0-9]{1,3})(?:[ ._-]*(?:e|-e|-|~)[ ._-]*([0-9]{1,3}))?`)
	cnEpRe        = regexp.MustCompile(`第[ ]*([0-9零〇一二两三四五六七八九十百]+)[ ]*[集话話回期]`)
	epRe          = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:ep|e)[ ._-]?([0-9]{1,3})(?:[ ._-]*(?:-|~|至)[ ._-]*(?:ep?)?[ ._-]*([0-9]{1,3}))?`)
	bracketNumRe  = regexp.MustCompile(`[\[【（(][ ]*([0-9]{1,3})[ ]*[\]】）)]`)
	standaloneRe  = regexp.MustCompile(`(?i)(?:^|[^0-9a-z])([0-9]{1,3})(?:$|[^0-9a-z])`)
	fpsRe         = regexp.MustCompile(`(?i)[0-9]{1,3}[ ]*(?:fps|帧率?|hz)`)
	seasonCNRe    = regexp.MustCompile(`第[ ]*([0-9零〇一二两三四五六七八九十百]+)[ ]*[季部]`)
	seasonEnRe    = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(season[ ._-]*([0-9]{1,2}))(?:[^a-z0-9]|$)`)
	seasonSRe     = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(s([0-9]{1,2}))(?:[^a-z0-9]|$)`)
	bracketTitle  = regexp.MustCompile(`[\[【（(][^\]】）)]*[\]】）)]`)
	decimalRe     = regexp.MustCompile(`[0-9]\.[0-9]`)
	resRe         = regexp.MustCompile(`(?i)[0-9]{3,4}[pi]`)
	codecRe       = regexp.MustCompile(`(?i)[xh]\.?26[45]`)
	dimRe         = regexp.MustCompile(`(?i)[0-9]{3,4}x[0-9]{3,4}`)
	versionRe     = regexp.MustCompile(`(?i)v[0-9]{1,2}`)
	noiseTokenRe  = regexp.MustCompile(`(?i)^(4k|8k|2160p|1080p|1080i|720p|576p|480p|hdr|hdr10|hdr10[+]?|dv|dovi|web|webrip|web-dl|webdl|bluray|blu-ray|bdrip|brrip|hdtv|dvdrip|hdrip|uhd|remux|repack|proper|complete|internal|limited|edition|imax|x264|x265|h264|h265|h[.]?26[45]|hevc|avc|av1|aac|ac3|eac3|ddp|ddp[0-9.]*|dts|dtshd|truehd|atmos|flac|opus|10bit|8bit|12bit|60fps|50fps|30fps|25fps|24fps|全集|完结|已完结|国语|粤语|国粤|中字|中文字幕|中英|中英双字|中英字幕|双语|双字|高码|高码率|未删减|未删减版|无删减|修复版|内封|内嵌|硬字幕|软字幕|杜比|杜比视界|臻彩|帧享|超清|高清|蓝光|标清|无水印|正式版|连载中|更新至.*|更至.*|全[0-9]+集|[0-9]+集全|hd|tc|ts)$`)
	noisePrefixRe = regexp.MustCompile(`(?i)^(x26[45]|h26[45]|h[.]26[45]|web-?dl|webrip|bluray|bdrip|hdrip|hdtv|dvdrip|ddp|aac|ac3|eac3|dts|10bit|hevc)`)
	yearRe        = regexp.MustCompile(`^(19|20)[0-9]{2}$`)
)

// parseNumber 解析阿拉伯数字或中文数字（如 二十三、一百零一、两）。
func parseNumber(s string) (int, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	digits := map[rune]int{'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	total, cur, seen := 0, 0, false
	for _, r := range s {
		switch {
		case r == '十':
			if cur == 0 {
				cur = 1
			}
			total += cur * 10
			cur = 0
			seen = true
		case r == '百':
			if cur == 0 {
				cur = 1
			}
			total += cur * 100
			cur = 0
			seen = true
		default:
			d, ok := digits[r]
			if !ok {
				return 0, false
			}
			cur = cur*10 + d
			seen = true
		}
	}
	return total + cur, seen
}

type epInfo struct {
	season int
	ep     int
	end    int
}

func plausibleEp(n int, max int) bool {
	return n >= 0 && n <= max
}

// parseEpisode 从文件名（不含扩展名）中识别季与集。
func parseEpisode(base string) (epInfo, bool) {
	// 1) S01E02 / S1E2 / S01E01E02 / S01E01-E02
	if m := sxeRe.FindStringSubmatch(base); m != nil {
		season, _ := strconv.Atoi(m[1])
		ep, _ := strconv.Atoi(m[2])
		end := 0
		if m[3] != "" {
			if e, err := strconv.Atoi(m[3]); err == nil && e > ep && e <= ep+30 {
				end = e
			}
		}
		return epInfo{season: season, ep: ep, end: end}, true
	}
	// 2) 第N集 / 第N话 / 第N回
	if m := cnEpRe.FindStringSubmatch(base); m != nil {
		if n, ok := parseNumber(m[1]); ok && plausibleEp(n, 999) {
			return epInfo{ep: n}, true
		}
	}
	// 3) EP02 / E02 / Ep.2 / E01-E02
	if m := epRe.FindStringSubmatch(base); m != nil {
		ep, _ := strconv.Atoi(m[1])
		end := 0
		if m[2] != "" {
			if e, err := strconv.Atoi(m[2]); err == nil && e > ep && e <= ep+30 {
				end = e
			}
		}
		return epInfo{ep: ep, end: end}, true
	}
	// 4) 方括号/圆括号里的纯数字：[02] 【02】 (02)
	ms := bracketNumRe.FindAllStringSubmatch(base, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		n, _ := strconv.Atoi(ms[i][1])
		if plausibleEp(n, 300) && !isTechNumber(n) {
			return epInfo{ep: n}, true
		}
	}
	// 5) 独立的 1~3 位数字（去掉分辨率/编码/小数/版本号后取最后一个可信数字）
	scan := base
	scan = decimalRe.ReplaceAllString(scan, " ")
	scan = dimRe.ReplaceAllString(scan, " ")
	scan = resRe.ReplaceAllString(scan, " ")
	scan = codecRe.ReplaceAllString(scan, " ")
	scan = versionRe.ReplaceAllString(scan, " ")
	scan = fpsRe.ReplaceAllString(scan, " ")
	ms = standaloneRe.FindAllStringSubmatch(scan, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		n, _ := strconv.Atoi(ms[i][1])
		if n >= 1 && n <= 300 && !isTechNumber(n) {
			return epInfo{ep: n}, true
		}
	}
	return epInfo{}, false
}

func isTechNumber(n int) bool {
	switch n {
	case 264, 265, 480, 540, 576, 720, 1080, 2160, 4320:
		return true
	}
	return false
}

// seasonFromName 从名称（文件夹或文件名）中提取季并返回去掉季标记后的名称。
func seasonFromName(name string) (string, int) {
	trim := func(s string) string {
		return strings.Join(strings.Fields(s), " ")
	}
	if m := seasonCNRe.FindStringSubmatchIndex(name); m != nil {
		if n, ok := parseNumber(name[m[2]:m[3]]); ok && n > 0 && n < 100 {
			// 用空格替换整个“第N季”
			rest := name[:m[0]] + " " + name[m[1]:]
			return trim(rest), n
		}
	}
	if m := seasonEnRe.FindStringSubmatchIndex(name); m != nil {
		if n, ok := parseNumber(name[m[4]:m[5]]); ok && n > 0 {
			rest := name[:m[2]] + " " + name[m[3]:]
			return trim(rest), n
		}
	}
	if m := seasonSRe.FindStringSubmatchIndex(name); m != nil {
		if n, ok := parseNumber(name[m[4]:m[5]]); ok && n > 0 {
			rest := name[:m[2]] + " " + name[m[3]:]
			return trim(rest), n
		}
	}
	return name, 0
}

func isCJK(r rune) bool { return unicode.Is(unicode.Han, r) }

// SeriesFromFolder 从文件夹名推断剧名与季。
// 例："庆余年 第二季 (2024) 4K" → ("庆余年", 2)；"Some.Show.S02.1080p.WEB-DL" → ("Some Show", 2)
func SeriesFromFolder(folder string) (string, int) {
	orig := strings.TrimSpace(folder)
	s := bracketTitle.ReplaceAllString(orig, " ")
	s, season := seasonFromName(s)
	// 统一把点/下划线/横线当作分隔符
	tokens := strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == '.' || r == '_' || r == '-' || r == '–' || r == '—' || r == '·'
	})
	var kept []string
	for _, tok := range tokens {
		if isNoiseToken(tok) {
			break
		}
		kept = append(kept, tok)
	}
	title := ""
	if len(kept) > 0 {
		allSingle := true
		for _, t := range kept {
			rs := []rune(t)
			if len(rs) != 1 || !isCJK(rs[0]) {
				allSingle = false
				break
			}
		}
		if allSingle {
			title = strings.Join(kept, "")
		} else {
			title = strings.Join(kept, " ")
		}
	}
	title = strings.Trim(title, " -–—:：·,，《》")
	if title == "" {
		if t := strings.Join(strings.Fields(bracketTitle.ReplaceAllString(orig, " ")), " "); t != "" {
			title = strings.Trim(t, " -–—:：·,，《》")
		}
	}
	if title == "" {
		title = "未命名剧集"
	}
	return title, season
}

func isNoiseToken(tok string) bool {
	t := strings.ToLower(strings.TrimSpace(tok))
	if t == "" {
		return false
	}
	if yearRe.MatchString(t) {
		return true
	}
	return noiseTokenRe.MatchString(t) || noisePrefixRe.MatchString(t)
}

// ParseEpisode 从文件名或去扩展名后的名称中识别季与集；季仅在 SxxExx 等显式写法中出现，否则为 0。
func ParseEpisode(name string) (season, episode int, ok bool) {
	base := filepath.Base(name)
	if IsVideo(base) {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	info, ok := parseEpisode(base)
	if !ok {
		return 0, 0, false
	}
	return info.season, info.ep, true
}

// HasEpisodeMarker 判断名称是否带明确的剧集标记（S01E01 / EP01 / 第1集 等）。
// 不做纯数字兜底：电影文件名里的年份/编码数字不应被当成集数。
func HasEpisodeMarker(name string) bool {
	base := filepath.Base(name)
	if IsVideo(base) {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return sxeRe.MatchString(base) || cnEpRe.MatchString(base) || epRe.MatchString(base)
}

// FormatName 生成目标文件名。
func FormatName(series string, season, ep, epEnd int, ext string) string {
	base := fmt.Sprintf("%s.S%02dE%02d", series, season, ep)
	if epEnd > ep {
		base += fmt.Sprintf("-E%02d", epEnd)
	}
	return base + ext
}

// BuildPlan 根据文件夹名与文件列表生成重命名预览。
// folderName 是当前顶级文件夹名；DirName 非空且与 folderName 不同的文件视为位于子文件夹中，
// 子文件夹名若含季信息（如 Season 2 / 第二季）会覆盖默认季。
func BuildPlan(folderName string, items []Item, opt Options) Plan {
	folderTitle, folderSeason := SeriesFromFolder(folderName)
	series := strings.TrimSpace(opt.Series)
	if series == "" {
		series = folderTitle
	}
	defaultSeason := folderSeason
	if defaultSeason <= 0 {
		defaultSeason = 1
	}
	if opt.Season > 0 {
		defaultSeason = opt.Season
	}

	plan := Plan{FolderName: folderName, Series: series, Season: defaultSeason, Items: make([]Entry, 0, len(items))}
	for _, it := range items {
		e := Entry{Fid: it.Fid, DirFid: it.DirFid, OldName: it.Name}
		if !IsVideo(it.Name) {
			e.Status = StatusSkip
			e.Reason = "非视频文件"
			plan.Items = append(plan.Items, e)
			continue
		}
		ext := filepath.Ext(it.Name)
		base := strings.TrimSuffix(it.Name, ext)
		info, ok := parseEpisode(base)
		if !ok {
			e.Status = StatusSkip
			e.Reason = "未识别到集数"
			plan.Items = append(plan.Items, e)
			continue
		}
		// 季：文件名显式 > 子文件夹显式 > 文件夹/用户默认
		season := 0
		if _, s := seasonFromName(base); s > 0 {
			season = s
		} else if info.season > 0 {
			season = info.season
		}
		if season <= 0 && it.DirName != "" && it.DirName != folderName {
			if _, s := seasonFromName(it.DirName); s > 0 {
				season = s
			}
		}
		if season <= 0 {
			season = defaultSeason
		}
		if season <= 0 || season > 99 {
			e.Status = StatusSkip
			e.Reason = "季数异常"
			plan.Items = append(plan.Items, e)
			continue
		}
		e.Season = season
		e.Episode = info.ep
		e.EpisodeEnd = info.end
		e.NewName = FormatName(series, season, info.ep, info.end, ext)
		if e.NewName == e.OldName {
			e.Status = StatusSame
			e.Reason = "已是目标名称"
		} else {
			e.Status = StatusRename
		}
		plan.Items = append(plan.Items, e)
	}

	// 冲突检测：同一目录下目标名称（忽略大小写）相同的多个文件
	type key struct{ dir, name string }
	groups := map[key][]int{}
	for i, e := range plan.Items {
		if e.Status == StatusRename || e.Status == StatusSame {
			k := key{dir: e.DirFid, name: strings.ToLower(e.NewName)}
			groups[k] = append(groups[k], i)
		}
	}
	for _, idxs := range groups {
		if len(idxs) <= 1 {
			continue
		}
		// 已有文件正好是目标名 → 它保持 same，其余标记冲突；否则全部冲突
		hasSame := false
		for _, i := range idxs {
			if plan.Items[i].Status == StatusSame {
				hasSame = true
			}
		}
		for _, i := range idxs {
			e := &plan.Items[i]
			if hasSame && e.Status == StatusSame {
				continue
			}
			e.Status = StatusConflict
			if hasSame {
				e.Reason = "目标名称已被同目录已有文件占用"
			} else {
				e.Reason = "多个文件对应同一集，请先手动处理重复文件"
			}
		}
	}

	for _, e := range plan.Items {
		switch e.Status {
		case StatusRename:
			plan.Renameable++
		case StatusSkip:
			plan.Skipped++
		case StatusConflict:
			plan.Conflicts++
		case StatusSame:
			plan.Unchanged++
		}
	}
	return plan
}
