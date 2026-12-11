<template>
  <el-container class="admin-shell">
    <el-header class="admin-header">
      <div class="admin-header__left">
        <router-link to="/" class="admin-brand">ACM-OJ 管理后台</router-link>
        <router-link to="/" class="admin-back">返回前台</router-link>
      </div>
      <div class="admin-header__right">
        <BackendSwitch />
        <ThemeMenu />
        <UserMenu />
      </div>
    </el-header>
    <el-container class="admin-body">
      <el-aside width="208px" class="admin-aside">
        <el-menu router :default-active="activeMenu">
          <el-menu-item index="/admin/problems">题目管理</el-menu-item>
          <el-menu-item index="/admin/tags">标签管理</el-menu-item>
          <el-menu-item index="/admin/users">用户管理</el-menu-item>
          <el-menu-item index="/admin/submissions">全量提交</el-menu-item>
          <el-menu-item index="/admin/health">健康与死信</el-menu-item>
        </el-menu>
      </el-aside>
      <el-main class="admin-main">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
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
  if (route.path.startsWith('/admin/problems')) return '/admin/problems'
  if (route.path.startsWith('/admin/tags')) return '/admin/tags'
  if (route.path.startsWith('/admin/users')) return '/admin/users'
  if (route.path.startsWith('/admin/submissions')) return '/admin/submissions'
  if (route.path.startsWith('/admin/health')) return '/admin/health'
  return route.path
})

onMounted(() => {
  void auth.restore()
})
</script>

<style scoped>
.admin-shell {
  min-height: 100vh;
  background: var(--el-bg-color-page);
}
.admin-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 60px;
  background: var(--el-bg-color);
  border-bottom: 1px solid var(--el-border-color-light);
}
.admin-header__left {
  display: flex;
  align-items: center;
  gap: 20px;
}
.admin-header__right {
  display: flex;
  align-items: center;
  gap: 16px;
}
.admin-brand {
  font-size: 18px;
  font-weight: 700;
  color: var(--el-color-primary);
  text-decoration: none;
}
.admin-back {
  font-size: 13px;
  color: var(--el-text-color-secondary);
  text-decoration: none;
}
.admin-back:hover {
  color: var(--el-color-primary);
}
.admin-body {
  align-items: stretch;
}
.admin-aside {
  background: var(--el-bg-color);
  border-right: 1px solid var(--el-border-color-light);
  min-height: calc(100vh - 60px);
}
.admin-aside :deep(.el-menu) {
  border-right: none;
}
.admin-main {
  padding: 20px 24px;
}
</style>
