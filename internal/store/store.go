// Package store 负责本地持久化：配置、加密 Cookie、STRM 清单、播放记录与重命名历史。
// 全部使用 JSON 文件 + 内存互斥锁，单进程运行足够可靠，零第三方依赖。
package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ScanSummary 是一次媒体库同步的结果摘要。
type ScanSummary struct {
	At         int64  `json:"at"`
	Added      int    `json:"added"`
	Updated    int    `json:"updated"`
	Removed    int    `json:"removed"`
	Unchanged  int    `json:"unchanged"`
	Total      int    `json:"total"`
	Warning    string `json:"warning,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// TrailItem 是定位夸克文件夹的路径片段（用于界面面包屑跳转）。
type TrailItem struct {
	Fid  string `json:"fid"`
	Name string `json:"name"`
}

// Library 是一个「夸克文件夹 → 本地 STRM 子目录」的同步映射。
type Library struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	RemoteFID   string       `json:"remote_fid"`
	RemotePath  string       `json:"remote_path"`
	Trail       []TrailItem  `json:"trail,omitempty"` // 从根到 RemoteFID 的完整路径（含 fid），旧数据可为空
	LocalSubdir string       `json:"local_subdir"`
	Enabled     bool         `json:"enabled"`
	FileCount   int          `json:"file_count"`
	LastScan    *ScanSummary `json:"last_scan,omitempty"`
}

// AccountInfo 是缓存的夸克账号状态。
type AccountInfo struct {
	Nickname  string `json:"nickname,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	CheckedAt int64  `json:"checked_at,omitempty"`
}

// Config 是持久化配置（data/config.json）。
type Config struct {
	StreamKey       string       `json:"stream_key,omitempty"`
	StrmDir         string       `json:"strm_dir,omitempty"` // 用户自定义的 STRM 输出目录（空则用启动参数默认值）
	CookieEnc       string       `json:"cookie_enc,omitempty"`
	PublicBaseURL   string       `json:"public_base_url,omitempty"`
	PlayMode        string       `json:"play_mode"`
	ScanIntervalMin int          `json:"scan_interval_min"`
	Libraries       []Library    `json:"libraries"`
	Account         *AccountInfo `json:"account,omitempty"`
	ScrapeEnabled   bool         `json:"scrape_enabled,omitempty"` // 可选模块：STRM 生成后自动刮削基础元数据（默认关闭）
	ScrapeAPIKey    string       `json:"scrape_api_key,omitempty"` // TMDB 免费 API Key（v3 auth）
	ScrapeProxy     string       `json:"scrape_proxy,omitempty"`   // 访问 TMDB 使用的代理，如 http://192.168.6.4:7890
	JellyfinURL     string       `json:"jellyfin_url,omitempty"`   // Jellyfin 服务端地址，如 http://192.168.6.4:18096
	JellyfinAPIKey  string       `json:"jellyfin_api_key,omitempty"`
	JellyfinNotify  bool         `json:"jellyfin_notify,omitempty"` // 刮削任务完成后通知 Jellyfin 扫盘
}

// ScrapeRecord 是一个剧集/电影目录的刮削结果。
type ScrapeRecord struct {
	Key       string   `json:"key"`                 // 相对 STRM 根目录的路径（斜杠分隔），如 TVs/疾风劲草
	Kind      string   `json:"kind"`                // tv / movie
	Query     string   `json:"query,omitempty"`     // 自动识别的搜索名
	ManualID  int      `json:"manual_id,omitempty"` // 人工指定的 TMDB ID（0 表示自动匹配）
	MatchedID int      `json:"matched_id,omitempty"`
	Title     string   `json:"title,omitempty"`
	Year      string   `json:"year,omitempty"`
	Status    string   `json:"status"` // ok / partial / ambiguous / notfound / error
	Message   string   `json:"message,omitempty"`
	Files     []string `json:"files,omitempty"` // 由本程序写入的文件（相对 STRM 根目录），清理时只删这些
	Diag      string   `json:"diag,omitempty"`  // 内部诊断摘要（如占位标题的翻译列表原始值），仅接口返回，不在页面展示
	UpdatedAt int64    `json:"updated_at"`
}

// ManifestEntry 记录一个由本程序生成的 .strm 文件对应的夸克文件。
type ManifestEntry struct {
	Fid       string `json:"fid"`
	Name      string `json:"name"`
	Size      int64  `json:"size,omitempty"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
}

// PlayRecord 是最近播放记录。
type PlayRecord struct {
	Fid       string `json:"fid"`
	Name      string `json:"name"`
	Mode      string `json:"mode"`
	UA        string `json:"ua,omitempty"`
	At        int64  `json:"at"`
	Status    int    `json:"status"`
	Completed bool   `json:"completed,omitempty"`
}

// State 是运行态数据（data/state.json），可重建但保留可避免重复生成。
type State struct {
	Manifests map[string]map[string]ManifestEntry `json:"manifests"`
	Plays     []PlayRecord                        `json:"plays,omitempty"`
	Scrapes   map[string]ScrapeRecord             `json:"scrapes,omitempty"`
}

// RenameItem 是一次重命名中的单个文件结果。
type RenameItem struct {
	Fid     string `json:"fid"`
	DirFid  string `json:"dir_fid,omitempty"`
	OldName string `json:"old_name"`
	NewName string `json:"new_name"`
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

// RenameBatch 是一次「应用重命名」的批次记录，可用于撤销。
type RenameBatch struct {
	ID         string       `json:"id"`
	At         int64        `json:"at"`
	FolderFid  string       `json:"folder_fid"`
	FolderPath string       `json:"folder_path"`
	Series     string       `json:"series"`
	Items      []RenameItem `json:"items"`
	Undone     bool         `json:"undone,omitempty"`
	UndoneAt   int64        `json:"undone_at,omitempty"`
	UndoOK     int          `json:"undo_ok,omitempty"`
	UndoFail   int          `json:"undo_fail,omitempty"`
}

// Store 是持久化存储。
type Store struct {
	mu         sync.Mutex
	dataDir    string
	strmDir    string
	key        []byte
	cfg        Config
	state      State
	renames    []RenameBatch
	cfgPath    string
	statePath  string
	renamePath string
	keyPath    string
}

// Open 加载（或初始化）数据目录。
func Open(dataDir, strmDir string) (*Store, error) {
	for _, d := range []string{dataDir, strmDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("创建目录 %s 失败: %w", d, err)
		}
	}
	s := &Store{
		dataDir:    dataDir,
		strmDir:    strmDir,
		cfgPath:    filepath.Join(dataDir, "config.json"),
		statePath:  filepath.Join(dataDir, "state.json"),
		renamePath: filepath.Join(dataDir, "renames.json"),
		keyPath:    filepath.Join(dataDir, "secret.key"),
	}
	key, err := loadOrCreateKey(s.keyPath)
	if err != nil {
		return nil, err
	}
	s.key = key

	s.cfg = Config{PlayMode: "proxy", ScanIntervalMin: 30}
	if err := readJSON(s.cfgPath, &s.cfg); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取配置失败: %w", err)
	}
	if s.cfg.PlayMode == "" {
		s.cfg.PlayMode = "proxy"
	}
	if s.cfg.Libraries == nil {
		s.cfg.Libraries = []Library{}
	}
	// 用户在界面里自定义过 STRM 目录则优先使用；目录不可用（如挂载丢失）时回退到启动参数默认目录
	if d := strings.TrimSpace(s.cfg.StrmDir); d != "" {
		if err := os.MkdirAll(d, 0o755); err == nil {
			s.strmDir = d
		}
	}
	s.state = State{Manifests: map[string]map[string]ManifestEntry{}}
	if err := readJSON(s.statePath, &s.state); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取状态失败: %w", err)
	}
	if s.state.Manifests == nil {
		s.state.Manifests = map[string]map[string]ManifestEntry{}
	}
	if s.state.Scrapes == nil {
		s.state.Scrapes = map[string]ScrapeRecord{}
	}
	if err := readJSON(s.renamePath, &s.renames); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取重命名历史失败: %w", err)
	}
	return s, nil
}

// DataDir 返回数据目录。
func (s *Store) DataDir() string { return s.dataDir }

// StrmDir 返回当前 STRM 输出目录。
func (s *Store) StrmDir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.strmDir
}

// SetStrmDir 修改 STRM 输出目录：必须是绝对路径、可创建且可写，成功后持久化。
func (s *Store) SetStrmDir(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return errors.New("STRM 目录不能为空")
	}
	if !filepath.IsAbs(dir) {
		return errors.New("请填写绝对路径，例如 /vol1/1000/media/strm")
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("无法创建目录 %s: %v", dir, err)
	}
	f, err := os.CreateTemp(dir, ".qstrm-write-test-*")
	if err != nil {
		return fmt.Errorf("目录不可写 %s: %v", dir, err)
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)

	s.mu.Lock()
	defer s.mu.Unlock()
	if filepath.Clean(s.strmDir) == dir {
		s.cfg.StrmDir = dir
		return writeJSON(s.cfgPath, &s.cfg)
	}
	oldCfg, oldDir := s.cfg, s.strmDir
	s.cfg.StrmDir = dir
	s.strmDir = dir
	if err := writeJSON(s.cfgPath, &s.cfg); err != nil {
		s.cfg, s.strmDir = oldCfg, oldDir
		return fmt.Errorf("保存配置失败: %v", err)
	}
	return nil
}

func loadOrCreateKey(path string) ([]byte, error) {
	if b, err := os.ReadFile(path); err == nil {
		if len(b) == 32 {
			return b, nil
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, fmt.Errorf("写入密钥文件失败: %w", err)
	}
	return key, nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// RandomHex 返回 n 字节随机数的十六进制字符串。
func RandomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------- 配置 ----------

// cloneConfig 深拷贝配置，避免调用方修改与 Store 内部共享的嵌套字段（Libraries/Trail/LastScan/Account）。
func cloneConfig(c Config) Config {
	if c.Libraries != nil {
		libs := make([]Library, len(c.Libraries))
		for i, l := range c.Libraries {
			if l.Trail != nil {
				l.Trail = append([]TrailItem(nil), l.Trail...)
			}
			if l.LastScan != nil {
				cp := *l.LastScan
				l.LastScan = &cp
			}
			libs[i] = l
		}
		c.Libraries = libs
	}
	if c.Account != nil {
		a := *c.Account
		c.Account = &a
	}
	return c
}

// Config 返回配置副本。
func (s *Store) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneConfig(s.cfg)
}

// Update 在锁内修改配置并落盘；fn 返回错误时不保存。
func (s *Store) Update(fn func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := cloneConfig(s.cfg)
	if err := fn(&c); err != nil {
		return err
	}
	if c.Libraries == nil {
		c.Libraries = []Library{}
	}
	old := s.cfg
	s.cfg = c
	if err := writeJSON(s.cfgPath, &s.cfg); err != nil {
		s.cfg = old
		return fmt.Errorf("保存配置失败: %w", err)
	}
	return nil
}

// ---------- Cookie 加解密 ----------

// Encrypt 使用数据目录密钥做 AES-256-GCM 加密，返回 base64。
func (s *Store) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt 解密 Encrypt 的结果。
func (s *Store) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密文长度异常")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// ---------- STRM 清单 ----------

// Manifest 返回某个媒体库的清单副本（relPath → 条目）。
func (s *Store) Manifest(libID string) map[string]ManifestEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]ManifestEntry{}
	for k, v := range s.state.Manifests[libID] {
		out[k] = v
	}
	return out
}

// SetManifest 保存某个媒体库的清单。
func (s *Store) SetManifest(libID string, m map[string]ManifestEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m == nil {
		m = map[string]ManifestEntry{}
	}
	s.state.Manifests[libID] = m
	return writeJSON(s.statePath, &s.state)
}

// DropManifest 删除某个媒体库的清单记录。
func (s *Store) DropManifest(libID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.state.Manifests, libID)
	return writeJSON(s.statePath, &s.state)
}

// ---------- 播放记录 ----------

// AddPlay 记录一次播放（仅保留最近 30 条）。
func (s *Store) AddPlay(rec PlayRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Plays = append([]PlayRecord{rec}, s.state.Plays...)
	if len(s.state.Plays) > 30 {
		s.state.Plays = s.state.Plays[:30]
	}
	_ = writeJSON(s.statePath, &s.state)
}

// MarkPlayCompleted 把某次观看标记为已看完（按 fid 与开始时间定位）。
func (s *Store) MarkPlayCompleted(fid string, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Plays {
		if s.state.Plays[i].Fid == fid && s.state.Plays[i].At == at {
			if s.state.Plays[i].Completed {
				return
			}
			s.state.Plays[i].Completed = true
			_ = writeJSON(s.statePath, &s.state)
			return
		}
	}
}

// Plays 返回最近播放记录副本。
func (s *Store) Plays() []PlayRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]PlayRecord(nil), s.state.Plays...)
}

// ClearPlays 清空最近播放记录并落盘，返回清除条数。
func (s *Store) ClearPlays() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.state.Plays)
	if n == 0 {
		return 0, nil
	}
	s.state.Plays = nil
	return n, writeJSON(s.statePath, &s.state)
}

// ---------- 刮削记录 ----------

// Scrapes 返回全部刮削记录副本（key → 记录）。
func (s *Store) Scrapes() map[string]ScrapeRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]ScrapeRecord, len(s.state.Scrapes))
	for k, v := range s.state.Scrapes {
		cp := v
		cp.Files = append([]string(nil), v.Files...)
		out[k] = cp
	}
	return out
}

// GetScrape 返回单个刮削记录。
func (s *Store) GetScrape(key string) (ScrapeRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.state.Scrapes[key]
	if !ok {
		return ScrapeRecord{}, false
	}
	v.Files = append([]string(nil), v.Files...)
	return v, true
}

// PutScrape 写入（或更新）一个刮削记录并落盘。
func (s *Store) PutScrape(rec ScrapeRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Scrapes == nil {
		s.state.Scrapes = map[string]ScrapeRecord{}
	}
	s.state.Scrapes[rec.Key] = rec
	return writeJSON(s.statePath, &s.state)
}

// DeleteScrape 删除一个刮削记录并落盘。
func (s *Store) DeleteScrape(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.state.Scrapes, key)
	return writeJSON(s.statePath, &s.state)
}

// ClearScrapes 清除全部刮削记录并落盘（不删除已写入的 NFO/图片），返回清除的条数。
func (s *Store) ClearScrapes() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.state.Scrapes)
	if n == 0 {
		return 0, nil
	}
	s.state.Scrapes = map[string]ScrapeRecord{}
	return n, writeJSON(s.statePath, &s.state)
}

// ---------- 重命名历史 ----------

// Renames 返回最近的重命名批次（新的在前）。
func (s *Store) Renames() []RenameBatch {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RenameBatch, len(s.renames))
	copy(out, s.renames)
	return out
}

// ClearRenames 清空重命名历史并落盘，返回清除条数。
func (s *Store) ClearRenames() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.renames)
	if n == 0 {
		return 0, nil
	}
	s.renames = nil
	return n, writeJSON(s.renamePath, &s.renames)
}

// AddRenameBatch 新增一个批次（最多保留 50 个）。
func (s *Store) AddRenameBatch(b RenameBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renames = append([]RenameBatch{b}, s.renames...)
	if len(s.renames) > 50 {
		s.renames = s.renames[:50]
	}
	return writeJSON(s.renamePath, &s.renames)
}

// UpdateRenameBatch 修改指定批次并落盘。
func (s *Store) UpdateRenameBatch(id string, fn func(*RenameBatch) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.renames {
		if s.renames[i].ID == id {
			if err := fn(&s.renames[i]); err != nil {
				return err
			}
			return writeJSON(s.renamePath, &s.renames)
		}
	}
	return errors.New("未找到该重命名记录")
}

// NowMS 返回当前毫秒时间戳。
func NowMS() int64 { return time.Now().UnixMilli() }
