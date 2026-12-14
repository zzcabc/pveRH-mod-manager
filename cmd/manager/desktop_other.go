//go:build !windows

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
)

// 非 Windows 平台保留原有的浏览器入口。
func runDesktop(server *http.Server, listener net.Listener) error {
	command := "xdg-open"
	if runtime.GOOS == "darwin" {
		command = "open"
	}
	go exec.Command(command, "http://"+server.Addr).Run()
	defer server.Close()
	return server.Serve(listener)
}

func reportError(message string) {
	fmt.Fprintln(os.Stderr, message)
}
