package main

import (
	"fmt"
	"os"
)

func main() {
	cfg, err := LoadConfig()
	if err != nil {
		reportError(fmt.Sprintf("加载配置失败，请检查程序目录中的 config.json。\n%v", err))
		os.Exit(1)
	}

	fmt.Printf("[启动] 游戏目录: %d 个, MOD目录: %d 个, 服务器: %s\n",
		len(cfg.GamePath), len(cfg.ModPath), cfg.ServerURL)

	if err := StartServer(cfg); err != nil {
		reportError(err.Error())
		os.Exit(1)
	}
}
