// 总览页：聚合端点状态卡 + 在线基模胶囊条 + 供应商卡片墙

import { useState } from 'react'
import { useNavigate } from 'react-router'
import { Download, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Card } from '@/components/ui/card'
import { useApi, invalidate } from '@/hooks/useApi'
import { api } from '@/api'
import { runtimeConfig } from '@/config/runtime'
import { StatusBanner } from '@/components/provider/StatusBanner'
import { ProviderCard } from '@/components/provider/ProviderCard'
import { ProviderFormDrawer } from '@/components/provider/ProviderFormDrawer'
import { DeleteProviderDialog } from '@/components/provider/DeleteProviderDialog'
import { toast } from 'sonner'
import type { Provider } from '@/types/api'

export default function Overview() {
  const { data: status, loading: statusLoading } = useApi('status', () => api.getStatus(), { pollMs: runtimeConfig.statusPollMs })
  const { data: providers, loading } = useApi('providers', () => api.listProviders())
  const navigate = useNavigate()

  const [editTarget, setEditTarget] = useState<Provider | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Provider | null>(null)
  const [formOpen, setFormOpen] = useState(false)

  const importLive = async () => {
    try {
      const p = await api.importLive('导入的配置')
      invalidate('providers', 'logs')
      toast.success('已导入为基模档案', { description: p.name })
    } catch (e) {
      toast.error('导入失败', { description: (e as Error).message })
    }
  }

  const onlineList = (providers ?? []).filter(p => p.online)

  return (
    <div className="space-y-6">
      <StatusBanner status={status} loading={statusLoading} onImport={importLive} />

      {onlineList.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
          <span className="font-medium text-foreground">并行在线（{onlineList.length}）：</span>
          {onlineList.map(p => (
            <span key={p.id} className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 text-xs text-emerald-700 dark:text-emerald-400">
              <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
              {p.name}
              <span className="font-mono text-muted-foreground">{p.modelId}</span>
            </span>
          ))}
          <span className="text-xs">codex --model 选用任意一个，Key 自动匹配</span>
        </div>
      )}

      <div className="flex items-center justify-between">
        <h2 className="text-base font-semibold">
          基模供应商{providers ? <span className="ml-1.5 text-sm font-normal text-muted-foreground">（{providers.length}）</span> : null}
        </h2>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={importLive}>
            <Download className="mr-1.5 h-3.5 w-3.5" /> 导入现有配置
          </Button>
          <Button size="sm" onClick={() => { setEditTarget(null); setFormOpen(true) }}>
            <Plus className="mr-1.5 h-3.5 w-3.5" /> 新建供应商
          </Button>
        </div>
      </div>

      {loading ? (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {[1, 2, 3].map(i => <Card key={i} className="soft-card p-4"><Skeleton className="h-24 w-full" /></Card>)}
        </div>
      ) : !providers?.length ? (
        <Card className="soft-card flex flex-col items-center gap-3 py-16 text-center">
          <p className="text-muted-foreground">还没有基模供应商</p>
          <div className="flex gap-2">
            <Button onClick={() => { setEditTarget(null); setFormOpen(true) }}>
              <Plus className="mr-1.5 h-4 w-4" /> 从预设新建
            </Button>
            <Button variant="outline" onClick={() => { setEditTarget(null); setFormOpen(true) }}>手动新建</Button>
          </div>
        </Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {providers.map(p => (
            <ProviderCard
              key={p.id} provider={p}
              onEdit={(x) => { setEditTarget(x); setFormOpen(true) }}
              onDelete={setDeleteTarget}
              onTune={(x) => navigate(`/tuning?provider=${x.id}`)}
            />
          ))}
        </div>
      )}

      <ProviderFormDrawer open={formOpen} onOpenChange={setFormOpen} editing={editTarget} />
      <DeleteProviderDialog provider={deleteTarget} open={!!deleteTarget} onOpenChange={(o) => !o && setDeleteTarget(null)} />
    </div>
  )
}
