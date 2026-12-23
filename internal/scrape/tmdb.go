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
	if q == nil {
		q = url.Values{}
	}
	q.Set("api_key", t.apiKey)
	q.Set("language", "zh-CN")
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
}

func (t *TMDB) TVDetails(ctx context.Context, id int) (*TVDetails, error) {
	q := url.Values{}
	q.Set("append_to_response", "credits,aggregate_credits,external_ids,content_ratings,images,keywords")
	q.Set("include_image_language", "zh,en,null")
	var out TVDetails
	if err := t.getJSON(ctx, "/tv/"+strconv.Itoa(id), q, &out); err != nil {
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
	var out SeasonDetails
	path := "/tv/" + strconv.Itoa(id) + "/season/" + strconv.Itoa(season)
	if err := t.getJSON(ctx, path, nil, &out); err != nil {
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
}

func (t *TMDB) MovieDetails(ctx context.Context, id int) (*MovieDetails, error) {
	q := url.Values{}
	q.Set("append_to_response", "credits,keywords,release_dates,images,external_ids")
	q.Set("include_image_language", "zh,en,null")
	var out MovieDetails
	if err := t.getJSON(ctx, "/movie/"+strconv.Itoa(id), q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
