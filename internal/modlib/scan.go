package modlib

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// View 区分本地可安装目录与资源服务兼容的历史目录。
type View uint8

const (
	Local View = iota
	Server

	SkinCategory     = "皮肤MOD"
	ModifierCategory = "修改器"
)

func LocalCategories() []string {
	return []string{"植物MOD", "僵尸MOD", SkinCategory, "关卡", "其他"}
}

var (
	localVersion   = regexp.MustCompile(`^(?:.+?-)?(\d+\.\d+(?:\.\d+)?)$`)
	genericVersion = regexp.MustCompile(`^.+?-通用$`)
)

// Version 在本地只识别数字版本和带前缀的通用目录。服务端优先去掉
// 完整作者前缀，允许作者和版本均含连字符，再兼容旧作者名和裸版本。
func (view View) Version(author, name string) string {
	if view == Local {
		if genericVersion.MatchString(name) {
			return "通用"
		}
		if match := localVersion.FindStringSubmatch(name); match != nil {
			return match[1]
		}
		return ""
	}
	if version, ok := strings.CutPrefix(name, author+"-"); ok {
		return version
	}
	if _, version, ok := strings.Cut(name, "-"); ok {
		return version
	}
	if len(name) > 0 && name[0] >= '0' && name[0] <= '9' {
		return name
	}
	return ""
}

func (view View) MatchesVersion(version, target string) bool {
	if version == "" {
		return false
	}
	if view == Local {
		return version == target || version == "通用"
	}
	return target == "" || version == target
}

func Authors(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var authors []string
	for _, entry := range entries {
		if entry.IsDir() {
			authors = append(authors, entry.Name())
		}
	}
	return authors, nil
}

type VersionDir struct {
	Author, Version, Path string
}

// VersionDirs 按磁盘名称顺序返回作者下的目录。未识别的版本留空，
// 以便管理器在搜索全部修改器时仍能找到其中的 ZIP。
func (view View) VersionDirs(root, authorFilter string) ([]VersionDir, error) {
	authors, err := Authors(root)
	if err != nil {
		return nil, err
	}
	var dirs []VersionDir
	for _, author := range authors {
		if authorFilter != "" && author != authorFilter {
			continue
		}
		parent := filepath.Join(root, author)
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				dirs = append(dirs, VersionDir{
					Author: author, Version: view.Version(author, entry.Name()),
					Path: filepath.Join(parent, entry.Name()),
				})
			}
		}
	}
	return dirs, nil
}

// Versions 汇总可读库的版本，同时返回不可读根目录的错误。
func (view View) Versions(roots ...string) ([]string, error) {
	seen := make(map[string]bool)
	versions := []string{}
	var scanErr error
	for _, root := range roots {
		dirs, err := view.VersionDirs(root, "")
		if err != nil {
			scanErr = errors.Join(scanErr, err)
			continue
		}
		for _, dir := range dirs {
			if dir.Version != "" && !seen[dir.Version] {
				seen[dir.Version] = true
				versions = append(versions, dir.Version)
			}
		}
	}
	slices.Sort(versions)
	return versions, scanErr
}

type Filter struct {
	Author, Version, Category string
}

// Package 的边界是分类下的第一级，Path 为目录或旧服务的单文件路径。
type Package struct {
	Author, Version, Category, Name, Path string
}

// WalkPackages 只枚举包的边界，不读取包内容。一个子目录不可读时继续扫描其他目录。
func (view View) WalkPackages(root string, filter Filter, visit func(Package)) error {
	dirs, err := view.VersionDirs(root, filter.Author)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		if !view.MatchesVersion(dir.Version, filter.Version) {
			continue
		}
		scanCategory := func(category string) {
			parent := filepath.Join(dir.Path, category)
			entries, err := os.ReadDir(parent)
			if err != nil {
				return
			}
			for _, entry := range entries {
				if view == Local && !entry.IsDir() {
					continue
				}
				visit(Package{
					Author: dir.Author, Version: dir.Version, Category: category,
					Name: entry.Name(), Path: filepath.Join(parent, entry.Name()),
				})
			}
		}
		if view == Local {
			for _, category := range LocalCategories() {
				if filter.Category == "" || filter.Category == category {
					scanCategory(category)
				}
			}
			continue
		}
		categories, err := os.ReadDir(dir.Path)
		if err != nil {
			continue
		}
		for _, category := range categories {
			name := category.Name()
			if filter.Category != "" && filter.Category != name {
				continue
			}
			if category.IsDir() {
				scanCategory(name)
			} else {
				// 兼容版本目录直属文件，其分类名也取文件名。
				visit(Package{Author: dir.Author, Version: dir.Version, Category: name, Name: name, Path: filepath.Join(dir.Path, name)})
			}
		}
	}
	return nil
}

// WalkFiles 递归枚举全部普通文件，保留前置和附属资源，不跟随符号链接。
// relative 使用正斜杠。root 本身为单文件时 relative 为 "."。
func WalkFiles(root string, visit func(filename, relative string, entry fs.DirEntry) error) error {
	return filepath.WalkDir(root, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, filename)
		if err != nil {
			return err
		}
		return visit(filename, filepath.ToSlash(relative), entry)
	})
}
