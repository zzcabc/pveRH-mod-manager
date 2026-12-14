package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// ===== MOD 模型 =====

// LocalModItem 本地 MOD 条目
type LocalModItem struct {
	DirName     string   `json:"dir_name"`     // 目录原始名
	DisplayName string   `json:"display_name"` // 显示中文名
	Author      string   `json:"author"`
	Version     string   `json:"version"`
	Category    string   `json:"category"` // 植物MOD / 僵尸MOD / ...
	SourcePath  string   `json:"source_path"`
	DllNames    []string `json:"dll_names"`            // MOD 包含的 dll 文件名
	PackageID   string   `json:"package_id,omitempty"` // 受管理的整包标识
	GamePath    string   `json:"game_path,omitempty"`
	Files       []string `json:"files,omitempty"` // 受管理包内相对 BepInEx 的文件路径
}

// ===== MOD 类别 =====

var modCategories = []string{"植物MOD", "僵尸MOD", "皮肤MOD", "关卡", "其他"}

// 已安装列表由安装记录和旧插件目录两部分组成，整个扫描期间不能切换磁盘状态。
var modsMu sync.Mutex

func isFrameworkDLL(name string) bool {
	switch strings.ToLower(name) {
	case "customizelib.bepinex.dll", "customizelib.bepinex.new.dll", "mengxilib.bepinex.dll",
		"il2cppinterop.common.dll", "il2cppinterop.runtime.dll", "hengmingmodslib.dll":
		return true
	}
	return false
}

// ===== 本地 MOD 扫描 =====

// ScanLocalMods 扫描 MOD 目录中匹配版本的 MOD
// 返回按类别分组的映射
func ScanLocalMods(modPath string, version string) (map[string][]LocalModItem, error) {
	result := make(map[string][]LocalModItem)
	for _, cat := range modCategories {
		result[cat] = []LocalModItem{}
	}

	if !DirExists(modPath) {
		return result, nil
	}

	authorDirs, err := os.ReadDir(modPath)
	if err != nil {
		return nil, fmt.Errorf("读取 MOD 目录失败: %w", err)
	}

	for _, authorDir := range authorDirs {
		if !authorDir.IsDir() {
			continue
		}
		author := authorDir.Name()
		authorPath := filepath.Join(modPath, author)

		verDirs, err := os.ReadDir(authorPath)
		if err != nil {
			continue
		}

		for _, verDir := range verDirs {
			if !verDir.IsDir() {
				continue
			}

			if !MatchVersionDir(verDir.Name(), version) {
				continue
			}

			verPath := filepath.Join(authorPath, verDir.Name())
			extractedVer := ExtractVersion(verDir.Name())

			// 遍历类别目录
			for _, cat := range modCategories {
				catPath := filepath.Join(verPath, cat)
				if !DirExists(catPath) {
					continue
				}

				modDirs, err := os.ReadDir(catPath)
				if err != nil {
					continue
				}

				for _, modDir := range modDirs {
					if !modDir.IsDir() {
						continue
					}

					modPath := filepath.Join(catPath, modDir.Name())
					files, err := localPackageFiles(modPath)
					if err != nil {
						fmt.Printf("[MOD] 跳过无法读取的包 %s: %v\n", modPath, err)
						continue
					}
					if len(files) == 0 {
						continue
					}
					item := LocalModItem{
						DirName:     modDir.Name(),
						DisplayName: ParseDisplayName(modDir.Name()),
						Author:      author,
						Version:     extractedVer,
						Category:    cat,
						SourcePath:  modPath,
					}
					item.PackageID = packageID(item)
					for target := range files {
						item.Files = append(item.Files, target)
						if isPluginDLL(target) {
							item.DllNames = append(item.DllNames, path.Base(target))
						}
					}
					sort.Strings(item.Files)
					// 列表用第一个 DLL 代表整个包，公共依赖排在实际插件之后。
					sort.Slice(item.DllNames, func(i, j int) bool {
						a, b := item.DllNames[i], item.DllNames[j]
						if isFrameworkDLL(a) != isFrameworkDLL(b) {
							return !isFrameworkDLL(a)
						}
						return a < b
					})
					result[cat] = append(result[cat], item)
				}
			}
		}
	}

	// 排序每类列表
	for _, items := range result {
		sort.Slice(items, func(i, j int) bool {
			if items[i].Author != items[j].Author {
				return items[i].Author < items[j].Author
			}
			return items[i].DisplayName < items[j].DisplayName
		})
	}

	return result, nil
}

// ScanInstalledMods 每个受管理包只显示一次，未纳入记录的旧插件仍按原路径列出。
func ScanInstalledMods(gamePath string) (map[string][]LocalModItem, error) {
	modsMu.Lock()
	defer modsMu.Unlock()
	return scanInstalled(gamePath)
}

func scanInstalled(gamePath string) (map[string][]LocalModItem, error) {
	result := make(map[string][]LocalModItem)
	for _, cat := range modCategories {
		result[cat] = []LocalModItem{}
	}
	packages, err := managedPackages(gamePath)
	if err != nil {
		return nil, err
	}
	covered := coveredPluginEntries(packages)
	for _, item := range packages {
		result[item.Category] = append(result[item.Category], item)
	}
	pluginsPath := filepath.Join(gamePath, "BepInEx", "plugins")
	entries, err := os.ReadDir(pluginsPath)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 plugins 目录失败: %w", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if covered[strings.ToLower(name)] || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if !entry.IsDir() {
			if !strings.EqualFold(filepath.Ext(name), ".dll") || isFrameworkDLL(name) {
				continue
			}
			name = strings.TrimSuffix(name, filepath.Ext(name))
		}
		category := guessCategory(name)
		result[category] = append(result[category], LocalModItem{
			DirName: name, DisplayName: ParseDisplayName(name), Category: category,
			SourcePath: filepath.Join(pluginsPath, entry.Name()),
		})
	}
	return result, nil
}

// 旧插件按 plugins 直属条目移除，不能连带删除包内文件或刚还原的原件。
func coveredPluginEntries(packages []LocalModItem) map[string]bool {
	covered := make(map[string]bool)
	for _, item := range packages {
		for _, file := range item.Files {
			if dir, sub, ok := strings.Cut(file, "/"); ok && strings.EqualFold(dir, "plugins") {
				top, _, _ := strings.Cut(sub, "/")
				covered[strings.ToLower(top)] = true
			}
		}
	}
	return covered
}

// ===== MOD 操作 =====

// InstallLocalMod 安装完整本地目录，记录与在线安装一致的归属信息。
func InstallLocalMod(item LocalModItem, gamePath string) error {
	files, err := localPackageFiles(item.SourcePath)
	if err != nil {
		return fmt.Errorf("读取 MOD 目录失败: %w", err)
	}
	item.DirName = filepath.Base(item.SourcePath)
	if item.DisplayName == "" {
		item.DisplayName = ParseDisplayName(item.DirName)
	}
	return installPackage(gamePath, item, files)
}

func GetModDllNames(sourcePath string) []string {
	var names []string
	files, _ := localPackageFiles(sourcePath)
	for file := range files {
		if isPluginDLL(file) {
			names = append(names, path.Base(file))
		}
	}
	sort.Strings(names)
	return names
}

func IsModInstalled(sourcePath, gamePath string) bool {
	files, err := localPackageFiles(sourcePath)
	if err != nil || len(files) == 0 {
		return false
	}
	for name := range files {
		if !FileExists(filepath.Join(gamePath, "BepInEx", filepath.FromSlash(name))) {
			return false
		}
	}
	return true
}

func UninstallMod(item LocalModItem) error {
	modsMu.Lock()
	defer modsMu.Unlock()
	if item.PackageID != "" {
		return removePackage(item)
	}
	// 兼容历史条目。重新核对它仍是列表中可单独移除的旧插件，避免旧页面误删整包内容。
	plugins := filepath.Dir(item.SourcePath)
	bep := filepath.Dir(plugins)
	if !strings.EqualFold(filepath.Base(plugins), "plugins") || !strings.EqualFold(filepath.Base(bep), "BepInEx") {
		return fmt.Errorf("不是有效的已安装插件路径，请刷新列表")
	}
	rows, err := scanInstalled(filepath.Dir(bep))
	if err != nil {
		return err
	}
	for _, entries := range rows {
		for _, actual := range entries {
			if actual.PackageID == "" && actual.SourcePath == item.SourcePath {
				return RemovePath(actual.SourcePath)
			}
		}
	}
	return fmt.Errorf("该插件已被移除或属于整包，请刷新列表")
}

// UninstallAllMods 先按清单移除受管理包，其余旧插件沿用原有的清理方式。
func UninstallAllMods(gamePath string) error {
	modsMu.Lock()
	defer modsMu.Unlock()
	packages, err := managedPackages(gamePath)
	if err != nil {
		return err
	}
	covered := coveredPluginEntries(packages)
	for _, item := range packages {
		if err := removePackage(item); err != nil {
			return err
		}
	}
	pluginsPath := filepath.Join(gamePath, "BepInEx", "plugins")
	if !DirExists(pluginsPath) {
		return nil
	}

	fmt.Printf("清空全部 MOD: %s\n", pluginsPath)

	entries, err := os.ReadDir(pluginsPath)
	if err != nil {
		return fmt.Errorf("读取 plugins 目录失败: %w", err)
	}

	for _, entry := range entries {
		if covered[strings.ToLower(entry.Name())] {
			continue
		}
		itemPath := filepath.Join(pluginsPath, entry.Name())
		if err := RemovePath(itemPath); err != nil {
			return fmt.Errorf("删除 %s 失败: %w", entry.Name(), err)
		}
	}

	return nil
}

// ===== 辅助 =====

// guessCategory 根据目录名猜测 MOD 类别
func guessCategory(dirName string) string {
	dirNameLower := filepath.Base(dirName)

	// 包含特定关键词则归类
	catKeywords := map[string]string{
		"僵尸":     "僵尸MOD",
		"zombie": "僵尸MOD",
		"皮肤":     "皮肤MOD",
		"skin":   "皮肤MOD",
		"关卡":     "关卡",
		"level":  "关卡",
		"植物":     "植物MOD",
		"plant":  "植物MOD",
	}

	for keyword, cat := range catKeywords {
		if contains(dirNameLower, keyword) {
			return cat
		}
	}

	return "植物MOD" // 默认归类植物MOD
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
