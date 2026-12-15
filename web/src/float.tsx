// Zodex 悬浮窗：48x48 紫色小圆球，中心实时显示当前生效基模的响应速度。
// 状态点：绿=有请求 / 黄=空闲 / 红=断连；悬停显示基模名与全程耗时；
// 按住拖动挪位置，单击打开主界面。
// 桌面端专属：通过 get_bootstrap 拿到内嵌后端地址与令牌，每 3 秒轮询。

import React, { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'

interface Bootstrap { apiBase: string; token: string }
interface FloatStatus {
  onlineCount: number
  hasRequest: boolean
  routerApplied?: boolean
  configuredModel?: string
  model?: string
  displayName?: string
  ttfbMs?: number
  totalMs?: number
  at?: string
}

type ConnState = 'loading' | 'ok' | 'error'

const invoke = <T,>(cmd: string, args?: Record<string, unknown>): Promise<T> => {
  const t = (window as unknown as { __TAURI__?: { core?: { invoke?: <R>(c: string, a?: Record<string, unknown>) => Promise<R> } } }).__TAURI__
  if (!t?.core?.invoke) return Promise.reject(new Error('no-tauri'))
  return t.core.invoke<T>(cmd, args)
}

function dotColor(conn: ConnState, st: FloatStatus | null): string {
  if (conn === 'error') return '#f43f5e'
  if (conn === 'loading') return '#a1a1aa'
  if (st?.hasRequest) return '#10b981'
  return '#f59e0b'
}

function BallApp() {
  const [boot, setBoot] = useState<Bootstrap | null>(null)
  const [status, setStatus] = useState<FloatStatus | null>(null)
  const [conn, setConn] = useState<ConnState>('loading')
  const timer = useRef<number | null>(null)
  const downPos = useRef<{ x: number; y: number } | null>(null)

  useEffect(() => {
    invoke<Bootstrap>('get_bootstrap')
      .then(b => setBoot(b))
      .catch(() => setConn('error'))
  }, [])

  useEffect(() => {
    if (!boot) return
    const tick = async () => {
      try {
        const r = await fetch(`${boot.apiBase}/float-status`, {
          headers: { Authorization: `Bearer ${boot.token}` },
        })
        if (!r.ok) throw new Error(String(r.status))
        setStatus(await r.json())
        setConn('ok')
      } catch {
        setConn('error')
      }
    }
    tick()
    timer.current = window.setInterval(tick, 3000)
    return () => { if (timer.current) window.clearInterval(timer.current) }
  }, [boot])

  // 按住即拖（系统级窗口拖动）
  const startDrag = (e: React.MouseEvent) => {
    if (e.button !== 0) return
    downPos.current = { x: e.clientX, y: e.clientY }
    invoke('float_start_drag').catch(() => {})
  }

  // 区分「点击」与「拖动结束」：位移小于 4px 才算点击 → 打开主界面
  const onClick = (e: React.MouseEvent) => {
    const d = downPos.current
    downPos.current = null
    const moved = d && (Math.abs(e.clientX - d.x) >= 4 || Math.abs(e.clientY - d.y) >= 4)
    if (!moved) invoke('focus_main').catch(() => {})
  }

  const name = status?.displayName || status?.model || (conn === 'error' ? '连接中断' : '等待基模')
  const dot = dotColor(conn, status)

  // 球心速度：最近一次请求的首 token 延迟；无请求显示 —
  let speed = '—'
  let unit = ''
  if (status?.hasRequest && status.ttfbMs !== undefined) {
    if (status.ttfbMs < 1000) {
      speed = String(status.ttfbMs)
      unit = 'ms'
    } else {
      speed = (status.ttfbMs / 1000).toFixed(1)
      unit = 's'
    }
  }
  const tip = `${name} · ${status?.hasRequest && status.totalMs !== undefined ? `全程 ${status.totalMs}ms` : '暂无请求'}（单击打开主界面，右键菜单，按住拖动）`

  // 右键菜单：总览 / 参数调优 / 设置 / 隐藏浮球 / 退出程序
  const onContextMenu = (e: React.MouseEvent) => {
    e.preventDefault()
    invoke('float_context_menu').catch(() => {})
  }

  return (
    <div
      title={tip}
      onMouseDown={startDrag}
      onClick={onClick}
      onContextMenu={onContextMenu}
      style={{
        boxSizing: 'border-box',
        width: 'calc(100% - 4px)',
        height: 'calc(100% - 4px)',
        margin: 2,
        borderRadius: '50%',
        background: 'linear-gradient(135deg, #8b5cf6 0%, #6366f1 100%)',
        boxShadow: '0 4px 12px rgba(124,58,237,0.45), inset 0 1px 0 rgba(255,255,255,0.35)',
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        color: '#fff',
        cursor: 'grab',
        userSelect: 'none',
        position: 'relative',
        lineHeight: 1,
      }}
    >
      <span style={{ fontSize: speed.length > 3 ? 10 : 12, fontWeight: 800, fontVariantNumeric: 'tabular-nums' }}>{speed}</span>
      {unit && <span style={{ fontSize: 7, opacity: 0.85, marginTop: 1 }}>{unit}</span>}
      <span style={{
        position: 'absolute', right: 0, bottom: 0,
        width: 9, height: 9, borderRadius: 999,
        background: dot, border: '2px solid rgba(255,255,255,0.95)',
        boxSizing: 'content-box',
      }} />
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<BallApp />)
