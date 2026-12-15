// Codex Switch 后端入口：REST API + 聚合路由 双服务
package main

import (
	"log"

	"baseswitch/internal/api"
	"baseswitch/internal/config"
	"baseswitch/internal/router"
	"baseswitch/internal/store"
)

func main() {
	cfg := config.Load()
	log.Printf("[baseswitch] CodexHome=%s DataDir=%s", cfg.CodexHome, cfg.DataDir)

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("[baseswitch] 存储初始化失败: %v", err)
	}

	// 聚合路由（Codex 指向它）
	go func() {
		if err := router.NewServer(cfg, st).Start(); err != nil {
			log.Fatalf("[router] 退出: %v", err)
		}
	}()

	// 管理后台 + 前端托管
	if err := api.NewServer(cfg, st).Start(); err != nil {
		log.Fatalf("[api] 退出: %v", err)
	}
}
