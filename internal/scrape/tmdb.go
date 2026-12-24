// Package scrape 提供可选的内置刮削模块：仅使用 TMDB 免费 API，
// 为已生成的 STRM 目录补齐 NFO 与图片，只补缺、不覆盖已有文件。
package scrape

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAPIBase = "https://api.themoviedb.org/3"
	defaultImgBase = "https://image.tmdb.org/t/p/original"
	// PublicImageBase 是写入 NFO 的远程图片地址前缀（与 TMM 输出保持一致），由 Jellyfin 自行拉取。
	PublicImageBase   = "https://image.tmdb.org/t/p/original"
	PublicProfileBase = "https://image.tmdb.org/t/p/h632"
)

// TMDB 是 TMDB v3 免费 API 的最小客户端。
type TMDB struct {
	apiKey  string
	apiBase string
	imgBase string
	hc      *http.Client
}

// NewTMDB 创建客户端；proxy 非空时所有请求（含图片下载）走该代理。
func NewTMDB(apiKey, proxy string) (*TMDB, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errors.New("尚未填写 TMDB API Key")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if p := strings.TrimSpace(proxy); p != "" {
		pu, err := url.Parse(p)
		if err != nil || pu.Host == "" {
			return nil, errors.New("代理地址格式不正确，应类似 http://192.168.6.4:7890")
		}
		tr.Proxy = http.ProxyURL(pu)
	} else {
		tr.Proxy = http.ProxyFromEnvironment
	}
	return &TMDB{
		apiKey:  apiKey,
		apiBase: defaultAPIBase,
		imgBase: defaultImgBase,
		hc:      &http.Client{Timeout: 60 * time.Second, Transport: tr},
	}, nil
}

// SetEndpoints 覆盖 API 与图片地址（测试用）。
func (t *TMDB) SetEndpoints(apiBase, imgBase string) {
	if apiBase != "" {
		t.apiBase = strings.TrimRight(apiBase, "/")
	}
	if imgBase != "" {
		t.imgBase = strings.TrimRight(imgBase, "/")
	}
}

func (t *TMDB) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	return t.getJSONLang(ctx, path, q, "zh-CN", out)
}

func (t *TMDB) getJSONLang(ctx context.Context, path string, q url.Values, lang string, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("api_key", t.apiKey)
	q.Set("language", lang)
	// 每次请求带唯一参数穿透 CDN 缓存：避免热播剧刚补录的数据在公共 API 缓存里滞后（QS 刮削请求量小，不做结果缓存）
	q.Set("cb", strconv.FormatInt(time.Now().UnixNano(), 10))
	u := t.apiBase + path + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := t.hc.Do(req)
	if err != nil {
		return fmt.Errorf("连接 TMDB 失败（国内网络需在设置中填写代理）: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("读取 TMDB 响应失败: %v", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("TMDB API Key 无效（401），请检查设置中的 Key")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("TMDB 返回异常状态 %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解析 TMDB 响应失败: %v", err)
	}
	return nil
}

// Download 下载图片到内存（单个文件上限 maxBytes）。
func (t *TMDB) Download(ctx context.Context, filePath string, maxBytes int64) ([]byte, error) {
	if !strings.HasPrefix(filePath, "/") {
		filePath = "/" + filePath
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.imgBase+filePath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := t.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载图片失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载图片返回状态 %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("下载图片中断: %v", err)
	}
	if int64(len(b)) > maxBytes {
		return nil, errors.New("图片超过大小上限")
	}
	if len(b) == 0 {
		return nil, errors.New("图片内容为空")
	}
	return b, nil
}

type videoInfo struct {
	Key      string `json:"key"`
	Site     string `json:"site"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Official bool   `json:"official"`
	ISO6391  string `json:"iso_639_1"`
}

type videoList struct {
	Results []videoInfo `json:"results"`
}

// ---------- 通用类型 ----------

type named struct {
	Name string `json:"name"`
}

type person struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ProfilePath string `json:"profile_path"`
}

type imageInfo struct {
	FilePath string `json:"file_path"`
	ISO6391  string `json:"iso_639_1"`
}

type externalIDs struct {
	IMDbID   string `json:"imdb_id"`
	TvdbID   int    `json:"tvdb_id"`
	TvrageID int    `json:"tvrage_id"`
}

type castMember struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	ProfilePath string `json:"profile_path"`
	Order       int    `json:"order"`
}

type crewMember struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	Department  string `json:"department"`
	ProfilePath string `json:"profile_path"`
}

type credits struct {
	Cast []castMember `json:"cast"`
	Crew []crewMember `json:"crew"`
}

type aggRole struct {
	Character string `json:"character"`
}

type aggCast struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	ProfilePath string    `json:"profile_path"`
	Roles       []aggRole `json:"roles"`
}

type aggCrew struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	ProfilePath string `json:"profile_path"`
}

// ---------- 搜索 ----------

type TVSearchResult struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	OriginalName string  `json:"original_name"`
	FirstAirDate string  `json:"first_air_date"`
	Overview     string  `json:"overview"`
	Popularity   float64 `json:"popularity"`
	PosterPath   string  `json:"poster_path"`
}

func (t *TMDB) SearchTV(ctx context.Context, query, year string) ([]TVSearchResult, error) {
	q := url.Values{}
	q.Set("query", query)
	if year != "" {
		q.Set("first_air_date_year", year)
	}
	var out struct {
		Results []TVSearchResult `json:"results"`
	}
	if err := t.getJSON(ctx, "/search/tv", q, &out); err != nil {
		return nil, err
	}
	return out.Results, nil
}

type MovieSearchResult struct {
	ID            int     `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	ReleaseDate   string  `json:"release_date"`
	Overview      string  `json:"overview"`
	Popularity    float64 `json:"popularity"`
	PosterPath    string  `json:"poster_path"`
}

func (t *TMDB) SearchMovie(ctx context.Context, query, year string) ([]MovieSearchResult, error) {
	q := url.Values{}
	q.Set("query", query)
	if year != "" {
		q.Set("year", year)
	}
	var out struct {
		Results []MovieSearchResult `json:"results"`
	}
	if err := t.getJSON(ctx, "/search/movie", q, &out); err != nil {
		return nil, err
	}
	return out.Results, nil
}

// ---------- 详情 ----------

type seasonBrief struct {
	SeasonNumber int    `json:"season_number"`
	Name         string `json:"name"`
	Overview     string `json:"overview"`
	PosterPath   string `json:"poster_path"`
	AirDate      string `json:"air_date"`
	EpisodeCount int    `json:"episode_count"`
}

type contentRating struct {
	ISO31661 string `json:"iso_3166_1"`
	Rating   string `json:"rating"`
}

// TVDetails 是 /tv/{id} 的响应。
type TVDetails struct {
	ID                  int           `json:"id"`
	Name                string        `json:"name"`
	OriginalName        string        `json:"original_name"`
	Overview            string        `json:"overview"`
	Tagline             string        `json:"tagline"`
	VoteAverage         float64       `json:"vote_average"`
	VoteCount           int           `json:"vote_count"`
	FirstAirDate        string        `json:"first_air_date"`
	LastAirDate         string        `json:"last_air_date"`
	EpisodeRunTime      []int         `json:"episode_run_time"`
	Status              string        `json:"status"`
	PosterPath          string        `json:"poster_path"`
	BackdropPath        string        `json:"backdrop_path"`
	Genres              []named       `json:"genres"`
	Networks            []named       `json:"networks"`
	ProductionCompanies []named       `json:"production_companies"`
	OriginCountry       []string      `json:"origin_country"`
	Seasons             []seasonBrief `json:"seasons"`
	NumberOfSeasons     int           `json:"number_of_seasons"`
	CreatedBy           []person      `json:"created_by"`
	ExternalIDs         externalIDs   `json:"external_ids"`
	ContentRatings      struct {
		Results []contentRating `json:"results"`
	} `json:"content_ratings"`
	Images struct {
		Logos []imageInfo `json:"logos"`
	} `json:"images"`
	AggregateCredits struct {
		Cast []aggCast `json:"cast"`
		Crew []aggCrew `json:"crew"`
	} `json:"aggregate_credits"`
	Credits  credits `json:"credits"`
	Keywords struct {
		Results []named `json:"results"`
	} `json:"keywords"`
	Videos       videoList `json:"videos"`
	EnglishTitle string    `json:"-"` // en-US 名称，仅当与中文名不同时填写
}

func (t *TMDB) TVDetails(ctx context.Context, id int) (*TVDetails, error) {
	return t.TVDetailsIn(ctx, id, "zh-CN")
}

// TVDetailsIn 按指定语言获取剧集详情（en-US 用于补齐分集缺失的标题/简介与英文标题）。
func (t *TMDB) TVDetailsIn(ctx context.Context, id int, lang string) (*TVDetails, error) {
	q := url.Values{}
	q.Set("append_to_response", "credits,aggregate_credits,external_ids,content_ratings,images,keywords,videos")
	q.Set("include_image_language", "zh,en,null")
	var out TVDetails
	if err := t.getJSONLang(ctx, "/tv/"+strconv.Itoa(id), q, lang, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Episode 是季详情里的单集。
type Episode struct {
	ID            int          `json:"id"`
	SeasonNumber  int          `json:"season_number"`
	EpisodeNumber int          `json:"episode_number"`
	Name          string       `json:"name"`
	Overview      string       `json:"overview"`
	AirDate       string       `json:"air_date"`
	StillPath     string       `json:"still_path"`
	Runtime       int          `json:"runtime"`
	VoteAverage   float64      `json:"vote_average"`
	VoteCount     int          `json:"vote_count"`
	Crew          []crewMember `json:"crew"`
	EnglishTitle  string       `json:"-"` // en-US 分集名，仅当与最终标题不同时填写
}

// SeasonDetails 是 /tv/{id}/season/{n} 的响应。
type SeasonDetails struct {
	ID           int       `json:"id"`
	SeasonNumber int       `json:"season_number"`
	Name         string    `json:"name"`
	Overview     string    `json:"overview"`
	PosterPath   string    `json:"poster_path"`
	AirDate      string    `json:"air_date"`
	Episodes     []Episode `json:"episodes"`
}

func (t *TMDB) SeasonDetails(ctx context.Context, id, season int) (*SeasonDetails, error) {
	return t.SeasonDetailsIn(ctx, id, season, "zh-CN")
}

// SeasonDetailsIn 按指定语言获取季详情。
func (t *TMDB) SeasonDetailsIn(ctx context.Context, id, season int, lang string) (*SeasonDetails, error) {
	var out SeasonDetails
	path := "/tv/" + strconv.Itoa(id) + "/season/" + strconv.Itoa(season)
	if err := t.getJSONLang(ctx, path, nil, lang, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EpisodeImagesResult 是 /tv/{id}/season/{s}/episode/{e}/images 的最小响应。
type EpisodeImagesResult struct {
	Stills []imageInfo `json:"stills"`
}

// EpisodeImages 获取单集剧照列表（用于 still_path 为空时的回退）。
func (t *TMDB) EpisodeImages(ctx context.Context, id, season, episode int) (*EpisodeImagesResult, error) {
	var out EpisodeImagesResult
	p := fmt.Sprintf("/tv/%d/season/%d/episode/%d/images", id, season, episode)
	if err := t.getJSON(ctx, p, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EpisodeTranslation 是一条分集翻译记录（兼容 data.name 与顶层 name 两种结构）。
type EpisodeTranslation struct {
	ISO6391  string `json:"iso_639_1"`
	ISO31661 string `json:"iso_3166_1"`
	Name     string `json:"name"`
	Data     struct {
		Name     string `json:"name"`
		Overview string `json:"overview"`
	} `json:"data"`
	OverviewText string `json:"overview"`
}

func (tr EpisodeTranslation) Title() string {
	if strings.TrimSpace(tr.Data.Name) != "" {
		return tr.Data.Name
	}
	return tr.Name
}

func (tr EpisodeTranslation) Plot() string {
	if tr.Data.Overview != "" {
		return tr.Data.Overview
	}
	return tr.OverviewText
}

// EpisodeExtra 是单集详情 + append_to_response=translations 的响应。
type EpisodeExtra struct {
	Name         string          `json:"name"`
	Overview     string          `json:"overview"`
	StillPath    string          `json:"still_path"`
	Translations json.RawMessage `json:"translations"`
	Results      json.RawMessage `json:"results"`
}

// ParseTranslations 兼容数组、{results:[...]} 包装、按语言键对象等多种返回形态，返回解析结果与原始片段。
func (e *EpisodeExtra) ParseTranslations() ([]EpisodeTranslation, string) {
	raw := e.Translations
	if len(raw) == 0 {
		raw = e.Results
	}
	if len(raw) == 0 {
		return nil, "(无 translations 字段)"
	}
	clip := string(raw)
	if len(clip) > 600 {
		clip = clip[:600]
	}
	var list []EpisodeTranslation
	if err := json.Unmarshal(raw, &list); err == nil && list != nil {
		return list, clip
	}
	var wrap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, clip
	}
	for _, k := range []string{"results", "translations", "items", "data"} {
		if sub, ok := wrap[k]; ok {
			if err := json.Unmarshal(sub, &list); err == nil && list != nil {
				return list, clip
			}
		}
	}
	// 按语言键索引的对象（如 {"zh-CN":{...},"en-US":{...}}）
	for key, val := range wrap {
		var item EpisodeTranslation
		if err := json.Unmarshal(val, &item); err != nil {
			continue
		}
		if item.ISO6391 == "" {
			parts := strings.SplitN(key, "-", 2)
			item.ISO6391 = parts[0]
			if len(parts) == 2 {
				item.ISO31661 = parts[1]
			}
		}
		list = append(list, item)
	}
	return list, clip
}

// EpisodeDetailsExtra 获取单集详情与全部语言翻译列表。
func (t *TMDB) EpisodeDetailsExtra(ctx context.Context, id, season, episode int) (*EpisodeExtra, error) {
	q := url.Values{}
	q.Set("append_to_response", "translations")
	var out EpisodeExtra
	p := fmt.Sprintf("/tv/%d/season/%d/episode/%d", id, season, episode)
	if err := t.getJSON(ctx, p, q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

type releaseDateItem struct {
	Certification string `json:"certification"`
	Type          int    `json:"type"`
}

type releaseDateResult struct {
	ISO31661     string            `json:"iso_3166_1"`
	ReleaseDates []releaseDateItem `json:"release_dates"`
}

// MovieDetails 是 /movie/{id} 的响应。
type MovieDetails struct {
	ID                  int     `json:"id"`
	Title               string  `json:"title"`
	OriginalTitle       string  `json:"original_title"`
	Overview            string  `json:"overview"`
	Tagline             string  `json:"tagline"`
	Runtime             int     `json:"runtime"`
	ReleaseDate         string  `json:"release_date"`
	VoteAverage         float64 `json:"vote_average"`
	VoteCount           int     `json:"vote_count"`
	PosterPath          string  `json:"poster_path"`
	BackdropPath        string  `json:"backdrop_path"`
	IMDbID              string  `json:"imdb_id"`
	Genres              []named `json:"genres"`
	ProductionCompanies []named `json:"production_companies"`
	ProductionCountries []struct {
		ISO31661 string `json:"iso_3166_1"`
		Name     string `json:"name"`
	} `json:"production_countries"`
	OriginCountry []string    `json:"origin_country"`
	Credits       credits     `json:"credits"`
	ExternalIDs   externalIDs `json:"external_ids"`
	Keywords      struct {
		Keywords []named `json:"keywords"`
	} `json:"keywords"`
	ReleaseDates struct {
		Results []releaseDateResult `json:"results"`
	} `json:"release_dates"`
	Images struct {
		Logos []imageInfo `json:"logos"`
	} `json:"images"`
	Videos       videoList `json:"videos"`
	EnglishTitle string    `json:"-"` // en-US 片名，仅当与中文名不同时填写
}

func (t *TMDB) MovieDetails(ctx context.Context, id int) (*MovieDetails, error) {
	return t.MovieDetailsIn(ctx, id, "zh-CN")
}

// MovieDetailsIn 按指定语言获取电影详情。
func (t *TMDB) MovieDetailsIn(ctx context.Context, id int, lang string) (*MovieDetails, error) {
	q := url.Values{}
	q.Set("append_to_response", "credits,keywords,release_dates,images,external_ids,videos")
	q.Set("include_image_language", "zh,en,null")
	var out MovieDetails
	if err := t.getJSONLang(ctx, "/movie/"+strconv.Itoa(id), q, lang, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
