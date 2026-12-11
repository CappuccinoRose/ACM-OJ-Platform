import { nextTick } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/store/auth'
import { logRouteTiming } from '@/utils/perf'
import { endRoute, startRoute } from './progress'

declare module 'vue-router' {
  interface RouteMeta {
    requiresAuth?: boolean
    requiresAdmin?: boolean
    title?: string
  }
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/pages/Login/index.vue'),
      meta: { title: '登录 / 注册' },
    },
    {
      path: '/',
      component: () => import('@/layouts/DefaultLayout.vue'),
      children: [
        {
          path: '',
          name: 'home',
          component: () => import('@/pages/Home/index.vue'),
          meta: { title: '首页' },
        },
        {
          path: 'problems',
          name: 'problems',
          component: () => import('@/pages/ProblemList/index.vue'),
          meta: { title: '题目列表' },
        },
        {
          path: 'problems/:id(\\d+)',
          name: 'problem-detail',
          component: () => import('@/pages/ProblemDetail/index.vue'),
          props: true,
          meta: { title: '题目详情' },
        },
        {
          path: 'submissions',
          name: 'submissions',
          component: () => import('@/pages/SubmissionRecord/index.vue'),
          meta: { requiresAuth: true, title: '我的提交' },
        },
        {
          path: 'submissions/:publicId',
          name: 'submission-detail',
          component: () => import('@/pages/SubmissionDetail/index.vue'),
          props: true,
          meta: { requiresAuth: true, title: '提交详情' },
        },
        {
          path: 'favorites',
          name: 'favorites',
          component: () => import('@/pages/Favorites/index.vue'),
          meta: { requiresAuth: true, title: '我的收藏' },
        },
        {
          path: 'profile',
          name: 'profile',
          component: () => import('@/pages/Profile/index.vue'),
          meta: { requiresAuth: true, title: '个人中心' },
        },
      ],
    },
    {
      path: '/admin',
      component: () => import('@/layouts/AdminLayout.vue'),
      meta: { requiresAuth: true, requiresAdmin: true },
      children: [
        { path: '', redirect: '/admin/problems' },
        {
          path: 'problems',
          name: 'admin-problems',
          component: () => import('@/pages/Admin/Problems/index.vue'),
          meta: { requiresAuth: true, requiresAdmin: true, title: '题目管理' },
        },
        {
          path: 'problems/:id(\\d+)',
          name: 'admin-problem-edit',
          component: () => import('@/pages/Admin/ProblemEdit/index.vue'),
          props: true,
          meta: { requiresAuth: true, requiresAdmin: true, title: '题目编辑' },
        },
        {
          path: 'users',
          name: 'admin-users',
          component: () => import('@/pages/Admin/Users/index.vue'),
          meta: { requiresAuth: true, requiresAdmin: true, title: '用户管理' },
        },
        {
          path: 'tags',
          name: 'admin-tags',
          component: () => import('@/pages/Admin/Tags/index.vue'),
          meta: { requiresAuth: true, requiresAdmin: true, title: '标签管理' },
        },
        {
          path: 'submissions',
          name: 'admin-submissions',
          component: () => import('@/pages/Admin/Submissions/index.vue'),
          meta: { requiresAuth: true, requiresAdmin: true, title: '全量提交' },
        },
        {
          path: 'health',
          name: 'admin-health',
          component: () => import('@/pages/Admin/Health/index.vue'),
          meta: { requiresAuth: true, requiresAdmin: true, title: '健康与死信' },
        },
      ],
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('@/pages/NotFound.vue'),
      meta: { title: '页面不存在' },
    },
  ],
})

let navigationStartedAt = 0

router.beforeEach(async (to) => {
  navigationStartedAt = performance.now()
  startRoute()
  if (!to.meta.requiresAuth) return true
  const auth = useAuthStore()
  if (!auth.ready) {
    await auth.restore()
  }
  if (!auth.isLoggedIn) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.meta.requiresAdmin && !auth.isAdmin) {
    return { name: 'home' }
  }
  return true
})

router.afterEach((to, from, failure) => {
  document.title = to.meta.title ? `${to.meta.title} · ACM-OJ` : 'ACM-OJ'
  void nextTick(() => {
    // 等下一帧把新视图画出来再结束进度条，避免进度条先消失、界面仍空白。
    requestAnimationFrame(() => {
      endRoute()
      if (!failure) {
        logRouteTiming(from.fullPath, to.fullPath, navigationStartedAt)
      }
    })
  })
})

// 路由分包加载失败（依赖重新预构建、发布换 hash、网络中断）时，旧代码会停在白屏。
// 首次失败整页重载拉取最新模块，短时间内重复失败则明确提示，不再静默白屏。
const ROUTE_RELOAD_KEY = 'oj.routeReloadAt'

function isChunkLoadError(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error)
  return /dynamically imported module|Importing a module script failed|Loading chunk|Importing module/i.test(message)
}

router.onError((error, to) => {
  endRoute()
  if (!isChunkLoadError(error)) {
    ElMessage.error('页面加载失败，请稍后重试')
    return
  }
  const lastReload = Number(sessionStorage.getItem(ROUTE_RELOAD_KEY) ?? '0')
  if (Date.now() - lastReload > 10_000) {
    sessionStorage.setItem(ROUTE_RELOAD_KEY, String(Date.now()))
    window.location.assign(to.fullPath)
    return
  }
  ElMessage.error('页面资源加载失败，请检查网络后刷新重试')
})

export default router
