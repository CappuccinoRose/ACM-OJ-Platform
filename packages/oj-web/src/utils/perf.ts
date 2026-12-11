// 开发环境性能探针：把首屏 LCP 与路由切换耗时打到控制台，便于改前/改后对比。
// 生产构建不会输出任何日志。

interface LargestContentfulPaint extends PerformanceEntry {
  renderTime?: number
  loadTime?: number
}

let lcp = 0

export function installPerfProbe(): void {
  if (!import.meta.env.DEV) return
  const supported = typeof PerformanceObserver !== 'undefined'
  if (supported) {
    try {
      new PerformanceObserver((list) => {
        for (const entry of list.getEntries() as LargestContentfulPaint[]) {
          lcp = Math.max(lcp, entry.renderTime || entry.loadTime || entry.startTime)
        }
      }).observe({ type: 'largest-contentful-paint', buffered: true })
    } catch {
      // 浏览器不支持 LCP 时只保留路由耗时。
    }
  }
  window.setTimeout(() => {
    const navigation = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined
    const domReady = navigation ? Math.round(navigation.domContentLoadedEventEnd) : 0
    console.info(`[perf] LCP=${Math.round(lcp)}ms domContentLoaded=${domReady}ms`)
  }, 3000)
}

/** 记录一次路由切换从开始到下一帧绘制的耗时。 */
export function logRouteTiming(from: string, to: string, startedAt: number): void {
  if (!import.meta.env.DEV) return
  const elapsed = Math.round(performance.now() - startedAt)
  console.info(`[perf] route ${from} -> ${to} ${elapsed}ms`)
}
