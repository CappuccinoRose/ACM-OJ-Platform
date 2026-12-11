import { ref } from 'vue'

/** 顶部路由进度条状态：导航期间显示，避免长任务时用户以为页面卡死。 */
export const routePending = ref(false)

export function startRoute(): void {
  routePending.value = true
}

export function endRoute(): void {
  routePending.value = false
}
