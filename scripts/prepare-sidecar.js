#!/usr/bin/env node
// 准备桌面端 sidecar：构建 Go 后端并复制为 Tauri 要求的 <name>-<target-triple> 命名
// 用法：node scripts/prepare-sidecar.js [target-triple]
// 不传 triple 时取本机 rustc host triple；环境变量 GO 可指定 go 可执行文件路径

const { execSync, execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')

// 先注入项目内置工具链（go / cargo），再开始干活
const { root, toolsRoot } = require('./env-node')

function hostTriple() {
  try {
    const out = execSync('rustc -vV', { encoding: 'utf8' })
    const m = out.match(/^host:\s*(\S+)/m)
    if (m) return m[1]
  } catch {}
  return process.platform === 'win32' ? 'x86_64-pc-windows-msvc' : 'x86_64-unknown-linux-gnu'
}

const triple = process.argv[2] || hostTriple()
console.log(`[sidecar] target triple: ${triple}`)

// triple → GOOS/GOARCH
const TRIPLE_TO_GO = {
  'x86_64-pc-windows-msvc': ['windows', 'amd64'],
  'x86_64-pc-windows-gnu': ['windows', 'amd64'],
  'aarch64-pc-windows-msvc': ['windows', 'arm64'],
  'x86_64-apple-darwin': ['darwin', 'amd64'],
  'aarch64-apple-darwin': ['darwin', 'arm64'],
  'x86_64-unknown-linux-gnu': ['linux', 'amd64'],
  'aarch64-unknown-linux-gnu': ['linux', 'arm64'],
}
const goTarget = TRIPLE_TO_GO[triple]
if (!goTarget) {
  console.error(`[sidecar] 未映射的 target triple: ${triple}（请在脚本中补充）`)
  process.exit(1)
}

// 定位 go：PATH 优先，其次项目内置工具链
function findGo() {
  try {
    execSync('go version', { stdio: 'ignore' })
    return 'go'
  } catch {}
  const local = path.join(toolsRoot, 'go', 'bin', process.platform === 'win32' ? 'go.exe' : 'go')
  if (fs.existsSync(local)) return local
  console.error(`[sidecar] 找不到 Go 工具链（PATH 与 ${path.relative(root, toolsRoot)}/go 均无）`)
  process.exit(1)
}

const go = findGo()
const isWin = goTarget[0] === 'windows'
const exeName = `baseswitch${isWin ? '.exe' : ''}`
const outPath = path.join(root, 'server', exeName)

console.log(`[sidecar] go build GOOS=${goTarget[0]} GOARCH=${goTarget[1]}`)
// Windows 下编成 GUI 子系统：作为桌面壳的子进程运行时不再弹出黑色命令窗
// 必须使用 -H=windowsgui； separated 形式实测仍会产出 Console 子系统。
const ldflags = isWin ? ['-ldflags=-H=windowsgui'] : []
execFileSync(go, ['build', ...ldflags, '-o', outPath, './cmd/server'], {
  cwd: path.join(root, 'server'),
  stdio: 'inherit',
  env: {
    ...process.env,
    GOOS: goTarget[0],
    GOARCH: goTarget[1],
    GOPATH: process.env.GOPATH || path.join(toolsRoot, 'gopath'),
    GOCACHE: process.env.GOCACHE || path.join(toolsRoot, 'gocache'),
  },
})

const binDir = path.join(root, 'desktop', 'src-tauri', 'binaries')
fs.mkdirSync(binDir, { recursive: true })
const dest = path.join(binDir, `baseswitch-${triple}${isWin ? '.exe' : ''}`)
fs.copyFileSync(outPath, dest)
console.log(`[sidecar] 已就位: ${path.relative(root, dest)}`)
