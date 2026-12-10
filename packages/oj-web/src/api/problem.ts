import { request } from './request'
import type { PageResult, ProblemDetail, ProblemListQuery, ProblemSummary, Tag } from '@/types/api'

export function listProblems(params: ProblemListQuery = {}): Promise<PageResult<ProblemSummary>> {
  return request<PageResult<ProblemSummary>>({ url: '/problems', method: 'get', params })
}

export function getProblem(id: number): Promise<ProblemDetail> {
  return request<ProblemDetail>({ url: `/problems/${id}`, method: 'get' })
}

export function listTags(): Promise<Tag[]> {
  return request<Tag[]>({ url: '/tags', method: 'get' })
}

export function favoriteProblem(id: number): Promise<null> {
  return request<null>({ url: `/problems/${id}/favorite`, method: 'post' })
}

export function unfavoriteProblem(id: number): Promise<null> {
  return request<null>({ url: `/problems/${id}/favorite`, method: 'delete' })
}

export function listFavorites(params: { page?: number; pageSize?: number }): Promise<PageResult<ProblemSummary>> {
  return request<PageResult<ProblemSummary>>({ url: '/users/me/favorites', method: 'get', params })
}
