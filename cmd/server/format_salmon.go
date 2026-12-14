package main

import (
	"path"
	"regexp"
	"strings"
)

var salmonVersion = regexp.MustCompile(`[0-9]+\.[0-9]+(?:\.[0-9]+)?`)

func planSalmon(p *formatPlan) error {
	for _, src := range p.files {
		// 版本来自合集名称，不能把后面的更新日期或包内目录序号当版本。
		root, rel, expanded := strings.Cut(strings.TrimPrefix(src, "历史MOD整理/"), "/")
		version := salmonVersion.FindString(root)
		if version == "" {
			p.skip(src)
			continue
		}
		if !expanded && strings.EqualFold(path.Ext(root), ".zip") {
			entries, err := p.archive(src)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if dst := salmonTarget(p.author, version, entry); dst != "" {
					p.addEntry(src, entry, dst)
				} else {
					p.skipEntry(src, entry)
				}
			}
			continue
		}
		if dst := salmonTarget(p.author, version, rel); dst != "" {
			p.add(src, dst)
		} else {
			p.skip(src)
		}
	}
	return nil
}

// 历史 ZIP 可能多一层同名外壳。4.0 改用了 PC版本目录并重排分类序号。
// 只发布分类下的独立包，连同包内的 core、插件、皮肤和 License 一起保留。
func salmonTarget(author, version, rel string) string {
	for {
		dir, rest, ok := strings.Cut(rel, "/")
		if !ok {
			return ""
		}
		rel = rest
		if strings.EqualFold(dir, "BepinEX版本") || dir == "1.PC版本" {
			break
		}
	}
	dir, rest, ok := strings.Cut(rel, "/")
	if !ok {
		return ""
	}
	_, label, _ := strings.Cut(dir, ".")
	pkg := rest
	var category string
	switch label {
	case "Mod植物", "Mod植物-诸神进化":
		category = "植物MOD"
		pkg = strings.TrimPrefix(rest, "隐藏植物/")
	case "Mod僵尸":
		category = "僵尸MOD"
	case "ModSkin皮肤", "Mod皮肤":
		category = "皮肤MOD"
	case "Mod关卡":
		category = "关卡"
	case "Mod插件":
		category = "其他"
	default:
		// 包括独立的 BepInEx前置框架、AllMod集合和配套资料。
		return ""
	}
	name, file, ok := strings.Cut(pkg, "/")
	if !ok || strings.HasPrefix(name, "All ") && strings.HasSuffix(name, "集合") {
		// 分类直属文件是说明或已有完整包的 DLL 副本。分类内的合集也不发布。
		return ""
	}
	return path.Join(targetDir(author, version, category, name), file)
}
