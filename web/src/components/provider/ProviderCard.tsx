// 供应商卡片（总览页卡片墙）：上线开关为主操作 + 启动命令复制

import { useState } from 'react'
import { Loader2, MoreVertical, Pencil, SlidersHorizontal, TerminalSquare, Trash2, Zap } from 'lucide-react'
import { toast } from 'sonner'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Switch } from '@/components/ui/switch'
import { Label } from '@/components/ui/label'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'
import { formatLatency, latencyLevel, timeAgo } from '@/lib/format'
import { api } from '@/api'
import { invalidate } from '@/hooks/useApi'
import type { Provider } from '@/types/api'

const latencyColor = { good: 'text-emerald-600', mid: 'text-amber-600', bad: 'text-red-500', none: 'text-muted-foreground' }

interface Props {
  provider: Provider
  onEdit: (p: Provider) => void
  onDelete: (p: Provider) => void
  /** 打开抽屉并直接展开高级模型参数面板 */
  onTune: (p: Provider) => void
}

export function ProviderCard({ provider: p, onEdit, onDelete, onTune }: Props) {
  const [testing, setTesting] = useState(false)
  const [toggling, setToggling] = useState(false)

  const test = async () => {
    setTesting(true)
    try {
      const res = await api.testProvider(p.id)
      invalidate('providers', 'status', 'logs')
      res.ok
        ? toast.success(`${p.name} 连通正常`, { description: `延迟 ${res.latencyMs}ms` })
        : toast.error(`${p.name} 测速失败`, { description: res.error })
    } finally {
      setTesting(false)
    }
  }

  const toggleOnline = async (online: boolean) => {
    setToggling(true)
    try {
      await api.setOnline(p.id, online)
      invalidate('providers', 'status', 'logs')
      toast.success(online ? `${p.name} 已上线` : `${p.name} 已下线`, {
        description: online ? '已加入聚合路由，可被 codex --model 选用' : undefined,
      })
    } catch (e) {
      toast.error('操作失败', { description: (e as Error).message })
    } finally {
      setToggling(false)
    }
  }

  const copyLaunch = async () => {
    try {
      const cmd = await api.getLaunchCommand(p.id)
      await navigator.clipboard.writeText(cmd)
      toast.success('启动命令已复制', { description: '经聚合端点路由，Key 自动匹配' })
    } catch (e) {
      toast.error('获取命令失败', { description: (e as Error).message })
    }
  }

  return (
    <Card className={cn(
      'soft-card relative flex flex-col gap-3 p-4 transition-all hover:-translate-y-0.5 hover:shadow-lg',
      p.online && 'border-emerald-500/40 ring-1 ring-emerald-500/20',
    )}>
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-center gap-2 min-w-0">
          {p.online && <span className="h-2 w-2 shrink-0 rounded-full bg-emerald-500 animate-pulse" />}
          <span className="font-semibold truncate">{p.name}</span>
          {p.online && <Badge className="bg-emerald-500/10 text-emerald-600 border-emerald-500/25 text-[10px]">在线</Badge>}
        </div>
        <span className={cn('font-mono text-xs shrink-0', latencyColor[latencyLevel(p.latencyMs)])}>
          {testing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : formatLatency(p.latencyMs)}
        </span>
      </div>

      <div className="space-y-1 text-xs">
        <div className="font-mono text-muted-foreground truncate">{p.modelId}</div>
        <div className="font-mono text-muted-foreground/70 truncate">{p.maskedKey}</div>
        {p.lastTestedAt && <div className="text-muted-foreground/60">上次测速 {timeAgo(p.lastTestedAt)}</div>}
      </div>

      {/* 上线开关：多个基模同时在线，由 codex --model 选用 */}
      <div className="flex items-center justify-between rounded-md bg-muted/60 px-2.5 py-1.5">
        <Label htmlFor={`online-${p.id}`} className="flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer">
          {toggling && <Loader2 className="h-3 w-3 animate-spin" />}
          启用该基模
        </Label>
        <Switch
          id={`online-${p.id}`}
          checked={p.online}
          disabled={toggling}
          onCheckedChange={toggleOnline}
          className="scale-90"
        />
      </div>

      <div className="mt-auto flex items-center gap-2 pt-1">
        <Button size="sm" variant="outline" className="flex-1" onClick={test} disabled={testing}>
          {testing ? <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" /> : <Zap className="mr-1.5 h-3.5 w-3.5" />}
          测速
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button size="sm" variant="ghost" className="h-8 w-8 p-0"><MoreVertical className="h-4 w-4" /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-52">
            <DropdownMenuItem onClick={copyLaunch} disabled={!p.online}>
              <TerminalSquare className="mr-2 h-3.5 w-3.5" /> 复制启动命令{p.online ? '' : '（需先上线）'}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => onEdit(p)}>
              <Pencil className="mr-2 h-3.5 w-3.5" /> 编辑
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => onTune(p)}>
              <SlidersHorizontal className="mr-2 h-3.5 w-3.5" /> 调优（高级模型参数）
            </DropdownMenuItem>
            <DropdownMenuItem
              className="text-red-500 focus:text-red-500"
              disabled={p.online}
              onClick={() => onDelete(p)}
            >
              <Trash2 className="mr-2 h-3.5 w-3.5" /> {p.online ? '删除（在线中需先下线）' : '删除'}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </Card>
  )
}
