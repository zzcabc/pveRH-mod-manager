package main

import (
	"path"
	"regexp"
	"strings"
)

var murongVersion = regexp.MustCompile("^[0-9]+\\.[0-9]+(\\.[0-9]+)?$")

// 两个作者名对应同一种发布结构。ZIP 内已有的依赖按原样随包分发，
// 不复制独立框架和可选兼容库，保留各包自带的 CustomizeLib。
func planMurong(p *formatPlan) error {
	for _, src := range p.files {
		version, rel, ok := strings.Cut(src, "/")
		if !ok || !murongVersion.MatchString(version) {
			continue
		}
		dir, file, nested := strings.Cut(rel, "/")
		switch {
		case strings.EqualFold(rel, "BepInEx.zip"), strings.Contains(dir, "前置库"),
			strings.HasPrefix(dir, "其他版本"), strings.EqualFold(path.Ext(rel), ".txt"):
			p.skip(src)
		case nested && strings.EqualFold(path.Ext(file), ".zip"):
			var category string
			switch {
			case strings.Contains(dir, "BepInEx二创植物"):
				category = "植物MOD"
			case strings.HasPrefix(dir, "插件"):
				category = "其他"
			default:
				continue
			}
			name := strings.TrimSuffix(path.Base(file), path.Ext(file))
			if err := p.unpack(src, targetDir(p.author, version, category, name)); err != nil {
				return err
			}
		}
	}
	return nil
}
