<template>
  <div class="app-shell">
    <header class="app-header">
      <router-link to="/" class="app-brand">ACM-OJ</router-link>
      <el-menu mode="horizontal" :ellipsis="false" router :default-active="activeMenu" class="app-nav">
        <el-menu-item index="/">首页</el-menu-item>
        <el-menu-item index="/problems">题目</el-menu-item>
        <el-menu-item v-if="auth.isLoggedIn" index="/submissions">我的提交</el-menu-item>
        <el-menu-item v-if="auth.isLoggedIn" index="/favorites">我的收藏</el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/admin/problems">管理后台</el-menu-item>
      </el-menu>
      <div class="app-header__right">
        <BackendSwitch />
        <ThemeMenu />
        <UserMenu />
      </div>
    </header>
    <main class="app-main">
      <router-view />
    </main>
    <footer class="app-footer">ACM-OJ · 内部算法训练平台</footer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/store/auth'
import BackendSwitch from '@/components/common/BackendSwitch.vue'
import ThemeMenu from '@/components/common/ThemeMenu.vue'
import UserMenu from '@/components/common/UserMenu.vue'

const auth = useAuthStore()
const route = useRoute()

const activeMenu = computed(() => {
  const path = route.path
  if (path.startsWith('/problems')) return '/problems'
  if (path.startsWith('/submissions')) return '/submissions'
  if (path.startsWith('/favorites')) return '/favorites'
  if (path.startsWith('/admin')) return '/admin/problems'
  return path
})

onMounted(() => {
  void auth.restore()
})
</script>

<style scoped>
.app-shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--el-bg-color-page);
}
.app-header {
  display: flex;
  align-items: center;
  gap: 24px;
  padding: 0 24px;
  height: 60px;
  background: var(--el-bg-color);
  border-bottom: 1px solid var(--el-border-color-light);
  position: sticky;
  top: 0;
  z-index: 20;
}
.app-brand {
  font-size: 20px;
  font-weight: 700;
  color: var(--el-color-primary);
  text-decoration: none;
  letter-spacing: 0.5px;
}
.app-nav {
  flex: 1;
  border-bottom: none;
}
.app-header__right {
  display: flex;
  align-items: center;
  gap: 16px;
}
.app-main {
  flex: 1;
  width: 100%;
  max-width: 1280px;
  margin: 0 auto;
  padding: 24px;
  box-sizing: border-box;
}
.app-footer {
  text-align: center;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  padding: 16px 0 24px;
}
</style>
