package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gaoshuZip(t *testing.T, entries ...string) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range entries {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func formatGaoshuSample(t *testing.T, files map[string]string) {
	t.Helper()
	sources := make(map[string]string)
	for name, data := range files {
		sources["高数羽衫/"+name] = data
	}
	setupLibrary(t, sources)
	src, dst := rootDir, filepath.Join(t.TempDir(), "library")
	preview, err := runFormat(src, dst, "高数羽衫", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Unmatched) != 0 {
		t.Errorf("已知样例未归类 %v", preview.Unmatched)
	}
	for _, op := range preview.Files {
		if strings.HasPrefix(op.Target, "高数羽衫/配套资料/") || strings.HasPrefix(op.Target, "高数羽衫/手动安装/") {
			t.Errorf("预览不应包含 %s", op.Target)
		}
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("预览写入了输出目录或无法检查目录: %v", err)
	}
	result, err := runFormat(src, dst, "高数羽衫", false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Written != preview.OutputFiles {
		t.Errorf("预览 %d 个目标，实际写入 %d", preview.OutputFiles, result.Written)
	}
	for _, dir := range []string{"配套资料", "手动安装"} {
		if _, err := os.Stat(filepath.Join(dst, "高数羽衫", dir)); !os.IsNotExist(err) {
			t.Errorf("不应生成目录 %s，Stat 返回 %v", dir, err)
		}
	}
	for name, data := range sources {
		got, err := os.ReadFile(filepath.Join(src, name))
		if err != nil || string(got) != data {
			t.Errorf("原文件发生变化 %s: %v", name, err)
		}
	}
	rootDir = dst
}

func TestGaoshuPlantsAndZombies(t *testing.T) {
	files := make(map[string]string)
	expected := make(map[string]string)
	for _, version := range []string{"3.6.1", "3.7", "3.9", "4.0"} {
		raw := version
		if raw == "3.6.1" {
			raw = "3.6（兼容3.6.1）"
		}
		for _, pack := range []struct{ dir, zip, category, name, main string }{
			{"2.二创植物", "AstralGodCabbage-究极星神卷心菜.zip", "植物MOD", "AstralGodCabbage-究极星神卷心菜", "AstralGodCabbage.dll"},
			{"3.二创僵尸", "僵尸-CannonGargantuar-伽农炮僵尸.zip", "僵尸MOD", "CannonGargantuar-伽农炮僵尸", "CannonGargantuar.dll"},
		} {
			files[pack.dir+"/"+raw+"/"+pack.zip] = gaoshuZip(t, "BepInEx/core/Il2CppInterop.Common.dll",
				"BepInEx/core/Il2CppInterop.Runtime.dll", "BepInEx/plugins/"+pack.main)
			expected[version+"/"+pack.category+"/"+pack.name] = pack.main
		}
	}
	formatGaoshuSample(t, files)
	for _, row := range queryMods(t, nil) {
		key := row.GameVer + "/" + row.ModType + "/" + row.NameCN
		if row.FileName != expected[key] || len(row.Files) != 3 {
			t.Errorf("主文件或依赖不符 %+v", row)
		}
		checkDownload(t, row.URL, "BepInEx/plugins/"+expected[key])
		for _, file := range row.Files {
			checkDownload(t, file.URL, file.Path)
		}
		delete(expected, key)
	}
	if len(expected) != 0 {
		t.Errorf("未被扫描的包 %v", expected)
	}
}

func TestGaoshuMixedResources(t *testing.T) {
	const (
		common = "BepInEx/core/Il2CppInterop.Common.dll"
		skin   = "BepInEx/plugins/SkinLoader.dll"
		level  = "BepInEx/plugins/LevelLoader.dll"
		lua    = `BepInEx\plugins\LuaHook\LuaHook.IL2CPP.dll`
		cfg    = `BepInEx\config\dev.luahook.framework.cfg.example`
		online = "BepInEx/plugins/PvZRHOnlineBepinexMod.dll"
		modZip = "1.修改器/3.7/PC/PvZRHModfiedFor3.7.zip"
		melon  = "融合Mod/皮肤加载器/SkinLoader.Melon.zip"
		hammer = "融合Mod/更多的锤子/3.1.1/MoreHammer.zip"
	)
	files := map[string]string{
		"BepInEx.zip":                      gaoshuZip(t, "winhttp.dll"),
		modZip:                             gaoshuZip(t, "PvZRHModfied.exe"),
		"1.修改器/4.1/PC/修改器.exe":             "pc",
		"1.修改器/4.1/其他/其他.APK":              "android",
		"1.修改器/3.9/植物ID表3.9.txt":           "ids",
		"其他说明.txt":                         "notes",
		"4.二创小宠物/宠物.zip":                   gaoshuZip(t, "BepInEx/plugins/Pet.dll"),
		"周年庆单品/周年庆.ZIP":                    gaoshuZip(t, "BepInEx/plugins/Anniversary.dll"),
		"植物皮肤/杨桃.zip":                      gaoshuZip(t, skin, "SkinLoader/23/StarFruit"),
		"融合Mod/丛林图/JungleLevel.zip":        gaoshuZip(t, level, "BepInEx/plugins/JungleLevel.dll", "Map/Jungle"),
		"融合Mod/纯水图/AllWaterLevel.zip":      gaoshuZip(t, level, "BepInEx/plugins/AllWaterLevel.dll"),
		"融合Mod/皮肤加载器/SkinLoader.zip":       gaoshuZip(t, skin),
		"融合Mod/领袖僵尸调整包/Boss.zip":           gaoshuZip(t, "BepInEx/plugins/Boss.dll"),
		"融合Mod/LuaHook/LuaHook-IL2CPP.zip": gaoshuZip(t, lua, cfg, "README.md"),
		"融合Mod/联机mod/4.0.5/联机.zip":         gaoshuZip(t, common, online),
		melon:                              gaoshuZip(t, "Mods/SkinLoader.Melon.dll"),
		hammer:                             gaoshuZip(t, "BepInEx/plugins/MoreHammer.dll"),
	}
	formatGaoshuSample(t, files)
	for rel, want := range map[string]string{
		"BepInEx.zip": files["BepInEx.zip"],
		"高数羽衫-3.7/修改器/PvZRHModfiedFor3.7/PvZRHModfiedFor3.7.zip":  files[modZip],
		"高数羽衫-4.1/修改器/修改器.exe":                                    "pc",
		"高数羽衫-通用/植物MOD/宠物/BepInEx/plugins/Pet.dll":                "BepInEx/plugins/Pet.dll",
		"高数羽衫-通用/植物MOD/周年庆/BepInEx/plugins/Anniversary.dll":       "BepInEx/plugins/Anniversary.dll",
		"高数羽衫-通用/关卡/纯水图/" + level:                                 level,
		"高数羽衫-通用/皮肤MOD/皮肤加载器/" + skin:                             skin,
		"高数羽衫-通用/僵尸MOD/领袖僵尸调整包_Boss/BepInEx/plugins/Boss.dll":     "BepInEx/plugins/Boss.dll",
		"高数羽衫-通用/其他/LuaHook/" + strings.ReplaceAll(lua, `\`, "/"): lua,
		"高数羽衫-通用/其他/LuaHook/" + strings.ReplaceAll(cfg, `\`, "/"): cfg,
		"高数羽衫-通用/其他/LuaHook/README.md":                            "README.md",
		"高数羽衫-4.0.5/其他/联机mod/" + online:                           online,
		"高数羽衫-4.0.5/其他/联机mod/" + common:                           common,
	} {
		if got, err := os.ReadFile(filepath.Join(rootDir, "高数羽衫", rel)); err != nil || string(got) != want {
			t.Errorf("文件内容或路径不符 %s: %v", rel, err)
		}
	}
	for _, row := range queryMods(t, nil) {
		if row.NameCN == "杨桃" || row.NameCN == "丛林图" || row.FileName == "SkinLoader.Melon.dll" || row.GameVer == "3.1.1" {
			t.Errorf("不应自动安装 %+v", row)
		}
	}
}
