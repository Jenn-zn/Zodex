// 高级模型参数：字段元数据 + 可复用编辑器 + 抽屉内折叠面板
// 逐基模调优 Codex 模型目录条目：工具模式 / 截断策略 / 上下文窗口 / 思考深度等。
// 每个字段「跟随默认」= 不改动目录原值；预设按钮一键套用常见调优组合。
// ModelParamsEditor 同时被抽屉面板（ProviderFormDrawer）和独立「参数调优」页使用。

import { useState } from 'react'
import { ChevronDown, ChevronRight, Eraser, Sparkles } from 'lucide-react'
import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/components/ui/select'
import type { ModelParams } from '@/types/api'

interface EditorProps {
  value: ModelParams | null
  onChange: (v: ModelParams | null) => void
}

const NO_CHANGE = '__keep__' // Select 不允许空字符串值，用占位符表示「跟随默认」

interface FieldMeta {
  key: keyof ModelParams
  label: string
  help: string
}

export const SELECT_FIELDS: (FieldMeta & { options: { value: string; label: string }[] })[] = [
  {
    key: 'toolMode', label: '工具模式',
    help: '标准 = 常规工具调用；code_mode_only = GPT 系列代码模式，能力强但贵且慢，DeepSeek 别开',
    options: [
      { value: 'null', label: '标准（null）' },
      { value: 'code_mode_only', label: 'code_mode_only' },
    ],
  },
  {
    key: 'useResponsesLite', label: '精简响应协议',
    help: '省 token 的轻量格式，兼容性差，建议关闭',
    options: [
      { value: 'true', label: '开启' },
      { value: 'false', label: '关闭' },
    ],
  },
  {
    key: 'shellType', label: '命令执行方式',
    help: 'unified_exec 统一执行器 / shell_command 传统方式，影响 Codex 跑命令的行为',
    options: [
      { value: 'unified_exec', label: 'unified_exec' },
      { value: 'shell_command', label: 'shell_command' },
    ],
  },
  {
    key: 'applyPatchToolType', label: '补丁工具类型',
    help: 'freeform 自由文本补丁 / 关闭则禁用补丁工具，影响 Codex 改文件的方式',
    options: [
      { value: 'freeform', label: 'freeform' },
      { value: 'null', label: '关闭（null）' },
    ],
  },
  {
    key: 'defaultReasoningLevel', label: '默认思考深度',
    help: 'low / medium / high / max，越深想得越多，但越慢越贵',
    options: [
      { value: 'low', label: 'low（最快）' },
      { value: 'medium', label: 'medium' },
      { value: 'high', label: 'high' },
      { value: 'max', label: 'max（最深）' },
    ],
  },
  {
    key: 'supportsReasoningSummaries', label: '思考摘要',
    help: '开了想得更多、步数更多、token 开销大、更慢；DeepSeek 嫌蠢才开，GPT 关掉可提速省钱',
    options: [
      { value: 'true', label: '开启' },
      { value: 'false', label: '关闭' },
    ],
  },
  {
    key: 'supportsSearchTool', label: '联网搜索工具',
    help: '声明模型支持搜索工具；中转站不支持就保持关闭',
    options: [
      { value: 'true', label: '开启' },
      { value: 'false', label: '关闭' },
    ],
  },
  {
    key: 'inputModalities', label: '输入模态',
    help: 'text = 纯文字；text,image = 支持图片输入',
    options: [
      { value: 'text', label: 'text（纯文字）' },
      { value: 'text,image', label: 'text,image（文字+图片）' },
    ],
  },
]

export const NUMBER_FIELDS: FieldMeta[] = [
  { key: 'truncationLimit', label: '截断阈值（字节）', help: '工具输出超限即截断；调小到 3000-5000 省 token、压缩间隔变长，但会丢细节' },
  { key: 'contextWindow', label: '上下文窗口', help: '模型可用上下文长度；别超中转站实际限制，否则报错' },
  { key: 'maxContextWindow', label: '最大上下文窗口', help: '窗口上限声明，一般与上下文窗口一致' },
  { key: 'autoCompactTokenLimit', label: '自动压缩阈值', help: '用到这么多 token 就自动压缩会话；经验值 = 窗口的 85%（如 500000 → 425000）' },
]

export function countSet(p: ModelParams | null | undefined): number {
  if (!p) return 0
  return Object.values(p).filter(v => v !== undefined).length
}

/** 参数编辑器主体：预设 + 全部字段（下拉两列网格 + 数值两列网格） */
export function ModelParamsEditor({ value, onChange }: EditorProps) {
  const params = value ?? {}
  const tuned = countSet(value)

  const patch = (partial: ModelParams) => {
    const next: ModelParams = { ...params, ...partial }
    for (const k of Object.keys(next) as (keyof ModelParams)[]) {
      if (next[k] === undefined) delete next[k]
    }
    onChange(Object.keys(next).length === 0 ? null : next)
  }

  const selectValue = (key: keyof ModelParams): string => {
    const v = params[key]
    if (v === undefined) return NO_CHANGE
    return String(v)
  }

  const onSelect = (key: keyof ModelParams, raw: string, isBool: boolean) => {
    if (raw === NO_CHANGE) {
      patch({ [key]: undefined })
      return
    }
    if (isBool) {
      patch({ [key]: raw === 'true' } as ModelParams)
    } else {
      patch({ [key]: raw } as ModelParams)
    }
  }

  const onNumber = (key: keyof ModelParams, raw: string) => {
    if (raw.trim() === '') {
      patch({ [key]: undefined })
      return
    }
    if (!/^\d+$/.test(raw.trim())) return // 非数字输入直接忽略
    patch({ [key]: parseInt(raw.trim(), 10) } as ModelParams)
  }

  const applyPresetDeepSeek = () => onChange({
    toolMode: 'null',
    useResponsesLite: false,
    shellType: 'unified_exec',
    applyPatchToolType: 'freeform',
    truncationMode: 'bytes',
    truncationLimit: 10000,
    defaultReasoningLevel: 'max',
    supportsReasoningSummaries: false,
    supportsSearchTool: false,
    inputModalities: 'text,image',
  })

  const applyPresetGptFast = () => onChange({
    ...params,
    supportsReasoningSummaries: false,
    truncationMode: 'bytes',
    truncationLimit: 3000,
  })

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" variant="outline" size="sm" className="h-7 text-xs" onClick={applyPresetDeepSeek}>
          <Sparkles className="mr-1 h-3 w-3" /> DeepSeek 省 token
        </Button>
        <Button type="button" variant="outline" size="sm" className="h-7 text-xs" onClick={applyPresetGptFast}>
          <Sparkles className="mr-1 h-3 w-3" /> GPT 提速（关思考摘要）
        </Button>
        <Button type="button" variant="ghost" size="sm" className="h-7 text-xs" onClick={() => onChange(null)} disabled={tuned === 0}>
          <Eraser className="mr-1 h-3 w-3" /> 全部恢复默认
        </Button>
      </div>

      <div className="grid gap-x-4 gap-y-4 sm:grid-cols-2">
        {SELECT_FIELDS.map(f => (
          <div key={f.key} className="space-y-1.5">
            <Label className="text-xs">{f.label}</Label>
            <Select
              value={selectValue(f.key)}
              onValueChange={raw => onSelect(f.key, raw, f.options.every(o => o.value === 'true' || o.value === 'false'))}
            >
              <SelectTrigger className="h-8 text-xs"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={NO_CHANGE}>跟随默认</SelectItem>
                {f.options.map(o => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}
              </SelectContent>
            </Select>
            <p className="text-[11px] leading-relaxed text-muted-foreground">{f.help}</p>
          </div>
        ))}

        {NUMBER_FIELDS.map(f => (
          <div key={f.key} className="space-y-1.5">
            <Label className="text-xs">{f.label}</Label>
            <Input
              className="h-8 font-mono text-xs"
              inputMode="numeric"
              placeholder="跟随默认"
              value={(params[f.key] as number | undefined)?.toString() ?? ''}
              onChange={e => onNumber(f.key, e.target.value)}
            />
            <p className="text-[11px] leading-relaxed text-muted-foreground">{f.help}</p>
          </div>
        ))}
      </div>

      <p className="text-[11px] leading-relaxed text-muted-foreground">
        提示：上下文窗口类参数请按中转站实际限额填写，填大了会被上游拒绝。
      </p>
    </div>
  )
}

interface PanelProps extends EditorProps {
  /** 打开抽屉时直接展开面板（从「调优」按钮进入时） */
  forceOpen?: boolean
}

/** 抽屉内嵌的折叠面板（新建/编辑供应商时使用） */
export function ModelParamsPanel({ value, onChange, forceOpen }: PanelProps) {
  const [open, setOpen] = useState(() => !!forceOpen || countSet(value) > 0)
  const tuned = countSet(value)

  return (
    <div className="rounded-md border">
      <button
        type="button"
        className="flex w-full items-center gap-2 px-3 py-2.5 text-left"
        onClick={() => setOpen(o => !o)}
      >
        {open ? <ChevronDown className="h-4 w-4 text-muted-foreground" /> : <ChevronRight className="h-4 w-4 text-muted-foreground" />}
        <span className="text-sm font-medium">高级模型参数</span>
        {tuned > 0
          ? <span className="rounded-full bg-violet-500/15 px-2 py-0.5 text-[11px] text-violet-400">已调优 {tuned} 项</span>
          : <span className="text-[11px] text-muted-foreground">全部跟随默认</span>}
      </button>

      {open && (
        <div className="border-t px-3 py-3">
          <p className="mb-3 text-[11px] leading-relaxed text-muted-foreground">
            逐基模调优 Codex 模型目录；「跟随默认」= 不改动目录原值。保存后点「一键应用」写入 Codex 生效。
          </p>
          <ModelParamsEditor value={value} onChange={onChange} />
        </div>
      )}
    </div>
  )
}
