import { ref } from 'vue'
import { defineStore } from 'pinia'
import type { SubmissionAccepted, SubmissionStatus } from '@/types/api'
import type { SubmissionUpdate } from '@/api/ws'

export interface TrackedSubmission {
  publicId: string
  status: SubmissionStatus
  judgeTimeMs: number | null
  judgeMemoryKb: number | null
  createdAt: string
}

export const useSubmissionStore = defineStore('submission', () => {
  const tracked = ref<Record<string, TrackedSubmission>>({})

  /** 提交受理后立即插入本地 PENDING 记录，等待推送或轮询更新。 */
  function track(accepted: SubmissionAccepted): void {
    tracked.value[accepted.publicId] = {
      publicId: accepted.publicId,
      status: accepted.status,
      judgeTimeMs: null,
      judgeMemoryKb: null,
      createdAt: accepted.createdAt,
    }
  }

  function applyUpdate(update: SubmissionUpdate): void {
    const current = tracked.value[update.publicId]
    if (!current) return
    current.status = update.status
    if (update.judgeTimeMs !== undefined) {
      current.judgeTimeMs = update.judgeTimeMs
    }
    if (update.judgeMemoryKb !== undefined) {
      current.judgeMemoryKb = update.judgeMemoryKb
    }
  }

  function untrack(publicId: string): void {
    delete tracked.value[publicId]
  }

  function get(publicId: string): TrackedSubmission | undefined {
    return tracked.value[publicId]
  }

  return { tracked, track, applyUpdate, untrack, get }
})
