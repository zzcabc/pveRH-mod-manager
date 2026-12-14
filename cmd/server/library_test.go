package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmptyAndMissingLibrary(t *testing.T) {
	setupLibrary(t, nil)
	library := rootDir
	for _, test := range []struct {
		path    string
		handler http.HandlerFunc
		empty   string
	}{
		{"/api/authors", handleAuthors, "null"},
		{"/api/versions", handleVersions, "[]"},
		{"/api/mods", handleModsList, "null"},
	} {
		query := func() string {
			rec := httptest.NewRecorder()
			test.handler(rec, httptest.NewRequest(http.MethodGet, test.path, nil))
			return strings.TrimSpace(rec.Body.String())
		}
		rootDir = library
		if got := query(); got != test.empty {
			t.Errorf("empty library %s = %s, want %s", test.path, got, test.empty)
		}
		rootDir = filepath.Join(library, "missing")
		got := query()
		if test.path == "/api/mods" {
			if got != "null" {
				t.Errorf("missing library %s = %s, want null", test.path, got)
			}
		} else {
			var result map[string]string
			if err := json.Unmarshal([]byte(got), &result); err != nil || result["error"] == "" {
				t.Errorf("missing library %s = %s, want error", test.path, got)
			}
		}
	}
}

func TestServerLegacyLibraryLayout(t *testing.T) {
	setupLibrary(t, map[string]string{
		"甲-乙/甲-乙-3.7-pre/直属.zip":                   "zip",
		"甲-乙/甲-乙-3.7-pre/扩展分类/HengMingModsLib.dll": "dll",
		"甲-乙/甲-乙-3.7-pre/扩展分类/0Harmony.dll":        "framework",
		"甲-乙/甲-乙-通用/扩展分类/旧版.dll":                   "generic",
	})
	params := url.Values{"ver": {"3.7-pre"}, "author": {"甲-乙"}}
	rows := queryMods(t, params)
	if len(rows) != 2 {
		t.Fatalf("unexpected packages %+v", rows)
	}
	for category, content := range map[string]string{"直属.zip": "zip", "扩展分类": "dll"} {
		params.Set("type", category)
		rows := queryMods(t, params)
		if len(rows) != 1 || rows[0].ModType != category || len(rows[0].Files) != 1 ||
			rows[0].Files[0].Path != rows[0].NameCN || rows[0].Files[0].URL != rows[0].URL {
			t.Fatalf("unexpected standalone file %+v", rows)
		}
		checkDownload(t, rows[0].URL, content)
	}
}
