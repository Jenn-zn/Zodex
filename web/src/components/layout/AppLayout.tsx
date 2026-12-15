// 应用布局：侧边导航 + 顶部全局状态条

import { useEffect } from 'react'
import { NavLink, Outlet, useNavigate } from 'react-router'
import {
  LayoutDashboard, Boxes, History, ScrollText, Settings as SettingsIcon,
  ArrowLeftRight, ChevronRight, PictureInPicture2, SlidersHorizontal,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { runtimeConfig } from '@/config/runtime'
import { useApi } from '@/hooks/useApi'
import { api, apiMode } from '@/api'
import { Badge } from '@/components/ui/badge'

const navItems = [
  { to: '/', label: '总览', icon: LayoutDashboard, end: true },
  { to: '/providers', label: '供应商管理', icon: Boxes },
  { to: '/tuning', label: '参数调优', icon: SlidersHorizontal },
  { to: '/backups', label: '备份与回滚', icon: History },
  { to: '/logs', label: '操作日志', icon: ScrollText },
  { to: '/settings', label: '设置', icon: SettingsIcon },
]

function HealthDot() {
  const { data } = useApi('status', () => api.getStatus(), { pollMs: runtimeConfig.statusPollMs })
  const ok = data?.health === 'ok'
  return (
    <div className="flex items-center gap-2 px-3 py-2 text-xs text-muted-foreground">
      <span className={cn('h-2 w-2 shrink-0 rounded-full', ok ? 'bg-emerald-500 animate-pulse' : 'bg-red-500')} />
      <span className="min-w-0 flex-1 truncate font-mono" title={data?.codexHomePath}>{data?.codexHomePath ?? runtimeConfig.codexHomeDisplay}</span>
      <span className="shrink-0">{ok ? '已挂载' : '异常'}</span>
    </div>
  )
}

function OnlineCapsule() {
  const navigate = useNavigate()
  const { data } = useApi('status', () => api.getStatus(), { pollMs: runtimeConfig.statusPollMs })
  if (!data || data.health !== 'ok') return null
  return (
    <button
      onClick={() => navigate('/')}
      className="flex items-center gap-2 rounded-full border border-border bg-card px-3 py-1.5 text-sm hover:bg-accent transition-colors"
    >
      <span className="h-2 w-2 rounded-full bg-emerald-500" />
      <span className="font-medium">{data.onlineCount} 个基模在线</span>
      {data.routerApplied
        ? <span className="text-muted-foreground text-xs">聚合端点已接入</span>
        : <span className="text-amber-600 text-xs">待接入 Codex</span>}
      <ChevronRight className="h-3.5 w-3.5 text-muted-foreground" />
    </button>
  )
}

/** 唤出悬浮窗按钮：仅桌面端（悬浮窗是原生窗口，网页/Docker 模式无此能力） */
function FloatShowButton() {
  if (apiMode !== 'tauri') return null
  const show = () => {
    const t = (window as unknown as { __TAURI__?: { core?: { invoke?: (c: string) => Promise<unknown> } } }).__TAURI__
    t?.core?.invoke?.('float_show')?.catch(() => {})
  }
  return (
    <button
      onClick={show}
      title="唤出悬浮窗（置顶显示当前基模速度）"
      className="flex items-center gap-1.5 rounded-full border border-border bg-card px-3 py-1.5 text-xs text-muted-foreground hover:bg-accent hover:text-foreground transition-colors"
    >
      <PictureInPicture2 className="h-3.5 w-3.5" />
      悬浮窗
    </button>
  )
}

export default function AppLayout() {
  const navigate = useNavigate()

  // 浮球右键菜单跳转：Rust 侧 emit('navigate', path) → 切到对应页面
  useEffect(() => {
    const t = (window as unknown as { __TAURI__?: { event?: { listen?: (n: string, cb: (e: { payload: string }) => void) => Promise<() => void> } } }).__TAURI__
    if (!t?.event?.listen) return
    const unlisten = t.event.listen('navigate', e => navigate(e.payload))
    return () => { unlisten?.then(f => f()) }
  }, [navigate])

  return (
    <div className="flex h-screen bg-background text-foreground">
      {/* 侧边栏 */}
      <aside className="flex w-56 shrink-0 flex-col border-r border-border bg-card/50">
        <div className="flex items-center gap-2.5 px-4 py-5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-sm">
            <ArrowLeftRight className="h-4.5 w-4.5" />
          </div>
          <div>
            <div className="text-sm font-semibold leading-tight">{runtimeConfig.appName}</div>
            <div className="text-[11px] text-muted-foreground">多基模一键切换</div>
          </div>
        </div>
        <nav className="flex-1 space-y-0.5 px-2">
          {navItems.map(item => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) => cn(
                'flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm transition-colors',
                isActive
                  ? 'bg-accent text-foreground font-medium'
                  : 'text-muted-foreground hover:bg-accent/60 hover:text-foreground',
              )}
            >
              <item.icon className="h-4 w-4" />
              {item.label}
            </NavLink>
          ))}
        </nav>
        <div className="border-t border-border">
          <HealthDot />
          <div className="flex items-center justify-between px-3 pb-3 text-[11px] text-muted-foreground">
            <span>v{runtimeConfig.appVersion}</span>
            <Badge variant="outline" className="text-[10px] font-normal">
              {runtimeConfig.apiMode === 'mock' ? '原型模式' : runtimeConfig.apiMode}
            </Badge>
          </div>
        </div>
      </aside>

      {/* 主区域 */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 shrink-0 items-center justify-between border-b border-border px-6">
          <span className="text-sm text-muted-foreground">Codex CLI · 多基模并行在线，--model 自由选用</span>
          <div className="flex items-center gap-2">
            <FloatShowButton />
            <OnlineCapsule />
          </div>
        </header>
        <main className="min-h-0 flex-1 overflow-y-auto p-6">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
