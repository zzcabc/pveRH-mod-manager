package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func storeSample(name string) LocalModItem {
	return LocalModItem{DirName: name, DisplayName: name, Category: "僵尸MOD", Author: "样例", Version: "3.7"}
}

func storeWrite(t *testing.T, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return name
}

func storeCheck(t *testing.T, name, content string) {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil || string(got) != content {
		t.Fatalf("%s: expected %q, got %q (%v)", name, content, got, err)
	}
}

func storeMissing(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("expected missing %s, got %v", name, err)
		}
	}
}

func storedItem(t *testing.T, game string, item LocalModItem) LocalModItem {
	t.Helper()
	items, err := managedPackages(game)
	if err != nil {
		t.Fatal(err)
	}
	for _, found := range items {
		if found.PackageID == packageID(item) {
			return found
		}
	}
	t.Fatalf("package %s missing from %v", item.DirName, items)
	return LocalModItem{}
}

func TestPackageStoreRoundTrip(t *testing.T) {
	game, src := t.TempDir(), t.TempDir()
	root := filepath.Join(game, "BepInEx")
	lib := storeWrite(t, filepath.Join(root, "core", "lib.dll"), "original")
	cfg := storeWrite(t, filepath.Join(root, "config", "setting.ini"), "same")
	unrelated := storeWrite(t, filepath.Join(root, "plugins", "other.dll"), "old")
	item := storeSample("重装机甲")
	files := map[string]string{
		"plugins/重装/Mech.dll":              storeWrite(t, filepath.Join(src, "a"), "mod"),
		"plugins/重装/另一个.DLL":               storeWrite(t, filepath.Join(src, "b"), "helper"),
		"plugins/重装/data/a.txt":            storeWrite(t, filepath.Join(src, "c"), "asset"),
		"core/lib.dll":                     storeWrite(t, filepath.Join(src, "d"), "new"),
		"config/setting.ini":               storeWrite(t, filepath.Join(src, "e"), "same"),
		"plugins/CustomizeLib.BepInEx.dll": storeWrite(t, filepath.Join(src, "f"), "framework"),
	}
	if err := commitPackage(game, item, files); err != nil {
		t.Fatal(err)
	}
	got := storedItem(t, game, item)
	if got.SourcePath != filepath.Join(root, "plugins", "重装", "Mech.dll") ||
		got.Category != item.Category || got.Version != item.Version || got.Author != item.Author ||
		!slices.Equal(got.DllNames, []string{"CustomizeLib.BepInEx.dll", "Mech.dll", "另一个.DLL"}) || len(got.Files) != len(files) {
		t.Fatalf("incorrect installed entry %+v", got)
	}
	for name, source := range files {
		data, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		storeCheck(t, filepath.Join(root, name), string(data))
	}
	// 安装记录来自游戏目录。重复安装须保留首次备份，并修复缺失的文件。
	if err := os.Remove(got.SourcePath); err != nil {
		t.Fatal(err)
	}
	if err := commitPackage(game, item, files); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, got.SourcePath, "mod")
	bad := got
	bad.SourcePath = unrelated
	if err := removePackage(bad); err == nil {
		t.Fatal("accepted an unrelated uninstall target")
	}
	got.Files = []string{"plugins/other.dll"}
	if err := removePackage(got); err != nil {
		t.Fatal(err)
	}
	storeMissing(t, filepath.Join(root, "plugins", "重装"), filepath.Join(root, packageStoreDir))
	storeCheck(t, unrelated, "old")
	storeCheck(t, lib, "original")
	storeCheck(t, cfg, "same")
	storeCheck(t, files["plugins/重装/Mech.dll"], "mod")
}

func TestPackageStoreSharedFiles(t *testing.T) {
	game, src := t.TempDir(), t.TempDir()
	root := filepath.Join(game, "BepInEx")
	lib := storeWrite(t, filepath.Join(root, "core", "lib.dll"), "before")
	shared := storeWrite(t, filepath.Join(src, "shared"), "common")
	a, b := storeSample("甲"), storeSample("乙")
	filesA := map[string]string{"core/lib.dll": shared, "plugins/甲.dll": shared, "plugins/shared/data": shared}
	filesB := map[string]string{"core/lib.dll": shared, "plugins/乙.dll": shared, "plugins/shared/data": shared}
	results := make(chan error, 3)
	go func() { results <- commitPackage(game, a, filesA) }()
	go func() { results <- commitPackage(game, b, filesB) }()
	go func() { results <- commitPackage(game, b, filesB) }()
	for range 3 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
	if items, err := managedPackages(game); err != nil || len(items) != 2 {
		t.Fatalf("two packages expected: %v %v", items, err)
	}
	if err := commitPackage(game, storeSample("丙"), map[string]string{"plugins/shared/data": storeWrite(t, filepath.Join(src, "conflict"), "different")}); err == nil {
		t.Fatal("overwrote a shared asset")
	}
	if err := removePackage(storedItem(t, game, a)); err != nil {
		t.Fatal(err)
	}
	storeMissing(t, filepath.Join(root, "plugins", "甲.dll"))
	storeCheck(t, filepath.Join(root, "plugins", "shared", "data"), "common")
	storeCheck(t, filepath.Join(root, "plugins", "乙.dll"), "common")
	storeCheck(t, lib, "common")
	if err := removePackage(storedItem(t, game, b)); err != nil {
		t.Fatal(err)
	}
	storeMissing(t, filepath.Join(root, "plugins", "shared"), filepath.Join(root, "plugins", "乙.dll"))
	storeCheck(t, lib, "before")
}

func TestPackageStoreRollbackAndRetry(t *testing.T) {
	game, src := t.TempDir(), t.TempDir()
	root := filepath.Join(game, "BepInEx")
	first := storeWrite(t, filepath.Join(root, "core", "common.dll"), "before")
	staged := storeWrite(t, filepath.Join(src, "sample"), "mod")
	last := filepath.Join(root, "plugins", "z.dat")
	item := storeSample("复测")
	files := map[string]string{"core/common.dll": staged, "plugins/a.dll": staged, "plugins/z.dat": filepath.Join(src, "missing")}
	if err := commitPackage(game, item, files); err == nil {
		t.Fatal("expected failure for missing staged file")
	}
	storeCheck(t, first, "before")
	storeMissing(t, filepath.Join(root, "plugins", "a.dll"), filepath.Join(root, packageStoreDir))
	files["plugins/z.dat"] = staged
	if err := commitPackage(game, item, files); err != nil {
		t.Fatal(err)
	}
	got := storedItem(t, game, item)
	storeWrite(t, last, "modified")
	if err := removePackage(got); err == nil {
		t.Fatal("removed a user change")
	}
	storeCheck(t, first, "mod")
	storeCheck(t, got.SourcePath, "mod")
	storeCheck(t, last, "modified")
	storeWrite(t, last, "mod")
	if err := removePackage(storedItem(t, game, item)); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, first, "before")
	storeMissing(t, last, got.SourcePath)
}

func TestPackageStoreOriginalRequiredForRemoval(t *testing.T) {
	game, src := t.TempDir(), t.TempDir()
	root := filepath.Join(game, "BepInEx")
	lib := storeWrite(t, filepath.Join(root, "core", "lib.dll"), "original")
	source := storeWrite(t, filepath.Join(src, "a"), "installed")
	files := map[string]string{"plugins/a.dll": source, "core/lib.dll": source}
	item := storeSample("备份")
	if err := commitPackage(game, item, files); err != nil {
		t.Fatal(err)
	}
	got := storedItem(t, game, item)
	storeWrite(t, source, "changed package")
	if err := commitPackage(game, item, files); err == nil {
		t.Fatal("replaced an installed package without uninstalling")
	}
	backup := filepath.Join(root, packageFile{Path: "core/lib.dll"}.backup())
	storeWrite(t, backup, "corrupt")
	if err := removePackage(got); err == nil {
		t.Fatal("restored a corrupt original")
	}
	storeCheck(t, lib, "installed")
	storeCheck(t, got.SourcePath, "installed")
	// 修复备份后，即使主 DLL 已被手动删除，仍可根据原清单还原其余文件。
	storeWrite(t, backup, "original")
	if err := os.Remove(got.SourcePath); err != nil {
		t.Fatal(err)
	}
	if err := removePackage(storedItem(t, game, item)); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, lib, "original")
	storeMissing(t, filepath.Join(root, "plugins"), filepath.Join(root, packageStoreDir))
}

func TestPackageStoreInvalidPathsAndIndex(t *testing.T) {
	game, src := t.TempDir(), t.TempDir()
	file := storeWrite(t, filepath.Join(src, "file"), "mod")
	item := storeSample("路径")
	for _, name := range []string{"../other", "/other", "C:/other", "plugins/../core/x", "plugins\\other", "plugins/x.", "plugins/a:foo", strings.ToUpper(packageStoreDir) + "/config"} {
		if err := commitPackage(game, item, map[string]string{name: file}); err == nil {
			t.Fatalf("accepted invalid relative path %q", name)
		}
	}
	if err := commitPackage(game, item, map[string]string{"plugins/Foo.dll": file, "plugins/foo.dll": file}); err == nil {
		t.Fatal("accepted duplicate files")
	}
	if err := commitPackage(game, item, map[string]string{"plugins/a.dll": file}); err != nil {
		t.Fatal(err)
	}
	got := storedItem(t, game, item)
	storeWrite(t, filepath.Join(game, "BepInEx", packageIndexPath), "{}")
	if _, err := managedPackages(game); err == nil {
		t.Fatal("expected a corrupt index error")
	}
	if err := removePackage(got); err == nil {
		t.Fatal("removed with a corrupt index")
	}
	storeCheck(t, got.SourcePath, "mod")
}

func TestPackageStoreNoLinkedDestination(t *testing.T) {
	game, outside := t.TempDir(), t.TempDir()
	src := storeWrite(t, filepath.Join(t.TempDir(), "source"), "mod")
	root := filepath.Join(game, "BepInEx")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "plugins")
	if err := os.Symlink(outside, link); err != nil {
		if runtime.GOOS != "windows" {
			t.Skipf("cannot create test link on this host: %v", err)
		}
		// 普通 Windows 帐户可能无法创建符号链接，目录联接无需该权限。
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command",
			"$ErrorActionPreference='Stop'; New-Item -ItemType Junction -Path $env:PVZ_TEST_LINK -Target $env:PVZ_TEST_TARGET | Out-Null")
		cmd.Env = append(os.Environ(), "PVZ_TEST_LINK="+link, "PVZ_TEST_TARGET="+outside)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cannot create test junction: %v %s", err, output)
		}
	}
	if err := commitPackage(game, storeSample("链接"), map[string]string{"plugins/a.dll": src}); err == nil {
		t.Fatal("wrote through a linked directory")
	}
	storeMissing(t, filepath.Join(outside, "a.dll"))
}
