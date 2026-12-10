import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/store/auth'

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

router.beforeEach(async (to) => {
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

router.afterEach((to) => {
  document.title = to.meta.title ? `${to.meta.title} · ACM-OJ` : 'ACM-OJ'
})

export default router
