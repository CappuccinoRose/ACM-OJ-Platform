import { request } from './request'
import type {
  CursorResult,
  SubmissionAccepted,
  SubmissionDetail,
  SubmissionListQuery,
  SubmissionSummary,
  SubmitRequest,
} from '@/types/api'

export interface SubmitPayload {
  problemId: number
  language: SubmitRequest['language']
  code: string
  idempotencyKey: string
}

export function createSubmission(payload: SubmitPayload): Promise<SubmissionAccepted> {
  return request<SubmissionAccepted>({
    url: '/submissions',
    method: 'post',
    data: payload,
  })
}

export function getSubmission(publicId: string, options: { silentError?: boolean } = {}): Promise<SubmissionDetail> {
  return request<SubmissionDetail>({
    url: `/submissions/${publicId}`,
    method: 'get',
    silentError: options.silentError,
  })
}

export function listSubmissions(params: SubmissionListQuery = {}): Promise<CursorResult<SubmissionSummary>> {
  return request<CursorResult<SubmissionSummary>>({ url: '/submissions', method: 'get', params })
}
