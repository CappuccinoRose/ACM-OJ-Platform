import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import {
  changePassword as apiChangePassword,
  getCurrentUser,
  login as apiLogin,
  logout as apiLogout,
  register as apiRegister,
} from '@/api/auth'
import { clearTokens, hasRefreshToken } from '@/api/request'
import type { UserProfile } from '@/types/api'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<UserProfile | null>(null)
  const ready = ref(false)
  let bootstrap: Promise<void> | null = null

  const isLoggedIn = computed(() => user.value !== null)
  const isAdmin = computed(() => user.value?.role === 'ADMIN')

  /** 刷新页面后访问令牌丢失，用 sessionStorage 中的刷新令牌恢复会话。 */
  async function restore(): Promise<void> {
    if (ready.value) return
    if (!bootstrap) {
      bootstrap = (async () => {
        if (hasRefreshToken()) {
          try {
            user.value = await getCurrentUser()
          } catch {
            user.value = null
          }
        }
        ready.value = true
      })().finally(() => {
        bootstrap = null
      })
    }
    return bootstrap
  }

  async function login(username: string, password: string): Promise<UserProfile> {
    const result = await apiLogin({ username, password })
    user.value = result.user
    ready.value = true
    return result.user
  }

  async function registerAndLogin(username: string, password: string): Promise<UserProfile> {
    await apiRegister({ username, password })
    return login(username, password)
  }

  function reset(): void {
    clearTokens()
    user.value = null
    ready.value = true
  }

  async function logout(): Promise<void> {
    try {
      await apiLogout()
    } finally {
      reset()
    }
  }

  async function refreshUser(): Promise<void> {
    user.value = await getCurrentUser()
  }

  async function updatePassword(oldPassword: string, newPassword: string): Promise<void> {
    await apiChangePassword({ oldPassword, newPassword })
    // 改密后 tokenVersion 递增，旧令牌全部失效，前端同步退出。
    reset()
  }

  return {
    user,
    ready,
    isLoggedIn,
    isAdmin,
    restore,
    login,
    registerAndLogin,
    logout,
    reset,
    refreshUser,
    updatePassword,
  }
})
