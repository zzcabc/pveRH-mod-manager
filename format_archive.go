package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/nwaples/rardecode/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// 路径在映射前先按文件名原样检查，不能让 Join 抹去归档中的上级路径。
func safeFormatPath(name string) bool {
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, ":\\\x00") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.TrimRight(part, ". ") != part {
			return false
		}
	}
	_, err := filepath.Localize(name)
	return err == nil
}

func decodeZipName(f *zip.File) string {
	if utf8.ValidString(f.Name) || f.Flags&0x800 != 0 {
		return f.Name
	}
	s, err := simplifiedchinese.GBK.NewDecoder().String(f.Name)
	if err != nil || strings.ContainsRune(s, utf8.RuneError) {
		return ""
	}
	return s
}

type archiveVisitor func(name string, open func() (io.ReadCloser, error)) error

// 先列出归档再映射。落盘时按原包顺序流式读取，每个压缩包只需重新打开一次。
func visitArchive(file string, visit archiveVisitor) error {
	seen := make(map[string]bool)
	next := func(name string, open func() (io.ReadCloser, error)) error {
		name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./")
		if !safeFormatPath(name) || seen[name] {
			return fmt.Errorf("归档条目路径无效或重复 %q", name)
		}
		seen[name] = true
		return visit(name, open)
	}
	if strings.EqualFold(filepath.Ext(file), ".rar") {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		r, err := rardecode.NewReader(f)
		if err != nil {
			return err
		}
		for {
			h, err := r.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			if h.IsDir {
				continue
			}
			if h.LinkType != 0 || h.Encrypted {
				return fmt.Errorf("不支持链接或加密 RAR 条目 %q", h.Name)
			}
			if err := next(h.Name, func() (io.ReadCloser, error) { return io.NopCloser(r), nil }); err != nil {
				return err
			}
		}
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "\\") {
			continue
		}
		if !f.Mode().IsRegular() {
			return fmt.Errorf("不支持非常规 ZIP 条目 %q", f.Name)
		}
		if err := next(decodeZipName(f), f.Open); err != nil {
			return err
		}
	}
	return nil
}

func (p *formatPlan) archive(src string) ([]string, error) {
	if names, ok := p.entries[src]; ok {
		return names, nil
	}
	if !safeFormatPath(src) {
		return nil, fmt.Errorf("无效源路径 %q", src)
	}
	var names []string
	err := visitArchive(filepath.Join(p.source, filepath.FromSlash(src)), func(name string, _ func() (io.ReadCloser, error)) error {
		names = append(names, name)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取 %s: %w", src, err)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("空压缩包 %s", src)
	}
	p.entries[src] = names
	return names, nil
}

func (p *formatPlan) unpack(src, dst string) error {
	entries, err := p.archive(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		p.addEntry(src, entry, path.Join(dst, entry))
	}
	return nil
}
