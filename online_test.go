package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestOnlinePackageDownloadAndRetry(t *testing.T) {
	game := t.TempDir()
	root := filepath.Join(game, "BepInEx")
	legacy := storeWrite(t, filepath.Join(root, "plugins", "old.dll"), "old")
	info := ServerModInfo{
		GameVer: "3.7", Author: "甲", ModType: "僵尸MOD", NameCN: "整包",
		URL: "/one", FileName: "Bomb.dll", Files: []ModFile{
			{Path: "BepInEx/plugins/Bomb.dll", URL: "/one", Size: 3},
			{Path: "BepInEx/plugins/data/Bomb.dll", URL: "/two", Size: 3},
			{Path: "BepInEx/config/配置.ini", URL: "/empty", Size: 0},
			{Path: "skin/skin_01", URL: "/asset", Size: 5},
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/mods", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("author") != info.Author {
			t.Errorf("筛选条件丢失 %v", r.URL)
		}
		json.NewEncoder(w).Encode([]ServerModInfo{info})
	})
	for url, content := range map[string]string{"/one": "one", "/two": "two", "/empty": "", "/short": "x", "/long": "assets", "/asset": "asset"} {
		mux.HandleFunc(url, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, content) })
	}
	server := httptest.NewServer(mux)
	defer server.Close()
	mods, err := FetchMods(server.URL, "3.7", info.Author, info.ModType)
	if err != nil || len(mods) != 1 || len(mods[0].Files) != 4 {
		t.Fatalf("查询结果错误 %+v %v", mods, err)
	}
	for _, broken := range []string{"/404", "/short", "/long"} {
		mods[0].Files[3].URL = broken
		if err := DownloadAndInstallServerMod(mods[0], game, server.URL); err == nil {
			t.Fatalf("%s 不应成功", broken)
		}
		storeMissing(t, filepath.Join(root, "plugins", "Bomb.dll"), filepath.Join(root, "config"), filepath.Join(root, packageStoreDir))
		storeCheck(t, legacy, "old")
	}
	mods[0].Files[3].URL = "/asset"
	if err := DownloadAndInstallServerMod(mods[0], game, server.URL); err != nil {
		t.Fatal(err)
	}
	server.Close()
	for rel, content := range map[string]string{"plugins/Bomb.dll": "one", "plugins/data/Bomb.dll": "two", "config/配置.ini": "", "plugins/skin/skin_01": "asset"} {
		storeCheck(t, filepath.Join(root, rel), content)
	}
	rows, err := ScanInstalledMods(game)
	if err != nil || len(rows["僵尸MOD"]) != 1 || len(rows["植物MOD"]) != 1 {
		t.Fatalf("已安装列表错误 %+v %v", rows, err)
	}
	installed := rows["僵尸MOD"][0]
	if len(installed.Files) != 4 || installed.PackageID != packageID(info.localItem()) {
		t.Fatalf("安装记录错误 %+v", installed)
	}
	for _, target := range []string{"plugins/Bomb.dll", "plugins/data", "config/配置.ini"} {
		if err := UninstallMod(LocalModItem{SourcePath: filepath.Join(root, target)}); err == nil {
			t.Errorf("旧条目不应能单独删除 %s", target)
		}
	}
	if err := UninstallMod(installed); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, legacy, "old")
	storeMissing(t, installed.SourcePath, filepath.Join(root, "plugins", "data"), filepath.Join(root, "plugins", "skin"), filepath.Join(root, "config"), filepath.Join(root, packageStoreDir))
	if err := UninstallMod(rows["植物MOD"][0]); err != nil {
		t.Fatal(err)
	}
	storeMissing(t, legacy)
}

func TestLegacySingleFileServer(t *testing.T) {
	game := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", "attachment; filename=\"Old.dll\"")
		fmt.Fprint(w, "legacy")
	}))
	defer srv.Close()
	mod := ServerModInfo{NameCN: "旧版", ModType: "植物MOD", URL: "/api/path?name=Other.dll"}
	if err := DownloadAndInstallServerMod(mod, game, srv.URL); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(game, "BepInEx", "plugins", "Old.dll")
	storeCheck(t, dest, "legacy")
	if err := UninstallMod(storedItem(t, game, mod.localItem())); err != nil {
		t.Fatal(err)
	}
	storeMissing(t, dest)
	mod.Files = []ModFile{}
	if err := DownloadAndInstallServerMod(mod, game, srv.URL); err == nil {
		t.Fatal("空清单不能降级为单文件安装")
	}
}

func TestLocalPackageScanAndRemoveAll(t *testing.T) {
	lib, game := t.TempDir(), t.TempDir()
	base := filepath.Join(lib, "作者", "作者-3.7", "植物MOD")
	storeWrite(t, filepath.Join(base, "重复目标", "x.dll"), "one")
	storeWrite(t, filepath.Join(base, "重复目标", "BepInEx", "plugins", "x.dll"), "two")
	src := storeWrite(t, filepath.Join(base, "可用", "Plant.dll"), "new")
	storeWrite(t, filepath.Join(base, "可用", "CustomizeLib.BepInEx.dll"), "lib")
	storeWrite(t, filepath.Join(base, "可用", "BepInEx", "core", "shared.dll"), "shared")
	storeWrite(t, filepath.Join(base, "可用", "data", "sub", "a.txt"), "data")
	bep := filepath.Join(game, "BepInEx")
	orig := storeWrite(t, filepath.Join(bep, "plugins", "Plant.dll"), "original")
	old := storeWrite(t, filepath.Join(bep, "plugins", "old.dll"), "old")
	local, err := ScanLocalMods(lib, "3.7")
	if err != nil || len(local["植物MOD"]) != 1 || local["植物MOD"][0].DirName != "可用" {
		t.Fatalf("一个无效包不应影响其他包 %+v %v", local, err)
	}
	item := local["植物MOD"][0]
	if len(item.DllNames) != 2 || item.DllNames[0] != "Plant.dll" {
		t.Errorf("本地列表应该优先展示实际插件，得到 %v", item.DllNames)
	}
	if err := InstallLocalMod(item, game); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, orig, "new")
	storeCheck(t, filepath.Join(bep, "plugins", "data", "sub", "a.txt"), "data")
	if err := UninstallAllMods(game); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, orig, "original")
	storeCheck(t, src, "new")
	storeMissing(t, old, filepath.Join(bep, "core", "shared.dll"), filepath.Join(bep, "plugins", "data"), filepath.Join(bep, packageStoreDir))
}

func TestInvalidPackageTargets(t *testing.T) {
	for _, names := range [][]string{{"../x.dll"}, {"/abs.dll"}, {"BepInEx/../x.dll"}, {"BepInEx/.pverh-mod-manager/index.json"}, {"x.dll", "BepInEx/plugins/X.dll"}, {".\\x.dll"}, {"a.zip", "BepInEx/plugins/a.zip"}} {
		if _, err := packageTargets("样例", names); err == nil {
			t.Errorf("接受了无效目标 %v", names)
		}
	}
}

func TestMengxiLibraryIsNotTheMainPlugin(t *testing.T) {
	lib, game := t.TempDir(), t.TempDir()
	base := filepath.Join(lib, "梧萱梦汐", "梧萱梦汐-4.0.5", "僵尸MOD", "无头骑士")
	const plugin = "NoHeadUltimateHorse.BepInEx.dll"
	storeWrite(t, filepath.Join(base, plugin), "main")
	storeWrite(t, filepath.Join(base, "BepInEx", "plugins", "MengxiLib.BepInEx.dll"), "library")
	local, err := ScanLocalMods(lib, "4.0.5")
	if err != nil || len(local["僵尸MOD"]) != 1 {
		t.Fatalf("本地扫描失败 %v %v", local, err)
	}
	item := local["僵尸MOD"][0]
	if len(item.DllNames) != 2 || item.DllNames[0] != plugin {
		t.Errorf("本地包主插件错误 %v", item.DllNames)
	}
	if err := InstallLocalMod(item, game); err != nil {
		t.Fatal(err)
	}
	record := storedItem(t, game, item)
	if filepath.Base(record.SourcePath) != plugin || len(record.Files) != 2 {
		t.Fatalf("整包主插件错误 %+v", record)
	}
}
