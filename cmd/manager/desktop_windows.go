package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const windowTitle = "植物大战僵尸融合版 MOD 管理器"

func reportError(message string) {
	fmt.Fprintln(os.Stderr, message)
	title, _ := windows.UTF16PtrFromString(windowTitle)
	text, _ := windows.UTF16PtrFromString(message)
	windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
}

func windowOptions() webview2.WindowOptions {
	user32 := windows.NewLazySystemDLL("user32.dll")
	user32.NewProc("SetProcessDPIAware").Call()
	dpi := uintptr(96)
	if getDPI := user32.NewProc("GetDpiForSystem"); getDPI.Find() == nil {
		dpi, _, _ = getDPI.Call()
	}
	metrics := user32.NewProc("GetSystemMetrics")
	width, _, _ := metrics.Call(0)  // SM_CXSCREEN
	height, _, _ := metrics.Call(1) // SM_CYSCREEN
	return webview2.WindowOptions{
		Title:  windowTitle,
		Center: true,
		Width:  uint(min(1000*dpi/96, width*95/100)),
		Height: uint(min(850*dpi/96, height*90/100)),
	}
}

func runDesktop(server *http.Server, listener net.Listener) error {
	version, err := webviewloader.GetInstalledVersion()
	if err != nil {
		return fmt.Errorf("检测 Microsoft Edge WebView2 运行时失败，请修复或重新安装运行时。\n%w", err)
	}
	if version == "" {
		return errors.New("未检测到 Microsoft Edge WebView2 运行时，请安装后重新启动管理器。\nhttps://developer.microsoft.com/microsoft-edge/webview2/")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("无法获取 WebView2 用户数据目录: %w", err)
	}

	// go-webview2 在初始化时已将主线程锁定到 COM STA，窗口和消息循环都留在该线程。
	view := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(cache, "pveRH-mod-manager", "WebView2"),
		WindowOptions: windowOptions(),
	})
	if view == nil {
		return errors.New("无法创建 WebView2 窗口，请检查运行时和本地缓存目录的写入权限。")
	}
	defer view.Destroy()

	done := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if !errors.Is(err, http.ErrServerClosed) {
			view.Dispatch(view.Terminate)
		}
		done <- err
	}()
	view.Navigate("http://" + server.Addr)
	view.Run()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		server.Close()
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("本地服务异常退出: %w", err)
	}
	return nil
}
