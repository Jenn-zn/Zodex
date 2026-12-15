// 领域类型定义 —— 与后端 REST API / Tauri IPC 的契约保持一致
// 产品模型：多个基模并行在线，无"默认"概念；Codex 指向本地聚合端点，
// 通过 codex --model <模型ID> 选用任意在线基模，Key 由聚合端点按基模自动匹配

/** 高级模型参数（对应 Codex 模型目录条目字段）。
 * 每个字段 undefined = 不改动目录原值；整体 null = 清空全部调优恢复默认 */
export interface ModelParams {
  /** 工具模式：'null'=标准工具调用 | 'code_mode_only'（GPT 系列，强但贵且慢） */
  toolMode?: string
  /** 精简响应协议：省 token 的轻量格式，兼容性差，建议关闭 */
  useResponsesLite?: boolean
  /** 命令执行方式：unified_exec 统一执行器 | shell_command 传统方式 */
  shellType?: string
  /** 补丁工具类型：'null'=关闭 | 'freeform' 自由文本补丁 */
  applyPatchToolType?: string
  /** 截断模式，目前固定 bytes */
  truncationMode?: string
  /** 截断阈值（字节）：工具输出超限即截断，调小（3-5k）省 token、压缩间隔变长 */
  truncationLimit?: number
  /** 上下文窗口：别超中转站实际限制，否则报错 */
  contextWindow?: number
  /** 最大上下文窗口，一般与上一项一致 */
  maxContextWindow?: number
  /** 自动压缩阈值：经验值 = 窗口的 85%（如 500000 → 425000） */
  autoCompactTokenLimit?: number
  /** 默认思考深度：low/medium/high/max，越深越慢越贵 */
  defaultReasoningLevel?: string
  /** 思考摘要：开了想得更多、步数更多、token 开销大、更慢 */
  supportsReasoningSummaries?: boolean
  /** 联网搜索工具声明：中转站不支持就保持关闭 */
  supportsSearchTool?: boolean
  /** 输入模态：'text' 纯文字 | 'text,image' 支持图片 */
  inputModalities?: string
}

export interface Provider {
  id: string
  name: string
  /** TOML 表名，slug，创建后不可改 */
  providerKey: string
  baseUrl: string
  modelId: string
  /** 脱敏 Key，如 sk-ab12····wxyz；真实 Key 永不出后端 */
  maskedKey: string
  remark: string
  wireApi: string
  /** 在线基模：加入聚合端点路由表，可被 codex --model 选用；多个可同时在线 */
  online: boolean
  latencyMs: number | null
  lastTestedAt: string | null
  createdAt: string
  /** 高级模型参数；null/缺省 = 全部跟随目录模板默认值 */
  params?: ModelParams | null
}

export interface ProviderInput {
  name: string
  providerKey: string
  baseUrl: string
  modelId: string
  /** 编辑时留空 = 不修改 */
  apiKey?: string
  remark?: string
  /** 高级模型参数；null = 清空全部调优 */
  params?: ModelParams | null
}

export type MountHealth = 'ok' | 'unmounted' | 'corrupted' | 'first-run'

export interface StatusInfo {
  health: MountHealth
  codexHomePath: string
  /** 本地聚合端点地址（由后端/配置给出，前端不硬编码） */
  routerEndpoint: string
  /** Codex 的 config.toml 是否已指向聚合端点 */
  routerApplied: boolean
  onlineCount: number
  /** live 配置不匹配任何档案 */
  unmanaged: boolean
}

export interface ApplyResult {
  ok: boolean
  backupId?: string
  durationMs: number
  error?: string
  hint?: string
  catalogError?: string
}

export interface TestResult {
  ok: boolean
  latencyMs?: number
  error?: string
}

export interface BackupItem {
  id: string
  createdAt: string
  reason: string
  providerName: string | null
  configSize: number
  authSize: number
  configPreview: string
  authPreview: string
}

/** 操作日志：上线/下线/应用端点/测速/恢复等 */
export interface ActivityLog {
  id: string
  createdAt: string
  action: 'online' | 'offline' | 'apply' | 'restore' | 'test' | 'create' | 'delete'
  providerName: string | null
  ok: boolean
  detail?: string
  error?: string
}

export interface Preset {
  id: string
  name: string
  group: string
  providerKey: string
  baseUrl: string
  modelId: string
  remark: string
}

export interface ApiClient {
  getStatus(): Promise<StatusInfo>
  listProviders(): Promise<Provider[]>
  createProvider(input: ProviderInput): Promise<Provider>
  updateProvider(id: string, input: ProviderInput): Promise<Provider>
  /** 在线中的供应商需先下线才允许删除 */
  deleteProvider(id: string): Promise<void>
  /** 上线/下线：加入或移出聚合端点路由表 */
  setOnline(id: string, online: boolean): Promise<void>
  /** 该基模的启动命令（经聚合端点，如 codex --model kimi-k2.5） */
  getLaunchCommand(id: string): Promise<string>
  /** 一键把 Codex 的 config.toml 指向聚合端点（自动备份） */
  applyRouter(): Promise<ApplyResult>
  testProvider(id: string): Promise<TestResult>
  /** 从目标 baseUrl 拉取可用模型列表（表单"拉取列表"按钮）；多数网关需鉴权，
   *  优先用表单里填的 apiKey，编辑场景可传 providerId 让后端用已存 Key */
  listModels(baseUrl: string, apiKey?: string, providerId?: string): Promise<string[]>
  importLive(name: string): Promise<Provider>
  listPresets(): Promise<Preset[]>
  listBackups(): Promise<BackupItem[]>
  restoreBackup(id: string): Promise<void>
  backupNow(): Promise<BackupItem>
  listLogs(): Promise<ActivityLog[]>
}
