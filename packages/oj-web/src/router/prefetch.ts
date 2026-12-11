// 路由预取：首屏空闲后提前加载其余路由分包，把首次跳转的模块下载/编译移出交互路径。
// 题目详情分包较大，改为鼠标移到题目链接时再预取。

type Loader = () => Promise<unknown>

const idleRoutes: Loader[] = [
  () => import('@/layouts/DefaultLayout.vue'),
  () => import('@/layouts/AdminLayout.vue'),
  () => import('@/pages/Home/index.vue'),
  () => import('@/pages/ProblemList/index.vue'),
  () => import('@/pages/SubmissionRecord/index.vue'),
  () => import('@/pages/Favorites/index.vue'),
  () => import('@/pages/Profile/index.vue'),
  () => import('@/pages/Login/index.vue'),
  () => import('@/pages/Admin/Problems/index.vue'),
  () => import('@/pages/Admin/Users/index.vue'),
  () => import('@/pages/Admin/Tags/index.vue'),
  () => import('@/pages/Admin/Submissions/index.vue'),
  () => import('@/pages/Admin/Health/index.vue'),
]

const detailRoute: Loader = () => import('@/pages/ProblemDetail/index.vue')

let scheduled = false

function load(loader: Loader): void {
  void loader().catch(() => {
    // 预取失败不打扰用户，真正导航时仍会重新请求。
  })
}

function run(): void {
  for (const loader of idleRoutes) load(loader)
}

/** 在首屏渲染完成后调用一次。 */
export function scheduleRoutePrefetch(): void {
  if (scheduled) return
  scheduled = true
  // 开发环境可用 ?noprefetch=1 关闭预取，便于对比预取前后的路由耗时。
  if (import.meta.env.DEV && new URLSearchParams(window.location.search).has('noprefetch')) return

  const idle = window.requestIdleCallback ?? ((callback: IdleRequestCallback) => window.setTimeout(callback, 800))
  idle(
    () => {
      run()
      document.addEventListener(
        'mouseover',
        (event) => {
          const target = event.target as HTMLElement | null
          if (target?.closest('a[href^="/problems/"]')) {
            load(detailRoute)
          }
        },
        { passive: true, once: false },
      )
    },
    { timeout: 3_000 },
  )
}
