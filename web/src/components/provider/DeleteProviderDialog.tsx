// 删除供应商确认弹窗：输入名称确认，仿 GitHub 删仓库

import { useState } from 'react'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import {
  AlertDialog, AlertDialogContent, AlertDialogHeader, AlertDialogTitle,
  AlertDialogDescription, AlertDialogFooter, AlertDialogCancel,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/api'
import { invalidate } from '@/hooks/useApi'
import type { Provider } from '@/types/api'

interface Props {
  provider: Provider | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function DeleteProviderDialog({ provider, open, onOpenChange }: Props) {
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)

  const confirmed = text.trim() === provider?.name

  const doDelete = async () => {
    if (!provider || !confirmed) return
    setBusy(true)
    try {
      await api.deleteProvider(provider.id)
      invalidate('providers', 'status')
      toast.success(`已删除 ${provider.name}`)
      onOpenChange(false)
      setText('')
    } catch (e) {
      toast.error('删除失败', { description: (e as Error).message })
    } finally {
      setBusy(false)
    }
  }

  return (
    <AlertDialog open={open} onOpenChange={(o) => { onOpenChange(o); if (!o) setText('') }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle className="text-red-400">删除供应商</AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-2">
              <p>此操作不可撤销。将删除「{provider?.name}」的档案及其加密保存的 API Key。</p>
              <p>请输入供应商名称 <span className="font-mono font-medium text-foreground">{provider?.name}</span> 以确认：</p>
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <Input value={text} onChange={e => setText(e.target.value)} placeholder={provider?.name} className="font-mono" />
        <AlertDialogFooter>
          <AlertDialogCancel>取消</AlertDialogCancel>
          <Button variant="destructive" disabled={!confirmed || busy} onClick={doDelete}>
            {busy && <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />} 永久删除
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
