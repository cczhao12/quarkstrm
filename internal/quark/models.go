package quark

// File 是夸克网盘中的一个文件或目录。
type File struct {
	Fid        string `json:"fid"`
	FileName   string `json:"file_name"`
	PdirFid    string `json:"pdir_fid"`
	Size       int64  `json:"size"`
	File       bool   `json:"file"`
	Dir        bool   `json:"dir"`
	Category   int    `json:"category"`
	FormatType string `json:"format_type"`
	UpdatedAt  int64  `json:"updated_at"`
	CreatedAt  int64  `json:"created_at"`
}

// IsDir 判断是否为目录。夸克接口用 file=false 表示目录。
func (f File) IsDir() bool { return !f.File }

// Account 是夸克账号信息。
type Account struct {
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	UID      string `json:"uid,omitempty"`
}
