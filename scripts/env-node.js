// 项目内置工具链环境注入（Node 版）：被 npm 脚本 require 后，
// 无论用户在 PowerShell / cmd / Git Bash / macOS zsh 下运行都能找到工具链。
// 已设置的外部变量优先（||= 不覆盖），方便 CI 或自定义工具链。
//
// 平台隔离：Windows 用 .tools/，macOS 用 .tools-mac/，Linux 用 .tools-linux/，
// 各平台的工具链与缓存互不污染。

const path = require('node:path')
const fs = require('node:fs')

const root = path.resolve(__dirname, '..')
const isWin = process.platform === 'win32'
// 与 env-<platform>.sh / .gitignore 保持一致：win→.tools，mac→.tools-mac，linux→.tools-linux
const PLAT_DIR = { win32: '.tools', darwin: '.tools-mac', linux: '.tools-linux' }
const toolsRoot = path.join(root, PLAT_DIR[process.platform] || `.tools-${process.platform}`)
const rustHome = path.join(toolsRoot, 'rust')

// CI 上由工作流自己的 setup-go / setup-node / rust-toolchain 提供工具链，
// 这里一概不覆盖（CI 环境变量天然按 runner 隔离）
if (process.env.CI) {
  module.exports = { root, toolsRoot }
  return
}

process.env.RUSTUP_HOME ||= path.join(rustHome, 'rustup')
process.env.CARGO_HOME ||= path.join(rustHome, 'cargo')
process.env.CARGO_TARGET_DIR ||= path.join(rustHome, 'target')
process.env.GOPATH ||= path.join(toolsRoot, 'gopath')
process.env.GOCACHE ||= path.join(toolsRoot, 'gocache')

function prependPath(dir) {
  if (fs.existsSync(dir)) {
    process.env.PATH = dir + path.delimiter + (process.env.PATH || '')
  }
}

if (isWin) {
  // Rust GNU 工具链的自包含 mingw 目录（dlltool / ld / gcc 驱动，仅 Windows 需要）
  try {
    const tcDir = path.join(rustHome, 'rustup', 'toolchains')
    for (const tc of fs.readdirSync(tcDir)) {
      const sc = path.join(tcDir, tc, 'lib', 'rustlib', 'x86_64-pc-windows-gnu', 'bin', 'self-contained')
      if (fs.existsSync(sc)) prependPath(sc)
    }
  } catch {}
  prependPath(path.join(toolsRoot, 'rust', 'mingw', 'mingw64', 'bin')) // as / windres / gcc
}

prependPath(path.join(rustHome, 'cargo', 'bin')) // cargo / rustc
prependPath(path.join(toolsRoot, 'go', 'bin'))   // go（目录不存在时自动跳过，回落到 PATH）

module.exports = { root, toolsRoot }
