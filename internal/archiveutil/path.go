// Package archiveutil 处理资源整理和桌面安装共用的归档文件名与相对路径。
package archiveutil

import (
	"archive/zip"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ZIPEntry 优先使用 UTF-8。旧中文 ZIP 的 GBK 字节可能含反斜杠，
// 必须先解码再统一分隔符。无法解码时返回空名，交由路径检查拒绝。
func ZIPEntry(f *zip.File) (string, fs.FileMode) {
	name := f.Name
	if !utf8.ValidString(name) && f.Flags&0x800 == 0 {
		decoded, err := simplifiedchinese.GBK.NewDecoder().String(name)
		if err != nil || strings.ContainsRune(decoded, utf8.RuneError) {
			return "", 0
		}
		name = decoded
	}
	name = strings.ReplaceAll(name, "\\", "/")
	mode := f.Mode()
	// 部分 Windows 归档仅以末尾的反斜杠标记目录，未设置目录属性。
	if !mode.IsDir() && strings.HasSuffix(name, "/") {
		mode = fs.ModeDir | 0755
	}
	return name, mode
}

// ValidPath 只接受可直接落盘的相对路径，调用方另行检查各自的保留目录。
func ValidPath(name string) bool {
	if _, err := filepath.Localize(name); err != nil || strings.ContainsAny(name, ":\\\x00") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.TrimRight(part, ". ") != part {
			return false
		}
	}
	return true
}
