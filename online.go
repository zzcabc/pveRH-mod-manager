package main

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ===== 服务器返回模型 =====

// ServerModInfo 服务器返回的 MOD 信息
type ServerModInfo struct {
	GameVer  string    `json:"game_ver"`
	Author   string    `json:"author"`
	ModType  string    `json:"mod_type"`
	NameCN   string    `json:"name_cn"`
	NameEN   string    `json:"name_en"`
	FileName string    `json:"file_name"`
	URL      string    `json:"url"`
	Files    []ModFile `json:"files,omitempty"`
}

type ModFile struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

func (info ServerModInfo) localItem() LocalModItem {
	name := info.NameCN
	if name == "" {
		name = info.FileName
	}
	return LocalModItem{
		DirName: name, DisplayName: ParseDisplayName(name),
		Category: info.ModType, Author: info.Author, Version: info.GameVer,
	}
}

// ===== HTTP 客户端 =====

var httpClient = &http.Client{
	Timeout: 15 * time.Second,
}

// ===== API 调用 =====

// FetchVersions 从服务器获取可用版本列表
func FetchVersions(serverURL string) ([]string, error) {
	apiURL := fmt.Sprintf("%s/api/versions", strings.TrimRight(serverURL, "/"))

	resp, err := httpClient.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("请求版本列表失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("服务器返回错误: %d", resp.StatusCode)
	}

	var versions []string
	if err := json.NewDecoder(resp.Body).Decode(&versions); err != nil {
		return nil, fmt.Errorf("解析版本列表失败: %w", err)
	}

	return versions, nil
}

// FetchAuthors 从服务器获取作者列表
func FetchAuthors(serverURL string) ([]string, error) {
	apiURL := fmt.Sprintf("%s/api/authors", strings.TrimRight(serverURL, "/"))

	resp, err := httpClient.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("请求作者列表失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("服务器返回错误: %d", resp.StatusCode)
	}

	var authors []string
	if err := json.NewDecoder(resp.Body).Decode(&authors); err != nil {
		return nil, fmt.Errorf("解析作者列表失败: %w", err)
	}

	return authors, nil
}

// FetchMods 从服务器查询 MOD 列表
// ver/author/modType 为空表示不过滤
func FetchMods(serverURL, ver, author, modType string) ([]ServerModInfo, error) {
	apiURL := fmt.Sprintf("%s/api/mods", strings.TrimRight(serverURL, "/"))

	params := url.Values{}
	if ver != "" {
		params.Set("ver", ver)
	}
	if author != "" {
		params.Set("author", author)
	}
	if modType != "" {
		params.Set("type", modType)
	}
	if len(params) > 0 {
		apiURL += "?" + params.Encode()
	}

	resp, err := httpClient.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("请求 MOD 列表失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("服务器返回错误: %d", resp.StatusCode)
	}

	var mods []ServerModInfo
	if err := json.NewDecoder(resp.Body).Decode(&mods); err != nil {
		return nil, fmt.Errorf("解析 MOD 列表失败: %w", err)
	}

	return mods, nil
}

// DownloadModFile 保留旧版单文件调用。完成下载后再替换目标文件。
func DownloadModFile(downloadURL, destDir, serverURL string) (string, error) {
	return downloadFile(ModFile{URL: downloadURL, Size: -1}, destDir, serverURL)
}

// 新版的目标文件名来自清单，响应头只用于旧服务。不同子目录里的同名文件独立暂存。
func downloadFile(entry ModFile, destDir, serverURL string) (string, error) {
	fullURL := entry.URL
	if strings.HasPrefix(fullURL, "/") {
		fullURL = strings.TrimRight(serverURL, "/") + fullURL
	}
	resp, err := httpClient.Get(fullURL)
	if err != nil {
		return "", fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载返回 HTTP %d", resp.StatusCode)
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(destDir, "download-*")
	if err != nil {
		return "", err
	}
	tmp := file.Name()
	var body io.Reader = resp.Body
	if entry.Size >= 0 {
		body = io.LimitReader(resp.Body, entry.Size+1)
	}
	n, err := io.Copy(file, body)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("保存下载文件失败: %w", err)
	}
	if entry.Size >= 0 {
		if n != entry.Size {
			os.Remove(tmp)
			return "", fmt.Errorf("文件大小不符，预期 %d 字节，收到 %d 字节，请刷新后重试", entry.Size, n)
		}
		return tmp, nil
	}

	defer os.Remove(tmp)
	name := extractFileName(resp, entry.URL)
	if strings.ContainsAny(name, "/\\") || !validPackagePath(name) {
		return "", fmt.Errorf("下载文件名无效 %q", name)
	}
	dest := filepath.Join(destDir, name)
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// 列表和安装入口使用相同的目标路径。旧服务器未提供清单时由附件名决定安装路径。
func (info ServerModInfo) installPaths() ([]string, error) {
	if len(info.Files) == 0 {
		return nil, fmt.Errorf("服务器返回的 MOD 文件清单为空，请刷新后重试")
	}
	paths := make([]string, len(info.Files))
	for i, file := range info.Files {
		if file.Size < 0 || file.URL == "" {
			return nil, fmt.Errorf("文件清单缺少有效的下载信息 %q", file.Path)
		}
		paths[i] = file.Path
	}
	return packageTargets(info.localItem().DirName, paths)
}

// DownloadAndInstallServerMod 先将整包下载并核对长度，再一次性交给安装记录管理。
func DownloadAndInstallServerMod(info ServerModInfo, gamePath, serverURL string) error {
	if gamePath == "" {
		return fmt.Errorf("请选择游戏目录")
	}
	tmp, err := os.MkdirTemp("", "pverh-download-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	item := info.localItem()
	if info.Files == nil {
		// 未发布清单的旧服务只提供一个文件，沿用附件名与插件目录约定。
		file, err := DownloadModFile(info.URL, tmp, serverURL)
		if err != nil {
			return fmt.Errorf("下载 MOD 失败: %w", err)
		}
		name := filepath.Base(file)
		if item.DirName == "" {
			item.DirName, item.DisplayName = name, name
		}
		return installPackage(gamePath, item, map[string]string{"plugins/" + name: file})
	}
	targets, err := info.installPaths()
	if err != nil {
		return err
	}
	staged := make(map[string]string, len(info.Files))
	for i, file := range info.Files {
		tmpFile, err := downloadFile(file, tmp, serverURL)
		if err != nil {
			return fmt.Errorf("下载 %s 失败 (%d/%d): %w", file.Path, i+1, len(info.Files), err)
		}
		staged[targets[i]] = tmpFile
	}
	return installPackage(gamePath, item, staged)
}

func extractFileName(resp *http.Response, downloadURL string) string {
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		return params["filename"]
	}
	if u, err := url.Parse(downloadURL); err == nil {
		if name := u.Query().Get("name"); name != "" {
			return name
		}
		if name := filepath.Base(u.Path); name != "." && name != string(filepath.Separator) {
			return name
		}
	}
	return "mod_download"
}
