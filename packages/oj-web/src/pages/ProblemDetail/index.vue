<template>
  <div class="page">
    <div class="page-head">
      <div>
        <el-button text @click="router.push('/problems')">← 返回题目列表</el-button>
        <h2 class="page-title">
          <span class="problem-id">#{{ problem?.id }}</span>
          {{ problem?.title ?? '题目详情' }}
        </h2>
        <div v-if="problem" class="problem-meta">
          <DifficultyTag :difficulty="problem.difficulty" />
          <el-tag v-if="problem.status !== 'PUBLISHED'" size="small" type="warning" effect="plain">
            {{ PROBLEM_STATUS_LABEL[problem.status] }}
          </el-tag>
          <el-text size="small" type="info">通过率 {{ formatPercent(problem.acceptanceRate) }}</el-text>
          <el-text size="small" type="info">时间限制 {{ problem.timeLimitMs }} ms</el-text>
          <el-text size="small" type="info">内存限制 {{ problem.memoryLimitMb }} MB</el-text>
        </div>
      </div>
      <div v-if="problem" class="problem-actions">
        <el-button :type="problem.favorited ? 'warning' : 'default'" @click="toggleFavorite">
          {{ problem.favorited ? '已收藏' : '收藏题目' }}
        </el-button>
        <el-button v-if="auth.isAdmin" @click="router.push(`/admin/problems/${problem.id}`)">管理此题</el-button>
      </div>
    </div>

    <el-skeleton v-if="loading" :rows="10" animated />
    <el-result v-else-if="notFound" icon="warning" title="题目不存在" sub-title="题目可能未发布、已下架或已被删除。">
      <template #extra>
        <el-button type="primary" @click="router.push('/problems')">返回题目列表</el-button>
      </template>
    </el-result>

    <template v-else-if="problem">
      <el-row :gutter="16">
        <el-col :lg="14" :md="24">
          <el-card shadow="never" class="statement-card">
            <section class="statement-section">
              <h3>题目描述</h3>
              <MarkdownView :source="problem.description" />
            </section>
            <section v-if="problem.inputDesc" class="statement-section">
              <h3>输入描述</h3>
              <MarkdownView :source="problem.inputDesc" />
            </section>
            <section v-if="problem.outputDesc" class="statement-section">
              <h3>输出描述</h3>
              <MarkdownView :source="problem.outputDesc" />
            </section>
            <section v-if="problem.sampleInput" class="statement-section">
              <div class="section-head">
                <h3>样例输入</h3>
                <el-button text size="small" @click="copy(problem.sampleInput)">复制</el-button>
              </div>
              <pre class="sample-block">{{ problem.sampleInput }}</pre>
            </section>
            <section v-if="problem.sampleOutput" class="statement-section">
              <div class="section-head">
                <h3>样例输出</h3>
                <el-button text size="small" @click="copy(problem.sampleOutput)">复制</el-button>
              </div>
              <pre class="sample-block">{{ problem.sampleOutput }}</pre>
            </section>
            <section v-if="problem.hint" class="statement-section">
              <h3>提示</h3>
              <MarkdownView :source="problem.hint" />
            </section>
            <div class="statement-tags">
              <el-tag v-for="tag in problem.tags" :key="tag.id" size="small" effect="plain">{{ tag.name }}</el-tag>
            </div>
          </el-card>
        </el-col>

        <el-col :lg="10" :md="24">
          <el-card shadow="never" class="submit-card">
            <template #header>
              <div class="card-header">
                <span>代码提交</span>
                <el-select v-model="language" size="small" style="width: 120px">
                  <el-option v-for="item in LANGUAGE_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
                </el-select>
              </div>
            </template>
            <el-alert
              v-if="!auth.isLoggedIn"
              type="info"
              :closable="false"
              title="登录后即可提交代码"
              description="提交记录和判题结果只对本人可见。"
              class="login-alert"
            />
            <CodeEditor v-model="code" :language="language" height="380px" />
            <el-button
              type="primary"
              class="submit-button"
              :loading="submitting"
              :disabled="cooldown > 0"
              @click="submit"
            >
              {{ cooldown > 0 ? `${cooldown} 秒后可再次提交` : '提交代码' }}
            </el-button>
            <el-text v-if="auth.isLoggedIn" size="small" type="info" class="submit-hint">
              结果通过 WebSocket 实时推送；断线后自动切换轮询。
            </el-text>

            <el-card v-if="active" shadow="never" class="result-card">
              <div class="result-head">
                <StatusTag :status="active.status" />
                <router-link class="result-link" :to="`/submissions/${active.publicId}`">查看提交详情</router-link>
              </div>
              <div class="result-meta">
                <span>耗时：{{ formatDuration(active.judgeTimeMs) }}</span>
                <span>内存：{{ formatMemory(active.judgeMemoryKb) }}</span>
              </div>
              <el-text v-if="!isTerminalStatus(active.status)" size="small" type="info">
                判题进行中，页面会自动更新结果。
              </el-text>
            </el-card>
          </el-card>
        </el-col>
      </el-row>

      <el-card shadow="never">
        <template #header>
          <div class="card-header">
            <span>最近提交</span>
            <el-button text size="small" @click="loadRecent">刷新</el-button>
          </div>
        </template>
        <el-empty v-if="!auth.isLoggedIn" description="登录后查看该题的提交记录" :image-size="80" />
        <SubmissionTable v-else :items="recent" :loading="recentLoading" :show-problem="false" />
      </el-card>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { favoriteProblem, getProblem, unfavoriteProblem } from '@/api/problem'
import { createSubmission, getSubmission, listSubmissions } from '@/api/submission'
import { ApiError } from '@/api/request'
import { isTerminalStatus, subscribeSubmission } from '@/api/ws'
import { useAuthStore } from '@/store/auth'
import { useSubmissionStore } from '@/store/submission'
import { LANGUAGE_OPTIONS, PROBLEM_STATUS_LABEL } from '@/constants/meta'
import { formatDuration, formatMemory, formatPercent } from '@/utils/format'
import { newIdempotencyKey } from '@/utils/idempotency'
import type { Language, ProblemDetail, SubmissionDetail, SubmissionSummary } from '@/types/api'
import MarkdownView from '@/components/common/MarkdownView.vue'
import DifficultyTag from '@/components/common/DifficultyTag.vue'
import StatusTag from '@/components/common/StatusTag.vue'
import CodeEditor from '@/components/CodeEditor/index.vue'
import SubmissionTable from '@/components/SubmissionTable/index.vue'

const props = defineProps<{ id: string }>()

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const submissionStore = useSubmissionStore()

const problem = ref<ProblemDetail | null>(null)
const loading = ref(false)
const notFound = ref(false)

const language = ref<Language>('cpp')
const code = ref('')
const submitting = ref(false)
const idempotencyKey = ref<string | null>(null)
const cooldown = ref(0)
let cooldownTimer: ReturnType<typeof setInterval> | null = null

const activePublicId = ref<string | null>(null)
const recent = ref<SubmissionSummary[]>([])
const recentLoading = ref(false)
const watchers = new Map<string, () => void>()

const active = computed(() => (activePublicId.value ? submissionStore.get(activePublicId.value) : undefined))

async function loadProblem(): Promise<void> {
  loading.value = true
  notFound.value = false
  try {
    problem.value = await getProblem(Number(props.id))
  } catch {
    problem.value = null
    notFound.value = true
  } finally {
    loading.value = false
  }
}

async function loadRecent(): Promise<void> {
  if (!auth.isLoggedIn || !problem.value) return
  recentLoading.value = true
  try {
    const result = await listSubmissions({ problemId: problem.value.id, pageSize: 10 })
    recent.value = result.items
    for (const item of result.items) {
      if (!isTerminalStatus(item.status)) {
        watchSubmission(item.publicId)
      }
    }
  } catch {
    recent.value = []
  } finally {
    recentLoading.value = false
  }
}

function patchRecent(publicId: string, detail: SubmissionDetail): void {
  const index = recent.value.findIndex((item) => item.publicId === publicId)
  const summary: SubmissionSummary = {
    publicId: detail.publicId,
    problemId: detail.problemId,
    problemTitle: detail.problemTitle,
    language: detail.language,
    status: detail.status,
    judgeTimeMs: detail.judgeTimeMs,
    judgeMemoryKb: detail.judgeMemoryKb,
    createdAt: detail.createdAt,
  }
  if (index >= 0) {
    recent.value.splice(index, 1, summary)
  } else {
    recent.value.unshift(summary)
  }
}

async function syncDetail(publicId: string): Promise<void> {
  try {
    const detail = await getSubmission(publicId, { silentError: true })
    submissionStore.applyUpdate({
      publicId,
      status: detail.status,
      judgeTimeMs: detail.judgeTimeMs,
      judgeMemoryKb: detail.judgeMemoryKb,
      detail,
    })
    patchRecent(publicId, detail)
  } catch {
    // 轮询或推送已给出终态时，详情同步失败不阻断页面。
  }
}

function watchSubmission(publicId: string): void {
  if (watchers.has(publicId)) return
  const off = subscribeSubmission(publicId, (update) => {
    submissionStore.applyUpdate(update)
    if (update.detail) {
      patchRecent(publicId, update.detail)
    }
    if (isTerminalStatus(update.status)) {
      watchers.delete(publicId)
      off()
      void syncDetail(publicId)
    }
  })
  watchers.set(publicId, off)
}

function stopAllWatchers(): void {
  for (const off of watchers.values()) off()
  watchers.clear()
}

function startCooldown(ms: number): void {
  if (cooldownTimer) clearInterval(cooldownTimer)
  cooldown.value = Math.max(1, Math.ceil(ms / 1000))
  cooldownTimer = setInterval(() => {
    cooldown.value -= 1
    if (cooldown.value <= 0 && cooldownTimer) {
      clearInterval(cooldownTimer)
      cooldownTimer = null
    }
  }, 1_000)
}

async function submit(): Promise<void> {
  if (!auth.isLoggedIn) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  if (!problem.value) return
  if (!code.value.trim()) {
    ElMessage.warning('请先编写代码')
    return
  }
  if (!idempotencyKey.value) {
    idempotencyKey.value = newIdempotencyKey()
  }
  submitting.value = true
  try {
    const accepted = await createSubmission({
      problemId: problem.value.id,
      language: language.value,
      code: code.value,
      idempotencyKey: idempotencyKey.value,
    })
    // 成功后换新键；失败保留旧键，重试复用同一个幂等键。
    idempotencyKey.value = null
    submissionStore.track(accepted)
    activePublicId.value = accepted.publicId
    recent.value.unshift({
      publicId: accepted.publicId,
      problemId: problem.value.id,
      problemTitle: problem.value.title,
      language: language.value,
      status: accepted.status,
      judgeTimeMs: null,
      judgeMemoryKb: null,
      createdAt: accepted.createdAt,
    })
    watchSubmission(accepted.publicId)
    ElMessage.success('已提交，正在判题')
  } catch (error) {
    if (error instanceof ApiError && error.code === 10004) {
      startCooldown(error.retryAfterMs ?? 1_000)
    }
  } finally {
    submitting.value = false
  }
}

async function toggleFavorite(): Promise<void> {
  if (!problem.value) return
  if (!auth.isLoggedIn) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  try {
    if (problem.value.favorited) {
      await unfavoriteProblem(problem.value.id)
      problem.value.favorited = false
      ElMessage.success('已取消收藏')
    } else {
      await favoriteProblem(problem.value.id)
      problem.value.favorited = true
      ElMessage.success('收藏成功')
    }
  } catch {
    // 错误提示由请求层统一处理。
  }
}

async function copy(text?: string | null): Promise<void> {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制')
  } catch {
    ElMessage.warning('复制失败，请手动选择文本')
  }
}

onMounted(async () => {
  await auth.restore()
  await loadProblem()
  await loadRecent()
})

watch(
  () => props.id,
  async () => {
    stopAllWatchers()
    activePublicId.value = null
    recent.value = []
    await loadProblem()
    await loadRecent()
  },
)

onBeforeUnmount(() => {
  stopAllWatchers()
  if (cooldownTimer) clearInterval(cooldownTimer)
})
</script>

<style scoped>
.problem-id {
  color: var(--el-text-color-secondary);
  font-weight: 400;
}
.problem-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 8px;
}
.problem-actions {
  display: flex;
  gap: 8px;
}
.statement-card {
  min-height: 420px;
}
.statement-section {
  margin-bottom: 24px;
}
.statement-section h3 {
  margin: 0 0 10px;
  font-size: 16px;
}
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.statement-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  border-top: 1px solid var(--el-border-color-lighter);
  padding-top: 14px;
}
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.login-alert {
  margin-bottom: 12px;
}
.submit-button {
  width: 100%;
  margin-top: 12px;
}
.submit-hint {
  display: block;
  margin-top: 8px;
}
.result-card {
  margin-top: 16px;
  background: var(--el-fill-color-lighter);
}
.result-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}
.result-meta {
  display: flex;
  gap: 20px;
  color: var(--el-text-color-regular);
  font-size: 13px;
  margin-bottom: 8px;
}
.result-link {
  color: var(--el-color-primary);
  font-size: 13px;
  text-decoration: none;
}
.result-link:hover {
  text-decoration: underline;
}
@media (max-width: 1200px) {
  .submit-card {
    margin-top: 16px;
  }
}
</style>
