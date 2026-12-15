// 供应商管理页：表格视图 + 搜索/筛选 + 并行在线开关

import { useMemo, useState } from 'react'
import { useNavigate } from 'react-router'
import { Pencil, Plus, Search, SlidersHorizontal, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from '@/components/ui/table'
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/components/ui/select'
import { useApi, invalidate } from '@/hooks/useApi'
import { api } from '@/api'
import { formatLatency, latencyLevel } from '@/lib/format'
import { cn } from '@/lib/utils'
import { ProviderFormDrawer } from '@/components/provider/ProviderFormDrawer'
import { DeleteProviderDialog } from '@/components/provider/DeleteProviderDialog'
import type { Provider } from '@/types/api'

const latencyColor = { good: 'text-emerald-600', mid: 'text-amber-600', bad: 'text-red-500', none: 'text-muted-foreground' }

export default function Providers() {
  const { data: providers, loading } = useApi('providers', () => api.listProviders())
  const navigate = useNavigate()
  const [keyword, setKeyword] = useState('')
  const [filter, setFilter] = useState('all')
  const [editTarget, setEditTarget] = useState<Provider | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Provider | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [togglingId, setTogglingId] = useState<string | null>(null)

  const toggleOnline = async (p: Provider, online: boolean) => {
    setTogglingId(p.id)
    try {
      await api.setOnline(p.id, online)
      invalidate('providers', 'status', 'logs')
      toast.success(online ? `${p.name} 已上线` : `${p.name} 已下线`)
    } catch (e) {
      toast.error('操作失败', { description: (e as Error).message })
    } finally {
      setTogglingId(null)
    }
  }

  const filtered = useMemo(() => (providers ?? []).filter(p => {
    if (keyword && !p.name.toLowerCase().includes(keyword.toLowerCase()) &&
        !p.modelId.toLowerCase().includes(keyword.toLowerCase())) return false
    if (filter === 'online') return p.online
    if (filter === 'offline') return !p.online
    if (filter === 'untested') return p.latencyMs === null
    return true
  }), [providers, keyword, filter])

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <div className="relative">
            <Search className="absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input value={keyword} onChange={e => setKeyword(e.target.value)} placeholder="搜索名称 / 模型…" className="w-56 pl-8 h-9" />
          </div>
          <Select value={filter} onValueChange={setFilter}>
            <SelectTrigger className="w-32 h-9"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="all">全部</SelectItem>
              <SelectItem value="online">在线</SelectItem>
              <SelectItem value="offline">离线</SelectItem>
              <SelectItem value="untested">未测速</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <Button size="sm" onClick={() => { setEditTarget(null); setFormOpen(true) }}>
          <Plus className="mr-1.5 h-3.5 w-3.5" /> 新建供应商
        </Button>
      </div>

      <div className="rounded-lg border border-border bg-card soft-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>名称</TableHead>
              <TableHead>模型 ID</TableHead>
              <TableHead>Base URL</TableHead>
              <TableHead>Key</TableHead>
              <TableHead className="text-right">延迟</TableHead>
              <TableHead>状态</TableHead>
              <TableHead>启用</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {loading ? (
              [1, 2, 3].map(i => (
                <TableRow key={i}><TableCell colSpan={8}><Skeleton className="h-8 w-full" /></TableCell></TableRow>
              ))
            ) : filtered.length === 0 ? (
              <TableRow>
                <TableCell colSpan={8} className="py-12 text-center text-muted-foreground">
                  {providers?.length ? '没有匹配的供应商' : '还没有供应商，点击右上角新建'}
                </TableCell>
              </TableRow>
            ) : filtered.map(p => (
              <TableRow key={p.id}>
                <TableCell className="font-medium">{p.name}</TableCell>
                <TableCell className="font-mono text-xs">{p.modelId}</TableCell>
                <TableCell className="max-w-56 truncate font-mono text-xs text-muted-foreground">{p.baseUrl}</TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{p.maskedKey}</TableCell>
                <TableCell className={cn('text-right font-mono text-xs', latencyColor[latencyLevel(p.latencyMs)])}>
                  {formatLatency(p.latencyMs)}
                </TableCell>
                <TableCell>
                  {p.online
                    ? <Badge className="bg-emerald-500/10 text-emerald-600 border-emerald-500/25 text-[10px]">在线</Badge>
                    : <span className="text-xs text-muted-foreground">离线</span>}
                </TableCell>
                <TableCell>
                  <Switch
                    checked={p.online}
                    disabled={togglingId === p.id}
                    onCheckedChange={(v) => toggleOnline(p, v)}
                    className="scale-90"
                  />
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button size="sm" variant="ghost" className="h-7 px-2 text-xs" onClick={() => { setEditTarget(p); setFormOpen(true) }}>
                      <Pencil className="mr-1 h-3 w-3" />编辑
                    </Button>
                    <Button
                      size="sm" variant="ghost"
                      className={cn('h-7 px-2 text-xs', p.params && 'text-violet-500')}
                      title="高级模型参数（工具模式 / 截断策略 / 思考深度等）"
                      onClick={() => navigate(`/tuning?provider=${p.id}`)}
                    >
                      <SlidersHorizontal className="mr-1 h-3 w-3" />调优
                    </Button>
                    <Button size="sm" variant="ghost" className="h-7 px-2 text-xs text-red-500 hover:text-red-500"
                      disabled={p.online} onClick={() => setDeleteTarget(p)}>
                      <Trash2 className="mr-1 h-3 w-3" />删除
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      <ProviderFormDrawer open={formOpen} onOpenChange={setFormOpen} editing={editTarget} />
      <DeleteProviderDialog provider={deleteTarget} open={!!deleteTarget} onOpenChange={(o) => !o && setDeleteTarget(null)} />
    </div>
  )
}
