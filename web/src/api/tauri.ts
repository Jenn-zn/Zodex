// Tauri 桌面端实现：壳内拉起内嵌 Go 后端（sidecar），前端用 HTTP + 本次启动随机令牌直连
// 与 Docker 部署共用同一套 REST 契约，IPC 只用于一次 get_bootstrap 握手
// IPC 通道走 window.__TAURI__ 全局（tauri.conf.json 开启 withGlobalTauri），
// 不依赖 @tauri-apps/api npm 包——裸包名在打包后的 webview 里无法解析

import type { ApiClient } from '@/types/api'
import { HttpClient } from './http'

type InvokeFn = <T>(cmd: string, args?: Record<string, unknown>) => Promise<T>

interface TauriGlobal {
  core?: { invoke?: InvokeFn }
}

interface Bootstrap {
  apiBase: string
  routerEndpoint: string
  token: string
  codexHome: string
  dataDir: string
}

let clientPromise: Promise<HttpClient> | null = null

function getInvoke(): Promise<InvokeFn> {
  const invoke = (window.__TAURI__ as TauriGlobal | undefined)?.core?.invoke
  if (!invoke) {
    return Promise.reject(
      new Error('桌面端运行环境不可用：请通过 Tauri 打包启动，或改用 VITE_API_MODE=http 对接容器后端'),
    )
  }
  return Promise.resolve(invoke)
}

function getClient(): Promise<HttpClient> {
  if (!clientPromise) {
    clientPromise = getInvoke()
      .then((invoke) => invoke<Bootstrap>('get_bootstrap'))
      .then((b) => new HttpClient({ baseUrl: b.apiBase, token: b.token }))
    // 握手失败（后端启动超时等）时允许下一次调用重试
    clientPromise.catch(() => { clientPromise = null })
  }
  return clientPromise
}

function call<T>(fn: (c: HttpClient) => Promise<T>): Promise<T> {
  return getClient().then(fn)
}

export class TauriClient implements ApiClient {
  getStatus() { return call((c) => c.getStatus()) }
  listProviders() { return call((c) => c.listProviders()) }
  createProvider(input: Parameters<ApiClient['createProvider']>[0]) { return call((c) => c.createProvider(input)) }
  updateProvider(id: string, input: Parameters<ApiClient['updateProvider']>[1]) { return call((c) => c.updateProvider(id, input)) }
  deleteProvider(id: string) { return call((c) => c.deleteProvider(id)) }
  setOnline(id: string, online: boolean) { return call((c) => c.setOnline(id, online)) }
  getLaunchCommand(id: string) { return call((c) => c.getLaunchCommand(id)) }
  applyRouter() { return call((c) => c.applyRouter()) }
  testProvider(id: string) { return call((c) => c.testProvider(id)) }
  listModels(baseUrl: string, apiKey?: string, providerId?: string) { return call((c) => c.listModels(baseUrl, apiKey, providerId)) }
  importLive(name: string) { return call((c) => c.importLive(name)) }
  listPresets() { return call((c) => c.listPresets()) }
  listBackups() { return call((c) => c.listBackups()) }
  restoreBackup(id: string) { return call((c) => c.restoreBackup(id)) }
  backupNow() { return call((c) => c.backupNow()) }
  listLogs() { return call((c) => c.listLogs()) }
}
