import { request } from './request'
import type {
  CursorResult,
  DlqEntry,
  Health,
  PageResult,
  ProblemDetail,
  ProblemListQuery,
  ProblemSummary,
  ProblemUpsertRequest,
  SubmissionListQuery,
  SubmissionSummary,
  Tag,
  TestCaseItem,
  TestCaseMeta,
  UpdateProblemRequest,
  UserListQuery,
  UserProfile,
  UserStatus,
} from '@/types/api'

export function adminListProblems(params: ProblemListQuery = {}): Promise<PageResult<ProblemSummary>> {
  return request<PageResult<ProblemSummary>>({ url: '/problems', method: 'get', params })
}

export function adminGetProblem(id: number): Promise<ProblemDetail> {
  return request<ProblemDetail>({ url: `/problems/${id}`, method: 'get' })
}

export function adminCreateProblem(payload: ProblemUpsertRequest): Promise<ProblemDetail> {
  return request<ProblemDetail>({ url: '/admin/problems', method: 'post', data: payload })
}

export function adminUpdateProblem(id: number, payload: UpdateProblemRequest): Promise<ProblemDetail> {
  return request<ProblemDetail>({ url: `/admin/problems/${id}`, method: 'put', data: payload })
}

export function adminDeleteProblem(id: number): Promise<null> {
  return request<null>({ url: `/admin/problems/${id}`, method: 'delete' })
}

export function adminPublishProblem(id: number): Promise<null> {
  return request<null>({ url: `/admin/problems/${id}/publish`, method: 'post' })
}

export function adminUnpublishProblem(id: number): Promise<null> {
  return request<null>({ url: `/admin/problems/${id}/unpublish`, method: 'post' })
}

export function adminReplaceTestCases(id: number, cases: TestCaseItem[]): Promise<TestCaseMeta> {
  return request<TestCaseMeta>({
    url: `/admin/problems/${id}/testcases`,
    method: 'put',
    data: { cases },
  })
}

export function adminGetTestCaseMeta(id: number): Promise<TestCaseMeta> {
  return request<TestCaseMeta>({ url: `/admin/problems/${id}/testcases/meta`, method: 'get' })
}

export function adminListUsers(params: UserListQuery = {}): Promise<PageResult<UserProfile>> {
  return request<PageResult<UserProfile>>({ url: '/admin/users', method: 'get', params })
}

export function adminUpdateUserStatus(id: number, status: UserStatus): Promise<null> {
  return request<null>({
    url: `/admin/users/${id}/status`,
    method: 'put',
    data: { status },
  })
}

export function adminCreateTag(name: string): Promise<Tag> {
  return request<Tag>({ url: '/admin/tags', method: 'post', data: { name } })
}

export function adminRenameTag(id: number, name: string): Promise<Tag> {
  return request<Tag>({ url: `/admin/tags/${id}`, method: 'put', data: { name } })
}

export function adminDeleteTag(id: number): Promise<null> {
  return request<null>({ url: `/admin/tags/${id}`, method: 'delete' })
}

export function adminListSubmissions(params: SubmissionListQuery = {}): Promise<CursorResult<SubmissionSummary>> {
  return request<CursorResult<SubmissionSummary>>({ url: '/admin/submissions', method: 'get', params })
}

export function adminGetHealth(): Promise<Health> {
  return request<Health>({ url: '/admin/health', method: 'get', silentError: true })
}

export function adminListDlq(params: { page?: number; pageSize?: number } = {}): Promise<{ items: DlqEntry[]; total: number }> {
  return request<{ items: DlqEntry[]; total: number }>({ url: '/admin/dlq', method: 'get', params })
}
