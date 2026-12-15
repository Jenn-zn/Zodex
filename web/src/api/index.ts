// API 入口：根据运行时配置选择实现
// mock = 原型演示 | http = Docker 后端 | tauri = 桌面端（壳内自动探测）
// 页面组件只 import 这里的 api，不关心底层是哪种实现

import { runtimeConfig } from '@/config/runtime'
import type { ApiClient } from '@/types/api'
import { MockClient } from './mock'
import { HttpClient } from './http'
import { TauriClient } from './tauri'

function createClient(): ApiClient {
  switch (runtimeConfig.apiMode) {
    case 'tauri': return new TauriClient()
    case 'http': return new HttpClient()
    case 'mock':
    default: return new MockClient()
  }
}

export const api: ApiClient = createClient()
export const apiMode = runtimeConfig.apiMode
