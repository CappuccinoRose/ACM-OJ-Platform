import type { components } from './openapi'

type Schemas = components['schemas']

export type SubmissionStatus = Schemas['SubmissionStatus']
export type ProblemStatus = Schemas['ProblemStatus']
export type Difficulty = Schemas['Difficulty']
export type UserRole = Schemas['UserRole']
export type UserStatus = Schemas['UserStatus']
export type Language = Schemas['Language']

export type UserProfile = Schemas['UserProfile']
export type AuthTokens = Schemas['AuthTokens']
export type LoginResult = Schemas['LoginResult']
export type Tag = Schemas['Tag']
export type ProblemSummary = Schemas['ProblemSummary']
export type ProblemDetail = Schemas['ProblemDetail']
export type ProblemUpsertRequest = Schemas['ProblemUpsertRequest']
export type UpdateProblemRequest = Schemas['UpdateProblemRequest']
export type SubmitRequest = Schemas['SubmitRequest']
export type RunRequest = Schemas['RunRequest']
export type RunResult = Schemas['RunResult']
export type SubmissionAccepted = Schemas['SubmissionAccepted']
export type SubmissionSummary = Schemas['SubmissionSummary']
export type SubmissionDetail = Schemas['SubmissionDetail']
export type CaseResult = Schemas['CaseResult']
export type Ticket = Schemas['Ticket']
export type UserStats = Schemas['UserStats']
export type Overview = Schemas['Overview']
export type TestCaseItem = Schemas['TestCaseItem']
export type TestCaseMeta = Schemas['TestCaseMeta']
export type Health = Schemas['Health']
export type DlqEntry = Schemas['DlqEntry']

/** 统一响应信封，字段与 packages/oj-common/proto/openapi.yaml 一致。 */
export interface ApiEnvelope<T> {
  code: number
  message: string
  data: T
  traceId: string
}

export interface ApiErrorBody {
  retryAfterMs?: number
  missingFields?: string[]
  currentVersion?: number
}

export interface PageResult<T> {
  page: number
  pageSize: number
  total: number
  items: T[]
}

export interface CursorResult<T> {
  items: T[]
  nextCursor: string | null
}

export interface ProblemListQuery {
  page?: number
  pageSize?: number
  keyword?: string
  difficulty?: Difficulty
  tagId?: number
  status?: ProblemStatus
}

export interface SubmissionListQuery {
  problemId?: number
  status?: SubmissionStatus
  language?: Language
  from?: string
  to?: string
  cursor?: string
  pageSize?: number
  userId?: number
}

export interface UserListQuery {
  page?: number
  pageSize?: number
  keyword?: string
  status?: UserStatus
  role?: UserRole
}
