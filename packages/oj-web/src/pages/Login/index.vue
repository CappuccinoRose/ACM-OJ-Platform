<template>
  <div class="login-page">
    <div class="login-card">
      <router-link to="/" class="login-brand">ACM-OJ</router-link>
      <p class="login-sub">内部算法训练平台</p>
      <el-tabs v-model="tab">
        <el-tab-pane label="登录" name="login">
          <el-form ref="loginFormRef" :model="loginForm" :rules="loginRules" label-position="top" @submit.prevent>
            <el-form-item label="用户名" prop="username">
              <el-input v-model="loginForm.username" placeholder="请输入用户名" autocomplete="username" />
            </el-form-item>
            <el-form-item label="密码" prop="password">
              <el-input
                v-model="loginForm.password"
                type="password"
                show-password
                placeholder="请输入密码"
                autocomplete="current-password"
                @keyup.enter="onLogin"
              />
            </el-form-item>
            <el-button type="primary" class="login-button" :loading="submitting" @click="onLogin">登录</el-button>
          </el-form>
        </el-tab-pane>
        <el-tab-pane label="注册" name="register">
          <el-form ref="registerFormRef" :model="registerForm" :rules="registerRules" label-position="top" @submit.prevent>
            <el-form-item label="用户名" prop="username">
              <el-input v-model="registerForm.username" placeholder="3–32 位字母、数字或下划线" autocomplete="username" />
            </el-form-item>
            <el-form-item label="密码" prop="password">
              <el-input
                v-model="registerForm.password"
                type="password"
                show-password
                placeholder="8–64 位密码"
                autocomplete="new-password"
              />
            </el-form-item>
            <el-form-item label="确认密码" prop="confirm">
              <el-input
                v-model="registerForm.confirm"
                type="password"
                show-password
                placeholder="再次输入密码"
                autocomplete="new-password"
                @keyup.enter="onRegister"
              />
            </el-form-item>
            <el-button type="primary" class="login-button" :loading="submitting" @click="onRegister">注册并登录</el-button>
          </el-form>
        </el-tab-pane>
      </el-tabs>
      <el-button text class="back-home" @click="router.push('/')">返回首页</el-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { useAuthStore } from '@/store/auth'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const tab = ref<'login' | 'register'>(route.query.mode === 'register' ? 'register' : 'login')
const submitting = ref(false)

const loginFormRef = ref<FormInstance>()
const registerFormRef = ref<FormInstance>()

const loginForm = reactive({ username: '', password: '' })
const registerForm = reactive({ username: '', password: '', confirm: '' })

const loginRules: FormRules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}

const registerRules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' },
    { pattern: /^[A-Za-z0-9_]{3,32}$/, message: '用户名需为 3–32 位字母、数字或下划线', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 8, max: 64, message: '密码长度需为 8–64 位', trigger: 'blur' },
  ],
  confirm: [
    { required: true, message: '请再次输入密码', trigger: 'blur' },
    {
      validator: (_rule, value: string, callback) => {
        if (value !== registerForm.password) {
          callback(new Error('两次输入的密码不一致'))
          return
        }
        callback()
      },
      trigger: 'blur',
    },
  ],
}

function redirectAfterLogin(): void {
  const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
  void router.replace(redirect)
}

async function onLogin(): Promise<void> {
  const form = loginFormRef.value
  if (!form) return
  const valid = await form.validate().catch(() => false)
  if (!valid) return
  submitting.value = true
  try {
    await auth.login(loginForm.username.trim(), loginForm.password)
    ElMessage.success('登录成功')
    redirectAfterLogin()
  } catch {
    // 错误提示由请求层统一处理。
  } finally {
    submitting.value = false
  }
}

async function onRegister(): Promise<void> {
  const form = registerFormRef.value
  if (!form) return
  const valid = await form.validate().catch(() => false)
  if (!valid) return
  submitting.value = true
  try {
    await auth.registerAndLogin(registerForm.username.trim(), registerForm.password)
    ElMessage.success('注册成功，已自动登录')
    redirectAfterLogin()
  } catch {
    // 错误提示由请求层统一处理。
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  await auth.restore()
  if (auth.isLoggedIn) {
    redirectAfterLogin()
  }
})
</script>

<style scoped>
.login-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, var(--el-color-primary-light-9) 0%, var(--el-fill-color-light) 100%);
  padding: 24px;
}
.login-card {
  width: 100%;
  max-width: 420px;
  background: var(--el-bg-color);
  border-radius: 12px;
  padding: 32px;
  box-shadow: var(--el-box-shadow);
}
.login-brand {
  display: block;
  text-align: center;
  font-size: 26px;
  font-weight: 700;
  color: var(--el-color-primary);
  text-decoration: none;
}
.login-sub {
  text-align: center;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  margin: 6px 0 20px;
}
.login-button {
  width: 100%;
  margin-top: 4px;
}
.back-home {
  width: 100%;
  margin-top: 12px;
}
</style>
