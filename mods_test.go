package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func setupLibrary(t *testing.T, files map[string]string) {
	t.Helper()
	oldRoot, oldURL := rootDir, baseURL
	t.Cleanup(func() { rootDir, baseURL = oldRoot, oldURL })
	rootDir, baseURL = t.TempDir(), ""
	for relative, content := range files {
		target := filepath.Join(rootDir, relative)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func queryMods(t *testing.T, params url.Values) []ModInfo {
	t.Helper()
	rec := httptest.NewRecorder()
	handleModsList(rec, httptest.NewRequest(http.MethodGet, "/api/mods?"+params.Encode(), nil))
	var rows []ModInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func checkDownload(t *testing.T, link, content string) {
	t.Helper()
	if !strings.HasPrefix(link, strings.TrimRight(baseURL, "/")+"/api/path?") {
		t.Fatalf("unexpected download URL %q", link)
	}
	rec := httptest.NewRecorder()
	handlePathDownload(rec, httptest.NewRequest(http.MethodGet, link, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != content {
		t.Fatalf("GET %s: HTTP %d, body %q, want %q", link, rec.Code, rec.Body.String(), content)
	}
}

func TestNestedDownload(t *testing.T) {
	setupLibrary(t, map[string]string{
		"高数羽衫/高数羽衫-3.7/植物MOD/卷心菜/BepInEx/plugins/Cabbage.dll": "nested",
	})
	rows := queryMods(t, nil)
	if len(rows) != 1 {
		t.Fatalf("unexpected results %+v", rows)
	}
	checkDownload(t, rows[0].URL, "nested")
}

func TestPackageListingAndDownloads(t *testing.T) {
	const (
		author   = "作者 +&%#"
		category = "僵尸MOD"
		name     = "机甲 +&%#"
		plugin   = "主程序 +&%#.dll"
	)
	contents := map[string]string{
		"BepInEx/plugins/" + plugin:                "僵尸",
		"BepInEx/plugins/sub/" + plugin:            "different",
		"BepInEx/plugins/sub/skin/图 +#.png":        "image",
		"BepInEx/plugins/CustomizeLib.BepInEx.dll": "shared",
		"BepInEx/core/Il2CppInterop.Common.dll":    "core",
		"BepInEx/config/机甲.cfg":                    "config",
		"Manual.zip":                               "archive",
		"说明.txt":                                   "",
	}
	library := map[string]string{
		author + "/3.7/植物MOD/" + name + "/a.dll":               "other type",
		author + "/" + author + "-通用/" + category + "/单文件.dll": "generic",
		"乙/3.7/" + category + "/a.dll":                         "other author",
		author + "/3.7/" + category + "/说明.txt":                "unrelated",
		author + "/3.7/" + category + "/0Harmony.dll":          "framework",
	}
	for rel, content := range contents {
		library[author+"/3.7/"+category+"/"+name+"/"+rel] = content
	}
	setupLibrary(t, library)
	baseURL = "https://example.test/prefix/"
	values := url.Values{"ver": {"3.7"}, "author": {author}, "type": {category}}
	rows := queryMods(t, values)
	if len(rows) != 1 {
		t.Fatalf("unexpected results %+v", rows)
	}
	row := rows[0]
	if row.Author != author || row.GameVer != "3.7" || row.ModType != category || row.NameCN != name || row.FileName != plugin {
		t.Fatalf("unexpected primary %+v", row)
	}
	checkDownload(t, row.URL, "僵尸")
	for _, f := range row.Files {
		content, ok := contents[f.Path]
		if !ok || f.Size != int64(len(content)) {
			t.Fatalf("unexpected file %+v", f)
		}
		checkDownload(t, f.URL, content)
		delete(contents, f.Path)
	}
	if len(contents) != 0 {
		t.Fatalf("missing files %v", contents)
	}
	values.Set("ver", "通用")
	rows = queryMods(t, values)
	if len(rows) != 1 || len(rows[0].Files) != 1 || rows[0].Files[0].Path != "单文件.dll" || rows[0].URL != rows[0].Files[0].URL {
		t.Fatalf("unexpected single file %+v", rows)
	}
	checkDownload(t, rows[0].URL, "generic")
	values.Set("ver", "8.0")
	if queryMods(t, values) != nil {
		t.Error("empty query must retain null")
	}
}

func TestSkinAssets(t *testing.T) {
	setupLibrary(t, map[string]string{
		"甲/3.7/皮肤MOD/水晶/skin/a.skin": "skin",
		"甲/3.7/皮肤MOD/水晶/skin/a.json": "metadata",
		"甲/3.7/皮肤MOD/日光/sun.png":     "sun",
		"甲/3.7/皮肤MOD/教程/帮助.txt":      "manual",
		"甲/3.7/皮肤MOD/preview.png":    "unrelated",
	})
	rows := queryMods(t, nil)
	if len(rows) != 2 {
		t.Fatalf("unexpected skin packages %+v", rows)
	}
	for _, row := range rows {
		switch row.NameCN {
		case "水晶":
			if len(row.Files) != 2 {
				t.Errorf("incomplete skin %+v", row)
			}
		case "日光":
			checkDownload(t, row.URL, "sun")
		default:
			t.Errorf("unexpected skin %+v", row)
		}
	}
}

func TestAuthorVersionListingAndFilters(t *testing.T) {
	setupLibrary(t, map[string]string{
		"Alpha-Beta/Alpha-Beta-3.7/植物MOD/杨桃/Star.dll":            "3.7",
		"Alpha-Beta/Alpha-Beta-通用/植物MOD/豌豆/Pea.dll":              "通用",
		"Alpha-Beta/4.0/植物MOD/玉米/Corn.dll":                       "4.0",
		"Alpha-Beta/旧名-3.6.1/植物MOD/小菇/Shroom.dll":                "3.6.1",
		"Alpha-Beta/Alpha-Beta-4.1-preview/植物MOD/南瓜/Pumpkin.dll": "4.1-preview",
	})
	rec := httptest.NewRecorder()
	handleVersions(rec, httptest.NewRequest(http.MethodGet, "/api/versions", nil))
	var versions []string
	if err := json.Unmarshal(rec.Body.Bytes(), &versions); err != nil {
		t.Fatal(err)
	}
	want := []string{"3.6.1", "3.7", "4.0", "4.1-preview", "通用"}
	if !slices.Equal(versions, want) {
		t.Errorf("GET /api/versions = %v, want %v", versions, want)
	}
	for _, version := range want {
		rows := queryMods(t, url.Values{"author": {"Alpha-Beta"}, "ver": {version}})
		if len(rows) != 1 || rows[0].GameVer != version {
			t.Errorf("ver=%s: unexpected results %+v", version, rows)
			continue
		}
		checkDownload(t, rows[0].URL, version)
	}
}
