<template>
  <main class="home">
    <h1>ACM-OJ</h1>
    <p>Vue 3 + Vite 纯 SPA 骨架。页面调用统一经过 src/api，浏览器只访问网关。</p>
    <p class="meta">当前后端：{{ runtime.backend }}，API 前缀：{{ runtime.apiBase }}</p>
  </main>
</template>

<script setup lang="ts">
import { runtime } from '@/api/request'
</script>

<style scoped>
.home {
  max-width: 720px;
  margin: 80px auto;
  padding: 0 24px;
  font-family: system-ui, -apple-system, 'Segoe UI', sans-serif;
}
.meta {
  color: #666;
}
</style>
