# Codex Switch

多基模并行在线的 Codex CLI 接入管理器：一次配置聚合端点，`codex --model <模型ID>` 自由选用任意在线基模，Key 自动匹配。

## 快速开始（Docker）

```bash
docker compose up -d --build
# 打开 http://127.0.0.1:8420/
```

Windows 挂载 Codex 目录：

```powershell
$env:CODEX_HOME="$env:USERPROFILE\.codex"; docker compose up -d --build
```

国内网络拉不动 Docker Hub 时，用加速站前缀构建（已实测可用）：

```bash
docker compose build --build-arg REGISTRY=docker.m.daocloud.io/library && docker compose up -d
```

## 本地开发

```bash
# 后端（Go，零第三方依赖）
cd server && go build -o baseswitch.exe ./cmd/server
BASESWITCH_CODEX_HOME=~/.codex ./baseswitch.exe

# 前端（React + Vite，默认 mock 数据演示模式）
cd web && npm install && npm run dev
# 连真实后端：VITE_API_MODE=http VITE_API_BASE_URL=http://127.0.0.1:8420/api npm run dev
```

## 配置（全部环境变量，零硬编码）

| 变量 | 默认 | 说明 |
|---|---|---|
| `BASESWITCH_PORT` | 8420 | 管理后台端口 |
| `BASESWITCH_ROUTER_PORT` | 8421 | 聚合端点端口 |
| `BASESWITCH_CODEX_HOME` | `~/.codex` | Codex 配置目录 |
| `BASESWITCH_DATA_DIR` | `./data` | 数据目录（档案/密钥/备份/日志） |
| `BASESWITCH_WEB_DIR` | `../web/dist` | 前端产物目录 |
| `BASESWITCH_TOKEN` | 空 | 设置后 /api 需 Bearer 令牌 |
| `BASESWITCH_MASTER_KEY` | 空 | 64 位十六进制主密钥；不设置则首启自动生成 |

## 桌面端

见 `desktop/README.md`（Tauri 壳 + 内嵌 Go 后端 sidecar，已在本机 GNU 工具链下构建并端到端验证）。
本机一键构建环境：`source scripts/env.sh` 后 `cd desktop && npm run build`。

## 一键发版（桌面安装包 + Docker 同步更新）

每次发版两端一起更新，避免 Web 端（8420）和桌面端版本不一致：

```bash
# Git Bash 中：
bash scripts/release-all.sh 0.3.9   # 升版本号，同时打 NSIS 安装包 + 重建 Docker 镜像并更新容器
bash scripts/release-all.sh         # 版本号不变，重打两端
bash scripts/release-all.sh --no-docker   # 只打桌面安装包
```

产物：`.tools/rust/target/release/bundle/nsis/Zodex_<版本>_x64-setup.exe`；
Docker 容器 `codex-switch` 自动重建，数据卷（./data、~/.codex）不受影响。
Web 端更新后浏览器需 `Ctrl+Shift+R` 强刷清缓存。

