#!/usr/bin/env bash
# Zodex 一键发版：桌面 NSIS 安装包 + Docker 镜像同步更新
#
# 用法（Git Bash 中）：
#   bash scripts/release-all.sh            # 沿用当前版本号，重打两端
#   bash scripts/release-all.sh 0.3.9      # 升版本号并重打两端
#   bash scripts/release-all.sh --no-docker   # 只打桌面安装包
#
# 产物：
#   .tools/rust/target/release/bundle/nsis/Zodex_<版本>_x64-setup.exe
#   Docker 镜像 codex-switch:latest，并自动重建 codex-switch 容器（数据卷不动）

set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
source scripts/env.sh
export PATH="$PATH:/c/Program Files/Docker/Docker/resources/bin"

WITH_DOCKER=1
NEW_VERSION=""
for arg in "$@"; do
  case "$arg" in
    --no-docker) WITH_DOCKER=0 ;;
    *) NEW_VERSION="$arg" ;;
  esac
done

CUR_VERSION=$(grep -m1 '"version"' desktop/package.json | sed -E 's/.*"version": "([^"]+)".*/\1/')
VERSION="${NEW_VERSION:-$CUR_VERSION}"

# 1. 同步 5 处版本号
if [ "$VERSION" != "$CUR_VERSION" ]; then
  echo "==> 版本号 $CUR_VERSION -> $VERSION"
  sed -i "s/\"version\": \"$CUR_VERSION\"/\"version\": \"$VERSION\"/" desktop/src-tauri/tauri.conf.json desktop/package.json
  sed -i "s/^version = \"$CUR_VERSION\"/version = \"$VERSION\"/" desktop/src-tauri/Cargo.toml desktop/launcher/Cargo.toml
  sed -i "s/appVersion: '$CUR_VERSION'/appVersion: '$VERSION'/" web/src/config/runtime.ts
fi
echo "==> 发版 v$VERSION"

# 2. 前端 + sidecar + 桌面 NSIS 安装包
echo "==> 构建桌面安装包"
node scripts/prepare-sidecar.js
(cd desktop && node ../scripts/tauri.js build --bundles nsis)

# 3. Docker 镜像重建 + 容器更新（./data 与 ~/.codex 挂载卷不受影响）
if [ "$WITH_DOCKER" = "1" ]; then
  echo "==> 重建 Docker 镜像并更新容器"
  docker-compose build --build-arg REGISTRY=docker.m.daocloud.io/library
  docker-compose up -d
fi

echo ""
echo "==> 完成 v$VERSION"
ls -lh ".tools/rust/target/release/bundle/nsis/Zodex_${VERSION}_x64-setup.exe"
if [ "$WITH_DOCKER" = "1" ]; then
  docker ps --filter name=codex-switch --format "Docker: {{.Names}} | {{.Status}}"
  echo "Web 端: http://127.0.0.1:8420/ （浏览器 Ctrl+Shift+R 强刷）"
fi
