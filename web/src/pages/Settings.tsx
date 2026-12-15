// 设置页：常规 / 安全 / 关于

import { useState } from 'react'
import { Copy, Loader2, Moon, Save, Sun, Monitor } from 'lucide-react'
import { useTheme } from 'next-themes'
import { toast } from 'sonner'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Button } from '@/components/ui/button'
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/components/ui/select'
import { runtimeConfig } from '@/config/runtime'
import { useApi, invalidate } from '@/hooks/useApi'
import { api } from '@/api'

const POLL_OPTIONS = [
  { value: '10000', label: '10 秒' },
  { value: '15000', label: '15 秒' },
  { value: '30000', label: '30 秒' },
  { value: '0', label: '关闭' },
]

export default function Settings() {
  const { theme, setTheme } = useTheme()
  const { data: status } = useApi('status', () => api.getStatus())
  const [backingUp, setBackingUp] = useState(false)

  const mountCmd = `docker run -d -p 8420:8420 -v "${status?.codexHomePath ?? runtimeConfig.codexHomeDisplay}:/codex-home" -v "./data:/data" codex-switch`

  const backupNow = async () => {
    setBackingUp(true)
    try {
      await api.backupNow()
      invalidate('backups')
      toast.success('手动备份完成', { description: '可在「备份与回滚」页查看' })
    } finally {
      setBackingUp(false)
    }
  }

  return (
    <div className="max-w-2xl space-y-5">
      <Card>
        <CardHeader>
          <CardTitle className="text-base">常规</CardTitle>
          <CardDescription>外观与刷新行为（原型模式：部分项即时生效，其余将在后端落地后持久化）</CardDescription>
        </CardHeader>
        <CardContent className="space-y-5">
          <div className="flex items-center justify-between">
            <Label>主题</Label>
            <Select value={theme} onValueChange={setTheme}>
              <SelectTrigger className="w-36"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="system"><span className="flex items-center gap-2"><Monitor className="h-3.5 w-3.5" />跟随系统</span></SelectItem>
                <SelectItem value="dark"><span className="flex items-center gap-2"><Moon className="h-3.5 w-3.5" />深色</span></SelectItem>
                <SelectItem value="light"><span className="flex items-center gap-2"><Sun className="h-3.5 w-3.5" />浅色</span></SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="flex items-center justify-between">
            <Label>状态轮询间隔</Label>
            <Select defaultValue={String(runtimeConfig.statusPollMs)}
              onValueChange={() => toast.info('原型模式：重启页面后按新配置生效（VITE_STATUS_POLL_MS）')}>
              <SelectTrigger className="w-36"><SelectValue /></SelectTrigger>
              <SelectContent>
                {POLL_OPTIONS.map(o => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}
              </SelectContent>
            </Select>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">安全</CardTitle>
          <CardDescription>凭据与访问控制</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between">
            <div>
              <Label>访问令牌</Label>
              <p className="text-xs text-muted-foreground mt-0.5">启用后所有 API 需携带 Bearer Token（通过 BASESWITCH_TOKEN 环境变量配置）</p>
            </div>
            <span className="text-xs text-muted-foreground">未启用</span>
          </div>
          <div className="flex items-center justify-between">
            <div>
              <Label>手动备份当前配置</Label>
              <p className="text-xs text-muted-foreground mt-0.5">立即为 config.toml + auth.json 创建一份快照</p>
            </div>
            <Button size="sm" variant="outline" onClick={backupNow} disabled={backingUp}>
              {backingUp ? <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" /> : <Save className="mr-1.5 h-3.5 w-3.5" />}
              立即备份
            </Button>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">关于</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-sm">
          <div className="flex justify-between"><span className="text-muted-foreground">版本</span><span className="font-mono">v{runtimeConfig.appVersion}</span></div>
          <div className="flex justify-between"><span className="text-muted-foreground">运行模式</span><span className="font-mono">{runtimeConfig.apiMode}{runtimeConfig.apiMode === 'mock' ? '（原型演示数据）' : ''}</span></div>
          <div className="flex justify-between"><span className="text-muted-foreground">聚合端点</span><span className="font-mono text-xs">{status?.routerEndpoint ?? runtimeConfig.routerEndpoint}</span></div>
          <div className="flex justify-between"><span className="text-muted-foreground">Codex 配置目录</span><span className="font-mono text-xs">{status?.codexHomePath ?? runtimeConfig.codexHomeDisplay}</span></div>
          <div className="rounded-md bg-muted p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs text-muted-foreground">Docker 启动命令</span>
              <Button size="sm" variant="ghost" className="h-6 px-2 text-xs"
                onClick={() => { navigator.clipboard.writeText(mountCmd); toast.success('命令已复制') }}>
                <Copy className="mr-1 h-3 w-3" />复制
              </Button>
            </div>
            <code className="mt-1 block break-all font-mono text-[11px] leading-relaxed">{mountCmd}</code>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
