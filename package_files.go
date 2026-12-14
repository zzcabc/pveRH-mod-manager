package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

// 插件、原文件备份和本次操作的临时文件在同一个卷内。
// 先记录可逆的改名操作，最后替换清单。失败时按相反顺序还原。
type packageEdit struct {
	*os.Root
	index   *packageIndex
	temp    string
	moves   []packageMove
	created []string
}

type packageMove struct{ from, to string }

func openPackageRoot(gamePath string, create bool) (*os.Root, error) {
	if gamePath == "" {
		return nil, errors.New("缺少游戏目录")
	}
	game, err := os.OpenRoot(gamePath)
	if err != nil {
		return nil, err
	}
	defer game.Close()
	if create {
		if err := game.Mkdir("BepInEx", 0755); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	info, err := game.Lstat("BepInEx")
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("BepInEx 必须是游戏目录中的普通文件夹")
	}
	return game.OpenRoot("BepInEx")
}

func editPackages(gamePath string, create bool, change func(*packageEdit) error) (err error) {
	packageMu.Lock()
	defer packageMu.Unlock()
	root, err := openPackageRoot(gamePath, create)
	if err != nil {
		return err
	}
	defer root.Close()
	index, err := loadPackageIndex(root)
	if err != nil {
		return err
	}
	if len(index.Packages) == 0 {
		if !create {
			return errors.New("找不到 MOD 安装记录，请刷新后重试")
		}
		if err := root.Mkdir(packageStoreDir, 0700); err != nil {
			return err
		}
	}
	// 仅在最后一包已移除或首次安装失败、目录为空时生效。
	defer root.Remove(packageStoreDir)
	tx := &packageEdit{Root: root, index: index, temp: packageStoreDir + "/tmp-" + rand.Text()}
	if err := root.Mkdir(tx.temp, 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			for _, m := range slices.Backward(tx.moves) {
				if undo := root.Rename(m.to, m.from); undo != nil {
					err = errors.Join(err, fmt.Errorf("还原失败，保留临时文件 %s: %w", tx.temp, undo))
					return
				}
			}
			for _, dir := range slices.Backward(tx.created) {
				root.Remove(dir)
			}
		}
		root.RemoveAll(tx.temp)
	}()
	if err = change(tx); err != nil {
		return err
	}

	// 只清理由管理器创建、没有其他包引用且仍为空的子目录。
	live := make(map[string]bool)
	for name := range index.Files {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			live[dir] = true
		}
	}
	var unused []string
	for dir := range index.Dirs {
		if !live[strings.ToLower(dir)] {
			unused = append(unused, dir)
			delete(index.Dirs, dir)
		}
	}
	if len(index.Packages) == 0 {
		err = tx.move(packageIndexPath, tx.tempFile())
	} else {
		index.Checksum = index.checksum()
		data, e := json.Marshal(index)
		if e != nil {
			return e
		}
		name := tx.tempFile()
		if err = root.WriteFile(name, data, 0600); err == nil {
			err = root.Rename(name, packageIndexPath)
		}
	}
	if err != nil {
		return fmt.Errorf("保存 MOD 安装记录失败: %w", err)
	}
	slices.Sort(unused)
	for _, dir := range slices.Backward(unused) {
		if info, e := root.Lstat(dir); e == nil && info.IsDir() {
			root.Remove(dir)
		}
	}
	return nil
}

func (tx *packageEdit) tempFile() string { return tx.temp + "/" + rand.Text() }

func (tx *packageEdit) move(from, to string) error {
	if _, err := tx.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("目标文件已存在 %s", to)
	}
	if err := tx.Rename(from, to); err != nil {
		return err
	}
	tx.moves = append(tx.moves, packageMove{from, to})
	return nil
}

func (tx *packageEdit) prepareParents(name string) error {
	dir := ""
	for part := range strings.SplitSeq(path.Dir(name), "/") {
		dir = path.Join(dir, part)
		info, err := tx.Lstat(dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := tx.Mkdir(dir, 0755); err != nil {
				return err
			}
			tx.index.Dirs[dir] = true
			tx.created = append(tx.created, dir)
		case err != nil:
			return err
		case !info.IsDir():
			return fmt.Errorf("路径必须是普通目录 %s", dir)
		}
	}
	return nil
}

func (tx *packageEdit) fileHash(name string) (string, error) {
	info, err := tx.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("目标必须是普通文件 %s", name)
	}
	f, err := tx.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}

func (tx *packageEdit) stage(source string) (string, string, error) {
	info, err := os.Lstat(source)
	if err != nil {
		return "", "", err
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("来源必须是普通文件 %s", source)
	}
	input, err := os.Open(source)
	if err != nil {
		return "", "", err
	}
	defer input.Close()
	name := tx.tempFile()
	out, err := tx.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), input)
	return name, hex.EncodeToString(h.Sum(nil)), errors.Join(err, out.Close())
}
