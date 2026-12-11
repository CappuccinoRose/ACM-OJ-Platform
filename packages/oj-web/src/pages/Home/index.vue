<template>
  <div class="page home">
    <section class="hero">
      <div>
        <h1 class="hero__title">ACM-OJ 内部算法训练平台</h1>
        <p class="hero__desc">
          同一份契约、三套等价后端。浏览题目、在线编写代码、提交判题，并实时查看评测结果。
        </p>
        <div class="hero__actions">
          <el-button type="primary" size="large" @click="router.push('/problems')">开始刷题</el-button>
          <el-button v-if="!auth.isLoggedIn" size="large" @click="router.push({ name: 'login' })">登录 / 注册</el-button>
          <el-button v-else size="large" @click="router.push({ name: 'submissions' })">我的提交</el-button>
        </div>
      </div>
      <div v-if="auth.isLoggedIn" class="hero__welcome">
        <el-avatar :size="48">{{ initial }}</el-avatar>
        <div>
          <div class="hero__username">你好，{{ auth.user?.username }}</div>
          <div class="muted">已通过 {{ auth.user?.solvedCount }} 题，累计提交 {{ auth.user?.submitCount }} 次</div>
        </div>
      </div>
    </section>

    <el-row :gutter="16">
      <el-col v-for="item in statCards" :key="item.label" :xs="12" :sm="12" :md="8" :lg="4">
        <el-card shadow="never" class="stat-card">
          <div class="stat-card__value">{{ item.value }}</div>
          <div class="stat-card__label">{{ item.label }}</div>
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="16">
      <el-col :md="15" :sm="24">
        <el-card shadow="never">
          <template #header>
            <div class="card-header">
              <span>难度分布</span>
              <el-text size="small" type="info">共 {{ overview?.problemCount ?? 0 }} 道题目</el-text>
            </div>
          </template>
          <div v-if="overview" class="difficulty-list">
            <div v-for="item in difficultyRows" :key="item.label" class="difficulty-row">
              <span class="difficulty-row__label">{{ item.label }}</span>
              <el-progress :percentage="item.percentage" :color="item.color" :stroke-width="12" />
              <span class="difficulty-row__count">{{ item.count }}</span>
            </div>
          </div>
          <el-skeleton v-else :rows="3" animated />
        </el-card>
      </el-col>
      <el-col :md="9" :sm="24">
        <el-card shadow="never">
          <template #header>平台公告</template>
          <ul class="notice-list">
            <li>题面支持 Markdown 与 KaTeX 数学公式，提交后结果通过 WebSocket 实时推送。</li>
            <li>连接中断时自动降级为轮询，无需手动刷新页面。</li>
            <li>提交使用幂等键，重复点击不会产生重复记录。</li>
            <li>开发环境可在右上角切换 Go / Spring / FastAPI 三套后端进行对照。</li>
          </ul>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { getOverview } from '@/api/stats'
import { useAuthStore } from '@/store/auth'
import type { Overview } from '@/types/api'

const router = useRouter()
const auth = useAuthStore()
const overview = ref<Overview | null>(null)

const initial = computed(() => (auth.user?.username ?? '?').slice(0, 1).toUpperCase())

const statCards = computed(() => [
  { label: '注册用户', value: overview.value?.userCount ?? 0 },
  { label: '题目总数', value: overview.value?.problemCount ?? 0 },
  { label: '提交总数', value: overview.value?.submissionCount ?? 0 },
  { label: '通过提交', value: overview.value?.acceptedSubmissionCount ?? 0 },
  {
    label: '整体通过率',
    value: overview.value ? `${(overview.value.acceptanceRate * 100).toFixed(1)}%` : '-',
  },
])

const difficultyRows = computed(() => {
  const distribution = overview.value?.difficultyDistribution
  if (!distribution) return []
  const total = distribution.EASY + distribution.MEDIUM + distribution.HARD
  const percent = (count: number) => (total > 0 ? Math.round((count / total) * 100) : 0)
  return [
    { label: '简单', count: distribution.EASY, percentage: percent(distribution.EASY), color: '#67c23a' },
    { label: '中等', count: distribution.MEDIUM, percentage: percent(distribution.MEDIUM), color: '#e6a23c' },
    { label: '困难', count: distribution.HARD, percentage: percent(distribution.HARD), color: '#f56c6c' },
  ]
})

onMounted(async () => {
  try {
    overview.value = await getOverview()
  } catch {
    overview.value = null
  }
})
</script>

<style scoped>
.hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  padding: 32px;
  border-radius: 12px;
  background: linear-gradient(120deg, var(--el-color-primary-light-9) 0%, var(--el-fill-color-light) 100%);
  border: 1px solid var(--el-border-color-lighter);
}
.hero__title {
  margin: 0 0 10px;
  font-size: 28px;
}
.hero__desc {
  margin: 0 0 20px;
  color: var(--el-text-color-regular);
  max-width: 620px;
}
.hero__actions {
  display: flex;
  gap: 12px;
}
.hero__welcome {
  display: flex;
  align-items: center;
  gap: 14px;
  background: var(--el-bg-color);
  border-radius: 10px;
  padding: 16px 20px;
  min-width: 260px;
  box-shadow: var(--el-box-shadow-light);
}
.hero__username {
  font-weight: 600;
  margin-bottom: 4px;
}
.stat-card__value {
  font-size: 26px;
  font-weight: 700;
  color: var(--el-color-primary);
}
.stat-card__label {
  margin-top: 4px;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.difficulty-list {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.difficulty-row {
  display: grid;
  grid-template-columns: 48px 1fr 48px;
  align-items: center;
  gap: 12px;
}
.difficulty-row__label {
  font-size: 14px;
}
.difficulty-row__count {
  text-align: right;
  color: var(--el-text-color-secondary);
}
.notice-list {
  margin: 0;
  padding-left: 18px;
  line-height: 1.9;
  color: var(--el-text-color-regular);
}
@media (max-width: 900px) {
  .hero {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
