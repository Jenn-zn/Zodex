// HTTP 实现：对接 REST 后端（Docker 容器 或 桌面端内嵌 sidecar）
// 地址与令牌默认来自运行时配置，也可由调用方显式覆盖（桌面端 bootstrap 场景），代码内零硬编码

import type {
  ActivityLog, ApiClient, ApplyResult, BackupItem, Preset, Provider,
  ProviderInput, StatusInfo, TestResult,
} from '@/types/api'
import { runtimeConfig } from '@/config/runtime'

export interface HttpClientOptions {
  /** 覆盖后端地址，默认 runtimeConfig.apiBaseUrl */
  baseUrl?: string
  /** 访问令牌（后端 BASESWITCH_TOKEN），默认 runtimeConfig.apiToken */
  token?: string
}

export class HttpClient implements ApiClient {
  private readonly baseUrl: string
  private readonly token: string

  constructor(opts: HttpClientOptions = {}) {
    this.baseUrl = opts.baseUrl ?? runtimeConfig.apiBaseUrl
    this.token = opts.token ?? runtimeConfig.apiToken
  }

  private async req<T>(method: string, path: string, body?: unknown): Promise<T> {
    const ctrl = new AbortController()
    const timer = setTimeout(() => ctrl.abort(), runtimeConfig.requestTimeoutMs)
    try {
      const headers: Record<string, string> = {}
      if (body) headers['Content-Type'] = 'application/json'
      if (this.token) headers['Authorization'] = `Bearer ${this.token}`
      const res = await fetch(`${this.baseUrl}${path}`, {
        method,
        headers: Object.keys(headers).length ? headers : undefined,
        body: body ? JSON.stringify(body) : undefined,
        signal: ctrl.signal,
      })
      if (!res.ok) {
        const payload = await res.json().catch(() => null) as { error?: { code?: string; message?: string } } | null
        const err = new Error(payload?.error?.message ?? `请求失败（${res.status}）`) as Error & { code?: number }
        err.code = res.status
        throw err
      }
      if (res.status === 204) return undefined as T
      return await res.json() as T
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') {
        throw new Error('请求超时，服务器可能已处理该操作。请先刷新列表确认结果，再重试。')
      }
      throw error
    } finally {
      clearTimeout(timer)
    }
  }

  getStatus() { return this.req<StatusInfo>('GET', '/status') }
  listProviders() { return this.req<Provider[]>('GET', '/providers') }
  createProvider(input: ProviderInput) { return this.req<Provider>('POST', '/providers', input) }
  updateProvider(id: string, input: ProviderInput) { return this.req<Provider>('PUT', `/providers/${id}`, input) }
  deleteProvider(id: string) { return this.req<void>('DELETE', `/providers/${id}`) }
  setOnline(id: string, online: boolean) { return this.req<void>('POST', `/providers/${id}/online`, { online }) }
  getLaunchCommand(id: string) { return this.req<string>('GET', `/providers/${id}/launch-command`) }
  applyRouter() { return this.req<ApplyResult>('POST', '/router/apply') }
  testProvider(id: string) { return this.req<TestResult>('POST', `/providers/${id}/test`) }
  listModels(baseUrl: string, apiKey?: string, providerId?: string) {
    return this.req<string[]>('POST', '/models/lookup', { baseUrl, apiKey, providerId })
  }
  importLive(name: string) { return this.req<Provider>('POST', '/import-live', { name }) }
  listPresets() { return this.req<Preset[]>('GET', '/presets') }
  listBackups() { return this.req<BackupItem[]>('GET', '/backups') }
  restoreBackup(id: string) { return this.req<void>('POST', `/backups/${id}/restore`) }
  backupNow() { return this.req<BackupItem>('POST', '/backups') }
  listLogs() { return this.req<ActivityLog[]>('GET', '/activity-logs') }
}
