#!/usr/bin/env bash
# Windows 本机构建环境（Git Bash）：source 后获得 go / cargo / mingw / node
# 用法：source scripts/env-windows.sh
# 与 macOS 环境隔离：工具链与缓存全部在项目内 .tools/（见 env-macos.sh 的 .tools-mac/）
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SC=$(echo "$ROOT"/.tools/rust/rustup/toolchains/*/lib/rustlib/x86_64-pc-windows-gnu/bin/self-contained)

export PATH="/c/Program Files/nodejs:$ROOT/.tools/go/bin:$ROOT/.tools/rust/cargo/bin:$ROOT/.tools/rust/mingw/mingw64/bin:$SC:$PATH"
export GOPATH="$ROOT/.tools/gopath"
export GOCACHE="$ROOT/.tools/gocache"
export CARGO_HOME="$ROOT/.tools/rust/cargo"
export RUSTUP_HOME="$ROOT/.tools/rust/rustup"
export CARGO_TARGET_DIR="$ROOT/.tools/rust/target"
