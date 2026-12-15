// Mock 实现：原型阶段的数据源，接口与真实后端完全一致
// 模型：多基模并行在线 + 本地聚合端点路由

import type {
  ActivityLog, ApiClient, ApplyResult, BackupItem, Preset, Provider,
  ProviderInput, StatusInfo, TestResult,
} from '@/types/api'
import { runtimeConfig } from '@/config/runtime'

const delay = (ms: number) => new Promise(r => setTimeout(r, ms))
const nid = () => Math.random().toString(36).slice(2, 10)
const now = () => new Date().toISOString()

export function maskKey(key: string): string {
  if (key.length <= 8) return key.slice(0, 2) + '····'
  return `${key.slice(0, 6)}····${key.slice(-4)}`
}

interface MockProvider extends Provider { apiKey: string }

const seedProviders: MockProvider[] = [
  {
    id: 'p-deepseek', name: 'DeepSeek', providerKey: 'deepseek',
    baseUrl: 'https://api.deepseek.com/v1', modelId: 'deepseek-v4-pro',
    apiKey: 'demo-ab12cd34ef56gh78ij90', maskedKey: maskKey('demo-ab12cd34ef56gh78ij90'),
    remark: '主力编码模型，走官方开放平台', wireApi: 'responses',
    online: true, latencyMs: 182, lastTestedAt: new Date(Date.now() - 2 * 60_000).toISOString(),
    createdAt: new Date(Date.now() - 30 * 86400_000).toISOString(),
  },
  {
    id: 'p-kimi', name: 'Kimi', providerKey: 'kimi',
    baseUrl: 'https://api.moonshot.cn/v1', modelId: 'kimi-k2.5',
    apiKey: 'demo-cd34ef56gh78ij90kl12', maskedKey: maskKey('demo-cd34ef56gh78ij90kl12'),
    remark: '长上下文任务用', wireApi: 'responses',
    online: true, latencyMs: null, lastTestedAt: null,
    createdAt: new Date(Date.now() - 20 * 86400_000).toISOString(),
  },
  {
    id: 'p-glm', name: 'GLM', providerKey: 'glm',
    baseUrl: 'https://open.bigmodel.cn/api/paas/v4', modelId: 'glm-5.3',
    apiKey: 'demo-ef56gh78ij90kl12mn34', maskedKey: maskKey('demo-ef56gh78ij90kl12mn34'),
    remark: '', wireApi: 'responses',
    online: false, latencyMs: 1240, lastTestedAt: new Date(Date.now() - 3600_000).toISOString(),
    createdAt: new Date(Date.now() - 15 * 86400_000).toISOString(),
  },
  {
    id: 'p-openai', name: 'OpenAI 官方', providerKey: 'openai-official',
    baseUrl: 'https://api.openai.com/v1', modelId: 'demo-gpt-model',
    apiKey: 'demo-gh78ij90kl12mn34op56', maskedKey: maskKey('demo-gh78ij90kl12mn34op56'),
    remark: '官方直连，需要代理', wireApi: 'responses',
    online: false, latencyMs: null, lastTestedAt: null,
    createdAt: new Date(Date.now() - 10 * 86400_000).toISOString(),
  },
]

const seedPresets: Preset[] = [
  { id: 'ps-openai', name: 'OpenAI 官方', group: '官方', providerKey: 'openai-official', baseUrl: 'https://api.openai.com/v1', modelId: 'demo-gpt-model', remark: '官方 API Key 接入' },
  { id: 'ps-deepseek', name: 'DeepSeek', group: '国内厂商', providerKey: 'deepseek', baseUrl: 'https://api.deepseek.com/v1', modelId: 'deepseek-v4-pro', remark: '深度求索官方平台' },
  { id: 'ps-kimi', name: 'Kimi', group: '国内厂商', providerKey: 'kimi', baseUrl: 'https://api.moonshot.cn/v1', modelId: 'kimi-k2.5', remark: '月之暗面开放平台' },
  { id: 'ps-glm', name: 'GLM 智谱', group: '国内厂商', providerKey: 'glm', baseUrl: 'https://open.bigmodel.cn/api/paas/v4', modelId: 'glm-5.3', remark: '智谱开放平台' },
  { id: 'ps-custom', name: '自定义中转站', group: '中转站', providerKey: 'custom', baseUrl: '', modelId: '', remark: '手动填写网关地址与模型' },
]

function configTomlOf(routerEndpoint: string): string {
  return [
    `model_provider = "baseswitch-router"`,
    `model = "deepseek-v4-pro"`,
    `cli_auth_credentials_store = "file"`,
    `preferred_auth_method = "apikey"`,
    ``,
    `approval_policy = "on-request"`,
    `sandbox_mode = "workspace-write"`,
    ``,
    `[model_providers.baseswitch-router]`,
    `name = "BaseSwitch Router"`,
    `base_url = "${routerEndpoint}"`,
    `wire_api = "responses"`,
    `requires_openai_auth = true`,
    ``,
  ].join('\n')
}

export class MockClient implements ApiClient {
  private providers: MockProvider[] = structuredClone(seedProviders)
  private backups: BackupItem[] = []
  private logs: ActivityLog[] = []
  private applied = false
  private seq = 0

  constructor() {
    this.logs = [
      { id: nid(), createdAt: new Date(Date.now() - 30 * 60_000).toISOString(), action: 'online', providerName: 'Kimi', ok: true, detail: '加入聚合路由表' },
      { id: nid(), createdAt: new Date(Date.now() - 95 * 60_000).toISOString(), action: 'test', providerName: 'GLM', ok: false, error: '401 Unauthorized：API Key 无效或已过期' },
      { id: nid(), createdAt: new Date(Date.now() - 200 * 60_000).toISOString(), action: 'online', providerName: 'DeepSeek', ok: true, detail: '加入聚合路由表' },
    ]
    this.backups = [this.makeBackup('手动备份', new Date(Date.now() - 96 * 60_000).toISOString())]
  }

  private makeBackup(reason: string, at = now()): BackupItem {
    const config = configTomlOf(runtimeConfig.routerEndpoint)
    const auth = JSON.stringify({ auth_mode: 'apikey', OPENAI_API_KEY: 'bs-router····oken' }, null, 2)
    return {
      id: `bk-${Date.now()}-${this.seq++}`, createdAt: at, reason,
      providerName: null,
      configSize: new TextEncoder().encode(config).length,
      authSize: new TextEncoder().encode(auth).length,
      configPreview: config, authPreview: auth,
    }
  }

  private log(action: ActivityLog['action'], providerName: string | null, ok: boolean, extra?: Partial<ActivityLog>) {
    this.logs.unshift({ id: nid(), createdAt: now(), action, providerName, ok, ...extra })
  }

  async getStatus(): Promise<StatusInfo> {
    await delay(120)
    return {
      health: 'ok',
      codexHomePath: runtimeConfig.codexHomeDisplay,
      routerEndpoint: runtimeConfig.routerEndpoint,
      routerApplied: this.applied,
      onlineCount: this.providers.filter(p => p.online).length,
      unmanaged: false,
    }
  }

  async listProviders(): Promise<Provider[]> {
    await delay(80)
    return this.providers.map(({ apiKey: _apiKey, ...p }) => p)
  }

  async createProvider(input: ProviderInput): Promise<Provider> {
    await delay(150)
    if (this.providers.some(p => p.providerKey === input.providerKey))
      throw new Error('表名已存在，请更换 providerKey')
    const key = input.apiKey ?? ''
    const p: MockProvider = {
      id: 'p-' + nid(), name: input.name, providerKey: input.providerKey,
      baseUrl: input.baseUrl, modelId: input.modelId,
      apiKey: key, maskedKey: maskKey(key),
      remark: input.remark ?? '', wireApi: 'responses',
      online: false, latencyMs: null, lastTestedAt: null, createdAt: now(),
    }
    this.providers.push(p)
    this.log('create', p.name, true)
    const { apiKey: _apiKey, ...pub } = p
    return pub
  }

  async updateProvider(id: string, input: ProviderInput): Promise<Provider> {
    await delay(150)
    const p = this.providers.find(x => x.id === id)
    if (!p) throw new Error('供应商不存在')
    p.name = input.name; p.baseUrl = input.baseUrl; p.modelId = input.modelId
    p.remark = input.remark ?? ''
    if (input.apiKey) { p.apiKey = input.apiKey; p.maskedKey = maskKey(input.apiKey) }
    const { apiKey: _apiKey, ...pub } = p
    return pub
  }

  async deleteProvider(id: string): Promise<void> {
    await delay(150)
    const p = this.providers.find(x => x.id === id)
    if (!p) throw new Error('供应商不存在')
    if (p.online) { const e = new Error('该基模在线中，请先下线再删除') as Error & { code?: number }; e.code = 409; throw e }
    this.providers = this.providers.filter(x => x.id !== id)
    this.log('delete', p.name, true)
  }

  async setOnline(id: string, online: boolean): Promise<void> {
    await delay(250)
    const p = this.providers.find(x => x.id === id)
    if (!p) throw new Error('供应商不存在')
    p.online = online
    this.log(online ? 'online' : 'offline', p.name, true, { detail: online ? '加入聚合路由表' : '移出聚合路由表' })
  }

  async getLaunchCommand(id: string): Promise<string> {
    await delay(60)
    const p = this.providers.find(x => x.id === id)
    if (!p) throw new Error('供应商不存在')
    return `codex --model ${p.modelId}`
  }

  async applyRouter(): Promise<ApplyResult> {
    const t0 = Date.now()
    await delay(400)
    this.backups.unshift(this.makeBackup('应用聚合端点前备份'))
    await delay(400)
    this.applied = true
    const durationMs = Date.now() - t0
    this.log('apply', null, true, { detail: `Codex 已指向聚合端点 ${runtimeConfig.routerEndpoint}` })
    return { ok: true, backupId: this.backups[0].id, durationMs }
  }

  async testProvider(id: string): Promise<TestResult> {
    await delay(500 + Math.random() * 900)
    const p = this.providers.find(x => x.id === id)
    if (!p) throw new Error('供应商不存在')
    const failRate = p.providerKey === 'openai-official' ? 0.5 : 0.08
    if (Math.random() < failRate) {
      const error = p.providerKey === 'openai-official' ? '连接超时（5000ms），请检查网络/代理' : '401 Unauthorized：API Key 无效或已过期'
      this.log('test', p.name, false, { error })
      return { ok: false, error }
    }
    const latencyMs = Math.round(80 + Math.random() * 1100)
    p.latencyMs = latencyMs; p.lastTestedAt = now()
    this.log('test', p.name, true, { detail: `${latencyMs}ms` })
    return { ok: true, latencyMs }
  }

  async listModels(baseUrl: string, _apiKey?: string, _providerId?: string): Promise<string[]> {
    await delay(600)
    if (!/^https?:\/\//.test(baseUrl)) throw new Error('Base URL 格式不正确')
    return ['demo-gpt-model', 'deepseek-v4-pro', 'deepseek-v4-flash', 'kimi-k2.5', 'glm-5.3']
  }

  async importLive(name: string): Promise<Provider> {
    await delay(200)
    return this.createProvider({
      name, providerKey: 'imported-' + nid().slice(0, 4),
      baseUrl: 'https://api.example.com/v1', modelId: 'unknown-model',
      apiKey: 'demo-imported' + nid(), remark: '从 live 配置导入',
    })
  }

  async listPresets(): Promise<Preset[]> { await delay(60); return seedPresets }

  async listBackups(): Promise<BackupItem[]> { await delay(80); return this.backups }

  async restoreBackup(id: string): Promise<void> {
    await delay(400)
    const bk = this.backups.find(b => b.id === id)
    if (!bk) throw new Error('备份不存在')
    this.backups.unshift(this.makeBackup('恢复前自动备份'))
    this.log('restore', null, true, { detail: `恢复到 ${bk.createdAt} 的配置` })
  }

  async backupNow(): Promise<BackupItem> {
    await delay(300)
    const bk = this.makeBackup('手动备份')
    this.backups.unshift(bk)
    return bk
  }

  async listLogs(): Promise<ActivityLog[]> { await delay(80); return this.logs }
}
