import { request, runtime, ApiError } from './request'
import { getSubmission } from './submission'
import type { SubmissionDetail, SubmissionStatus, Ticket } from '@/types/api'

const TERMINAL_STATUSES: ReadonlySet<SubmissionStatus> = new Set<SubmissionStatus>([
  'ACCEPTED',
  'WRONG_ANSWER',
  'TIME_LIMIT_EXCEEDED',
  'MEMORY_LIMIT_EXCEEDED',
  'RUNTIME_ERROR',
  'COMPILE_ERROR',
])

const POLL_FAST_MS = 3_000
const POLL_SLOW_MS = 10_000
const POLL_SWITCH_MS = 10_000
const POLL_TIMEOUT_MS = 5 * 60_000
const MAX_RECONNECT = 3

export interface SubmissionUpdate {
  publicId: string
  status: SubmissionStatus
  judgeTimeMs?: number | null
  judgeMemoryKb?: number | null
  /** 轮询兜底时携带完整详情；WS 推送只有终态摘要。 */
  detail?: SubmissionDetail
}

type SubmissionHandler = (update: SubmissionUpdate) => void

function isTerminal(status: SubmissionStatus): boolean {
  return TERMINAL_STATUSES.has(status)
}

function buildWsUrl(ticket: string): string {
  const url = new URL(runtime.wsPath, window.location.origin)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  url.searchParams.set('ticket', ticket)
  return url.toString()
}

function fetchTicket(): Promise<string> {
  return request<Ticket>({ url: '/ws/ticket', method: 'post', silentError: true }).then((data) => data.ticket)
}

/**
 * 应用级 WebSocket 单例。
 * 多标签页各自独立；按 publicId 订阅；断线重连三次仍失败切 3 秒轮询，
 * 10 秒后放慢到 10 秒，终态或 5 分钟超时停止。
 */
class SubmissionRealtime {
  private socket: WebSocket | null = null
  private connecting = false
  private retries = 0
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private pollTimer: ReturnType<typeof setTimeout> | null = null
  private polling = false
  private pollStartedAt = 0
  private pollGeneration = 0
  private readonly handlers = new Map<string, Set<SubmissionHandler>>()
  private readonly finished = new Set<string>()

  subscribe(publicId: string, handler: SubmissionHandler): () => void {
    if (this.finished.has(publicId)) {
      return () => undefined
    }
    let set = this.handlers.get(publicId)
    if (!set) {
      set = new Set()
      this.handlers.set(publicId, set)
    }
    set.add(handler)

    if (this.polling) {
      this.ensurePollLoop()
    } else if (this.socket?.readyState === WebSocket.OPEN) {
      this.sendSubscribe([publicId])
    } else {
      this.ensureConnection()
    }

    return () => this.removeHandler(publicId, handler)
  }

  private removeHandler(publicId: string, handler: SubmissionHandler): void {
    const set = this.handlers.get(publicId)
    if (!set) return
    set.delete(handler)
    if (set.size === 0) {
      this.handlers.delete(publicId)
    }
    if (this.handlers.size === 0) {
      this.shutdown()
    }
  }

  private activeIds(): string[] {
    return [...this.handlers.keys()]
  }

  private ensureConnection(): void {
    if (this.handlers.size === 0 || this.connecting || this.polling) return
    if (this.socket?.readyState === WebSocket.OPEN) {
      this.sendSubscribe(this.activeIds())
      return
    }
    void this.connect()
  }

  private async connect(): Promise<void> {
    if (this.connecting) return
    this.connecting = true
    try {
      const ticket = await fetchTicket()
      if (this.handlers.size === 0) {
        this.connecting = false
        return
      }
      const socket = new WebSocket(buildWsUrl(ticket))
      this.socket = socket
      socket.onopen = () => {
        this.connecting = false
        this.retries = 0
        this.sendSubscribe(this.activeIds())
      }
      socket.onmessage = (event) => this.handleMessage(event)
      socket.onerror = () => {
        // 关闭事件统一处理重连与轮询切换。
      }
      socket.onclose = () => {
        this.connecting = false
        if (this.socket === socket) {
          this.socket = null
        }
        this.handleDisconnect()
      }
    } catch {
      this.connecting = false
      this.handleDisconnect()
    }
  }

  private handleDisconnect(): void {
    if (this.handlers.size === 0 || this.polling) return
    if (this.retries >= MAX_RECONNECT) {
      this.startPolling()
      return
    }
    this.retries += 1
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null
      if (this.handlers.size === 0) return
      void this.connect()
    }, this.retries * 1_000)
  }

  private sendSubscribe(publicIds: string[]): void {
    if (publicIds.length === 0 || this.socket?.readyState !== WebSocket.OPEN) return
    this.socket.send(JSON.stringify({ type: 'subscribe', publicIds }))
  }

  private handleMessage(event: MessageEvent): void {
    let message: {
      type?: string
      publicId?: string
      status?: SubmissionStatus
      judgeTimeMs?: number
      judgeMemoryKb?: number
    }
    try {
      message = JSON.parse(String(event.data))
    } catch {
      return
    }
    if (message.type === 'ping') {
      this.socket?.send(JSON.stringify({ type: 'pong' }))
      return
    }
    if (message.type !== 'result' || !message.publicId || !message.status) {
      return
    }
    const publicId = message.publicId
    const update: SubmissionUpdate = {
      publicId,
      status: message.status,
      judgeTimeMs: message.judgeTimeMs ?? null,
      judgeMemoryKb: message.judgeMemoryKb ?? null,
    }
    this.emit(update)
    if (isTerminal(message.status)) {
      this.finish(publicId)
    }
  }

  private emit(update: SubmissionUpdate): void {
    const set = this.handlers.get(update.publicId)
    if (!set) return
    for (const handler of [...set]) {
      handler(update)
    }
  }

  private finish(publicId: string): void {
    this.finished.add(publicId)
    this.handlers.delete(publicId)
    if (this.handlers.size === 0) {
      this.shutdown()
    }
  }

  private startPolling(): void {
    if (this.polling || this.handlers.size === 0) return
    this.clearReconnectTimer()
    if (this.socket) {
      const socket = this.socket
      this.socket = null
      socket.onclose = null
      socket.close()
    }
    this.polling = true
    this.pollStartedAt = Date.now()
    this.pollGeneration += 1
    this.ensurePollLoop()
  }

  private ensurePollLoop(): void {
    if (!this.polling || this.pollTimer) return
    const generation = this.pollGeneration
    const elapsed = Date.now() - this.pollStartedAt
    const delay = elapsed < POLL_SWITCH_MS ? POLL_FAST_MS : POLL_SLOW_MS
    this.pollTimer = setTimeout(() => {
      this.pollTimer = null
      void this.pollOnce(generation)
    }, delay)
  }

  private async pollOnce(generation: number): Promise<void> {
    if (!this.polling || generation !== this.pollGeneration) return
    const ids = this.activeIds()
    if (ids.length === 0) return

    if (Date.now() - this.pollStartedAt > POLL_TIMEOUT_MS) {
      this.stopPolling()
      return
    }

    const results = await Promise.allSettled(ids.map((id) => getSubmission(id, { silentError: true })))
    results.forEach((result, index) => {
      const publicId = ids[index]
      if (result.status === 'fulfilled') {
        const detail = result.value
        this.emit({
          publicId,
          status: detail.status,
          judgeTimeMs: detail.judgeTimeMs ?? null,
          judgeMemoryKb: detail.judgeMemoryKb ?? null,
          detail,
        })
        if (isTerminal(detail.status)) {
          this.finish(publicId)
        }
        return
      }
      // 资源不可见或账号失权时停止该条轮询，其余错误等下个周期继续。
      const error = result.reason
      if (error instanceof ApiError && (error.code === 30001 || error.status === 401 || error.status === 403)) {
        this.finish(publicId)
      }
    })

    if (this.handlers.size === 0) {
      this.stopPolling()
      return
    }
    this.ensurePollLoop()
  }

  private stopPolling(): void {
    this.polling = false
    this.pollGeneration += 1
    if (this.pollTimer) {
      clearTimeout(this.pollTimer)
      this.pollTimer = null
    }
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
  }

  private shutdown(): void {
    this.stopPolling()
    this.clearReconnectTimer()
    this.retries = 0
    this.connecting = false
    if (this.socket) {
      const socket = this.socket
      this.socket = null
      socket.onclose = null
      socket.close()
    }
    this.finished.clear()
  }
}

export const realtime = new SubmissionRealtime()

/** 订阅某个提交的结果；返回退订函数，组件卸载时调用。 */
export function subscribeSubmission(publicId: string, handler: SubmissionHandler): () => void {
  return realtime.subscribe(publicId, handler)
}

export function isTerminalStatus(status: SubmissionStatus): boolean {
  return isTerminal(status)
}
