import { request, clearTokens, setTokens } from './request'
import type { LoginResult, UserProfile } from '@/types/api'

export interface LoginPayload {
  username: string
  password: string
}

export interface RegisterPayload {
  username: string
  password: string
}

export async function login(payload: LoginPayload): Promise<LoginResult> {
  const result = await request<LoginResult>({
    url: '/auth/login',
    method: 'post',
    data: payload,
  })
  setTokens(result)
  return result
}

export function register(payload: RegisterPayload): Promise<UserProfile> {
  return request<UserProfile>({
    url: '/auth/register',
    method: 'post',
    data: payload,
  })
}

export async function logout(): Promise<void> {
  try {
    await request<null>({ url: '/auth/logout', method: 'post', silentError: true })
  } finally {
    clearTokens()
  }
}

export function getCurrentUser(): Promise<UserProfile> {
  return request<UserProfile>({ url: '/users/me', method: 'get' })
}

export function changePassword(payload: { oldPassword: string; newPassword: string }): Promise<null> {
  return request<null>({
    url: '/users/me/password',
    method: 'put',
    data: payload,
  })
}
