package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pveRH-mod-manager/internal/modlib"
)

// ===== 修改器模型 =====

// ModifierPack 修改器包信息
type ModifierPack struct {
	FileName   string `json:"file_name"`   // zip 文件名
	Version    string `json:"version"`     // 匹配的版本
	Author     string `json:"author"`      // 所属作者
	SourcePath string `json:"source_path"` // zip 完整路径
}

// ===== 修改器扫描 =====

// FindModifier 在 MOD 目录中搜索匹配目标版本的修改器 zip
// 搜索路径：{modPath}/{作者}/{作者}-{version}/修改器/
func FindModifier(modPath string, version string) (*ModifierPack, error) {
	if !DirExists(modPath) {
		return nil, fmt.Errorf("MOD 目录不存在: %s", modPath)
	}

	dirs, err := modlib.Local.VersionDirs(modPath, "")
	if err != nil {
		return nil, fmt.Errorf("读取 MOD 目录失败: %w", err)
	}
	for _, dir := range dirs {
		if !modlib.Local.MatchesVersion(dir.Version, version) {
			continue
		}
		parent := filepath.Join(dir.Path, modlib.ModifierCategory)
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			// 兼容修改器直属 ZIP 和子目录中的 ZIP，按原目录顺序选取首个匹配项。
			folder, files := parent, []os.DirEntry{entry}
			if entry.IsDir() {
				folder = filepath.Join(parent, entry.Name())
				files, err = os.ReadDir(folder)
				if err != nil {
					continue
				}
			}
			for _, file := range files {
				if !file.IsDir() && strings.HasSuffix(strings.ToLower(file.Name()), ".zip") && matchModifierZip(file.Name(), version) {
					return &ModifierPack{
						FileName:   file.Name(),
						Version:    version,
						Author:     dir.Author,
						SourcePath: filepath.Join(folder, file.Name()),
					}, nil
				}
			}
		}
	}

	return nil, fmt.Errorf("未找到匹配版本 %s 的修改器 zip", version)
}

// FindAllModifiers 搜索所有可用的修改器（不限版本）
func FindAllModifiers(modPath string) []ModifierPack {
	var packs []ModifierPack

	if !DirExists(modPath) {
		return packs
	}

	dirs, _ := modlib.Local.VersionDirs(modPath, "")
	for _, dir := range dirs {
		modifierDir := filepath.Join(dir.Path, modlib.ModifierCategory)
		if !DirExists(modifierDir) {
			continue
		}
		// 搜索全部修改器时保留任意深度的子目录。
		filepath.Walk(modifierDir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			if strings.HasSuffix(strings.ToLower(info.Name()), ".zip") && matchModifierZip(info.Name(), dir.Version) {
				packs = append(packs, ModifierPack{
					FileName:   info.Name(),
					Version:    dir.Version,
					Author:     dir.Author,
					SourcePath: path,
				})
			}
			return nil
		})
	}

	return packs
}

// ===== 修改器安装 =====

// InstallModifier 安装修改器：解压到游戏目录
func InstallModifier(pack ModifierPack, gamePath string) error {
	fmt.Printf("安装修改器: %s (版本 %s, 作者 %s)\n", pack.FileName, pack.Version, pack.Author)
	fmt.Printf("解压到: %s\n", gamePath)

	if err := Unzip(pack.SourcePath, gamePath); err != nil {
		return fmt.Errorf("安装修改器失败: %w", err)
	}

	return nil
}

// ===== 辅助 =====

// matchModifierZip 判断文件名是否匹配 PvZRHModfiedFor{版本}[].zip 格式
func matchModifierZip(fileName, version string) bool {
	name := strings.ToLower(fileName)

	// 标准格式：PvZRHModfiedFor3.7【...】.zip
	expected := strings.ToLower(fmt.Sprintf("PvZRHModfiedFor%s", version))
	if strings.Contains(name, expected) {
		return true
	}

	// 不带版本后缀的格式（如 PvZRHModfied【26-6-28更新】.exe）
	// 只要包含 PvZRHModfied 即视为修改器
	if strings.Contains(name, strings.ToLower("PvZRHModfied")) {
		return true
	}

	return false
}
