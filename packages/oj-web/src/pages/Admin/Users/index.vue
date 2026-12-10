<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">用户管理</h2>
        <p class="page-subtitle">禁用会立即使该用户所有令牌失效；管理员不可禁用自己。</p>
      </div>
    </div>

    <el-card shadow="never">
      <div class="filter-bar">
        <el-input v-model="filters.keyword" placeholder="搜索用户名" clearable @keyup.enter="search" />
        <el-select v-model="filters.status" placeholder="状态" clearable>
          <el-option v-for="item in USER_STATUS_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-select v-model="filters.role" placeholder="角色" clearable>
          <el-option label="普通用户" value="USER" />
          <el-option label="管理员" value="ADMIN" />
        </el-select>
        <el-button type="primary" :loading="loading" @click="search">查询</el-button>
        <el-button @click="resetFilters">重置</el-button>
      </div>
    </el-card>

    <el-card shadow="never">
      <el-table :data="items" v-loading="loading" empty-text="没有符合条件的用户">
        <el-table-column prop="id" label="编号" width="90" />
        <el-table-column prop="username" label="用户名" min-width="160" />
        <el-table-column label="角色" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="row.role === 'ADMIN' ? 'warning' : 'info'" effect="plain">
              {{ userRoleLabel(row.role) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 'ACTIVE' ? 'success' : 'danger'" effect="plain">
              {{ userStatusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="submitCount" label="提交数" width="90" />
        <el-table-column prop="solvedCount" label="通过题数" width="100" />
        <el-table-column label="最近登录" width="180">
          <template #default="{ row }">{{ formatDateTime(row.lastLoginAt) }}</template>
        </el-table-column>
        <el-table-column label="注册时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.status === 'ACTIVE'"
              text
              type="danger"
              size="small"
              :disabled="row.id === auth.user?.id"
              @click="onToggle(row, 'DISABLED')"
            >
              禁用
            </el-button>
            <el-button v-else text type="primary" size="small" @click="onToggle(row, 'ACTIVE')">启用</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="pager">
        <el-pagination
          v-model:current-page="filters.page"
          v-model:page-size="filters.pageSize"
          :total="total"
          :page-sizes="[10, 20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="onSizeChange"
        />
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { adminListUsers, adminUpdateUserStatus } from '@/api/admin'
import { useAuthStore } from '@/store/auth'
import { USER_STATUS_OPTIONS, userRoleLabel, userStatusLabel } from '@/constants/meta'
import { formatDateTime } from '@/utils/format'
import type { UserProfile, UserRole, UserStatus } from '@/types/api'

const auth = useAuthStore()
const items = ref<UserProfile[]>([])
const total = ref(0)
const loading = ref(false)

const filters = reactive<{
  keyword: string
  status: UserStatus | ''
  role: UserRole | ''
  page: number
  pageSize: number
}>({
  keyword: '',
  status: '',
  role: '',
  page: 1,
  pageSize: 20,
})

async function load(): Promise<void> {
  loading.value = true
  try {
    const result = await adminListUsers({
      page: filters.page,
      pageSize: filters.pageSize,
      keyword: filters.keyword || undefined,
      status: filters.status || undefined,
      role: filters.role || undefined,
    })
    items.value = result.items
    total.value = result.total
  } catch {
    items.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

function search(): void {
  filters.page = 1
  void load()
}

function onSizeChange(): void {
  filters.page = 1
  void load()
}

function resetFilters(): void {
  filters.keyword = ''
  filters.status = ''
  filters.role = ''
  filters.page = 1
  void load()
}

async function onToggle(user: UserProfile, status: UserStatus): Promise<void> {
  const action = status === 'DISABLED' ? '禁用' : '启用'
  try {
    await ElMessageBox.confirm(`确认${action}用户「${user.username}」？`, `${action}用户`, {
      type: 'warning',
      confirmButtonText: action,
      cancelButtonText: '取消',
    })
    await adminUpdateUserStatus(user.id, status)
    ElMessage.success(`${action}成功`)
    await load()
  } catch {
    // 取消或错误提示由请求层处理。
  }
}

onMounted(() => {
  void load()
})
</script>
