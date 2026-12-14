// Package assets 提供桌面管理器的内嵌页面和默认框架清单。
package assets

import "embed"

//go:embed frontend/* gamefile.json
var Files embed.FS
