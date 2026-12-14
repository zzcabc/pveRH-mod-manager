package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const (
	packageStoreDir  = ".pverh-mod-manager"
	packageIndexPath = packageStoreDir + "/index.json"
)

// 暂存、下载在锁外完成。修改插件和读写同一份安装记录必须串行。
var packageMu sync.Mutex

type packageIndex struct {
	Packages map[string]LocalModItem `json:"packages"`
	Files    map[string]packageFile  `json:"files"` // 按 Windows 路径忽略大小写
	Dirs     map[string]bool         `json:"created_dirs"`
	Checksum string                  `json:"checksum,omitempty"`
}

type packageFile struct {
	Path     string `json:"path"`
	Hash     string `json:"sha256"`
	Original string `json:"original,omitempty"` // 空为新增，等于 Hash 为复用原文件，否则已有备份
}

func packageID(item LocalModItem) string {
	key, _ := json.Marshal([4]string{item.Author, item.Version, item.Category, item.DirName})
	return fmt.Sprintf("%x", sha256.Sum256(key))
}

func (f packageFile) backup() string {
	return fmt.Sprintf("%s/original-%x", packageStoreDir, sha256.Sum256([]byte(f.Path)))
}

func (idx packageIndex) checksum() string {
	idx.Checksum = ""
	data, _ := json.Marshal(idx)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// 所有路径以 BepInEx 为根。包内文件与管理器自己的记录不能互相覆盖。
func validPackagePath(name string) bool {
	if _, err := filepath.Localize(name); err != nil || strings.ContainsAny(name, ":\\\x00") {
		return false
	}
	first, _, _ := strings.Cut(name, "/")
	if strings.EqualFold(first, packageStoreDir) {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.TrimRight(part, ". ") != part {
			return false
		}
	}
	return true
}

func loadPackageIndex(root *os.Root) (*packageIndex, error) {
	idx := &packageIndex{Packages: make(map[string]LocalModItem), Files: make(map[string]packageFile), Dirs: make(map[string]bool)}
	info, err := root.Lstat(packageStoreDir)
	if errors.Is(err, fs.ErrNotExist) {
		return idx, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("安装记录目录不可用，请检查 %s", packageStoreDir)
	}
	info, err = root.Lstat(packageIndexPath)
	if err != nil {
		return nil, fmt.Errorf("无法读取安装记录，请检查 %s: %w", packageIndexPath, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s 必须是普通文件", packageIndexPath)
	}
	data, err := root.ReadFile(packageIndexPath)
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, idx) != nil || idx.Checksum != idx.checksum() ||
		idx.Packages == nil || idx.Files == nil || idx.Dirs == nil {
		return nil, fmt.Errorf("安装记录损坏，请从备份还原 %s", packageIndexPath)
	}
	for key, f := range idx.Files {
		if key != strings.ToLower(f.Path) || !validPackagePath(f.Path) || f.Hash == "" {
			return nil, fmt.Errorf("安装记录中的文件无效 %q", key)
		}
	}
	for id, item := range idx.Packages {
		if id != packageID(item) || len(item.Files) == 0 {
			return nil, fmt.Errorf("无效的 MOD 安装记录 %q", id)
		}
		for _, name := range item.Files {
			if f, ok := idx.Files[strings.ToLower(name)]; !ok || f.Path != name {
				return nil, fmt.Errorf("安装记录中的文件无效 %q", name)
			}
		}
	}
	for dir := range idx.Dirs {
		if !validPackagePath(dir) {
			return nil, fmt.Errorf("安装记录中的目录无效 %q", dir)
		}
	}
	return idx, nil
}

// 从相对路径还原当前游戏的真实目标，兼容游戏目录整体迁移。
func installedPackage(gamePath string, item LocalModItem) LocalModItem {
	item.PackageID = packageID(item)
	item.GamePath = gamePath
	item.DllNames = nil
	mainFile, priority := item.Files[0], 0
	for _, name := range item.Files {
		if !strings.HasPrefix(strings.ToLower(name), "plugins/") {
			continue
		}
		rank := 1
		if strings.EqualFold(path.Ext(name), ".dll") {
			rank = 2
			item.DllNames = append(item.DllNames, path.Base(name))
			if !isFrameworkDLL(path.Base(name)) {
				rank = 3
			}
		}
		if rank > priority {
			mainFile, priority = name, rank
		}
	}
	slices.Sort(item.DllNames)
	item.SourcePath = filepath.Join(gamePath, "BepInEx", filepath.FromSlash(mainFile))
	return item
}

func managedPackages(gamePath string) ([]LocalModItem, error) {
	packageMu.Lock()
	defer packageMu.Unlock()
	root, err := openPackageRoot(gamePath, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	idx, err := loadPackageIndex(root)
	if err != nil {
		return nil, err
	}
	items := make([]LocalModItem, 0, len(idx.Packages))
	for _, id := range slices.Sorted(maps.Keys(idx.Packages)) {
		items = append(items, installedPackage(gamePath, idx.Packages[id]))
	}
	return items, nil
}

func commitPackage(gamePath string, item LocalModItem, staged map[string]string) error {
	if len(staged) == 0 || item.DirName == "" {
		return errors.New("缺少 MOD 名称或安装文件")
	}
	seen := make(map[string]bool)
	for name := range staged {
		key := strings.ToLower(name)
		if !validPackagePath(name) || seen[key] {
			return fmt.Errorf("无效或重复的安装路径 %q", name)
		}
		seen[key] = true
	}
	return editPackages(gamePath, true, func(tx *packageEdit) error {
		id := packageID(item)
		next := LocalModItem{
			DirName: item.DirName, DisplayName: item.DisplayName, Author: item.Author,
			Category: item.Category, Version: item.Version,
		}
		for _, name := range slices.Sorted(maps.Keys(staged)) {
			if err := tx.install(name, staged[name]); err != nil {
				return fmt.Errorf("安装 %s 失败: %w", name, err)
			}
			next.Files = append(next.Files, tx.index.Files[strings.ToLower(name)].Path)
		}
		slices.Sort(next.Files)
		if old, exists := tx.index.Packages[id]; exists && !slices.Equal(old.Files, next.Files) {
			return errors.New("该 MOD 的文件清单已变化，请先移除原包再安装")
		}
		tx.index.Packages[id] = next
		return nil
	})
}

func (tx *packageEdit) install(name, source string) error {
	key := strings.ToLower(name)
	tmp, hash, err := tx.stage(source)
	if err != nil {
		return err
	}
	record, owned := tx.index.Files[key]
	if owned {
		if hash != record.Hash {
			return errors.New("同名文件与已安装的 MOD 内容不同，请先移除冲突的 MOD")
		}
		name = record.Path
	}
	if err := tx.prepareParents(name); err != nil {
		return err
	}
	current, err := tx.fileHash(name)
	if err != nil {
		return err
	}
	if !owned {
		record = packageFile{Path: name, Hash: hash, Original: current}
		tx.index.Files[key] = record
	}
	if current == hash {
		return nil
	}
	if current != "" {
		if owned {
			return errors.New("文件在安装后已被修改，请先备份并核对")
		}
		if err := tx.move(name, record.backup()); err != nil {
			return err
		}
	}
	return tx.move(tmp, name)
}

func removePackage(item LocalModItem) error {
	return editPackages(item.GamePath, false, func(tx *packageEdit) error {
		record, ok := tx.index.Packages[item.PackageID]
		if !ok || item.SourcePath != installedPackage(item.GamePath, record).SourcePath {
			return errors.New("已安装 MOD 与请求不一致，请刷新后重试")
		}
		delete(tx.index.Packages, item.PackageID)
		// 从剩余包推导引用，避免维护额外的引用计数。
		used := make(map[string]bool)
		for _, other := range tx.index.Packages {
			for _, name := range other.Files {
				used[name] = true
			}
		}
		for _, name := range record.Files {
			if used[name] {
				continue
			}
			key := strings.ToLower(name)
			if err := tx.uninstall(tx.index.Files[key]); err != nil {
				return fmt.Errorf("移除 %s 失败: %w", name, err)
			}
			delete(tx.index.Files, key)
		}
		return nil
	})
}

func (tx *packageEdit) uninstall(f packageFile) error {
	if f.Original == f.Hash {
		return nil // 安装前已有相同的文件，保留现状。
	}
	if err := tx.prepareParents(f.Path); err != nil {
		return err
	}
	current, err := tx.fileHash(f.Path)
	if err != nil {
		return err
	}
	if current != "" {
		if current != f.Hash {
			return errors.New("文件在安装后已被修改，请先备份并核对")
		}
		if err := tx.move(f.Path, tx.tempFile()); err != nil {
			return err
		}
	}
	if f.Original != "" {
		hash, err := tx.fileHash(f.backup())
		if err != nil {
			return err
		}
		if hash != f.Original {
			return errors.New("原文件备份缺失或损坏，已停止移除")
		}
		return tx.move(f.backup(), f.Path)
	}
	return nil
}
