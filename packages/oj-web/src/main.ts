import { createApp } from 'vue'
import { createPinia } from 'pinia'
import 'element-plus/theme-chalk/dark/css-vars.css'
import '@/assets/main.css'
import App from './App.vue'
import router from './router'
import { setUnauthorizedHandler } from '@/api/request'
import { useAuthStore } from '@/store/auth'
import { useThemeStore } from '@/store/theme'
import { scheduleRoutePrefetch } from '@/router/prefetch'
import { installPerfProbe } from '@/utils/perf'

const app = createApp(App)
const pinia = createPinia()

app.use(pinia)

// 首帧渲染前先落主题，刷新时不会先亮后暗。KaTeX 样式改为随 Markdown 组件按需加载。
useThemeStore(pinia)

app.use(router)

// 401 且刷新失败时统一清理登录态并回到登录页；重定向地址由路由守卫保留。
setUnauthorizedHandler(() => {
  const auth = useAuthStore(pinia)
  auth.reset()
  const current = router.currentRoute.value
  if (current.name !== 'login') {
    void router.replace({
      name: 'login',
      query: current.fullPath !== '/' ? { redirect: current.fullPath } : undefined,
    })
  }
})

installPerfProbe()

app.mount('#app')

// 首屏空闲时预取其余路由分包，后续跳转不再等待模块下载。
void router.isReady().then(() => scheduleRoutePrefetch())
