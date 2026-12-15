// 供应商新建/编辑抽屉（右侧滑出）

import { useEffect, useMemo, useState } from 'react'
import { Eye, EyeOff, Loader2, RefreshCw, Zap } from 'lucide-react'
import { toast } from 'sonner'
import {
  Sheet, SheetContent, SheetHeader, SheetTitle, SheetDescription, SheetFooter,
} from '@/components/ui/sheet'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Separator } from '@/components/ui/separator'
import {
  Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue,
} from '@/components/ui/select'
import { api } from '@/api'
import { invalidate, useApi } from '@/hooks/useApi'
import { slugify } from '@/lib/format'
import type { Provider, ProviderInput } from '@/types/api'
import { ModelParamsPanel } from './ModelParamsPanel'

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** 传入则为编辑模式 */
  editing: Provider | null
  /** 从「调优」按钮进入：直接展开高级模型参数面板 */
  openParams?: boolean
}

const emptyForm: ProviderInput = { name: '', providerKey: '', baseUrl: '', modelId: '', apiKey: '', remark: '', params: null }

/** 用户常会粘贴供应商控制台的“密钥管理”网页地址；明显是网页路由时自动还原 API 根地址。 */
function normalizeApiBaseUrl(raw: string): { baseUrl: string; corrected: boolean } {
  try {
    const url = new URL(raw)
    if (/^\/(keys\d*|tokens?|console|dashboard)\/?$/i.test(url.pathname)) {
      url.pathname = '/v1'
      url.search = ''
      url.hash = ''
      return { baseUrl: url.toString(), corrected: true }
    }
  } catch {
    // 交给原有校验给出明确错误
  }
  return { baseUrl: raw, corrected: false }
}

export function ProviderFormDrawer({ open, onOpenChange, editing, openParams }: Props) {
  const isEdit = !!editing
  const [form, setForm] = useState<ProviderInput>(emptyForm)
  const [keyTouched, setKeyTouched] = useState(false)
  const [showKey, setShowKey] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [fetchingModels, setFetchingModels] = useState(false)
  const [modelOptions, setModelOptions] = useState<string[]>([])
  const { data: presets } = useApi('presets', () => api.listPresets())

  useEffect(() => {
    if (open) {
      setForm(editing
        ? { name: editing.name, providerKey: editing.providerKey, baseUrl: editing.baseUrl, modelId: editing.modelId, apiKey: '', remark: editing.remark, params: editing.params ?? null }
        : emptyForm)
      setErrors({}); setShowKey(false); setKeyTouched(false); setModelOptions([])
    }
  }, [open, editing])

  const presetGroups = useMemo(() => {
    const groups = new Map<string, NonNullable<typeof presets>>()
    ;(presets ?? []).forEach(p => {
      if (!groups.has(p.group)) groups.set(p.group, [])
      groups.get(p.group)!.push(p)
    })
    return groups
  }, [presets])

  const applyPreset = (presetId: string) => {
    const p = (presets ?? []).find(x => x.id === presetId)
    if (!p) return
    setForm(f => ({
      ...f,
      name: p.name, providerKey: p.providerKey === 'custom' ? f.providerKey : p.providerKey,
      baseUrl: p.baseUrl || f.baseUrl, modelId: p.modelId || f.modelId,
    }))
    setErrors({})
  }

  const set = <K extends keyof ProviderInput>(k: K, v: ProviderInput[K]) => {
    setForm(f => {
      const next = { ...f, [k]: v }
      if (k === 'name' && !isEdit && !keyTouched) next.providerKey = slugify(String(v))
      return next
    })
    setErrors(e => ({ ...e, [k as string]: '' }))
  }

  const validate = (): boolean => {
    const e: Record<string, string> = {}
    if (!form.name.trim()) e.name = '必填'
    if (!/^[A-Za-z][A-Za-z0-9-]*$/.test(form.providerKey)) e.providerKey = '字母开头，仅含字母/数字/连字符'
    // 保留字精确匹配：TOML 表名区分大小写，OpenAI 与内建 openai 不冲突，放行
    if (form.providerKey === 'openai' || form.providerKey === 'baseswitch-router')
      e.providerKey = `"${form.providerKey}" 是保留字，请更换`
    if (!/^https?:\/\/\S+$/.test(form.baseUrl.trim())) e.baseUrl = '必须以 http(s):// 开头且不含空格'
    if (!form.modelId.trim()) e.modelId = '必填'
    if (!isEdit && !(form.apiKey ?? '').trim()) e.apiKey = '必填'
    if ((form.apiKey ?? '').trim() && (form.apiKey ?? '').trim().length < 8) e.apiKey = 'Key 长度至少 8 位'
    setErrors(e)
    return Object.keys(e).length === 0
  }

  const submit = async (andTest: boolean) => {
    if (!validate()) return
    setSaving(true)
    try {
      const payload: ProviderInput = {
        ...form,
        baseUrl: form.baseUrl.trim().replace(/\/+$/, ''),
        apiKey: form.apiKey?.trim() ? form.apiKey.trim() : undefined,
      }
      const saved = isEdit ? await api.updateProvider(editing!.id, payload) : await api.createProvider(payload)
      invalidate('providers', 'status')
      toast.success(isEdit ? '供应商已更新' : `已添加 ${saved.name}`)
      if (andTest) {
        setTesting(true)
        const res = await api.testProvider(saved.id)
        invalidate('providers', 'status')
        res.ok
          ? toast.success(`连通正常，延迟 ${res.latencyMs}ms`)
          : toast.error('测速失败', { description: res.error })
        setTesting(false)
      }
      onOpenChange(false)
    } catch (e) {
      toast.error('保存失败', { description: (e as Error).message })
    } finally {
      setSaving(false)
      setTesting(false)
    }
  }

  const fetchModels = async () => {
    const normalized = normalizeApiBaseUrl(form.baseUrl.trim())
    if (!/^https?:\/\/\S+$/.test(normalized.baseUrl)) {
      setErrors(er => ({ ...er, baseUrl: '先填写合法的 Base URL' }))
      toast.error('无法拉取', { description: '请先填写 API 地址（例如 https://api.xxx.com/v1）' })
      return
    }
    // 多数网关 /models 需要鉴权：新建时必须先填 Key；编辑时后端可用已存 Key
    if (!isEdit && !form.apiKey?.trim()) {
      setErrors(er => ({ ...er, apiKey: '请先粘贴 API Key，再获取此 Key 支持的模型' }))
      toast.error('无法拉取', { description: '请先粘贴 API Key：模型列表需要鉴权' })
      return
    }
    if (normalized.corrected) {
      set('baseUrl', normalized.baseUrl)
      toast.info('已自动修正 API 地址', { description: `密钥管理网页不能查询模型，已改用 ${normalized.baseUrl}` })
    }
    setErrors(er => ({ ...er, baseUrl: '', apiKey: '' }))
    setFetchingModels(true)
    try {
      const list = await api.listModels(normalized.baseUrl, form.apiKey?.trim() || undefined, editing?.id)
      setModelOptions(list)
      toast.success(`此 Key 支持 ${list.length} 个模型`, { description: '请从模型 ID 下方的列表中点击选择' })
    } catch (e) {
      toast.error('拉取失败', { description: (e as Error).message })
    } finally {
      setFetchingModels(false)
    }
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="right" className="w-full sm:max-w-md overflow-y-auto">
        <SheetHeader>
          <SheetTitle>{isEdit ? '编辑供应商' : '新建供应商'}</SheetTitle>
          <SheetDescription>{isEdit ? '保存后若该供应商正生效，将同步刷新 live 配置' : '从预设快速开始，或完全手动填写'}</SheetDescription>
        </SheetHeader>

        <div className="mt-6 space-y-5">
          {!isEdit && (
            <>
              <div className="space-y-2">
                <Label>从预设开始</Label>
                <Select onValueChange={applyPreset}>
                  <SelectTrigger><SelectValue placeholder="选择预设模板…" /></SelectTrigger>
                  <SelectContent>
                    {[...presetGroups.entries()].map(([group, items]) => (
                      <SelectGroup key={group}>
                        <SelectLabel>{group}</SelectLabel>
                        {items.map(p => <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>)}
                      </SelectGroup>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="flex items-center gap-3 text-xs text-muted-foreground">
                <Separator className="flex-1" /> 或手动填写 <Separator className="flex-1" />
              </div>
            </>
          )}

          <div className="space-y-2">
            <Label htmlFor="f-name">名称 *</Label>
            <Input id="f-name" value={form.name} onChange={e => set('name', e.target.value)} placeholder="例如 DeepSeek" />
            {errors.name && <p className="text-xs text-red-400">{errors.name}</p>}
          </div>

          <div className="space-y-2">
            <Label htmlFor="f-key">表名（providerKey）*</Label>
            <Input
              id="f-key" value={form.providerKey}
              onChange={e => { setKeyTouched(true); set('providerKey', e.target.value) }}
              placeholder="deepseek" className="font-mono"
            />
            <p className="text-[11px] text-muted-foreground">
              {isEdit ? '可修改；需字母开头、仅含字母/数字/连字符，且不与其它供应商重名' : '写入 config.toml 的 [model_providers.<表名>]'}
            </p>
            {errors.providerKey && <p className="text-xs text-red-400">{errors.providerKey}</p>}
          </div>

          <div className="space-y-2">
            <Label htmlFor="f-base">Base URL（API 地址）*</Label>
            <Input id="f-base" value={form.baseUrl} onChange={e => set('baseUrl', e.target.value)} placeholder="https://api.example.com/v1" className="font-mono text-sm" />
            <p className="text-[11px] text-muted-foreground">填写服务商的 API 地址，通常以 /v1 结尾；误粘贴 /keys、/keys2 等密钥管理网页时会自动修正</p>
            {errors.baseUrl && <p className="text-xs text-red-400">{errors.baseUrl}</p>}
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label htmlFor="f-model">模型 ID *</Label>
              <Button type="button" variant="outline" size="sm" className="h-7 px-2 text-xs" onClick={fetchModels} disabled={fetchingModels}>
                {fetchingModels ? <Loader2 className="mr-1 h-3 w-3 animate-spin" /> : <RefreshCw className="mr-1 h-3 w-3" />}
                {fetchingModels ? '正在查询…' : '获取此 Key 支持的模型'}
              </Button>
            </div>
            <Input id="f-model" value={form.modelId} onChange={e => set('modelId', e.target.value)} placeholder="无需提前填写，拉取后从下方选择" className="font-mono text-sm" />
            {modelOptions.length > 0 && (
              <div className="rounded-md border">
                <div className="border-b px-2.5 py-1.5 text-[11px] text-muted-foreground">
                  此 Key 支持 {modelOptions.length} 个模型，点击一个填入：
                </div>
                <div className="max-h-44 overflow-y-auto p-1">
                  {modelOptions.map(m => (
                    <button
                      key={m} type="button" onClick={() => set('modelId', m)}
                      className={`block w-full rounded px-2 py-1.5 text-left font-mono text-xs hover:bg-accent ${form.modelId === m ? 'bg-accent font-semibold text-foreground' : 'text-muted-foreground'}`}
                    >
                      {m}
                    </button>
                  ))}
                </div>
              </div>
            )}
            {errors.modelId && <p className="text-xs text-red-400">{errors.modelId}</p>}
          </div>

          <div className="space-y-2">
            <Label htmlFor="f-apikey">API Key {isEdit ? '' : '*'}</Label>
            <div className="relative">
              <Input
                id="f-apikey" type={showKey ? 'text' : 'password'}
                value={form.apiKey} onChange={e => set('apiKey', e.target.value)}
                placeholder={isEdit ? `已保存（${editing!.maskedKey}），输入新值以替换` : 'sk-…'}
                className="pr-9 font-mono text-sm"
              />
              <button
                type="button" tabIndex={-1}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                onClick={() => setShowKey(s => !s)}
              >
                {showKey ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </button>
            </div>
            <p className="text-[11px] text-muted-foreground">Key 加密存储，界面与日志中永不出现明文</p>
            {errors.apiKey && <p className="text-xs text-red-400">{errors.apiKey}</p>}
          </div>

          <div className="space-y-2">
            <Label htmlFor="f-remark">备注</Label>
            <Textarea id="f-remark" value={form.remark} onChange={e => set('remark', e.target.value)} placeholder="可选，例如使用场景、套餐信息" rows={2} />
          </div>

          <ModelParamsPanel value={form.params ?? null} onChange={v => set('params', v)} forceOpen={openParams} />
        </div>

        <SheetFooter className="mt-8 flex-row gap-2 sm:justify-end">
          <Button variant="outline" onClick={() => submit(false)} disabled={saving}>
            {saving && !testing && <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />} 保存
          </Button>
          <Button onClick={() => submit(true)} disabled={saving}>
            {testing ? <Loader2 className="mr-1.5 h-4 w-4 animate-spin" /> : <Zap className="mr-1.5 h-4 w-4" />}
            保存并测速
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
