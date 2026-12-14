package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSalmonCollections(t *testing.T) {
	const (
		author = "林秋鲑鱼"
		pc     = author + "/鲑鱼MOD整理4.0 (9.25更新）/1.PC版本/"
		plant  = pc + "3.Mod植物/隐藏植物/金鱼/"
		zipSrc = author + "/历史MOD整理/鲑鱼MOD整理 3.8.1 (8.14更新）.zip"
		old    = "鲑鱼MOD整理 3.8.1 (8.14更新）/BepinEX版本/"
	)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for file, content := range map[string]string{
		"1.AllMod集合/BepInEx/plugins/all.dll":                    "all-old",
		"2.Mod植物-诸神进化/寒冰/BepInEx/plugins/ice.dll":               "ice",
		"2.Mod植物/寒冰/BepInEx/plugins/ice.dll":                    "ice",
		"2.Mod植物/ice.dll":                                       "ice",
		"3.Mod僵尸/企鹅/BepInEx/plugins/penguin.dll":                "penguin",
		"4.ModSkin皮肤/金毛/BepInEx/plugins/skin/skin_1342_0":       "skin",
		"4.ModSkin皮肤/金毛/License/LICENSE":                        "license",
		"4.ModSkin皮肤/All 皮肤集合/BepInEx/plugins/skin/skin_1342_0": "skin",
		"5.Mod关卡/窝瓜/BepInEx/plugins/stage.dll":                  "stage",
		"6.BepInEx前置框架/winhttp.dll":                             "framework-old",
	} {
		f, err := w.Create(old + file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	library := map[string]string{
		author + "/安装教程.txt": "help",
		zipSrc:               buf.String(),
		pc + "1.BepInEx前置框架/dotnet/System.dll":            "framework",
		pc + "2.AllMod集合/BepInEx/plugins/all.dll":         "all",
		pc + "3.Mod植物/All 二创植物集合/BepInEx/plugins/all.dll": "plants",
		pc + "6.Mod皮肤/颜值脸/BepInEx/plugins/skin/skin_2":    "face",
		pc + "8.Mod插件/插件功能一栏.txt":                         "instructions",
		pc + "8.Mod插件/辅助/BepInEx/plugins/tool.dll":        "tool",
	}
	files := map[string]string{
		"BepInEx/core/Il2CppInterop.Common.dll":    "core",
		"BepInEx/plugins/CustomizeLib.BepInEx.dll": "shared",
		"BepInEx/plugins/main.dll":                 "main",
		"BepInEx/plugins/sub/extra.dll":            "extra",
		"BepInEx/plugins/skin/skin_1":              "asset",
		"BepInEx/config/a.cfg":                     "config",
		"License/LICENSE":                          "license",
	}
	for file, content := range files {
		library[plant+file] = content
	}
	setupLibrary(t, library)
	src, dst := rootDir, filepath.Join(t.TempDir(), "new")
	preview, err := runFormat(src, dst, author, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Unmatched) != 0 {
		t.Fatalf("待核对 %v", preview.Unmatched)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("预览不应创建目录，Stat 返回 %v", err)
	}
	if _, err := runFormat(src, dst, author, false); err != nil {
		t.Fatal(err)
	}
	for file, want := range library {
		if data, err := os.ReadFile(filepath.Join(src, file)); err != nil || string(data) != want {
			t.Errorf("原始文件缺失或内容不符 %s，读取错误 %v", file, err)
		}
	}
	for _, dir := range []string{"配套资料", "前置框架", "合集"} {
		if _, err := os.Stat(filepath.Join(dst, author, dir)); !os.IsNotExist(err) {
			t.Errorf("不应生成目录 %s，Stat 返回 %v", dir, err)
		}
	}
	if preview.OutputFiles != 14 {
		t.Errorf("预览应仅包含 14 个独立包文件，实际 %d", preview.OutputFiles)
	}
	rootDir = dst
	want := map[string]string{
		"4.0/植物MOD/金鱼":   "main",
		"4.0/皮肤MOD/颜值脸":  "face",
		"4.0/其他/辅助":      "tool",
		"3.8.1/植物MOD/寒冰": "ice",
		"3.8.1/僵尸MOD/企鹅": "penguin",
		"3.8.1/关卡/窝瓜":    "stage",
		"3.8.1/皮肤MOD/金毛": "skin",
	}
	for _, row := range queryMods(t, nil) {
		key := row.GameVer + "/" + row.ModType + "/" + row.NameCN
		if _, ok := want[key]; !ok {
			t.Fatalf("重复或不应上架的包 %s", key)
		}
		checkDownload(t, row.URL, want[key])
		delete(want, key)
		if row.NameCN == "金鱼" {
			for _, file := range row.Files {
				if _, ok := files[file.Path]; !ok {
					t.Fatalf("意外的包内文件 %s", file.Path)
				}
				checkDownload(t, file.URL, files[file.Path])
				delete(files, file.Path)
			}
			if len(files) != 0 {
				t.Errorf("整包清单缺文件 %v", files)
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("未发布的包 %v", want)
	}
}
