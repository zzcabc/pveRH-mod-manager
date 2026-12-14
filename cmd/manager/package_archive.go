package main

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"

	"pveRH-mod-manager/internal/archiveutil"
)

func (idx *packageIndex) archiveConflict(file string) error {
	var names []string
	for _, item := range idx.Packages {
		if slices.Contains(item.Files, file) {
			names = append(names, item.DirName)
		}
	}
	slices.Sort(names)
	return fmt.Errorf("文件 BepInEx/%s 与已安装的 MOD 冲突，请先移除 %s 再安装", file, strings.Join(names, "、"))
}

type archiveTarget struct {
	name string
	mode os.FileMode
}

// 共用的文件由框架或修改器继续使用。先逐个比对压缩包、安装记录、磁盘上的内容，
// 遇到冲突时不写入任何 ZIP 条目。新归属仅在全部解压成功后随事务保存。
func archiveTargets(files []*zip.File, tx *packageEdit) ([]archiveTarget, error) {
	targets := make([]archiveTarget, len(files))
	dirs := make(map[string]bool)
	for i, f := range files {
		entry, mode := archiveutil.ZIPEntry(f)
		name := path.Clean(entry)
		if name == "." && mode.IsDir() {
			continue
		}
		top, rel, _ := strings.Cut(name, "/")
		inBep := strings.EqualFold(top, "BepInEx") && rel != ""
		if !validPackagePath(name) || inBep && !validPackagePath(rel) {
			return nil, fmt.Errorf("无效的解压路径 %q", f.Name)
		}
		targets[i] = archiveTarget{name: name, mode: mode}
		if tx == nil || !inBep {
			continue
		}
		key := strings.ToLower(rel)
		if mode.IsDir() {
			dirs[key] = true
		}
		record, ok := tx.index.Files[key]
		if !ok {
			continue
		}
		if mode.IsDir() || record.Original != "" && record.Original != record.Hash {
			return nil, tx.index.archiveConflict(record.Path) // 已有其他原件需要还原，不能让新工具接管。
		}
		current, err := tx.fileHash(record.Path)
		if err != nil {
			return nil, err
		}
		if current != "" && current != record.Hash {
			return nil, fmt.Errorf("请备份改动并恢复原内容。%w", tx.index.archiveConflict(record.Path))
		}
		input, err := f.Open()
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		_, err = io.Copy(h, input)
		if err = errors.Join(err, input.Close()); err != nil {
			return nil, err
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != record.Hash {
			return nil, tx.index.archiveConflict(record.Path)
		}
		record.Original = record.Hash
		tx.index.Files[key] = record
		if current != "" {
			targets[i].name = "" // 已经是工具所需的文件，避免重复截断写入。
		} else {
			targets[i].name = "BepInEx/" + record.Path
		}
	}
	if tx != nil {
		for dir := range tx.index.Dirs {
			if dirs[strings.ToLower(dir)] {
				delete(tx.index.Dirs, dir) // 工具也要求保留的空目录
			}
		}
	}
	return targets, nil
}

func extractArchive(dst string, files []*zip.File, tx *packageEdit) error {
	targets, err := archiveTargets(files, tx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return fmt.Errorf("创建解压目标目录失败: %w", err)
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()
	for i, f := range files {
		name, mode := targets[i].name, targets[i].mode
		if name == "" {
			continue
		}
		if mode.IsDir() {
			if err := root.MkdirAll(name, mode.Perm()); err != nil {
				return fmt.Errorf("创建解压目录失败: %w", err)
			}
			continue
		}
		if err := root.MkdirAll(path.Dir(name), 0755); err != nil {
			return fmt.Errorf("创建目录失败: %w", err)
		}
		srcFile, err := f.Open()
		if err != nil {
			return fmt.Errorf("打开 zip 内文件失败: %w", err)
		}
		dstFile, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
		if err != nil {
			srcFile.Close()
			return fmt.Errorf("创建解压文件失败: %w", err)
		}
		_, err = io.Copy(dstFile, srcFile)
		if err = errors.Join(err, srcFile.Close(), dstFile.Close()); err != nil {
			return fmt.Errorf("解压写入失败: %w", err)
		}
	}
	return nil
}
