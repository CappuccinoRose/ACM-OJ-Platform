<template>
  <div class="user-menu">
    <template v-if="auth.isLoggedIn">
      <el-dropdown trigger="click" @command="onCommand">
        <span class="user-menu__trigger">
          <el-avatar :size="28">{{ initial }}</el-avatar>
          <span class="user-menu__name">{{ auth.user?.username }}</span>
          <el-tag v-if="auth.isAdmin" size="small" type="warning" effect="plain">管理员</el-tag>
        </span>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="profile">个人中心</el-dropdown-item>
            <el-dropdown-item command="favorites">我的收藏</el-dropdown-item>
            <el-dropdown-item v-if="auth.isAdmin" command="admin">管理后台</el-dropdown-item>
            <el-dropdown-item command="logout" divided>退出登录</el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </template>
    <template v-else>
      <el-button text @click="goLogin">登录</el-button>
      <el-button type="primary" size="small" @click="goRegister">注册</el-button>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '@/store/auth'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

const initial = computed(() => (auth.user?.username ?? '?').slice(0, 1).toUpperCase())

function goLogin(): void {
  void router.push({ name: 'login', query: route.name === 'login' ? undefined : { redirect: route.fullPath } })
}

function goRegister(): void {
  void router.push({ name: 'login', query: { mode: 'register', redirect: route.fullPath } })
}

async function onCommand(command: string): Promise<void> {
  if (command === 'profile') {
    void router.push({ name: 'profile' })
    return
  }
  if (command === 'favorites') {
    void router.push({ name: 'favorites' })
    return
  }
  if (command === 'admin') {
    void router.push({ name: 'admin-problems' })
    return
  }
  if (command === 'logout') {
    await auth.logout()
    ElMessage.success('已退出登录')
    if (route.meta.requiresAuth) {
      void router.push({ name: 'home' })
    }
  }
}
</script>

<style scoped>
.user-menu {
  display: flex;
  align-items: center;
  gap: 4px;
}
.user-menu__trigger {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  color: var(--el-text-color-primary);
  outline: none;
}
.user-menu__name {
  font-size: 14px;
}
</style>
