# 桌面端打包（Tauri）

把 `web/` 前端包进原生桌面壳，并**内嵌 Go 后端作为 sidecar**：桌面壳启动时自动拉起打包在应用内的
后端进程，前端在窗口内通过 HTTP + 本次启动随机令牌访问它。业务逻辑零重复——供应商管理、
TOML 改写、加密存储、聚合路由、备份恢复全部由已测试的 Go 后端承担。

## 架构

```
┌─ Codex Switch.exe（Tauri 壳）────────────────────┐
│  webview 加载打包的前端                           │
│       │ get_bootstrap（IPC，仅一次握手）           │
│       ▼                                          │
│  Rust 壳：选端口 → 生成随机令牌 → 拉起 sidecar ───┼──► baseswitch 后端进程（Go）
│       │                                          │    ├─ :8420 REST API（带令牌鉴权）
│       └──────── HTTP + Bearer 令牌 ──────────────┼──► └─ :8421 聚合路由（Codex 指向）
└──────────────────────────────────────────────────┘
```

- 数据目录：`%APPDATA%\baseswitch`（Windows）——供应商档案、加密密钥、备份、backend.log
- 正常关闭窗口时后端进程随之退出；`backend.log` 保留后端运行日志用于排查

## 前置

- Node.js（构建前端 + Tauri CLI）
- Go 工具链（构建 sidecar；项目内置 `.tools/go` 会被自动识别）
- Rust 工具链（`rustup`）。Windows 推荐 MSVC；本仓库在 GNU 工具链下也验证通过
  （GNU 需完整 MinGW：binutils + gcc + crt + winpthreads，见 `scripts/`）

## 命令

```bash
cd desktop
npm install          # 首次：安装 @tauri-apps/cli

npm run dev          # 开发模式：构建 sidecar + web dev server + 开桌面窗口
npm run build        # 打包：构建 sidecar + web/dist + 产出安装包（nsis/msi）
```

产物在 `desktop/src-tauri/target/release/bundle/`。
（本机验证时 target 目录由 `CARGO_TARGET_DIR` 指定，产物在对应目录的 `release/bundle/`。）

`npm run build` 内部流程：`scripts/prepare-sidecar.js`（go build → 复制为
`src-tauri/binaries/baseswitch-<target-triple>.exe`）→ `tauri build`（先跑
`npm --prefix ../web run build`）。

## 配置（全部走环境变量，零硬编码）

桌面壳与后端共用同一组变量，壳解析后注入后端进程：

| 变量 | 作用 | 默认 |
|---|---|---|
| `BASESWITCH_PORT` | REST API 端口 | 8420（被占用自动后扫 50 个端口） |
| `BASESWITCH_ROUTER_PORT` | 聚合端点端口 | 8421（同上） |
| `BASESWITCH_CODEX_HOME` | Codex 配置目录 | 系统用户目录下 `.codex` |
| `BASESWITCH_DATA_DIR` | 应用数据目录 | `%APPDATA%\baseswitch` |
| `BASESWITCH_TOKEN` | API 访问令牌 | 每次启动随机生成（bst- 前缀） |
| `BASESWITCH_MASTER_KEY` | 密钥加密主密钥 | 首启自动生成到数据目录 master.key |

## 目录结构

```
desktop/
├── launcher/           # Rust 纯逻辑 crate：配置/端口/令牌/就绪探测（7 个单测）
└── src-tauri/
    ├── src/main.rs     # 壳入口：sidecar 生命周期、日志落盘、退出清理
    ├── src/commands.rs # IPC：get_bootstrap（前端拿 apiBase + token）
    ├── binaries/       # sidecar 二进制（prepare-sidecar.js 生成，勿手改）
    └── icons/          # 应用图标
```
