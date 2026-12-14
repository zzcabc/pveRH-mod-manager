package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func formatZip(t *testing.T, contents map[string]string) string {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, data := range contents {
		e, err := w.CreateHeader(&zip.FileHeader{Name: name, NonUTF8: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestFormatAllRetainsInputAndDependencies(t *testing.T) {
	const current = "慕容梧萱"
	const old = "慕容孤晴"
	const category = "BepInEx二创植物（4.1）"
	gbk, err := simplifiedchinese.GBK.NewEncoder().String("BepInEx/plugins/贴图/杨桃")
	if err != nil {
		t.Fatal(err)
	}
	plant := formatZip(t, map[string]string{
		"BepInEx/plugins/MoneyStar.dll":            "plugin",
		"BepInEx/plugins/CustomizeLib.BepInEx.dll": "pinned",
		"BepInEx/core/Lib.dll":                     "core",
		gbk:                                        "skin",
	})
	sources := map[string]string{
		"高数羽衫/BepInEx.zip":                                "shared",
		current + "/4.1/BepInEx.zip":                      "shared",
		current + "/4.2/BepInEx.zip":                      "other",
		current + "/4.1/" + category + "/杨桃.zip":          plant,
		current + "/4.1/插件(使用方法同二创)/词条.zip":               formatZip(t, map[string]string{"BepInEx/plugins/Word.dll": "word"}),
		current + "/4.1/可用最新前置库/CustomizeLib.BepInEx.dll": "optional",
		current + "/4.1/使用教程.txt":                         "instructions",
		current + "/4.2/新分类/未定义.bin":                      "retain",
		old + "/3.7/BepInEx二创植物（3.7）/杨桃.zip":              plant,
	}
	setupLibrary(t, sources)
	src := rootDir
	dst := filepath.Join(t.TempDir(), "output")
	planned, err := runFormat(src, dst, "all", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(planned.Unmatched) != 1 || !strings.HasSuffix(planned.Unmatched[0], "未定义.bin") {
		t.Fatalf("待核对项错误 %v", planned.Unmatched)
	}
	if planned.SkippedInputs != 5 || planned.OutputFiles != 10 {
		t.Fatalf("应跳过独立框架、可选库、教程和未识别文件，实际跳过 %d，输出 %d", planned.SkippedInputs, planned.OutputFiles)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("预览产生了输出 %v", err)
	}
	got, err := runFormat(src, dst, "all", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Written != planned.OutputFiles || got.InputFiles != len(sources) {
		t.Fatalf("预览与实际不符 %+v", got)
	}
	for name, data := range sources {
		if b, err := os.ReadFile(filepath.Join(src, name)); err != nil || string(b) != data {
			t.Fatalf("来源被改动 %s %v", name, err)
		}
	}
	for _, op := range got.Files {
		sum, err := formatFileHash(filepath.Join(dst, op.Target))
		if err != nil || op.SHA256 != sum {
			t.Fatalf("清单不符 %+v %v", op, err)
		}
	}
	again, err := runFormat(src, dst, "all", false)
	if err != nil || again.Written != 0 || again.Unchanged != planned.OutputFiles {
		t.Fatalf("重复整理不符 %v", err)
	}
	rootDir = dst
	rows := queryMods(t, url.Values{"author": {current}, "type": {"植物MOD"}})
	if len(rows) != 1 || len(rows[0].Files) != 4 || rows[0].FileName != "MoneyStar.dll" {
		t.Fatalf("上架清单不符 %+v", rows)
	}
	if len(queryMods(t, url.Values{"author": {old}})) != 1 || len(queryMods(t, url.Values{"type": {"其他"}})) != 1 {
		t.Fatal("旧作者或插件未上架")
	}
	for _, f := range rows[0].Files {
		content := map[string]string{"BepInEx/plugins/MoneyStar.dll": "plugin", "BepInEx/plugins/CustomizeLib.BepInEx.dll": "pinned", "BepInEx/core/Lib.dll": "core", "BepInEx/plugins/贴图/杨桃": "skin"}[f.Path]
		checkDownload(t, f.URL, content)
	}
	if data, err := os.ReadFile(filepath.Join(dst, "高数羽衫/BepInEx.zip")); err != nil || string(data) != "shared" {
		t.Fatalf("共享框架未保留 %v", err)
	}
	for _, dir := range []string{"配套资料", "前置框架"} {
		if _, err := os.Stat(filepath.Join(dst, current, dir)); !os.IsNotExist(err) {
			t.Errorf("不应生成 %s", dir)
		}
	}
}

func TestFormatConflictAndRetry(t *testing.T) {
	const srcFile = "慕容梧萱/4.1/BepInEx二创植物/名字.zip"
	const target = "慕容梧萱/慕容梧萱-4.1/植物MOD/名字/BepInEx/plugins/"
	setupLibrary(t, map[string]string{srcFile: formatZip(t, map[string]string{"BepInEx/plugins/B.dll": "original"})})
	dst := filepath.Join(t.TempDir(), "library")
	if _, err := runFormat(rootDir, dst, "all", false); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"changed", "original"} {
		archive := formatZip(t, map[string]string{"BepInEx/plugins/A.dll": "new", "BepInEx/plugins/B.dll": content})
		if err := os.WriteFile(filepath.Join(rootDir, srcFile), []byte(archive), 0644); err != nil {
			t.Fatal(err)
		}
		got, err := runFormat(rootDir, dst, "all", false)
		if content == "changed" {
			if err == nil {
				t.Fatal("同名不同内容应报错")
			}
			if _, err := os.Stat(filepath.Join(dst, target, "A.dll")); !os.IsNotExist(err) {
				t.Fatal("失败后留下了新增文件")
			}
		} else if err != nil || got.Unchanged != 1 || got.Written != 1 {
			t.Fatalf("重试失败 %+v %v", got, err)
		}
		data, err := os.ReadFile(filepath.Join(dst, target, "B.dll"))
		if err != nil || string(data) != "original" {
			t.Fatal("原有目标被替换")
		}
	}
}

func TestFormatInvalidInput(t *testing.T) {
	const author = "慕容梧萱"
	const name = author + "/4.1/BepInEx二创植物/坏包.zip"
	setupLibrary(t, map[string]string{name: "broken"})
	dst := filepath.Join(t.TempDir(), "output")
	for _, content := range []string{"broken", formatZip(t, map[string]string{"../escape.dll": "x"}), formatZip(t, map[string]string{"BepInEx\\plugins\\..\\x.dll": "x"})} {
		if err := os.WriteFile(filepath.Join(rootDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := runFormat(rootDir, dst, "all", false); err == nil {
			t.Fatal("无效 ZIP 不应成功")
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Fatal("失败后产生了部分输出")
		}
	}
	for _, bad := range []string{rootDir, filepath.Join(rootDir, "child"), filepath.Dir(rootDir)} {
		if _, _, err := formatRoots(rootDir, bad); err == nil {
			t.Fatalf("源与目标重叠 %s", bad)
		}
	}
	if _, err := runFormat(rootDir, dst, "unknown", false); err == nil {
		t.Fatal("未知作者不应静默成功")
	}
}

func TestFormatDoesNotMergeStaleFiles(t *testing.T) {
	const name = "慕容梧萱/4.1/BepInEx二创植物/示例.zip"
	setupLibrary(t, map[string]string{name: formatZip(t, map[string]string{"BepInEx/plugins/A.dll": "before"})})
	dst := filepath.Join(t.TempDir(), "out")
	if _, err := runFormat(rootDir, dst, "all", false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, name), []byte(formatZip(t, map[string]string{"BepInEx/plugins/B.dll": "after"})), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := runFormat(rootDir, dst, "all", false); err == nil || !strings.Contains(err.Error(), "A.dll") {
		t.Fatalf("不应将已过期的插件混入新包 %v", err)
	}
	rootDir = dst
	rows := queryMods(t, nil)
	if len(rows) != 1 || len(rows[0].Files) != 1 || rows[0].FileName != "A.dll" {
		t.Fatalf("旧包应保持完好 %+v", rows)
	}
}

func TestFormatHTTP(t *testing.T) {
	setupLibrary(t, map[string]string{"慕容梧萱/4.1/使用教程.txt": "help", "慕容梧萱/4.1/插件/样例.zip": formatZip(t, map[string]string{"Sample.dll": "plugin"})})
	oldSrc, oldDst := formatSource, formatOutput
	t.Cleanup(func() { formatSource, formatOutput = oldSrc, oldDst })
	formatSource = rootDir
	formatOutput = filepath.Join(t.TempDir(), "output")
	rootDir = formatOutput
	for _, dry := range []bool{true, false} {
		link := "/api/formatpath?author=all"
		if dry {
			link += "&dry_run=true"
		}
		rec := httptest.NewRecorder()
		handleFormatPath(rec, httptest.NewRequest(http.MethodGet, link, nil))
		var data struct {
			Status string
			Report formatReport
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil || data.Status != "ok" || data.Report.DryRun != dry || data.Report.OutputFiles != 1 || data.Report.SkippedInputs != 1 {
			t.Fatalf("返回不符 %s", rec.Body)
		}
		if _, err := os.Stat(filepath.Join(rootDir, "慕容梧萱/配套资料")); !os.IsNotExist(err) {
			t.Fatal("HTTP 不应生成配套资料")
		}
		_, err := os.Stat(filepath.Join(rootDir, "慕容梧萱/慕容梧萱-4.1/其他/样例/Sample.dll"))
		if os.IsNotExist(err) != dry {
			t.Fatalf("写入不符 %v", err)
		}
	}
}
