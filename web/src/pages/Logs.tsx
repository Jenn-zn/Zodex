// 操作日志页：上线/下线/应用端点/测速/恢复 等动作流水

import { Fragment, useMemo, useState } from 'react'
import {
  ArrowDownToLine, ArrowUpFromLine, CheckCircle2, ChevronDown, Download,
  PlugZap, RotateCcw, ScrollText, XCircle, Zap, PlusCircle, Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from '@/components/ui/table'
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/components/ui/select'
import { useApi } from '@/hooks/useApi'
import { api } from '@/api'
import { formatTimeShort } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { ActivityLog } from '@/types/api'

const ACTION_META: Record<ActivityLog['action'], { label: string; icon: typeof Zap }> = {
  online: { label: '上线', icon: ArrowUpFromLine },
  offline: { label: '下线', icon: ArrowDownToLine },
  apply: { label: '应用聚合端点', icon: PlugZap },
  restore: { label: '恢复备份', icon: RotateCcw },
  test: { label: '测速', icon: Zap },
  create: { label: '新建', icon: PlusCircle },
  delete: { label: '删除', icon: Trash2 },
}

export default function Logs() {
  const { data: logs, loading } = useApi('logs', () => api.listLogs())
  const [resultFilter, setResultFilter] = useState('all')
  const [expanded, setExpanded] = useState<string | null>(null)

  const filtered = useMemo(() => (logs ?? []).filter(l => {
    if (resultFilter === 'ok') return l.ok
    if (resultFilter === 'failed') return !l.ok
    return true
  }), [logs, resultFilter])

  const exportCsv = () => {
    const header = '时间,操作,基模,结果,详情\n'
    const rows = filtered.map(l =>
      [l.createdAt, ACTION_META[l.action]?.label ?? l.action, l.providerName ?? '', l.ok ? '成功' : '失败', l.detail ?? l.error ?? ''].join(','),
    ).join('\n')
    const blob = new Blob(['﻿' + header + rows], { type: 'text/csv;charset=utf-8' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = `activity-logs-${Date.now()}.csv`
    a.click()
    URL.revokeObjectURL(a.href)
    toast.success('日志已导出（不含任何 Key）')
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-base font-semibold">操作日志</h2>
        <div className="flex gap-2">
          <Select value={resultFilter} onValueChange={setResultFilter}>
            <SelectTrigger className="w-28 h-9"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="all">全部结果</SelectItem>
              <SelectItem value="ok">仅成功</SelectItem>
              <SelectItem value="failed">仅失败</SelectItem>
            </SelectContent>
          </Select>
          <Button size="sm" variant="outline" onClick={exportCsv} disabled={!filtered.length}>
            <Download className="mr-1.5 h-3.5 w-3.5" /> 导出 CSV
          </Button>
        </div>
      </div>

      {loading ? (
        <Card className="soft-card p-4 space-y-2">{[1, 2, 3].map(i => <Skeleton key={i} className="h-9 w-full" />)}</Card>
      ) : !filtered.length ? (
        <Card className="soft-card flex flex-col items-center gap-2 py-16 text-muted-foreground">
          <ScrollText className="h-8 w-8 opacity-40" />
          <p>暂无日志</p>
        </Card>
      ) : (
        <div className="rounded-lg border border-border bg-card soft-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>时间</TableHead>
                <TableHead>操作</TableHead>
                <TableHead>基模</TableHead>
                <TableHead>结果</TableHead>
                <TableHead>详情</TableHead>
                <TableHead className="w-10" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map(l => {
                const meta = ACTION_META[l.action]
                const hasDetail = !l.ok && (l.error || l.detail)
                return (
                  <Fragment key={l.id}>
                    <TableRow className={cn(!l.ok && 'bg-red-500/5')}>
                      <TableCell className="font-mono text-xs">{formatTimeShort(l.createdAt)}</TableCell>
                      <TableCell>
                        <span className="inline-flex items-center gap-1.5 text-sm">
                          {meta && <meta.icon className="h-3.5 w-3.5 text-muted-foreground" />}
                          {meta?.label ?? l.action}
                        </span>
                      </TableCell>
                      <TableCell className="text-sm">{l.providerName ?? '—'}</TableCell>
                      <TableCell>
                        {l.ok ? (
                          <Badge className="bg-emerald-500/10 text-emerald-600 border-emerald-500/25 text-[10px]">
                            <CheckCircle2 className="mr-1 h-3 w-3" />成功
                          </Badge>
                        ) : (
                          <Badge className="bg-red-500/10 text-red-500 border-red-500/25 text-[10px]">
                            <XCircle className="mr-1 h-3 w-3" />失败
                          </Badge>
                        )}
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">{l.ok ? (l.detail ?? '—') : '—'}</TableCell>
                      <TableCell>
                        {hasDetail && (
                          <Button size="sm" variant="ghost" className="h-7 w-7 p-0"
                            onClick={() => setExpanded(expanded === l.id ? null : l.id)}>
                            <ChevronDown className={cn('h-4 w-4 transition-transform', expanded === l.id && 'rotate-180')} />
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                    {expanded === l.id && hasDetail && (
                      <TableRow className="bg-red-500/5">
                        <TableCell colSpan={6}>
                          <div className="space-y-1 px-2 py-1 text-xs">
                            {l.error && <p><span className="text-muted-foreground">错误：</span><span className="font-mono">{l.error}</span></p>}
                            {l.detail && <p><span className="text-muted-foreground">详情：</span>{l.detail}</p>}
                          </div>
                        </TableCell>
                      </TableRow>
                    )}
                  </Fragment>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  )
}
