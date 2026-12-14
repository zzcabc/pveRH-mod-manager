package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func formatRoots(src, dst string) (string, string, error) {
	if src == "" {
		return "", "", errors.New("请指定原始 MOD 根目录")
	}
	src, err := filepath.Abs(src)
	if err != nil {
		return "", "", err
	}
	src, err = filepath.EvalSymlinks(src)
	if err != nil {
		return "", "", err
	}
	if dst == "" {
		dst = src + "-Formatted"
	}
	dst, err = filepath.Abs(dst)
	if err != nil {
		return "", "", err
	}
	// 目标可能尚不存在。解析已有祖先，避免通过目录联接写回原始库。
	parent := dst
	for {
		_, err := os.Lstat(parent)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(parent) == parent {
			return "", "", err
		}
		parent = filepath.Dir(parent)
	}
	real, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", "", err
	}
	sub, err := filepath.Rel(parent, dst)
	if err != nil {
		return "", "", err
	}
	dst = filepath.Join(real, sub)
	inside := func(a, b string) bool {
		rel, err := filepath.Rel(a, b)
		return err == nil && filepath.IsLocal(rel)
	}
	if inside(src, dst) || inside(dst, src) {
		return "", "", fmt.Errorf("原始库和输出库不能相同或互相嵌套: %s, %s", src, dst)
	}
	return src, dst, nil
}

func formatDigest(r io.Reader, w io.Writer) (string, error) {
	h := sha256.New()
	if w != nil {
		w = io.MultiWriter(w, h)
	} else {
		w = h
	}
	if _, err := io.Copy(w, r); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func formatFileHash(filename string) (string, error) {
	f, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return formatDigest(f, nil)
}

type formatOutputSet struct {
	stage, dest string
	// 同名内容不一致时停止，不让依赖或用户已有文件被无声覆盖。
	hashes   map[string]string
	newFiles []string
}

func (s *formatOutputSet) write(op *formatFile, open func() (io.ReadCloser, error)) error {
	key := strings.ToLower(op.Target)
	dest := filepath.Join(s.dest, op.Target)
	existing, seen := s.hashes[key]
	if !seen {
		if info, err := os.Lstat(dest); err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("目标必须是普通文件 %s", dest)
			}
			existing, err = formatFileHash(dest)
			if err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	in, err := open()
	if err != nil {
		return err
	}
	defer in.Close()
	if existing != "" {
		op.SHA256, err = formatDigest(in, nil)
		if err != nil {
			return err
		}
		if op.SHA256 != existing {
			return fmt.Errorf("目标内容冲突 %s，未覆盖。请核对来源或选择新输出目录", op.Target)
		}
	} else {
		tmp := filepath.Join(s.stage, op.Target)
		if err = os.MkdirAll(filepath.Dir(tmp), 0755); err != nil {
			return err
		}
		w, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		op.SHA256, err = formatDigest(in, w)
		if err = errors.Join(err, w.Close()); err != nil {
			return err
		}
		s.newFiles = append(s.newFiles, op.Target)
	}
	s.hashes[key] = op.SHA256
	return nil
}

// 不能先检查再覆盖式改名，另一个整理进程可能恰好已写入同一位置。
// 暂存目录与输出同卷，优先原子创建硬链接。在不支持硬链接的卷上独占新建并复制。
func publishNewFile(staged, dest string) error {
	if err := os.Link(staged, dest); err == nil || os.IsExist(err) {
		return err
	}
	src, err := os.Open(staged)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	if err = errors.Join(err, out.Close()); err != nil {
		return errors.Join(err, os.Remove(dest))
	}
	return nil
}

// 首次发布整体改名。增量整理仅追加已核对的新文件，既有文件一律不覆盖。
// 如果追加发生错误，只撤回本次已经写入的文件。
func (s *formatOutputSet) publish(fresh bool) (err error) {
	libraryLock.Lock()
	defer libraryLock.Unlock()
	if fresh {
		return os.Rename(s.stage, s.dest)
	}
	var added []string
	defer func() {
		if err != nil {
			for _, file := range added {
				err = errors.Join(err, os.Remove(file))
			}
		}
	}()
	for _, target := range s.newFiles {
		name := filepath.Join(s.dest, target)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		if err := publishNewFile(filepath.Join(s.stage, target), name); err != nil {
			return fmt.Errorf("发布新文件 %s 失败，请检查目标后重试: %w", name, err)
		}
		added = append(added, name)
	}
	return nil
}

// 旧包中有本次没列出的文件时不能直接合并，否则扫描器会把旧 DLL 也当新依赖发布。
func inspectExistingLibrary(dst string, ops []formatFile) error {
	expected := make(map[string]bool, len(ops))
	packages := make(map[string]bool)
	for _, op := range ops {
		key := strings.ToLower(op.Target)
		expected[key] = true
		parts := strings.SplitN(key, "/", 5)
		if len(parts) == 5 && strings.HasPrefix(parts[1], parts[0]+"-") {
			packages[strings.Join(parts[:4], "/")] = true
		}
	}
	return filepath.WalkDir(dst, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("输出库包含链接或非常规文件 %s", name)
		}
		rel, err := filepath.Rel(dst, name)
		if err != nil {
			return err
		}
		key := strings.ToLower(filepath.ToSlash(rel))
		parts := strings.SplitN(key, "/", 5)
		if len(parts) == 5 && packages[strings.Join(parts[:4], "/")] && !expected[key] {
			return fmt.Errorf("旧包中含有本次清单以外的文件 %s，请先核对或另选输出目录", rel)
		}
		return nil
	})
}

func publishFormat(src, dst string, report *formatReport) error {
	_, err := os.Lstat(dst)
	fresh := os.IsNotExist(err)
	if !fresh {
		if err != nil {
			return err
		}
		if err := inspectExistingLibrary(dst, report.Files); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dst), ".mod-format-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	set := formatOutputSet{stage: stage, dest: dst, hashes: make(map[string]string)}
	// 顺序稳定，同一归档只打开一次，避免每个条目重复扫描大型合集。
	files := make(map[string]map[string][]*formatFile)
	var sources []string
	for i, op := range report.Files {
		if files[op.Source] == nil {
			files[op.Source] = make(map[string][]*formatFile)
			sources = append(sources, op.Source)
		}
		files[op.Source][op.Entry] = append(files[op.Source][op.Entry], &report.Files[i])
	}
	for _, srcName := range sources {
		file := filepath.Join(src, srcName)
		entries := files[srcName]
		write := func(name string, open func() (io.ReadCloser, error)) error {
			if len(entries[name]) == 0 {
				if report.omitted[archiveEntry{srcName, name}] {
					return nil
				}
				return fmt.Errorf("未预览的条目 %q，请重新整理", name)
			}
			for _, op := range entries[name] {
				if err := set.write(op, open); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
			delete(entries, name)
			return nil
		}
		if entries[""] != nil {
			if err := write("", func() (io.ReadCloser, error) { return os.Open(file) }); err != nil {
				return fmt.Errorf("%s: %w", srcName, err)
			}
		}
		if len(entries) > 0 {
			if err := visitArchive(file, write); err != nil {
				return fmt.Errorf("%s: %w", srcName, err)
			}
			if len(entries) > 0 {
				return fmt.Errorf("归档条目缺失，请检查 %s", srcName)
			}
		}
	}
	if err := set.publish(fresh); err != nil {
		return err
	}
	report.Written = len(set.newFiles)
	report.Unchanged = report.OutputFiles - report.Written
	return nil
}
