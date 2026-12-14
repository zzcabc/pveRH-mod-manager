package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ModInfo 表示一个 mod 的元信息
type ModInfo struct {
	GameVer  string    `json:"game_ver"`
	Author   string    `json:"author"`
	ModType  string    `json:"mod_type"`
	NameCN   string    `json:"name_cn"`
	NameEN   string    `json:"name_en"`
	FileName string    `json:"file_name"`
	URL      string    `json:"url"`
	Files    []ModFile `json:"files,omitempty"`
}

// ModFile 描述包内的一个文件。Path 相对 MOD 目录，始终使用正斜杠。
type ModFile struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

var (
	rootDir      string
	listen       string
	baseURL      string
	formatSource string
	formatOutput string
	formatJSON   bool
)

func main() {
	flag.StringVar(&rootDir, "dir", ".", "Mod 文件根目录")
	flag.StringVar(&listen, "listen", ":8443", "监听地址")
	flag.StringVar(&baseURL, "url", "", "基础 URL (用于生成下载链接)")
	formatAuthor := flag.String("format", "", "整理指定作者的 MOD，all 表示全部已支持的作者")
	flag.StringVar(&formatOutput, "out", "", "独立输出库，命令行整理默认使用源目录旁的 <目录名>-Formatted")
	flag.BoolVar(&formatJSON, "json", false, "以 JSON 输出整理清单及文件哈希")
	dryRun := flag.Bool("dry-run", false, "仅预览格式化操作，不实际执行")
	flag.Parse()

	absDir, err := filepath.Abs(rootDir)
	if err != nil {
		log.Fatalf("无法解析根目录: %v", err)
	}
	rootDir = absDir
	formatSource = absDir

	// CLI 格式化模式
	if *formatAuthor != "" {
		if *dryRun {
			if err := dryRunFormat(rootDir, *formatAuthor); err != nil {
				log.Fatalf("预览失败: %v", err)
			}
			return
		}
		if err := formatAuthorMods(rootDir, *formatAuthor); err != nil {
			log.Fatalf("格式化失败: %v", err)
		}
		return
	}

	// 服务器模式
	if *dryRun || formatJSON {
		log.Fatal("-dry-run 和 -json 需要与 -format=<作者或 all> 一起使用")
	}
	if formatOutput != "" {
		_, rootDir, err = formatRoots(formatSource, formatOutput)
		if err != nil {
			log.Fatal(err)
		}
	}
	http.HandleFunc("/api/versions", handleVersions)
	http.HandleFunc("/api/mods", handleModsList)
	http.HandleFunc("/api/formatpath", handleFormatPath)
	http.HandleFunc("/api/path", handlePathDownload)
	http.HandleFunc("/api/authors", handleAuthors)
	http.Handle("/files/", http.StripPrefix("/files/", http.FileServer(http.Dir(rootDir))))

	displayAddr := listen
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "localhost" + displayAddr
	}
	log.Printf("服务器启动于 http://%s, 根目录: %s", displayAddr, rootDir)
	if err := http.ListenAndServe(listen, nil); err != nil {
		log.Fatalf("服务器启动失败: %v", err)
	}
}

// ============================================================
// API 处理器
// ============================================================

func handleVersions(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == http.MethodOptions {
		return
	}

	libraryLock.RLock()
	defer libraryLock.RUnlock()
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}

	versionSet := make(map[string]bool)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		authorDir := filepath.Join(rootDir, entry.Name())
		subEntries, err := os.ReadDir(authorDir)
		if err != nil {
			continue
		}
		for _, sub := range subEntries {
			if !sub.IsDir() {
				continue
			}
			ver := authorVersion(entry.Name(), sub.Name())
			if ver != "" {
				versionSet[ver] = true
			}
		}
	}

	versions := make([]string, 0, len(versionSet))
	for v := range versionSet {
		versions = append(versions, v)
	}
	sort.Strings(versions)
	writeJSON(w, versions)
}

func handleModsList(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == http.MethodOptions {
		return
	}

	verFilter := r.URL.Query().Get("ver")
	authorFilter := r.URL.Query().Get("author")
	typeFilter := r.URL.Query().Get("type")

	mods := scanMods(rootDir, verFilter, authorFilter, typeFilter)
	writeJSON(w, mods)
}

func handleFormatPath(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == http.MethodOptions {
		return
	}

	author := r.URL.Query().Get("author")
	if author == "" {
		writeJSON(w, map[string]string{"status": "error", "message": "缺少 author 参数"})
		return
	}

	src := formatSource
	if src == "" {
		src = rootDir
	}
	report, err := runFormat(src, formatOutput, author, r.URL.Query().Get("dry_run") == "true")
	if err != nil {
		writeJSON(w, map[string]string{"status": "error", "message": err.Error()})
		return
	}
	report.Files = nil
	writeJSON(w, map[string]any{"status": "ok", "message": fmt.Sprintf("%s 整理完成", author), "report": report})
}

func handlePathDownload(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == http.MethodOptions {
		return
	}

	modPath := r.URL.Query().Get("path")
	fileName := r.URL.Query().Get("name")

	if modPath == "" {
		writeJSON(w, map[string]string{"error": "缺少 path 参数"})
		return
	}

	if !filepath.IsLocal(modPath) || (fileName != "" && !filepath.IsLocal(fileName)) {
		http.Error(w, "禁止访问", http.StatusForbidden)
		return
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		http.Error(w, "资源库不可用", http.StatusInternalServerError)
		return
	}
	defer root.Close()
	relative := filepath.Join(modPath, fileName)
	info, err := root.Lstat(relative)
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "文件不存在", http.StatusNotFound)
		return
	}
	file, err := root.Open(relative)
	if err != nil {
		http.Error(w, "无法打开文件", http.StatusNotFound)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", info.Name()))
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func handleAuthors(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == http.MethodOptions {
		return
	}

	libraryLock.RLock()
	defer libraryLock.RUnlock()
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}

	var authors []string
	for _, entry := range entries {
		if entry.IsDir() {
			authors = append(authors, entry.Name())
		}
	}
	sort.Strings(authors)
	writeJSON(w, authors)
}

// ============================================================
// 文件扫描
// ============================================================

// 作者名和版本名均可含连字符。先移除完整作者前缀，再兼容旧命名和裸版本目录。
func authorVersion(author, dirName string) string {
	if version, ok := strings.CutPrefix(dirName, author+"-"); ok {
		return version
	}
	return extractVersion(dirName)
}

func extractVersion(name string) string {
	parts := strings.SplitN(name, "-", 2)
	if len(parts) >= 2 {
		return parts[len(parts)-1]
	}
	if len(name) > 0 && name[0] >= '0' && name[0] <= '9' {
		return name
	}
	return ""
}

var modFileExts = map[string]bool{
	".dll": true,
	".zip": true,
	".rar": true,
	".exe": true,
	".apk": true,
}

var frameworkDlls = map[string]bool{
	"0harmony.dll":                     true,
	"asmresolver.dll":                  true,
	"bepinex.core.dll":                 true,
	"bepinex.preloader.core.dll":       true,
	"bepinex.unity.common.dll":         true,
	"bepinex.unity.il2cpp.dll":         true,
	"customizelib.bepinex.dll":         true,
	"customizelib.bepinex.new.dll":     true,
	"mengxilib.bepinex.dll":            true,
	"il2cppinterop.common.dll":         true,
	"il2cppinterop.generator.dll":      true,
	"il2cppinterop.harmonysupport.dll": true,
	"il2cppinterop.runtime.dll":        true,
}

func scanMods(dir, verFilter, authorFilter, typeFilter string) []ModInfo {
	libraryLock.RLock()
	defer libraryLock.RUnlock()
	var mods []ModInfo

	authorEntries, err := os.ReadDir(dir)
	if err != nil {
		return mods
	}

	for _, authorEntry := range authorEntries {
		if !authorEntry.IsDir() {
			continue
		}
		author := authorEntry.Name()
		if authorFilter != "" && author != authorFilter {
			continue
		}

		authorDir := filepath.Join(dir, author)
		verEntries, err := os.ReadDir(authorDir)
		if err != nil {
			continue
		}

		for _, verEntry := range verEntries {
			if !verEntry.IsDir() {
				continue
			}
			verDirName := verEntry.Name()
			gameVer := authorVersion(author, verDirName)
			if gameVer == "" {
				continue
			}
			if verFilter != "" && gameVer != verFilter {
				continue
			}

			verDir := filepath.Join(authorDir, verDirName)
			categories, err := os.ReadDir(verDir)
			if err != nil {
				continue
			}
			for _, category := range categories {
				if typeFilter != "" && category.Name() != typeFilter {
					continue
				}
				parent := verDir
				entries := []os.DirEntry{category} // 兼容版本目录直属文件
				if category.IsDir() {
					parent = filepath.Join(verDir, category.Name())
					entries, err = os.ReadDir(parent)
					if err != nil {
						continue
					}
				}
				for _, entry := range entries {
					mod := ModInfo{
						GameVer: gameVer, Author: author, ModType: category.Name(), NameCN: entry.Name(),
					}
					if collectPackage(dir, filepath.Join(parent, entry.Name()), &mod) {
						mods = append(mods, mod)
					}
				}
			}
		}
	}

	sort.Slice(mods, func(i, j int) bool {
		if mods[i].Author != mods[j].Author {
			return mods[i].Author < mods[j].Author
		}
		if mods[i].GameVer != mods[j].GameVer {
			return mods[i].GameVer < mods[j].GameVer
		}
		return mods[i].NameCN < mods[j].NameCN
	})

	return mods
}

// 包的边界是分类下的第一级。旧客户端通过顶层 URL 下载主文件，
// 新客户端使用完整清单，因此框架依赖和附属资源不能从清单中过滤。
func collectPackage(root, packagePath string, mod *ModInfo) bool {
	best, bestDepth := 0, 0
	err := filepath.WalkDir(packagePath, func(filename string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(packagePath, filename)
		if err != nil {
			return err
		}
		if relative == "." { // 分类直属单文件
			relative = entry.Name()
		}
		dir, err := filepath.Rel(root, filepath.Dir(filename))
		if err != nil {
			return err
		}
		params := url.Values{"path": {filepath.ToSlash(dir)}, "name": {entry.Name()}}
		file := ModFile{
			Path: filepath.ToSlash(relative),
			URL:  strings.TrimRight(baseURL, "/") + "/api/path?" + params.Encode(),
			Size: info.Size(),
		}
		mod.Files = append(mod.Files, file)

		priority := primaryPriority(file.Path, mod.ModType == "皮肤MOD" && filename != packagePath)
		depth := strings.Count(file.Path, "/")
		if priority > best || priority == best && depth < bestDepth {
			best, bestDepth = priority, depth
			mod.FileName, mod.URL = entry.Name(), file.URL
		}
		return nil
	})
	// 读取中途失败时不发布残缺的包。
	return err == nil && best > 0
}

func primaryPriority(relative string, skinAsset bool) int {
	lower := strings.ToLower(relative)
	if frameworkDlls[path.Base(lower)] || strings.Contains("/"+lower, "/bepinex/core/") ||
		strings.HasPrefix(lower, "license/") || path.Base(lower) == "license" {
		return 0
	}
	ext := path.Ext(lower)
	if ext == ".dll" {
		if strings.Contains("/"+lower, "/plugins/") {
			return 4
		}
		return 3
	}
	if modFileExts[ext] {
		return 2
	}
	// 皮肤包可能只有皮肤资源，不含可单独加载的 DLL。
	if skinAsset {
		switch ext {
		case ".txt", ".md", ".pdf", ".url", ".ini", ".log":
			return 0
		}
		return 1
	}
	return 0
}

// ============================================================
// HTTP 工具
// ============================================================

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
