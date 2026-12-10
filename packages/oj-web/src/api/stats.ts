import { request } from './request'
import type { Overview, UserStats } from '@/types/api'

export function getOverview(): Promise<Overview> {
  return request<Overview>({ url: '/stats/overview', method: 'get' })
}

export function getMyStats(): Promise<UserStats> {
  return request<UserStats>({ url: '/users/me/stats', method: 'get' })
}
