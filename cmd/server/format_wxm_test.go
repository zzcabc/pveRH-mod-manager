package main

import (
	"archive/zip"
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 只有一个节和一段 CLR 元数据的样例，不需要实际加载程序集。
func wxmTestDLL(t *testing.T, assembly string) string {
	t.Helper()
	metadata := "BSJB\x00" + assembly + "\x00"
	optional := pe.OptionalHeader32{Magic: 0x10b, NumberOfRvaAndSizes: 16}
	optional.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_COM_DESCRIPTOR] = pe.DataDirectory{VirtualAddress: 0x2000, Size: 16}
	header := pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_I386, NumberOfSections: 1, SizeOfOptionalHeader: uint16(binary.Size(optional))}
	section := pe.SectionHeader32{VirtualAddress: 0x2000, SizeOfRawData: uint32(16 + len(metadata))}
	section.PointerToRawData = uint32(binary.Size(header) + binary.Size(optional) + binary.Size(section))
	var b bytes.Buffer
	for _, value := range []any{header, optional, section, [4]uint32{16, 0, 0x2010, uint32(len(metadata))}} {
		if err := binary.Write(&b, binary.LittleEndian, value); err != nil {
			t.Fatal(err)
		}
	}
	b.WriteString(metadata)
	b.WriteString("MengxiLib.BepInEx\x00") // 元数据之外的字符串不能算作库引用。
	return b.String()
}

func formatWXMSample(t *testing.T, files map[string]string) string {
	t.Helper()
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "output")
	for name, content := range files {
		file := filepath.Join(src, "梧萱梦汐", name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	preview, err := runFormat(src, dst, "梧萱梦汐", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) || len(preview.Unmatched) != 0 {
		t.Fatalf("预览写入目标或存在未识别资源 %v %v", err, preview.Unmatched)
	}
	for _, file := range preview.Files {
		if !strings.HasPrefix(file.Target, "梧萱梦汐/梧萱梦汐-") {
			t.Errorf("预览不应包含 MOD 包之外的文件 %s", file.Target)
		}
	}
	report, err := runFormat(src, dst, "梧萱梦汐", false)
	if err != nil {
		t.Fatal(err)
	}
	if report.Written != preview.OutputFiles {
		t.Fatalf("实际写入 %d，预览 %d", report.Written, preview.OutputFiles)
	}
	for _, dir := range []string{"配套资料", "前置框架"} {
		if _, err := os.Lstat(filepath.Join(dst, "梧萱梦汐", dir)); !os.IsNotExist(err) {
			t.Errorf("不应生成梧萱梦汐/%s，检查结果 %v", dir, err)
		}
	}
	for name, want := range files {
		if b, err := os.ReadFile(filepath.Join(src, "梧萱梦汐", name)); err != nil || string(b) != want {
			t.Fatalf("原始资料发生变化 %s %v", name, err)
		}
	}
	return dst
}

func TestWXMVersionsAndPackages(t *testing.T) {
	const old = "3.7（更新）/"
	const newBranch = "4.0.5-fix（重构）/MOD（更换了自己的前置库）/"
	const pinned = ".【置顶】MOD前置文件（请安装）/"
	const customize = "BepInEx/plugins/CustomizeLib.BepInEx.dll"
	const mengxi = "BepInEx/plugins/MengXiLib.BepInEx.dll"
	const alternate = "BepInEx/plugins/CustomizeLib.BepInEx.NEW.dll"
	dll := wxmTestDLL(t, "CustomizeLib.BepInEx")
	usesMengxi := wxmTestDLL(t, "MengxiLib.BepInEx")
	independent := wxmTestDLL(t, "BepInEx.Core")
	dst := formatWXMSample(t, map[string]string{
		old + pinned + customize: "3.7", old + pinned + alternate: "备选",
		old + pinned + "dotnet/host.dll":                  "框架",
		old + "MOD植物/坚果/白鱼版/Nut.dll":                      dll,
		old + "MOD植物/坚果/林秋版/Nut.dll":                      dll,
		old + "MOD植物/坚果/images/icon.png":                  "共有图片",
		old + "MOD植物/坚果/lib/common.dll":                   independent,
		old + "MOD插件/ID导出插件/PlantIdLogger.dll":            independent,
		old + "MOD插件/ID导出插件/安装说明.txt":                     "热键",
		old + "MOD插件/ID导出插件/使用说明.md":                      "如何使用",
		old + "MOD插件/使用说明书/教程.md":                         "分类说明",
		old + "MOD插件/说明.txt":                              "其他说明",
		old + "MOD地图/丛林/BepInEx/plugins/Jungle.dll":       dll,
		old + "MOD地图/丛林/BepInEx/core/Common.dll":          "core",
		old + "MOD地图/丛林/BepInEx/core/Runtime.dll":         "runtime",
		old + "MOD铲子/MoreShovel.BepInex.dll":              independent,
		old + "MOD铲子/MoreShovels/ice.png":                 "铲子",
		old + "MOD手套/MoreGlove.BepInEx.dll":               independent,
		old + "MOD手套/MoreGloves/Gold.png":                 "手套",
		old + "安卓适配版/MOD植物/坚果/Nut.dll":                    "安卓版",
		old + "修改器/PVZRHTools.rar":                        "工具原包",
		newBranch + pinned + mengxi:                       "4.0.5",
		newBranch + "MOD僵尸/白舞王（不需前置库）/Dance.dll":          usesMengxi,
		newBranch + "MOD植物/双子/Main.dll":                   usesMengxi,
		newBranch + "MOD植物/双子/Helper.dll":                 independent,
		newBranch + "MOD植物/双子/data/first.dat":             "data",
		newBranch + "林秋鲑鱼MOD（已兼容安卓）/鲑鱼/Salmon.dll":        usesMengxi,
		newBranch + "林秋鲑鱼MOD（已兼容安卓）/自动播放/Auto.dll":        independent,
		newBranch + "联机MOD/Client/BepInEx/plugins/联机.dll": "联机版",
	})
	const v37 = "梧萱梦汐-3.7/"
	const v405 = "梧萱梦汐-4.0.5/"
	for file, want := range map[string]string{
		v37 + "植物MOD/坚果_林秋版/" + customize:      "3.7",
		v37 + "植物MOD/坚果_白鱼版/images/icon.png":   "共有图片",
		v37 + "其他/ID导出插件/说明/ID导出插件/安装说明.txt":   "热键",
		v37 + "其他/ID导出插件/说明/ID导出插件/使用说明.md":    "如何使用",
		v37 + "关卡/丛林/BepInEx/core/Common.dll":  "core",
		v37 + "关卡/丛林/BepInEx/core/Runtime.dll": "runtime",
		v37 + "其他/MOD铲子/MoreShovels/ice.png":   "铲子",
		v37 + "其他/MOD手套/MoreGloves/Gold.png":   "手套",
		v405 + "植物MOD/双子/" + mengxi:            "4.0.5",
		v405 + "植物MOD/双子/data/first.dat":       "data",
		v405 + "其他/林秋鲑鱼_鲑鱼/" + mengxi:          "4.0.5",
	} {
		if b, err := os.ReadFile(filepath.Join(dst, "梧萱梦汐", file)); err != nil || string(b) != want {
			t.Errorf("文件 %s 检查失败 %v", file, err)
		}
	}
	expected := map[string]int{
		"坚果_白鱼版": 4, "坚果_林秋版": 4, "丛林": 4, "MOD铲子": 2, "MOD手套": 2, "ID导出插件": 3,
		"白舞王（不需前置库）": 1, "双子": 4, "林秋鲑鱼_鲑鱼": 2, "林秋鲑鱼_自动播放": 1,
	}
	for _, row := range scanMods(dst, "", "梧萱梦汐", "") {
		if len(row.Files) != expected[row.NameCN] {
			t.Errorf("多余或不完整的包 %s %v", row.NameCN, row.Files)
		}
		delete(expected, row.NameCN)
	}
	if len(expected) != 0 {
		t.Fatalf("缺少 MOD %v", expected)
	}
}

func TestWXMPluginDataPaths(t *testing.T) {
	const base = "3.7/MOD插件/图鉴/"
	dst := formatWXMSample(t, map[string]string{
		base + "BepInEx/plugins/Guide.dll":    "plugin",
		base + "BepInEx/plugins/data/ids.txt": "ids",
		base + "BepInEx/config/设置说明.md":       "config",
		base + "data/README.md":               "nested",
		base + "values.txt":                   "values",
		base + "使用说明.md":                      "manual",
	})
	for file, want := range map[string]string{
		"BepInEx/plugins/data/ids.txt": "ids",
		"BepInEx/config/设置说明.md":       "config",
		"data/README.md":               "nested",
		"values.txt":                   "values",
		"说明/图鉴/使用说明.md":                "manual",
	} {
		b, err := os.ReadFile(filepath.Join(dst, "梧萱梦汐/梧萱梦汐-3.7/其他/图鉴", file))
		if err != nil || string(b) != want {
			t.Errorf("包内路径错误 %s %q %v", file, b, err)
		}
	}
}

func TestWXMVariantBundledLibrary(t *testing.T) {
	for _, tt := range []struct{ assembly, bundled string }{
		{"CustomizeLib.BepInEx", "CustomizeLib.BepInEx.dll"},
		{"MengxiLib.BepInEx", "Plugins/MengXiLib.BepInEx.dll"},
		{"MengxiLib.BepInEx", "BepInEx/plugins/MengxiLib.BepInEx.dll"},
	} {
		t.Run(tt.bundled, func(t *testing.T) {
			const base = "4.1/MOD植物/坚果/"
			pinned := "BepInEx/plugins/" + tt.assembly + ".dll"
			dll := wxmTestDLL(t, tt.assembly)
			dst := formatWXMSample(t, map[string]string{
				"4.1/.【置顶】MOD前置文件/" + pinned: "版本前置",
				base + "自带版/Nut.dll":         dll,
				base + "自带版/" + tt.bundled:   "随包前置",
				base + "普通版/Nut.dll":         dll,
			})
			rows := scanMods(dst, "4.1", "梧萱梦汐", "植物MOD")
			if len(rows) != 2 || len(rows[0].Files) != 2 || len(rows[1].Files) != 2 {
				t.Fatalf("每个变体应只有主插件和一个前置 DLL，实际为 %v", rows)
			}
			for file, want := range map[string]string{"坚果_自带版/" + tt.bundled: "随包前置", "坚果_普通版/" + pinned: "版本前置"} {
				b, err := os.ReadFile(filepath.Join(dst, "梧萱梦汐/梧萱梦汐-4.1/植物MOD", file))
				if err != nil || string(b) != want {
					t.Errorf("前置来源错误 %s %q %v", file, b, err)
				}
			}
		})
	}
}

func TestWXMSkinArchive(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"917/HypnoQueen", "917/说明.txt"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	dst := formatWXMSample(t, map[string]string{
		"4.2/MOD（更新）/MOD皮肤/魅后菇.zip":             buf.String(),
		"4.2/融合版联机MOD/M版框架/MelonLoader.x64.zip": "独立框架",
	})
	rows := scanMods(dst, "4.2", "梧萱梦汐", "")
	if len(rows) != 1 || rows[0].NameCN != "魅后菇" || len(rows[0].Files) != 1 ||
		rows[0].Files[0].Path != "BepInEx/plugins/Skin/HypnoQueen" {
		t.Fatalf("应仅发布皮肤资源 %v", rows)
	}
}
