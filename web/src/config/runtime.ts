// 运行时配置层 —— 全项目唯一读取配置的地方，杜绝硬编码
// 优先级：默认值 < 构建期环境变量(VITE_*) < 桌面端探测 < 运行时注入(window.__BASESWITCH_CONFIG__)
// 桌面端(Tauri)启动时可注入 window.__BASESWITCH_CONFIG__ 覆盖任意项；Web 模式用 .env 文件

export type ApiMode = 'mock' | 'http' | 'tauri'

export interface RuntimeConfig {
  appName: string
  appVersion: string
  /** mock=内置模拟数据(原型) | http=REST 后端(Docker) | tauri=桌面端(sidecar HTTP) */
  apiMode: ApiMode
  /** http 模式下的后端地址，如 http://127.0.0.1:8420/api */
  apiBaseUrl: string
  /** http 模式下的访问令牌（对应后端 BASESWITCH_TOKEN），空 = 不带鉴权头 */
  apiToken: string
  /** 顶部状态轮询间隔(毫秒)，0 = 关闭轮询 */
  statusPollMs: number
  /** 请求超时(毫秒) */
  requestTimeoutMs: number
  /** 本地聚合端点地址（http 模式下由后端实际值覆盖展示） */
  routerEndpoint: string
  /** 界面展示的 Codex 配置目录（仅展示用，真实路径由后端/桌面端解析） */
  codexHomeDisplay: string
}

declare global {
  interface Window {
    __BASESWITCH_CONFIG__?: Partial<RuntimeConfig>
    __TAURI__?: unknown
  }
}

const defaults: RuntimeConfig = {
  appName: 'Zodex',
  appVersion: '0.3.13',
  apiMode: 'mock',
  apiBaseUrl: 'http://127.0.0.1:8420/api',
  apiToken: '',
  statusPollMs: 15000,
  requestTimeoutMs: 30000,
  routerEndpoint: 'http://127.0.0.1:8421/v1',
  codexHomeDisplay: '~/.codex',
}

function fromBuildEnv(): Partial<RuntimeConfig> {
  const env = import.meta.env
  const out: Partial<RuntimeConfig> = {}
  if (env.VITE_APP_NAME) out.appName = String(env.VITE_APP_NAME)
  if (env.VITE_APP_VERSION) out.appVersion = String(env.VITE_APP_VERSION)
  if (env.VITE_API_MODE) out.apiMode = env.VITE_API_MODE as ApiMode
  if (env.VITE_API_BASE_URL) out.apiBaseUrl = String(env.VITE_API_BASE_URL)
  if (env.VITE_API_TOKEN) out.apiToken = String(env.VITE_API_TOKEN)
  if (env.VITE_STATUS_POLL_MS !== undefined && env.VITE_STATUS_POLL_MS !== '')
    out.statusPollMs = Number(env.VITE_STATUS_POLL_MS)
  if (env.VITE_REQUEST_TIMEOUT_MS !== undefined && env.VITE_REQUEST_TIMEOUT_MS !== '')
    out.requestTimeoutMs = Number(env.VITE_REQUEST_TIMEOUT_MS)
  if (env.VITE_ROUTER_ENDPOINT) out.routerEndpoint = String(env.VITE_ROUTER_ENDPOINT)
  if (env.VITE_CODEX_HOME_DISPLAY) out.codexHomeDisplay = String(env.VITE_CODEX_HOME_DISPLAY)
  return out
}

function fromDesktopDetect(): Partial<RuntimeConfig> {
  // 运行在 Tauri 壳内时走 tauri 模式：壳内拉起内嵌后端（sidecar），
  // 前端通过 get_bootstrap 拿到 apiBase + 随机令牌后走 HTTP（见 api/tauri.ts）
  if (typeof window !== 'undefined' && window.__TAURI__) {
    return { apiMode: 'tauri' }
  }
  return {}
}

function fromRuntimeInject(): Partial<RuntimeConfig> {
  if (typeof window !== 'undefined') return window.__BASESWITCH_CONFIG__ ?? {}
  return {}
}

export const runtimeConfig: RuntimeConfig = {
  ...defaults,
  ...fromBuildEnv(),
  ...fromDesktopDetect(),
  ...fromRuntimeInject(),
}
