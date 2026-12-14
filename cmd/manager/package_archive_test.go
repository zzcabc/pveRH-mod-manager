package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func storeArchive(t *testing.T, entries ...[2]string) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "BepInEx.zip")
	out, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	z := zip.NewWriter(out)
	for _, entry := range entries {
		w, err := z.Create(entry[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, entry[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return filename
}

func TestModifierGBKPaths(t *testing.T) {
	game := t.TempDir()
	gbk := func(name string) string {
		encoded, err := simplifiedchinese.GBK.NewEncoder().String(name)
		if err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	archive := storeArchive(t,
		[2]string{gbk(`BepInEx\plugins\贴图\`), ""},
		[2]string{gbk(`BepInEx\plugins\贴图\杨桃.png`), "skin"})
	if err := InstallModifier(ModifierPack{SourcePath: archive}, game); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, filepath.Join(game, "BepInEx", "plugins", "贴图", "杨桃.png"), "skin")
}

func TestPackageArchiveSharedDependency(t *testing.T) {
	game := t.TempDir()
	item := storeSample("卷心菜")
	lib := "core/Il2CppInterop.Common.dll"
	src := storeWrite(t, filepath.Join(t.TempDir(), "source"), "shared")
	if err := installPackage(game, item, map[string]string{lib: src, "plugins/mod.dll": src}); err != nil {
		t.Fatal(err)
	}
	archive := storeArchive(t,
		[2]string{"winhttp.dll", "framework"},
		[2]string{"BepInEx/plugins/", ""},
		[2]string{"BepInEx/core/Il2CppInterop.Common.dll", "shared"})
	if err := InstallBepInEx(game, []string{filepath.Dir(archive)}); err != nil {
		t.Fatal(err)
	}
	if err := UninstallMod(storedItem(t, game, item)); err != nil {
		t.Fatal(err)
	}
	storeCheck(t, filepath.Join(game, "winhttp.dll"), "framework")
	storeCheck(t, filepath.Join(game, "BepInEx", lib), "shared")
	storeMissing(t, filepath.Join(game, "BepInEx", "plugins", "mod.dll"))
	if !DirExists(filepath.Join(game, "BepInEx", "plugins")) {
		t.Fatal("removed framework's empty plugin directory")
	}
}

func TestPackageArchiveConflict(t *testing.T) {
	for _, test := range []struct{ reason, before, current, archive string }{
		{"different content", "", "mod", "other"},
		{"an original to restore", "before", "mod", "mod"},
		{"modified after installation", "", "edited", "mod"},
	} {
		t.Run(test.reason, func(t *testing.T) {
			game := t.TempDir()
			item := storeSample("甲")
			lib := filepath.Join(game, "BepInEx", "core", "lib.dll")
			if test.before != "" {
				storeWrite(t, lib, test.before)
			}
			src := storeWrite(t, filepath.Join(t.TempDir(), "source"), "mod")
			if err := installPackage(game, item, map[string]string{"core/lib.dll": src, "plugins/shared.dll": src}); err != nil {
				t.Fatal(err)
			}
			storeWrite(t, lib, test.current)
			archive := storeArchive(t,
				[2]string{"new/file.txt", "must not extract"},
				[2]string{"BepInEx/plugins/shared.dll", "mod"},
				[2]string{"BepInEx/core/LIB.dll", test.archive})
			err := InstallModifier(ModifierPack{SourcePath: archive}, game)
			if err == nil || !strings.Contains(err.Error(), "先移除") {
				t.Fatalf("expected uninstall advice for a package conflict, got %v", err)
			}
			storeMissing(t, filepath.Join(game, "new"))
			storeCheck(t, lib, test.current)
			storeWrite(t, lib, "mod")
			if err := UninstallMod(storedItem(t, game, item)); err != nil {
				t.Fatal(err)
			}
			storeMissing(t, filepath.Join(game, "BepInEx", "plugins", "shared.dll"))
			if test.before != "" {
				storeCheck(t, lib, test.before)
			} else {
				storeMissing(t, lib)
			}
		})
	}
}

func TestPackageArchiveUnrelatedPlugin(t *testing.T) {
	game, item := t.TempDir(), storeSample("乙")
	framework := storeArchive(t, [2]string{"BepInEx/core/helper.dll", "framework"})
	if err := InstallBepInEx(game, []string{filepath.Dir(framework)}); err != nil {
		t.Fatal(err)
	}
	src := storeWrite(t, filepath.Join(t.TempDir(), "source"), "mod")
	if err := installPackage(game, item, map[string]string{"plugins/mod.dll": src}); err != nil {
		t.Fatal(err)
	}
	archive := storeArchive(t, [2]string{"BepInEx/plugins/tool.dll", "tool"})
	if err := InstallModifier(ModifierPack{SourcePath: archive}, game); err != nil {
		t.Fatal(err)
	}
	got := storedItem(t, game, item)
	storeCheck(t, got.SourcePath, "mod")
	if err := UninstallMod(got); err != nil {
		t.Fatal(err)
	}
	storeMissing(t, got.SourcePath)
	storeCheck(t, filepath.Join(game, "BepInEx", "core", "helper.dll"), "framework")
	storeCheck(t, filepath.Join(game, "BepInEx", "plugins", "tool.dll"), "tool")
}
