package main

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var gaoshuVersionPattern = regexp.MustCompile(`^([0-9]+)\.([0-9]+)(\.[0-9]+)?$`)

// 旧库从 3.6 起发布。更早的资源只留在源目录，避免将它们误标为通用。
func gaoshuVersion(raw string) string {
	if raw == "3.6（兼容3.6.1）" {
		return "3.6.1"
	}
	m := gaoshuVersionPattern.FindStringSubmatch(raw)
	if m == nil {
		return ""
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < 3 || major == 3 && minor < 6 {
		return ""
	}
	return raw
}

func planGaoshu(p *formatPlan) error {
	for _, src := range p.files {
		if strings.EqualFold(src, "BepInEx.zip") {
			p.add(src, "BepInEx.zip")
			continue
		}
		parts := strings.Split(src, "/")
		file := path.Base(src)
		ext := path.Ext(file)
		name := strings.TrimSuffix(file, ext)
		version, category := "通用", ""
		// 高数羽衫只输出框架、PC 修改器和管理器能直接安装的包。
		switch {
		case parts[0] == "1.修改器" && len(parts) == 4 && strings.EqualFold(parts[2], "PC"):
			version = gaoshuVersion(parts[1])
			if version == "" {
				p.skip(src)
			} else if strings.EqualFold(ext, ".zip") {
				p.add(src, path.Join(targetDir(p.author, version, "修改器", name), file))
			} else if strings.EqualFold(ext, ".exe") {
				p.add(src, targetDir(p.author, version, "修改器", file))
			} else {
				p.skip(src)
			}
			continue
		case (parts[0] == "2.二创植物" || parts[0] == "3.二创僵尸") && len(parts) == 3:
			version = gaoshuVersion(parts[1])
			category = "植物MOD"
			if parts[0] == "3.二创僵尸" {
				category = "僵尸MOD"
				name = strings.TrimPrefix(name, "僵尸-")
			}
		case (parts[0] == "4.二创小宠物" || parts[0] == "周年庆单品" || parts[0] == "植物皮肤") && len(parts) == 2:
			category = "植物MOD"
			if parts[0] == "植物皮肤" {
				category = "皮肤MOD"
			}
		case parts[0] == "融合Mod" && (len(parts) == 3 || len(parts) == 4):
			if len(parts) == 4 {
				version = gaoshuVersion(parts[2])
			}
			group := parts[1]
			switch group {
			case "纯水图", "丛林图", "关卡加载器":
				category, name = "关卡", group
			case "领袖僵尸调整包":
				category, name = "僵尸MOD", group+"_"+name
			case "皮肤加载器":
				category = "皮肤MOD"
				if name == "SkinLoader" {
					name = group
				}
			case "死神狙索敌补丁", "我给你放个", "真正的太阳", "LuaHook", "真正的神笔马良", "马良可识别二创", "联机mod", "更多的锤子":
				category, name = "其他", group
			}
		}

		if category == "" || version == "" || !strings.EqualFold(ext, ".zip") {
			p.skip(src)
			continue
		}
		if err := gaoshuPackage(p, src, version, category, name); err != nil {
			return err
		}
	}
	return nil
}

func gaoshuPackage(p *formatPlan, src, version, category, name string) error {
	entries, err := p.archive(src)
	if err != nil {
		return err
	}
	// 管理器只写 BepInEx，依赖游戏根目录资源或 MelonLoader 的包整体跳过。
	for _, entry := range entries {
		dir, _, _ := strings.Cut(entry, "/")
		switch strings.ToLower(dir) {
		case "skinloader", "map", "melonloader", "mods":
			p.skip(src)
			return nil
		}
	}
	return p.unpack(src, targetDir(p.author, version, category, name))
}
