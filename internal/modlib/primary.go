package modlib

import (
	"path"
	"strings"
)

// IsFrameworkDLL 只影响主文件选择和旧插件展示，整包清单始终保留这些依赖。
func (view View) IsFrameworkDLL(name string) bool {
	switch strings.ToLower(name) {
	case "customizelib.bepinex.dll", "customizelib.bepinex.new.dll", "mengxilib.bepinex.dll",
		"il2cppinterop.common.dll", "il2cppinterop.runtime.dll":
		return true
	case "hengmingmodslib.dll":
		return view == Local
	case "0harmony.dll", "asmresolver.dll", "bepinex.core.dll", "bepinex.preloader.core.dll",
		"bepinex.unity.common.dll", "bepinex.unity.il2cpp.dll", "il2cppinterop.generator.dll",
		"il2cppinterop.harmonysupport.dll":
		return view == Server
	}
	return false
}

// PrimaryPriority 返回主文件优先级。已安装路径相对 BepInEx，优先选择
// plugins 下的实际插件。服务端路径相对原包，不单独发布核心库和前置。
func (view View) PrimaryPriority(relative string, skinAsset bool) int {
	lower := strings.ToLower(relative)
	if view == Local && !strings.HasPrefix(lower, "plugins/") {
		return 0
	}
	if view == Server && (strings.Contains("/"+lower, "/bepinex/core/") ||
		strings.HasPrefix(lower, "license/") || path.Base(lower) == "license") {
		return 0
	}
	if view.IsFrameworkDLL(path.Base(lower)) {
		if view == Local {
			return 2
		}
		return 0
	}
	ext := path.Ext(lower)
	if ext == ".dll" {
		if strings.Contains("/"+lower, "/plugins/") {
			return 4
		}
		return 3
	}
	if view == Local {
		return 1
	}
	switch ext {
	case ".zip", ".rar", ".exe", ".apk":
		return 2
	case ".txt", ".md", ".pdf", ".url", ".ini", ".log":
		return 0
	}
	if skinAsset {
		return 1
	}
	return 0
}
