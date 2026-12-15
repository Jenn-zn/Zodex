// 配置层：全部来自环境变量，代码内零硬编码绝对路径/密钥
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

type Config struct {
	Port           int    // REST API + 前端静态托管端口
	RouterPort     int    // 聚合端点端口（Codex 指向这里）
	CodexHome      string // Codex 配置目录（含 config.toml / auth.json）
	DataDir        string // 应用数据目录（providers.json / logs.json / backups / master.key）
	WebDir         string // 前端构建产物目录
	Token          string // 可选：API 访问令牌
	RequestTimeout int    // 测速等出站请求超时（秒）
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func userHome() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

func Load() *Config {
	c := &Config{
		Port:           envInt("BASESWITCH_PORT", 8420),
		RouterPort:     envInt("BASESWITCH_ROUTER_PORT", 8421),
		CodexHome:      envOr("BASESWITCH_CODEX_HOME", filepath.Join(userHome(), ".codex")),
		DataDir:        envOr("BASESWITCH_DATA_DIR", filepath.Join(".", "data")),
		WebDir:         envOr("BASESWITCH_WEB_DIR", filepath.Join("..", "web", "dist")),
		Token:          os.Getenv("BASESWITCH_TOKEN"),
		RequestTimeout: envInt("BASESWITCH_REQUEST_TIMEOUT_S", 60),
	}
	return c
}

// RouterEndpoint 聚合端点对外地址（本机回环）
func (c *Config) RouterEndpoint() string {
	return fmt.Sprintf("http://127.0.0.1:%d/v1", c.RouterPort)
}
