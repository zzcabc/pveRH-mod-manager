// Package modlib 读取作者资源库，供本地管理器和 HTTP 资源服务共用。
package modlib

// ModInfo 保留旧服务的主文件链接。未提供 Files 时，管理器按单文件安装。
type ModInfo struct {
	GameVer  string    `json:"game_ver"`
	Author   string    `json:"author"`
	ModType  string    `json:"mod_type"`
	NameCN   string    `json:"name_cn"`
	NameEN   string    `json:"name_en"`
	FileName string    `json:"file_name"`
	URL      string    `json:"url"`
	Files    []ModFile `json:"files,omitempty"`
}

// ModFile 的 Path 相对 MOD 目录，始终使用正斜杠。
type ModFile struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}
