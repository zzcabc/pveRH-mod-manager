package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"io"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var wxmVersion = regexp.MustCompile(`^\d+\.\d+(?:\.\d+)?`)
var wxmNoLibrary = regexp.MustCompile(`(无需|无须|不需要?|不依赖|免)前置`)
var wxmManual = regexp.MustCompile(`(?i)^[^/]*(说明|指南|教程|readme|F\d+导出)[^/]*\.(txt|md)$`)

var wxmCategories = map[string]string{
	"MOD植物": "植物MOD", "MOD迷你宠物": "植物MOD", "MOD僵尸": "僵尸MOD",
	"MOD关卡": "关卡", "MOD地图": "关卡", "MOD插件": "其他",
	"MOD铲子": "其他", "MOD手套": "其他", "MOD皮肤": "皮肤MOD",
}

type wxmPackage struct {
	version, category, name string
	files                   []string
}

func planWXM(p *formatPlan) error {
	// 用原版本目录隔离前置，避免同一数字版本的不同分支交叉取库。
	libs := make(map[string][]string)
	packages := make(map[string]*wxmPackage)
	for _, src := range p.files {
		branch, rest, _ := strings.Cut(src, "/")
		version := wxmVersion.FindString(branch)
		group, rest, _ := strings.Cut(rest, "/")
		if group == "MOD" || strings.HasPrefix(group, "MOD（") {
			group, rest, _ = strings.Cut(rest, "/")
		}
		if version == "" || rest == "" {
			p.skip(src)
			continue
		}
		if strings.HasPrefix(strings.TrimPrefix(group, "."), "【置顶】") && strings.Contains(group, "前置") {
			// 置顶目录只作为版本依赖来源。3.7 的 .NEW.dll 与标准版同名，只选标准版。
			p.skip(src)
			switch strings.ToLower(rest) {
			case "bepinex/plugins/customizelib.bepinex.dll", "bepinex/plugins/mengxilib.bepinex.dll":
				libs[branch] = append(libs[branch], src)
			}
			continue
		}
		ext := strings.ToLower(path.Ext(src))
		if group == "MOD皮肤" && (ext == ".rar" || ext == ".zip") {
			if err := wxmSkin(p, version, src); err != nil {
				return err
			}
			continue
		}
		category := wxmCategories[group]
		name, file, _ := strings.Cut(rest, "/")
		switch {
		case group == "MOD铲子" || group == "MOD手套":
			// 分类根部 DLL 与旁边的 MoreShovels、MoreGloves 图片目录属于同一包。
			name, file = group, rest
		case strings.HasPrefix(group, "林秋鲑鱼MOD"):
			category, name = "其他", "林秋鲑鱼_"+name
		}
		if category == "" || file == "" || ext == ".mkv" ||
			(ext == ".txt" || ext == ".md") && (!strings.Contains(rest, "/") || category == "皮肤MOD" && wxmManual.MatchString(file)) {
			// 安卓版、修改器、联机版（含 MelonLoader ZIP）、说明书和辅助工具不作为桌面 MOD。
			p.skip(src)
			continue
		}
		base := strings.TrimSuffix(src, "/"+file)
		if packages[base] == nil {
			packages[base] = &wxmPackage{version: version, category: category, name: name}
		}
		packages[base].files = append(packages[base].files, file)
	}
	for _, base := range slices.Sorted(maps.Keys(packages)) {
		branch, _, _ := strings.Cut(base, "/")
		packages[base].plan(p, base, libs[branch])
	}
	return nil
}

// 同一插件 DLL 分别置于多个同级子目录中才是互斥变体。
// 普通多 DLL、BepInEx/core、plugins 和资源目录都留在原包。
func wxmVariants(files []string) []string {
	dirs := make(map[string]bool)
	dlls := make(map[string]string)
	for _, file := range files {
		if !strings.EqualFold(path.Ext(file), ".dll") {
			continue
		}
		dir, dll, nested := strings.Cut(file, "/")
		if !nested || strings.EqualFold(dir, "BepInEx") || strings.EqualFold(dir, "plugins") {
			return nil
		}
		dll = strings.ToLower(dll)
		if sibling, exists := dlls[dll]; exists && sibling != dir {
			dirs[sibling], dirs[dir] = true, true
		}
		dlls[dll] = dir
	}
	return slices.Sorted(maps.Keys(dirs))
}

func (mod *wxmPackage) plan(p *formatPlan, base string, libs []string) {
	if mod.category != "皮肤MOD" && !slices.ContainsFunc(mod.files, wxmPlugin) {
		for _, file := range mod.files {
			p.skip(path.Join(base, file))
		}
		return
	}
	variants := wxmVariants(mod.files)
	if len(variants) == 0 {
		variants = []string{""}
	}
	for _, variant := range variants {
		name := mod.name
		if variant != "" {
			name += "_" + variant
		}
		dst := targetDir(p.author, mod.version, mod.category, name)
		needed := make(map[string]bool)
		bundled := make(map[string]bool)
		for _, file := range mod.files {
			rel := file
			if dir, rest, _ := strings.Cut(file, "/"); variant != "" && slices.Contains(variants, dir) {
				if dir != variant {
					continue
				}
				rel = rest
			}
			src := path.Join(base, file)
			// 只归拢包根的明确说明文档。嵌套文本可能是插件按固定路径读取的数据。
			if wxmManual.MatchString(rel) {
				rel = path.Join("说明", name, rel)
			}
			p.add(src, path.Join(dst, rel))
			if len(libs) == 0 || wxmNoLibrary.MatchString(name) || !wxmPlugin(rel) {
				continue
			}
			// 管理器把这三种布局安装到同一插件目录。每个变体优先保留自身的前置。
			switch strings.ToLower(path.Dir(rel)) {
			case ".", "plugins", "bepinex/plugins":
				bundled[strings.ToLower(path.Base(rel))] = true
			}
			metadata := wxmMetadata(filepath.Join(p.source, filepath.FromSlash(src)))
			for _, lib := range libs {
				assembly := strings.ToLower(strings.TrimSuffix(path.Base(lib), path.Ext(lib)))
				// 无可识别的 CLR 信息时，常规内容按置顶说明使用本版唯一的前置库。
				// 其他作者移植包、工具、皮肤仅按实际引用附带。
				if bytes.Contains(metadata, []byte(assembly+"\x00")) ||
					metadata == nil && len(libs) == 1 && mod.category != "其他" && mod.category != "皮肤MOD" {
					needed[lib] = true
				}
			}
		}
		for _, lib := range libs {
			if needed[lib] && !bundled[strings.ToLower(path.Base(lib))] {
				p.add(lib, path.Join(dst, "BepInEx/plugins", path.Base(lib)))
			}
		}
	}
}

func wxmPlugin(file string) bool {
	return strings.EqualFold(path.Ext(file), ".dll") && !strings.HasPrefix(strings.ToLower(file), "bepinex/core/")
}

// 只读 PE 中的 CLR 元数据，匹配以零字节结尾的程序集名，避免把大型内嵌资源读入内存。
func wxmMetadata(filename string) []byte {
	f, err := pe.Open(filename)
	if err != nil {
		return nil
	}
	defer f.Close()
	var cli pe.DataDirectory
	switch header := f.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		cli = header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_COM_DESCRIPTOR]
	case *pe.OptionalHeader64:
		cli = header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_COM_DESCRIPTOR]
	}
	read := func(rva, size uint32) []byte {
		for _, s := range f.Sections {
			offset := int64(rva) - int64(s.VirtualAddress)
			if offset >= 0 && offset+int64(size) <= int64(s.Size) {
				data, err := io.ReadAll(io.NewSectionReader(s, offset, int64(size)))
				if err == nil && len(data) == int(size) {
					return data
				}
			}
		}
		return nil
	}
	header := read(cli.VirtualAddress, 16)
	if len(header) != 16 {
		return nil
	}
	metadata := read(binary.LittleEndian.Uint32(header[8:]), binary.LittleEndian.Uint32(header[12:]))
	if !bytes.HasPrefix(metadata, []byte("BSJB")) {
		return nil
	}
	return bytes.ToLower(metadata)
}

// 皮肤 RAR 的外壳可能是名称、不同的简称，甚至只有编号（如 917/HypnoQueen）。
func wxmSkin(p *formatPlan, version, src string) error {
	entries, err := p.archive(src)
	if err != nil {
		return err
	}
	name := strings.TrimSuffix(path.Base(src), path.Ext(src))
	dst := targetDir(p.author, version, "皮肤MOD", name)
	for _, entry := range entries {
		switch strings.ToLower(path.Ext(entry)) {
		case ".txt", ".md", ".url":
			p.skipEntry(src, entry)
			continue
		}
		rel := entry
		if dir, sub, ok := strings.Cut(entry, "/"); ok && !strings.EqualFold(dir, "BepInEx") &&
			!strings.EqualFold(dir, "plugins") && !strings.EqualFold(dir, "Skin") {
			rel = sub
		}
		switch lower := strings.ToLower(rel); {
		case strings.HasPrefix(lower, "bepinex/plugins/skin/"):
		case strings.HasPrefix(lower, "plugins/skin/"):
			rel = path.Join("BepInEx", rel)
		case strings.HasPrefix(lower, "skin/"):
			rel = path.Join("BepInEx/plugins", rel)
		default:
			rel = path.Join("BepInEx/plugins/Skin", rel)
		}
		p.addEntry(src, entry, path.Join(dst, rel))
	}
	return nil
}
