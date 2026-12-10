<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">个人中心</h2>
        <p class="page-subtitle">查看账号信息、刷题统计，并管理登录密码。</p>
      </div>
    </div>

    <el-row :gutter="16">
      <el-col :md="9" :sm="24">
        <el-card shadow="never">
          <div class="profile-head">
            <el-avatar :size="56">{{ initial }}</el-avatar>
            <div>
              <div class="profile-name">{{ auth.user?.username }}</div>
              <div class="profile-tags">
                <el-tag size="small" :type="auth.isAdmin ? 'warning' : 'info'" effect="plain">
                  {{ auth.user ? USER_ROLE_LABEL[auth.user.role] : '-' }}
                </el-tag>
                <el-tag size="small" :type="auth.user?.status === 'ACTIVE' ? 'success' : 'danger'" effect="plain">
                  {{ auth.user ? USER_STATUS_LABEL[auth.user.status] : '-' }}
                </el-tag>
              </div>
            </div>
          </div>
          <el-descriptions :column="1" border class="profile-desc">
            <el-descriptions-item label="用户编号">{{ auth.user?.id }}</el-descriptions-item>
            <el-descriptions-item label="累计提交">{{ stats?.submitCount ?? auth.user?.submitCount ?? 0 }}</el-descriptions-item>
            <el-descriptions-item label="通过题目">{{ stats?.solvedCount ?? auth.user?.solvedCount ?? 0 }}</el-descriptions-item>
            <el-descriptions-item label="最近登录">{{ formatDateTime(auth.user?.lastLoginAt) }}</el-descriptions-item>
            <el-descriptions-item label="注册时间">{{ formatDateTime(auth.user?.createdAt) }}</el-descriptions-item>
          </el-descriptions>
          <div class="profile-actions">
            <el-button type="primary" plain @click="router.push('/submissions')">我的提交</el-button>
            <el-button plain @click="router.push('/favorites')">我的收藏</el-button>
          </div>
        </el-card>
      </el-col>

      <el-col :md="15" :sm="24">
        <el-card shadow="never">
          <template #header>修改密码</template>
          <el-alert
            type="info"
            :closable="false"
            title="修改密码后所有旧令牌立即失效，需要重新登录。"
            class="password-alert"
          />
          <el-form
            ref="formRef"
            :model="form"
            :rules="rules"
            label-width="100px"
            style="max-width: 460px"
            @submit.prevent
          >
            <el-form-item label="当前密码" prop="oldPassword">
              <el-input v-model="form.oldPassword" type="password" show-password autocomplete="current-password" />
            </el-form-item>
            <el-form-item label="新密码" prop="newPassword">
              <el-input v-model="form.newPassword" type="password" show-password autocomplete="new-password" />
            </el-form-item>
            <el-form-item label="确认新密码" prop="confirm">
              <el-input v-model="form.confirm" type="password" show-password autocomplete="new-password" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="submitting" @click="onSubmit">保存并重新登录</el-button>
              <el-button @click="auth.logout().then(() => router.push('/'))">退出登录</el-button>
            </el-form-item>
          </el-form>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { getMyStats } from '@/api/stats'
import { useAuthStore } from '@/store/auth'
import { USER_ROLE_LABEL, USER_STATUS_LABEL } from '@/constants/meta'
import { formatDateTime } from '@/utils/format'
import type { UserStats } from '@/types/api'

const router = useRouter()
const auth = useAuthStore()

const stats = ref<UserStats | null>(null)
const submitting = ref(false)
const formRef = ref<FormInstance>()

const form = reactive({ oldPassword: '', newPassword: '', confirm: '' })

const initial = computed(() => (auth.user?.username ?? '?').slice(0, 1).toUpperCase())

const rules: FormRules = {
  oldPassword: [{ required: true, message: '请输入当前密码', trigger: 'blur' }],
  newPassword: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 8, max: 64, message: '密码长度需为 8–64 位', trigger: 'blur' },
  ],
  confirm: [
    { required: true, message: '请再次输入新密码', trigger: 'blur' },
    {
      validator: (_rule, value: string, callback) => {
        if (value !== form.newPassword) {
          callback(new Error('两次输入的新密码不一致'))
          return
        }
        callback()
      },
      trigger: 'blur',
    },
  ],
}

async function onSubmit(): Promise<void> {
  const formEl = formRef.value
  if (!formEl) return
  const valid = await formEl.validate().catch(() => false)
  if (!valid) return
  submitting.value = true
  try {
    await auth.updatePassword(form.oldPassword, form.newPassword)
    ElMessage.success('密码已修改，请重新登录')
    void router.replace({ name: 'login' })
  } catch {
    // 错误提示由请求层统一处理。
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  await auth.refreshUser()
  try {
    stats.value = await getMyStats()
  } catch {
    stats.value = null
  }
})
</script>

<style scoped>
.profile-head {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 18px;
}
.profile-name {
  font-size: 18px;
  font-weight: 600;
  margin-bottom: 6px;
}
.profile-tags {
  display: flex;
  gap: 6px;
}
.profile-desc {
  margin-bottom: 16px;
}
.profile-actions {
  display: flex;
  gap: 8px;
}
.password-alert {
  margin-bottom: 18px;
}
</style>
