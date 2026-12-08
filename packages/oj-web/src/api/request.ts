import axios, { type AxiosError } from 'axios'

export type BackendName = 'go' | 'spring' | 'fastapi'

interface RuntimeConfig {
  apiBase: string
  backend: BackendName
  wsPath: string
}

declare global {
  interface Window {
    __OJ_CONFIG__?: Partial<RuntimeConfig>
  }
}

const defaults: RuntimeConfig = {
  apiBase: '/api/v1',
  backend: 'go',
  wsPath: '/api/v1/ws',
}

export const runtime: RuntimeConfig = { ...defaults, ...window.__OJ_CONFIG__ }

// 访问令牌只放内存；刷新令牌与刷新流程在 M5 按设计补齐，不使用 Cookie。
let accessToken: string | null = null

export function setAccessToken(token: string | null): void {
  accessToken = token
}

const http = axios.create({
  baseURL: runtime.apiBase,
  timeout: 15_000,
  headers: { 'Content-Type': 'application/json' },
})

http.interceptors.request.use((config) => {
  if (accessToken) {
    config.headers.Authorization = `Bearer ${accessToken}`
  }
  // 生产不附加，由网关固定 BACKEND_TARGET；仅开发/测试用于切换对照后端。
  if (import.meta.env.DEV) {
    config.headers['X-OJ-Backend'] = runtime.backend
  }
  return config
})

http.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => Promise.reject(error),
)

export default http
