import type { Difficulty, Language, ProblemStatus, SubmissionStatus, UserRole, UserStatus } from '@/types/api'

export const SUBMISSION_STATUS_LABEL: Record<SubmissionStatus, string> = {
  PENDING: '等待判题',
  JUDGING: '判题中',
  ACCEPTED: '通过',
  WRONG_ANSWER: '答案错误',
  TIME_LIMIT_EXCEEDED: '超时',
  MEMORY_LIMIT_EXCEEDED: '超内存',
  RUNTIME_ERROR: '运行错误',
  COMPILE_ERROR: '编译错误',
}

export type TagType = 'primary' | 'success' | 'info' | 'warning' | 'danger'

export const SUBMISSION_STATUS_TYPE: Record<SubmissionStatus, TagType> = {
  PENDING: 'info',
  JUDGING: 'primary',
  ACCEPTED: 'success',
  WRONG_ANSWER: 'danger',
  TIME_LIMIT_EXCEEDED: 'warning',
  MEMORY_LIMIT_EXCEEDED: 'warning',
  RUNTIME_ERROR: 'danger',
  COMPILE_ERROR: 'danger',
}

/** 设计要求的紫色状态，Element Plus 无内置类型，用自定义类呈现。 */
export const SUBMISSION_STATUS_CUSTOM_CLASS: Partial<Record<SubmissionStatus, string>> = {
  RUNTIME_ERROR: 'status-purple',
  COMPILE_ERROR: 'status-purple',
}

export const SUBMISSION_STATUS_OPTIONS = (Object.keys(SUBMISSION_STATUS_LABEL) as SubmissionStatus[]).map(
  (value) => ({ value, label: SUBMISSION_STATUS_LABEL[value] }),
)

export const DIFFICULTY_LABEL: Record<Difficulty, string> = {
  EASY: '简单',
  MEDIUM: '中等',
  HARD: '困难',
}

export const DIFFICULTY_TYPE: Record<Difficulty, TagType> = {
  EASY: 'success',
  MEDIUM: 'warning',
  HARD: 'danger',
}

export const DIFFICULTY_OPTIONS = (Object.keys(DIFFICULTY_LABEL) as Difficulty[]).map((value) => ({
  value,
  label: DIFFICULTY_LABEL[value],
}))

export const PROBLEM_STATUS_LABEL: Record<ProblemStatus, string> = {
  DRAFT: '草稿',
  PUBLISHED: '已发布',
  UNPUBLISHED: '已下架',
}

export const PROBLEM_STATUS_TYPE: Record<ProblemStatus, TagType> = {
  DRAFT: 'info',
  PUBLISHED: 'success',
  UNPUBLISHED: 'warning',
}

export const PROBLEM_STATUS_OPTIONS = (Object.keys(PROBLEM_STATUS_LABEL) as ProblemStatus[]).map((value) => ({
  value,
  label: PROBLEM_STATUS_LABEL[value],
}))

export const LANGUAGE_LABEL: Record<Language, string> = {
  c: 'C',
  cpp: 'C++',
  java: 'Java',
  python: 'Python',
  go: 'Go',
}

export const LANGUAGE_OPTIONS = (Object.keys(LANGUAGE_LABEL) as Language[]).map((value) => ({
  value,
  label: LANGUAGE_LABEL[value],
}))

export const USER_ROLE_LABEL: Record<UserRole, string> = {
  USER: '普通用户',
  ADMIN: '管理员',
}

export const USER_STATUS_LABEL: Record<UserStatus, string> = {
  ACTIVE: '正常',
  DISABLED: '已禁用',
}

export const USER_STATUS_OPTIONS = (Object.keys(USER_STATUS_LABEL) as UserStatus[]).map((value) => ({
  value,
  label: USER_STATUS_LABEL[value],
}))

export function languageLabel(language: Language): string {
  return LANGUAGE_LABEL[language] ?? language
}

export function problemStatusLabel(status: ProblemStatus): string {
  return PROBLEM_STATUS_LABEL[status] ?? status
}

export function problemStatusType(status: ProblemStatus): TagType {
  return PROBLEM_STATUS_TYPE[status] ?? 'info'
}

export function userRoleLabel(role: UserRole): string {
  return USER_ROLE_LABEL[role] ?? role
}

export function userStatusLabel(status: UserStatus): string {
  return USER_STATUS_LABEL[status] ?? status
}
