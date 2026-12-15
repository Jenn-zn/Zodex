#!/usr/bin/env bash
# 构建环境入口（ dispatcher ）：按当前平台转发到对应的环境脚本。
#   Windows (Git Bash) → env-windows.sh（工具链在 .tools/）
#   macOS              → env-macos.sh （工具链缓存在 .tools-mac/，与 Windows 隔离）
# 用法：source scripts/env.sh
_here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*|Windows_NT)
    source "$_here/env-windows.sh" ;;
  Darwin)
    source "$_here/env-macos.sh" ;;
  *)
    echo "[env] 未支持的平台: $(uname -s)，请按需新增 env-<platform>.sh" >&2
    return 1 2>/dev/null || exit 1 ;;
esac
