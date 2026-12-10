import axios, { AxiosError, type AxiosRequestConfig, type InternalAxiosRequestConfig } from 'axios'
import { ElMessage } from 'element-plus'
import type { ApiEnvelope, ApiErrorBody, AuthTokens } from '@/types/api'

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

declare module 'axios' {
  export interface AxiosRequestConfig {
    /** 只抛错、不弹全局提示，供轮询等后台请求使用。 */
    silentError?: boolean
  }
}

interface RetryableConfig extends InternalAxiosRequestConfig {
  _retried?: boolean
  silentError?: boolean
}

const defaults: RuntimeConfig = {
  apiBase: '/api/v1',
  backend: 'go',
  wsPath: '/api/v1/ws',
}

export const runtime: RuntimeConfig = { ...defaults, ...(window.__OJ_CONFIG__ ?? {}) }

const REFRESH_STORAGE_KEY = 'oj.refreshToken'
const BACKEND_STORAGE_KEY = 'oj.backend'

// 访问令牌只放内存；刷新令牌放 sessionStorage；不使用 Cookie。
let accessToken: string | null = null
let refreshToken: string | null = sessionStorage.getItem(REFRESH_STORAGE_KEY)

export function getAccessToken(): string | null {
  return accessToken
}

export function hasRefreshToken(): boolean {
  return Boolean(refreshToken)
}

export function setTokens(tokens: Pick<AuthTokens, 'accessToken' | 'refreshToken'>): void {
  accessToken = tokens.accessToken
  refreshToken = tokens.refreshToken
  sessionStorage.setItem(REFRESH_STORAGE_KEY, tokens.refreshToken)
}

export function clearTokens(): void {
  accessToken = null
  refreshToken = null
  sessionStorage.removeItem(REFRESH_STORAGE_KEY)
}

/** 开发/测试通过请求头切换对照后端；生产由网关固定，前端不附加。 */
export function currentBackend(): BackendName {
  if (import.meta.env.DEV) {
    const stored = localStorage.getItem(BACKEND_STORAGE_KEY)
    if (stored === 'go' || stored === 'spring' || stored === 'fastapi') {
      return stored
    }
  }
  return runtime.backend
}

export function switchBackend(name: BackendName): void {
  localStorage.setItem(BACKEND_STORAGE_KEY, name)
}

export class ApiError extends Error {
  readonly code: number
  readonly status: number
  readonly traceId: string | null
  readonly data: ApiErrorBody | null

  constructor(code: number, message: string, status: number, data?: ApiErrorBody | null, traceId?: string | null) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
    this.data = data ?? null
    this.traceId = traceId ?? null
  }

  get retryAfterMs(): number | undefined {
    return this.data?.retryAfterMs
  }

  get missingFields(): string[] | undefined {
    return this.data?.missingFields
  }

  get currentVersion(): number | undefined {
    return this.data?.currentVersion
  }
}

let unauthorizedHandler: (() => void) | null = null

/** 由应用入口注入：清理登录态并跳转登录页。 */
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler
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
  if (import.meta.env.DEV) {
    config.headers['X-OJ-Backend'] = currentBackend()
  }
  return config
})

let refreshPromise: Promise<boolean> | null = null

async function refreshSession(): Promise<boolean> {
  if (!refreshToken) return false
  if (!refreshPromise) {
    refreshPromise = (async () => {
      try {
        const response = await axios.post<ApiEnvelope<AuthTokens>>(
          `${runtime.apiBase}/auth/refresh`,
          { refreshToken },
          { timeout: 15_000, headers: { 'Content-Type': 'application/json' } },
        )
        const envelope = response.data
        if (!envelope || envelope.code !== 0 || !envelope.data?.accessToken) {
          return false
        }
        setTokens(envelope.data)
        return true
      } catch {
        return false
      } finally {
        refreshPromise = null
      }
    })()
  }
  return refreshPromise
}

function notify(error: ApiError, silent?: boolean): void {
  if (!silent) {
    ElMessage.error(error.message)
  }
}

function fallbackMessage(status: number, error: AxiosError): string {
  if (!error.response) {
    return status === 0 ? '网络异常，请检查网关是否可用' : '请求失败，请稍后重试'
  }
  switch (status) {
    case 400:
      return '参数缺失或格式错误'
    case 401:
      return '未登录或令牌过期'
    case 403:
      return '没有操作权限'
    case 404:
      return '资源不存在'
    case 409:
      return '当前状态不允许该操作'
    case 429:
      return '请求过于频繁'
    case 503:
      return '判题服务暂不可用'
    default:
      return '服务内部错误'
  }
}

http.interceptors.response.use(
  (response) => {
    const envelope = response.data as ApiEnvelope<unknown> | undefined
    if (envelope && typeof envelope.code === 'number' && envelope.code !== 0) {
      const error = new ApiError(envelope.code, envelope.message, response.status, null, envelope.traceId)
      notify(error, (response.config as RetryableConfig).silentError)
      return Promise.reject(error)
    }
    return response
  },
  async (error: AxiosError<ApiEnvelope<ApiErrorBody>>) => {
    const config = error.config as RetryableConfig | undefined
    const status = error.response?.status ?? 0
    const envelope = error.response?.data
    const code = envelope?.code ?? 90001

    // 401：仅 20001/20002 尝试用刷新令牌换一次访问令牌并重放原请求。
    if (status === 401 && code !== 20003 && config && !config._retried && hasRefreshToken()) {
      const refreshed = await refreshSession()
      if (refreshed && accessToken) {
        config._retried = true
        config.headers.Authorization = `Bearer ${accessToken}`
        return http.request(config)
      }
      clearTokens()
      unauthorizedHandler?.()
    }

    const apiError = new ApiError(
      code,
      envelope?.message || fallbackMessage(status, error),
      status,
      envelope?.data ?? null,
      envelope?.traceId ?? null,
    )
    notify(apiError, config?.silentError)
    return Promise.reject(apiError)
  },
)

/** 页面只通过 api/ 下的函数访问后端，统一在这里取 data 字段。 */
export async function request<T>(config: AxiosRequestConfig): Promise<T> {
  const response = await http.request<ApiEnvelope<T>>(config)
  return response.data.data
}
