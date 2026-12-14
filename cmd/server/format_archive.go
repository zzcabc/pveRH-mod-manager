package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"pveRH-mod-manager/internal/archiveutil"

	"github.com/nwaples/rardecode/v2"
)

type archiveVisitor func(name string, open func() (io.ReadCloser, error)) error

// 先列出归档再映射。落盘时按原包顺序流式读取，每个压缩包只需重新打开一次。
func visitArchive(file string, visit archiveVisitor) error {
	seen := make(map[string]bool)
	next := func(name string, open func() (io.ReadCloser, error)) error {
		// 在 Join 前检查原有层级，避免折叠掉归档中的上级路径。
		name = strings.TrimPrefix(name, "./")
		if !archiveutil.ValidPath(name) || seen[name] {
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
			name := strings.ReplaceAll(h.Name, "\\", "/")
			if err := next(name, func() (io.ReadCloser, error) { return io.NopCloser(r), nil }); err != nil {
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
		name, mode := archiveutil.ZIPEntry(f)
		if mode.IsDir() {
			continue
		}
		if !mode.IsRegular() {
			return fmt.Errorf("不支持非常规 ZIP 条目 %q", f.Name)
		}
		if err := next(name, f.Open); err != nil {
			return err
		}
	}
	return nil
}

func (p *formatPlan) archive(src string) ([]string, error) {
	if names, ok := p.entries[src]; ok {
		return names, nil
	}
	if !archiveutil.ValidPath(src) {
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
