#!/usr/bin/env bash
# macOS 本机构建环境：source 后获得 go / cargo / node
# 用法：source scripts/env-macos.sh
# 与 Windows 环境隔离：工具链缓存全部在项目内 .tools-mac/，绝不触碰 .tools/
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOOLS="$ROOT/.tools-mac"

# 优先使用系统/Homebrew 的 go 与 node（brew install go node）；
# 若项目内放了 .tools-mac/go 则优先用项目内的（版本可锁定）。
if [ -x "$TOOLS/go/bin/go" ]; then
  export PATH="$TOOLS/go/bin:$PATH"
fi
export GOPATH="$TOOLS/gopath"
export GOCACHE="$TOOLS/gocache"
export CARGO_HOME="$TOOLS/rust/cargo"
export RUSTUP_HOME="$TOOLS/rust/rustup"
export CARGO_TARGET_DIR="$TOOLS/rust/target"
export PATH="$CARGO_HOME/bin:$PATH"

# 双架构 sidecar / universal dmg 需要两个 Rust target：
#   rustup target add x86_64-apple-darwin aarch64-apple-darwin
echo "[env-macos] 工具链缓存隔离于 $TOOLS"
