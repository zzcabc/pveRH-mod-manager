package main

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

func isPluginDLL(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), "plugins/") && strings.EqualFold(path.Ext(name), ".dll")
}

// 在线清单和本地资源使用同一套映射。目标路径始终相对游戏的 BepInEx 目录。
func packageTargets(name string, paths []string) ([]string, error) {
	if name == "" || strings.ContainsAny(name, "/\\") || !validPackagePath(name) {
		return nil, fmt.Errorf("无效的 MOD 名称 %q", name)
	}
	// 旧版无 DLL 的本地资源按目录安装。带有明确布局的包保留布局。
	asFolder := true
	// 保留旧在线单文件下载的位置，压缩包和可执行文件均按原文件保存。
	if len(paths) == 1 && !strings.Contains(paths[0], "/") {
		switch strings.ToLower(path.Ext(paths[0])) {
		case ".zip", ".rar", ".exe", ".apk":
			asFolder = false
		}
	}
	for _, rel := range paths {
		if !validPackagePath(rel) {
			return nil, fmt.Errorf("无效的包内路径 %q", rel)
		}
		dir, _, nested := strings.Cut(rel, "/")
		if strings.EqualFold(path.Ext(rel), ".dll") || rel == name ||
			nested && (strings.EqualFold(dir, "BepInEx") || strings.EqualFold(dir, "plugins") || strings.EqualFold(dir, "skin")) {
			asFolder = false
		}
	}

	seen := make(map[string]bool)
	targets := make([]string, len(paths))
	for i, rel := range paths {
		dir, sub, nested := strings.Cut(rel, "/")
		var dest string
		switch {
		case nested && strings.EqualFold(dir, "BepInEx"):
			dest = sub
		case nested && strings.EqualFold(dir, "plugins"):
			dest = "plugins/" + sub
		case asFolder:
			dest = "plugins/" + name + "/" + rel
		default:
			dest = "plugins/" + rel
		}
		key := strings.ToLower(dest)
		if !validPackagePath(dest) || seen[key] {
			return nil, fmt.Errorf("无效或重复的安装路径 %q", dest)
		}
		seen[key] = true
		targets[i] = dest
	}
	return targets, nil
}

// 本地安装重新枚举源目录，页面传回的文件清单仅用于展示。
func localPackageFiles(source string) (map[string]string, error) {
	var paths []string
	err := filepath.WalkDir(source, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(source, filename)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	targets, err := packageTargets(filepath.Base(source), paths)
	if err != nil {
		return nil, err
	}
	files := make(map[string]string, len(paths))
	for i, target := range targets {
		files[target] = filepath.Join(source, filepath.FromSlash(paths[i]))
	}
	return files, nil
}

func installPackage(gamePath string, item LocalModItem, files map[string]string) error {
	modsMu.Lock()
	defer modsMu.Unlock()
	return commitPackage(gamePath, item, files)
}
