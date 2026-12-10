import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import 'element-plus/dist/index.css'
import 'katex/dist/katex.min.css'
import '@/assets/main.css'
import App from './App.vue'
import router from './router'
import { setUnauthorizedHandler } from '@/api/request'
import { useAuthStore } from '@/store/auth'

const app = createApp(App)
const pinia = createPinia()

app.use(pinia)
app.use(router)
app.use(ElementPlus, { locale: zhCn })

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

app.mount('#app')
