// 备份与回滚页：时间线 + 预览 + 恢复

import { useState } from 'react'
import { Eye, History, Loader2, RotateCcw, Save } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Dialog, DialogContent, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent,
  AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useApi, invalidate } from '@/hooks/useApi'
import { api } from '@/api'
import { formatBytes, formatTime } from '@/lib/format'
import type { BackupItem } from '@/types/api'

export default function Backups() {
  const { data: backups, loading } = useApi('backups', () => api.listBackups())
  const [preview, setPreview] = useState<BackupItem | null>(null)
  const [restoreTarget, setRestoreTarget] = useState<BackupItem | null>(null)
  const [busy, setBusy] = useState(false)
  const [backingUp, setBackingUp] = useState(false)

  const backupNow = async () => {
    setBackingUp(true)
    try {
      await api.backupNow()
      invalidate('backups')
      toast.success('手动备份完成')
    } finally {
      setBackingUp(false)
    }
  }

  const restore = async () => {
    if (!restoreTarget) return
    setBusy(true)
    try {
      await api.restoreBackup(restoreTarget.id)
      invalidate('backups', 'status', 'providers', 'logs')
      toast.success('已恢复到该备份', { description: '恢复前的配置已自动另存为新备份' })
      setRestoreTarget(null)
    } catch (e) {
      toast.error('恢复失败', { description: (e as Error).message })
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-base font-semibold">备份历史</h2>
          <p className="text-xs text-muted-foreground mt-0.5">每次切换/恢复前自动备份，保留最近 10 份</p>
        </div>
        <Button size="sm" variant="outline" onClick={backupNow} disabled={backingUp}>
          {backingUp ? <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" /> : <Save className="mr-1.5 h-3.5 w-3.5" />}
          立即备份
        </Button>
      </div>

      {loading ? (
        <div className="space-y-3">{[1, 2].map(i => <Card key={i} className="p-4"><Skeleton className="h-10 w-full" /></Card>)}</div>
      ) : !backups?.length ? (
        <Card className="flex flex-col items-center gap-2 py-16 text-muted-foreground">
          <History className="h-8 w-8 opacity-40" />
          <p>暂无备份，执行一次切换后会自动产生</p>
        </Card>
      ) : (
        <div className="relative space-y-3 pl-5 before:absolute before:left-[5px] before:top-2 before:bottom-2 before:w-px before:bg-border">
          {backups.map(b => (
            <div key={b.id} className="relative">
              <span className="absolute -left-5 top-5 h-2.5 w-2.5 rounded-full border-2 border-background bg-primary" />
              <Card className="flex flex-row items-center justify-between gap-4 p-4">
                <div className="min-w-0">
                  <div className="text-sm font-medium">{b.reason}</div>
                  <div className="mt-0.5 text-xs text-muted-foreground">
                    {formatTime(b.createdAt)} · config.toml {formatBytes(b.configSize)} · auth.json {formatBytes(b.authSize)}
                  </div>
                </div>
                <div className="flex shrink-0 gap-2">
                  <Button size="sm" variant="ghost" onClick={() => setPreview(b)}>
                    <Eye className="mr-1.5 h-3.5 w-3.5" /> 预览
                  </Button>
                  <Button size="sm" variant="outline" onClick={() => setRestoreTarget(b)}>
                    <RotateCcw className="mr-1.5 h-3.5 w-3.5" /> 恢复
                  </Button>
                </div>
              </Card>
            </div>
          ))}
        </div>
      )}

      {/* 预览弹窗 */}
      <Dialog open={!!preview} onOpenChange={(o) => !o && setPreview(null)}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle className="text-sm">备份预览 · {preview && formatTime(preview.createdAt)}</DialogTitle>
          </DialogHeader>
          <Tabs defaultValue="config">
            <TabsList>
              <TabsTrigger value="config">config.toml</TabsTrigger>
              <TabsTrigger value="auth">auth.json（已打码）</TabsTrigger>
            </TabsList>
            <TabsContent value="config">
              <pre className="max-h-96 overflow-auto rounded-md bg-muted p-3 font-mono text-xs leading-relaxed">{preview?.configPreview}</pre>
            </TabsContent>
            <TabsContent value="auth">
              <pre className="max-h-96 overflow-auto rounded-md bg-muted p-3 font-mono text-xs leading-relaxed">{preview?.authPreview}</pre>
            </TabsContent>
          </Tabs>
        </DialogContent>
      </Dialog>

      {/* 恢复确认 */}
      <AlertDialog open={!!restoreTarget} onOpenChange={(o) => !o && setRestoreTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>恢复到此备份？</AlertDialogTitle>
            <AlertDialogDescription>
              将覆盖当前 live 配置（config.toml 与 auth.json）。覆盖前会自动对当前配置做一次新备份，可再次回滚。
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction onClick={restore} disabled={busy}>
              {busy && <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />} 确认恢复
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
