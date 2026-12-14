package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestLocalLibraryVersionAndCategoryRules(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{
		"甲-乙/旧名-3.7/植物MOD/花/Flower.dll",
		"甲-乙/旧名-3.7/植物MOD/散装.dll",
		"甲-乙/旧名-3.7/扩展分类/其他/Other.dll",
		"甲-乙/3.6.1/植物MOD/旧版/Old.dll",
		"甲-乙/甲-乙-3.7-preview/植物MOD/预览版/Pre.dll",
		"甲-乙/甲-乙-通用/其他/资源包/data/icon.png",
		"甲-乙/甲-乙-通用/修改器/子目录/PvZRHModfied.zip",
		"甲-乙/未知/修改器/子目录/嵌套/PvZRHModfied.zip",
	} {
		storeWrite(t, filepath.Join(root, name), name)
	}
	versions := DetectVersions([]string{filepath.Join(root, "不存在"), root})
	if !slices.Equal(versions, []string{"3.6.1", "3.7", "通用"}) {
		t.Fatalf("本地版本列表 %v", versions)
	}
	rows, err := ScanLocalMods(root, "3.7")
	if err != nil || len(rows) != 5 || len(rows["植物MOD"]) != 1 || rows["植物MOD"][0].DirName != "花" ||
		len(rows["其他"]) != 1 || rows["其他"][0].Version != "通用" ||
		!slices.Equal(rows["其他"][0].Files, []string{"plugins/资源包/data/icon.png"}) {
		t.Fatalf("本地扫描错误 %+v %v", rows, err)
	}
	pack, err := FindModifier(root, "3.7")
	if err != nil || pack.Version != "3.7" || pack.Author != "甲-乙" {
		t.Fatalf("未找到通用修改器 %+v %v", pack, err)
	}
	if packs := FindAllModifiers(root); len(packs) != 2 {
		t.Fatalf("全部修改器应包含未识别版本下的嵌套 ZIP %+v", packs)
	}
}

func TestLegacyPluginVisibilityAndRemoval(t *testing.T) {
	game := t.TempDir()
	plugins := filepath.Join(game, "BepInEx", "plugins")
	old := storeWrite(t, filepath.Join(plugins, "0Harmony.dll"), "legacy")
	lib := storeWrite(t, filepath.Join(plugins, "HengMingModsLib.dll"), "lib")
	rows, err := ScanInstalledMods(game)
	if err != nil || len(rows["植物MOD"]) != 1 || rows["植物MOD"][0].SourcePath != old {
		t.Fatalf("旧插件列表错误 %+v %v", rows, err)
	}
	if err := UninstallMod(LocalModItem{SourcePath: lib}); err == nil {
		t.Fatal("前置库不能作为旧插件单独移除")
	}
	if err := UninstallMod(rows["植物MOD"][0]); err != nil {
		t.Fatal(err)
	}
	storeMissing(t, old)
	storeCheck(t, lib, "lib")
}
