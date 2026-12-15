// 总览页顶部状态卡：聚合端点状态 + 异常态引导

import { AlertTriangle, CheckCircle2, Copy, FileWarning, Loader2, Rocket, Router } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { api } from '@/api'
import { invalidate } from '@/hooks/useApi'
import { runtimeConfig } from '@/config/runtime'
import type { StatusInfo } from '@/types/api'

interface Props {
  status: StatusInfo | null
  loading: boolean
  onImport: () => void
}

export function StatusBanner({ status, loading, onImport }: Props) {
  const [applying, setApplying] = useState(false)

  if (loading || !status) {
    return <Card className="soft-card p-5"><Skeleton className="h-16 w-full" /></Card>
  }

  const applyRouter = async () => {
    setApplying(true)
    try {
      const res = await api.applyRouter()
      invalidate('status', 'backups', 'logs')
      if (!res.ok) {
        toast.error('应用失败', { description: res.error })
      } else if (res.catalogError) {
        toast.warning('聚合端点已应用，但模型列表同步失败', { description: res.catalogError })
      } else {
        toast.success('已应用聚合端点和在线模型', { description: `Codex 配置已指向 ${status.routerEndpoint}（耗时 ${res.durationMs}ms），原配置已备份` })
      }
    } catch (e) {
      toast.error('应用失败', { description: (e as Error).message })
    } finally {
      setApplying(false)
    }
  }

  if (status.health === 'unmounted') {
    const cmd = `docker run -d -p 8420:8420 -v "${status.codexHomePath}:/codex-home" -v "./data:/data" codex-switch`
    return (
      <Card className="soft-card border-red-500/40 bg-red-500/5 p-5">
        <div className="flex items-start gap-3">
          <AlertTriangle className="mt-0.5 h-5 w-5 text-red-500 shrink-0" />
          <div className="space-y-2">
            <p className="font-medium text-red-500">Codex 配置目录未挂载，工具无法读写配置</p>
            <p className="text-sm text-muted-foreground">请确认容器启动时已挂载 {status.codexHomePath}：</p>
            <div className="flex items-center gap-2 rounded-md bg-muted p-2 font-mono text-xs">
              <code className="flex-1 break-all">{cmd}</code>
              <Button size="sm" variant="ghost" className="h-7 w-7 p-0 shrink-0"
                onClick={() => { navigator.clipboard.writeText(cmd); toast.success('命令已复制') }}>
                <Copy className="h-3.5 w-3.5" />
              </Button>
            </div>
          </div>
        </div>
      </Card>
    )
  }

  if (status.health === 'corrupted') {
    return (
      <Card className="soft-card border-red-500/40 bg-red-500/5 p-5">
        <div className="flex items-start gap-3">
          <FileWarning className="mt-0.5 h-5 w-5 text-red-500 shrink-0" />
          <div>
            <p className="font-medium text-red-500">config.toml 解析失败</p>
            <p className="mt-1 text-sm text-muted-foreground">文件可能存在语法错误。可手动修复，或「备份并重建」为干净模板。</p>
            <Button size="sm" variant="destructive" className="mt-3"
              onClick={() => toast.info('原型模式：该操作将在真实后端中执行备份+重建')}>
              备份并重建
            </Button>
          </div>
        </div>
      </Card>
    )
  }

  if (status.health === 'first-run') {
    return (
      <Card className="soft-card border-primary/40 bg-primary/5 p-5">
        <div className="flex items-start gap-3">
          <Rocket className="mt-0.5 h-5 w-5 text-primary shrink-0" />
          <div>
            <p className="font-medium">欢迎使用 {runtimeConfig.appName}</p>
            <p className="mt-1 text-sm text-muted-foreground">三步开始：① 新建基模并填入 API Key → ② 打开「并行在线」开关 → ③ 应用聚合端点后，用 codex --model 选用任意在线基模</p>
          </div>
        </div>
      </Card>
    )
  }

  if (status.unmanaged) {
    return (
      <Card className="soft-card border-amber-500/40 bg-amber-500/5 p-5">
        <div className="flex items-start gap-3">
          <AlertTriangle className="mt-0.5 h-5 w-5 text-amber-500 shrink-0" />
          <div>
            <p className="font-medium text-amber-600 dark:text-amber-400">当前 live 配置不在本工具档案中</p>
            <p className="mt-1 text-sm text-muted-foreground">检测到手动修改过的 Codex 配置，可导入为基模档案后再统一管理</p>
            <Button size="sm" variant="outline" className="mt-3" onClick={onImport}>导入为基模档案</Button>
          </div>
        </div>
      </Card>
    )
  }

  // 正常状态：聚合端点 + 在线数
  return (
    <Card className="soft-card p-5">
      <div className="flex items-center justify-between gap-4 flex-wrap">
        <div className="flex items-center gap-3 min-w-0">
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-gradient-to-br from-indigo-500 to-violet-600 text-white">
            <Router className="h-4.5 w-4.5" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="font-semibold">聚合端点</span>
              <span className="font-mono text-sm text-muted-foreground">{status.routerEndpoint}</span>
              {status.routerApplied
                ? <span className="inline-flex items-center gap-1 text-xs text-emerald-600"><CheckCircle2 className="h-3.5 w-3.5" />Codex 已接入</span>
                : <span className="text-xs text-amber-600">Codex 尚未接入</span>}
            </div>
            <div className="mt-0.5 text-xs text-muted-foreground">
              {status.onlineCount} 个基模在线 · 用 <code className="font-mono">codex --model &lt;模型ID&gt;</code> 选用任意在线基模，Key 自动匹配
            </div>
          </div>
        </div>
        <div className="flex shrink-0 gap-2">
          <Button size="sm" variant={status.routerApplied ? 'outline' : 'default'}
            onClick={applyRouter} disabled={applying || status.onlineCount === 0}>
            {applying ? <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" /> : <CheckCircle2 className="mr-1.5 h-3.5 w-3.5" />}
            {status.routerApplied ? '重新应用到 Codex' : '一键应用到 Codex'}
          </Button>
          <Button size="sm" variant="outline"
            onClick={() => { navigator.clipboard.writeText(status.routerEndpoint); toast.success('端点地址已复制') }}>
            <Copy className="mr-1.5 h-3.5 w-3.5" /> 复制端点
          </Button>
        </div>
      </div>
    </Card>
  )
}
