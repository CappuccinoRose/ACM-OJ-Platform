import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'

// 开发由 Vite 把 /api 代理到网关；生产由网关托管 dist，浏览器始终同源访问。
// Element Plus 按需引入：组件、指令与 ElMessage 等函数式 API 由插件按使用注入，
// 避免整包进入首屏 chunk。
export default defineConfig({
  plugins: [
    vue(),
    AutoImport({
      resolvers: [ElementPlusResolver()],
      dts: 'src/auto-imports.d.ts',
    }),
    Components({
      resolvers: [ElementPlusResolver()],
      dts: 'src/components.d.ts',
    }),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  // 按需引入的组件样式由插件在转换期注入，Vite 的依赖扫描看不到它们；
  // 不预先纳入预构建时，首次进入某个路由会触发运行期重新预构建并整页 reload，
  // 正在进行的路由懒加载被中断，表现为个人中心/收藏/管理后台白屏。这里一次性预热。
  optimizeDeps: {
    include: [
      'element-plus/es',
      'element-plus/es/components/*/style/css',
      'element-plus/theme-chalk/dark/css-vars.css',
      'element-plus/es/locale/lang/zh-cn',
      'katex',
      'markdown-it',
      'dompurify',
      'monaco-editor/esm/vs/editor/editor.api',
      'monaco-editor/esm/vs/editor/editor.worker?worker',
      'monaco-editor/esm/vs/basic-languages/*/*.contribution',
    ],
  },
  build: {
    target: 'es2020',
    // 不手工切分 Monaco/Markdown：手工 chunk 会把 Vite 的预加载辅助函数放进大 chunk，
    // 导致入口 index.html 反而 modulepreload 2MB 的 Monaco。交给 Rollup 按动态导入切分。
    modulePreload: { polyfill: false },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: process.env.OJ_GATEWAY_URL || 'http://127.0.0.1:8080',
        changeOrigin: true,
        ws: true,
      },
    },
  },
  // 本地用构建产物验收首屏/路由时，同样把 /api 代理到网关。
  preview: {
    port: 4173,
    proxy: {
      '/api': {
        target: process.env.OJ_GATEWAY_URL || 'http://127.0.0.1:8080',
        changeOrigin: true,
        ws: true,
      },
    },
  },
})
