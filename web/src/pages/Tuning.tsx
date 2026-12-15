// 参数调优页：逐基模调优 Codex 模型目录参数（独立页面，不再藏在抽屉里）
// 每个供应商一张卡：中文说明的完整字段表单，改了才出现「保存」；
// 保存后点顶部「一键应用到 Codex」写入模型目录生效。

import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { Rocket, Save, Undo2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useApi, invalidate } from '@/hooks/useApi'
import { api } from '@/api'
import { ModelParamsEditor, countSet } from '@/components/provider/ModelParamsPanel'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import type { ModelParams, Provider } from '@/types/api'

function TuningCard({ provider, highlight }: { provider: Provider; highlight: boolean }) {
  const [params, setParams] = useState<ModelParams | null>(provider.params ?? null)
  const [saving, setSaving] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  // 外部数据刷新后同步（例如保存成功 invalidate 之后）
  useEffect(() => { setParams(provider.params ?? null) }, [provider.params])

  useEffect(() => {
    if (highlight && ref.current) {
      ref.current.scrollIntoView({ behavior: 'smooth', block: 'center' })
    }
  }, [highlight])

  const dirty = useMemo(
    () => JSON.stringify(params ?? null) !== JSON.stringify(provider.params ?? null),
    [params, provider.params],
  )
  const tuned = countSet(params)

  const save = async () => {
    setSaving(true)
    try {
      await api.updateProvider(provider.id, {
        name: provider.name,
        providerKey: provider.providerKey,
        baseUrl: provider.baseUrl,
        modelId: provider.modelId,
        remark: provider.remark,
        params,
      })
      invalidate('providers')
      toast.success('参数已保存', { description: `${provider.name} · 记得点顶部「一键应用到 Codex」写入生效` })
    } catch (e) {
      toast.error('保存失败', { description: (e as Error).message })
    } finally {
      setSaving(false)
    }
  }

  return (
    <Card
      ref={ref}
      className={cn('soft-card p-5 transition-shadow', highlight && 'ring-2 ring-violet-500')}
    >
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <span className="text-sm font-semibold">{provider.name}</span>
        <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">{provider.modelId}</span>
        {provider.online
          ? <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/10 px-2 py-0.5 text-[11px] text-emerald-600 dark:text-emerald-400"><span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />在线</span>
          : <span className="rounded-full bg-muted px-2 py-0.5 text-[11px] text-muted-foreground">离线</span>}
        {tuned > 0
          ? <span className="rounded-full bg-violet-500/15 px-2 py-0.5 text-[11px] text-violet-500">已调优 {tuned} 项</span>
          : <span className="text-[11px] text-muted-foreground">全部跟随默认</span>}
        <div className="ml-auto flex gap-2">
          <Button variant="ghost" size="sm" className="h-7 text-xs" disabled={!dirty || saving}
            onClick={() => setParams(provider.params ?? null)}>
            <Undo2 className="mr-1 h-3 w-3" /> 放弃修改
          </Button>
          <Button size="sm" className="h-7 text-xs" disabled={!dirty || saving} onClick={save}>
            <Save className="mr-1 h-3 w-3" /> {saving ? '保存中…' : '保存'}
          </Button>
        </div>
      </div>
      <ModelParamsEditor value={params} onChange={setParams} />
    </Card>
  )
}

export default function Tuning() {
  const { data: providers, loading } = useApi('providers', () => api.listProviders())
  const [searchParams] = useSearchParams()
  const focusId = searchParams.get('provider')
  const [applying, setApplying] = useState(false)

  const apply = async () => {
    setApplying(true)
    try {
      await api.applyRouter()
      invalidate('status', 'logs')
      toast.success('已应用到 Codex', { description: '模型目录已更新，重启 Codex 会话后生效' })
    } catch (e) {
      toast.error('应用失败', { description: (e as Error).message })
    } finally {
      setApplying(false)
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">参数调优</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            逐基模调整 Codex 模型目录参数（工具模式 / 思考深度 / 截断策略 / 上下文窗口…）。
            「跟随默认」= 不改动目录原值；每张卡独立保存，最后统一应用到 Codex。
          </p>
        </div>
        <Button onClick={apply} disabled={applying}>
          <Rocket className="mr-1.5 h-4 w-4" /> {applying ? '应用中…' : '一键应用到 Codex'}
        </Button>
      </div>

      {loading ? (
        <div className="space-y-4">{[1, 2].map(i => <Card key={i} className="soft-card p-5"><Skeleton className="h-40 w-full" /></Card>)}</div>
      ) : !providers?.length ? (
        <Card className="soft-card py-16 text-center text-muted-foreground">还没有基模供应商，先去「供应商管理」添加</Card>
      ) : (
        <div className="space-y-4">
          {providers.map(p => (
            <TuningCard key={p.id} provider={p} highlight={p.id === focusId} />
          ))}
        </div>
      )}
    </div>
  )
}
