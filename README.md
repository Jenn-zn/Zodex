<div align="center">
  <img src="desktop/src-tauri/icons/icon.png" width="104" alt="Zodex Logo" />

  # Zodex

  **让 Codex 自由连接每一个模型。**

  多供应商、多基模并行在线，一次配置，自由选择，Key 自动匹配。

  [![Go](https://img.shields.io/badge/Go-Backend-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
  [![React](https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react&logoColor=20232A)](https://react.dev/)
  [![Tauri](https://img.shields.io/badge/Tauri-Desktop-FFC131?style=flat-square&logo=tauri&logoColor=white)](https://tauri.app/)
  [![Docker](https://img.shields.io/badge/Docker-Ready-2496ED?style=flat-square&logo=docker&logoColor=white)](https://www.docker.com/)

  [📖 使用操作手册](docs/USER_GUIDE.md) · [下载安装](#-下载安装) · [核心能力](#-核心能力) · [本地开发](#-本地开发)

</div>

---

## ✨ 为什么选择 Zodex？

换模型，不该再是一场修改配置、寻找 Key、重启终端的重复劳动。

**Zodex** 是一个面向 Codex 的多基模接入管理器：将不同供应商和模型统一接入本地聚合端点，让它们同时在线。使用时只需指定模型 ID，Zodex 自动完成请求路由与对应 Key 匹配。

```bash
codex --model <你的模型ID>
```

不硬编码供应商地址，不在源码里保存 Key，也不需要为了切换模型反复重写 Codex 配置。

## 🚀 核心能力

| 能力 | 说明 |
| --- | --- |
| **多基模并行在线** | 多个供应商、多个模型同时可用，由 Codex 按模型 ID 自由选择 |
| **Key 自动匹配** | 请求进入聚合端点后，自动路由到目标模型并使用对应凭证 |
| **供应商配置管理** | 中文界面集中管理供应商、接口地址、密钥和模型列表 |
| **模型列表拉取** | 从供应商接口获取当前 Key 可用的模型，减少手工填写 |
| **高级参数调优** | 独立页面配置上下文窗口、推理摘要、压缩阈值等模型参数 |
| **一键应用** | 将所选配置写入 Codex，同时自动备份原始配置 |
| **实时悬浮球** | 桌面端悬浮展示当前模型的连接速度，支持拖动与快捷菜单 |
| **配置备份恢复** | 保留历史配置，需要时可以恢复，降低误操作风险 |
| **桌面与 Web 双端** | 同一套后端能力，支持 Tauri 桌面应用与 Docker Web 部署 |

## 🧭 工作方式

```text
┌──────────────┐        codex --model <模型ID>
│    Codex     │ ─────────────────────────────┐
└──────────────┘                              │
                                              ▼
                                    ┌──────────────────┐
                                    │  Zodex 聚合路由   │
                                    │  识别模型 · 匹配 Key │
                                    └────────┬─────────┘
                                             │
                         ┌───────────────────┼───────────────────┐
                         ▼                   ▼                   ▼
                   ┌───────────┐       ┌───────────┐       ┌───────────┐
                   │  供应商 A  │       │  供应商 B  │       │  供应商 C  │
                   │  模型与 Key │       │  模型与 Key │       │  模型与 Key │
                   └───────────┘       └───────────┘       └───────────┘
```

Zodex 负责接入与路由，模型能力、额度和可用性仍由对应供应商决定。

## 📥 下载安装

### Windows 桌面版（推荐）

**无需安装 Go、Node.js、Rust 或 Docker，下载安装包即可使用。**

[**⬇️ 下载 Zodex v0.3.13 Windows x64 安装包**](https://github.com/Jenn-zn/Zodex/releases/download/v0.3.13/Zodex_0.3.13_x64-setup.exe)

1. 下载 `Zodex_0.3.13_x64-setup.exe`。
2. 双击安装包，按照安装向导完成安装。
3. 从开始菜单或桌面快捷方式启动 **Zodex**。
4. 在应用内添加供应商、API 地址和 Key，然后拉取模型并应用到 Codex。

安装包不包含任何供应商地址、API Key 或个人 Codex 配置，所有连接信息都由你在首次使用时自行填写。

### macOS 桌面版（Intel x64）

[**⬇️ 下载 Zodex v0.3.13 macOS x64 DMG**](https://github.com/Jenn-zn/Zodex/releases/download/v0.3.13/Zodex_0.3.13_x64.dmg)

1. 下载并打开 `Zodex_0.3.13_x64.dmg`。
2. 将 **Zodex** 拖入「应用程序」目录。
3. 启动应用后，添加供应商、API 地址和 Key，然后拉取模型并应用到 Codex。

此 DMG 为 **Intel x64** 架构；Apple Silicon 原生 ARM 包不在当前版本中。

[查看全部版本与发布说明](https://github.com/Jenn-zn/Zodex/releases) · [校验值与备用下载](https://github.com/Jenn-zn/Zodex/releases/tag/v0.3.13)

## ⚡ 快速开始

### 方式一：Docker 部署 Web 版

**前置要求：** 已安装并启动 Docker 与 Docker Compose。

```bash
git clone https://github.com/Jenn-zn/Zodex.git
cd Zodex
docker compose up -d --build
```

打开管理后台：**http://127.0.0.1:8420/**

本地聚合端点：**http://127.0.0.1:8421/**

Windows PowerShell 用户可显式挂载 Codex 配置目录：

```powershell
$env:CODEX_HOME="$env:USERPROFILE\.codex"
docker compose up -d --build
```

如果所在网络无法直接拉取 Docker Hub 镜像，可以在构建时传入镜像站前缀：

```bash
docker compose build --build-arg REGISTRY=docker.m.daocloud.io/library
docker compose up -d
```

### 方式二：桌面端

桌面端基于 **Tauri**，内嵌 Go 后端，无需另外手动启动服务。构建与平台打包说明见 [桌面端文档](desktop/README.md)。

```bash
cd desktop
npm install
npm run dev       # 开发模式
npm run build     # 构建当前平台的桌面安装包
```

> 桌面构建需要 Node.js、Go 和 Rust 工具链。安装包目标及构建环境会随平台变化，请以桌面端文档和本机工具链为准。

## 🪄 使用方式

1. **新建供应商**：填写名称、API 地址和对应 Key。
2. **拉取模型列表**：获取该供应商当前可用的模型，选择需要接入的模型。
3. **按需调优**：在「参数调优」页面设置上下文、推理和压缩等参数。
4. **应用到 Codex**：保存配置并一键应用；原始配置会自动备份。
5. **重启 Codex**：让新配置生效，然后通过 `codex --model <模型ID>` 选用模型。

多个已启用模型会保持并行在线，无须反复设置“默认模型”。

## 🖥️ 本地开发

### 后端

```bash
cd server
go build -o baseswitch ./cmd/server
BASESWITCH_CODEX_HOME=~/.codex ./baseswitch
```

Windows PowerShell 可运行：

```powershell
cd server
go run ./cmd/server
```

### 前端

```bash
cd web
npm install
npm run dev
```

前端默认使用 Mock 数据演示。连接真实后端：

```bash
VITE_API_MODE=http VITE_API_BASE_URL=http://127.0.0.1:8420/api npm run dev
```

## ⚙️ 环境变量

所有供应商地址与密钥均来自用户配置，以下变量只控制 Zodex 自身运行方式。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `BASESWITCH_PORT` | `8420` | 管理后台与 REST API 端口 |
| `BASESWITCH_ROUTER_PORT` | `8421` | Codex 聚合端点端口 |
| `BASESWITCH_CODEX_HOME` | `~/.codex` | Codex 配置目录 |
| `BASESWITCH_DATA_DIR` | `./data` | 配置、密钥、备份和日志目录 |
| `BASESWITCH_WEB_DIR` | `../web/dist` | 前端构建产物目录 |
| `BASESWITCH_TOKEN` | 空 | 设置后，访问 `/api` 需要 Bearer 令牌 |
| `BASESWITCH_MASTER_KEY` | 空 | 64 位十六进制主密钥；未设置时首次启动自动生成 |

桌面端使用独立数据目录，并在每次启动时生成随机 API 令牌，详见 [桌面端文档](desktop/README.md)。

## 🏗️ 技术架构

```text
Zodex
├── server/             Go 后端：供应商、密钥、路由、备份与 Codex 配置
├── web/                React + TypeScript + Vite 管理界面
├── desktop/            Tauri 桌面壳与 Go sidecar 启动器
├── scripts/            构建与发版脚本
└── docker-compose.yml  Web 版一键部署
```

- **Go 后端**：统一承载业务逻辑，桌面端与 Web 端不重复实现。
- **本地凭证存储**：Key 保存在本机数据目录，不写入源码或公开仓库。
- **随机启动握手**：桌面壳通过随机令牌与内嵌后端通信。
- **配置变更可恢复**：应用配置前保留备份。

## 🔐 安全说明

- 不要将真实 API Key、个人 Codex 配置或数据目录提交到仓库。
- 不要把管理端口和聚合端口直接暴露到不受信任的公网。
- 在共享或远程环境中，请设置 `BASESWITCH_TOKEN` 并妥善保管主密钥。
- 仓库中的演示数据均为虚构内容，不可用于真实服务。

## 🤝 参与贡献

欢迎提交 Issue 和 Pull Request，让 Zodex 支持更多真实使用场景。

1. Fork 本仓库并创建功能分支。
2. 保持改动聚焦，不提交个人配置、密钥或本机路径。
3. 提交前运行相关后端测试和前端构建。
4. 在 PR 中说明改动目的、验证方式及平台影响。

如果 Zodex 让你的模型切换更轻松，欢迎点亮 **⭐ Star**，也欢迎分享给需要它的开发者。

---

<div align="center">
  <strong>Zodex · Connect Codex to every model.</strong>
</div>
