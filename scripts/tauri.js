#!/usr/bin/env node
// Tauri CLI 包装器：先注入项目内置工具链环境，再转发参数给 tauri CLI。
// 让 desktop/npm run dev|build 在 PowerShell / cmd / Git Bash 下开箱即用。

require('./env-node')

const fs = require('node:fs')
const path = require('node:path')
const { spawnSync } = require('node:child_process')

const desktopDir = path.resolve(__dirname, '..', 'desktop')

// 当前进程的 node 可能是 Electron 宿主伪装的（ELECTRON_RUN_AS_NODE=1，
// execPath 指向宿主 exe），用它再生子进程会把宿主路径混进 CLI 参数，
// 报 "unrecognized subcommand '...\Kimi.exe'"。因此：
// 1) 找一个真正的 node.exe；2) 直调 CLI 的 JS 入口绕过 .cmd 垫片；3) 清掉该环境变量。
function findRealNode() {
  const candidates = [
    process.env.NODE_EXE,
    'C:\\Program Files\\nodejs\\node.exe',
  ].filter(Boolean)
  for (const c of candidates) {
    if (fs.existsSync(c)) return c
  }
  // process.execPath 是宿主 exe 时退回 PATH 查找（source scripts/env.sh 后必中）
  return process.execPath.toLowerCase().endsWith('node.exe') ? process.execPath : 'node'
}

const jsEntry = path.join(desktopDir, 'node_modules', '@tauri-apps', 'cli', 'tauri.js')
const useJs = fs.existsSync(jsEntry)
const cmd = useJs
  ? findRealNode()
  : path.join(desktopDir, 'node_modules', '.bin', process.platform === 'win32' ? 'tauri.cmd' : 'tauri')
const args = useJs ? [jsEntry, ...process.argv.slice(2)] : process.argv.slice(2)

const env = { ...process.env }
delete env.ELECTRON_RUN_AS_NODE

const r = spawnSync(cmd, args, {
  stdio: 'inherit',
  cwd: desktopDir,
  env,
  shell: !useJs && process.platform === 'win32',
})
process.exit(r.status ?? 1)
