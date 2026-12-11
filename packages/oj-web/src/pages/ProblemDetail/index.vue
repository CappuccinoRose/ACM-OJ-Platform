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
      <div ref="workbenchRef" class="workbench" :class="{ 'workbench--dragging': dragging }">
        <section class="workbench__pane workbench__statement" :style="{ flexBasis: `${statementWidth}%` }">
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
        </section>

        <div
          class="workbench__divider"
          role="separator"
          aria-orientation="vertical"
          aria-label="拖动调整题面与代码区宽度"
          @pointerdown="onDividerPointerDown"
        >
          <span class="workbench__divider-bar" />
        </div>

        <section class="workbench__pane workbench__code">
          <el-card shadow="never" class="code-card">
            <template #header>
              <div class="card-header">
                <span>代码</span>
                <el-select v-model="language" size="small" style="width: 120px">
                  <el-option v-for="item in LANGUAGE_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
                </el-select>
              </div>
            </template>
            <el-alert
              v-if="!auth.isLoggedIn"
              type="info"
              :closable="false"
              title="登录后即可自测运行与提交代码"
              description="提交记录和判题结果只对本人可见。"
              class="login-alert"
            />
            <CodeEditor v-model="code" :language="language" height="clamp(240px, calc(100vh - 620px), 560px)" />

            <div class="run-actions">
              <el-button :loading="running" @click="runSelfTest">自测运行</el-button>
              <el-button type="primary" :loading="submitting" :disabled="cooldown > 0" @click="submit">
                {{ cooldown > 0 ? `${cooldown} 秒后可再次提交` : '提交代码' }}
              </el-button>
              <el-text size="small" type="info">自测只运行一次，不产生提交记录</el-text>
            </div>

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

          <el-card shadow="never" class="testcase-card">
            <template #header>
              <div class="card-header">
                <span>自测用例</span>
                <el-button text size="small" @click="resetSample">恢复样例</el-button>
              </div>
            </template>
            <div class="testcase-grid">
              <label class="testcase-field">
                <span class="testcase-label">输入</span>
                <el-input
                  v-model="testInput"
                  type="textarea"
                  :rows="5"
                  resize="vertical"
                  placeholder="默认使用题目样例输入，可自行修改"
                />
              </label>
              <label class="testcase-field">
                <span class="testcase-label">期望输出（可选，仅用于本地比对）</span>
                <el-input
                  v-model="testExpected"
                  type="textarea"
                  :rows="5"
                  resize="vertical"
                  placeholder="填写后会把运行输出与期望输出做比对"
                />
              </label>
            </div>

            <el-alert
              v-if="runError"
              type="error"
              :closable="false"
              :title="runError"
              class="run-alert"
            />
            <template v-if="runResult">
              <div class="run-summary">
                <StatusTag :status="runResult.status" />
                <span>耗时：{{ runResult.timeMs }} ms</span>
                <span>内存：{{ runResult.memoryKb }} KB</span>
                <span>退出码：{{ runResult.exitCode }}</span>
                <el-tag v-if="runResult.truncated" size="small" type="warning" effect="plain">输出已截断</el-tag>
                <el-tag
                  v-if="expectedMatched !== null"
                  size="small"
                  :type="expectedMatched ? 'success' : 'danger'"
                  effect="plain"
                >
                  {{ expectedMatched ? '与期望输出一致' : '与期望输出不一致' }}
                </el-tag>
              </div>
              <div class="run-block">
                <span class="run-block__title">标准输出</span>
                <pre class="run-block__content">{{ runResult.stdout || '（无输出）' }}</pre>
              </div>
              <div v-if="runResult.stderr" class="run-block">
                <span class="run-block__title">标准错误</span>
                <pre class="run-block__content run-block__content--stderr">{{ runResult.stderr }}</pre>
              </div>
            </template>
            <el-empty v-else-if="!runError" description="点击「自测运行」查看输出" :image-size="64" />
          </el-card>
        </section>
      </div>

      <el-card shadow="never" class="recent-card">
        <template #header>
          <div class="card-header">
            <span>最近提交</span>
            <el-button text size="small" @click="loadRecent()">刷新</el-button>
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
import { favoriteProblem, getProblem, unfavoriteProblem } from '@/api/problem'
import { createSubmission, getSubmission, listSubmissions, runCode } from '@/api/submission'
import { ApiError } from '@/api/request'
import { isTerminalStatus, subscribeSubmission } from '@/api/ws'
import { useAuthStore } from '@/store/auth'
import { useSubmissionStore } from '@/store/submission'
import { LANGUAGE_OPTIONS, PROBLEM_STATUS_LABEL } from '@/constants/meta'
import { formatDuration, formatMemory, formatPercent } from '@/utils/format'
import { newIdempotencyKey } from '@/utils/idempotency'
import type { Language, ProblemDetail, RunResult, SubmissionDetail, SubmissionSummary } from '@/types/api'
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

// ---- 可拖拽分栏 ----
const SPLIT_STORAGE_KEY = 'oj.workbench.split'
const MIN_SPLIT = 28
const MAX_SPLIT = 72

const workbenchRef = ref<HTMLElement | null>(null)
const statementWidth = ref(readSplit())
const dragging = ref(false)

function readSplit(): number {
  const stored = Number(localStorage.getItem(SPLIT_STORAGE_KEY))
  if (!Number.isFinite(stored) || stored < MIN_SPLIT || stored > MAX_SPLIT) return 50
  return stored
}

function onDividerPointerDown(event: PointerEvent): void {
  dragging.value = true
  document.body.classList.add('is-resizing')
  window.addEventListener('pointermove', onDividerPointerMove)
  window.addEventListener('pointerup', stopDragging, { once: true })
  event.preventDefault()
}

function onDividerPointerMove(event: PointerEvent): void {
  const element = workbenchRef.value
  if (!element) return
  const rect = element.getBoundingClientRect()
  if (rect.width === 0) return
  const percent = ((event.clientX - rect.left) / rect.width) * 100
  statementWidth.value = Math.min(MAX_SPLIT, Math.max(MIN_SPLIT, Math.round(percent)))
}

function stopDragging(): void {
  if (!dragging.value) return
  dragging.value = false
  document.body.classList.remove('is-resizing')
  window.removeEventListener('pointermove', onDividerPointerMove)
  localStorage.setItem(SPLIT_STORAGE_KEY, String(statementWidth.value))
}

// ---- 自测运行 ----
const running = ref(false)
const runResult = ref<RunResult | null>(null)
const runError = ref('')
const testInput = ref('')
const testExpected = ref('')

function normalizeOutput(text: string): string {
  return text
    .replace(/\r\n/g, '\n')
    .split('\n')
    .map((line) => line.replace(/[ \t]+$/, ''))
    .join('\n')
    .replace(/\n+$/, '')
    .trim()
}

const expectedMatched = computed<boolean | null>(() => {
  if (!runResult.value || !testExpected.value.trim()) return null
  return normalizeOutput(runResult.value.stdout) === normalizeOutput(testExpected.value)
})

function resetSample(): void {
  testInput.value = problem.value?.sampleInput ?? ''
  testExpected.value = problem.value?.sampleOutput ?? ''
  runResult.value = null
  runError.value = ''
}

async function runSelfTest(): Promise<void> {
  if (!auth.isLoggedIn) {
    void router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }
  if (!problem.value) return
  if (!code.value.trim()) {
    ElMessage.warning('请先编写代码')
    return
  }
  running.value = true
  runError.value = ''
  try {
    runResult.value = await runCode({
      problemId: problem.value.id,
      language: language.value,
      code: code.value,
      stdin: testInput.value,
    })
  } catch (error) {
    runResult.value = null
    runError.value = error instanceof ApiError ? error.message : '自测运行失败，请稍后重试'
  } finally {
    running.value = false
  }
}

// ---- 题目数据与提交 ----
async function loadProblem(): Promise<void> {
  loading.value = true
  notFound.value = false
  try {
    problem.value = await getProblem(Number(props.id))
    resetSample()
  } catch {
    problem.value = null
    notFound.value = true
  } finally {
    loading.value = false
  }
}

async function loadRecent(problemId?: number): Promise<void> {
  const id = problemId ?? problem.value?.id
  if (!auth.isLoggedIn || !id) return
  recentLoading.value = true
  try {
    const result = await listSubmissions({ problemId: id, pageSize: 10 })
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
  // 题目与提交记录并行拉取，避免串行等待。
  await Promise.all([auth.restore(), loadProblem(), loadRecent(Number(props.id))])
})

watch(
  () => props.id,
  async (id) => {
    stopAllWatchers()
    activePublicId.value = null
    recent.value = []
    runResult.value = null
    runError.value = ''
    await Promise.all([loadProblem(), loadRecent(Number(id))])
  },
)

onBeforeUnmount(() => {
  stopAllWatchers()
  stopDragging()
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

.workbench {
  display: flex;
  align-items: stretch;
}
.workbench--dragging {
  user-select: none;
  cursor: col-resize;
}
.workbench__pane {
  min-width: 0;
}
.workbench__statement {
  flex-grow: 0;
  flex-shrink: 0;
}
.workbench__code {
  flex: 1 1 0;
}
.workbench__divider {
  flex: 0 0 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: col-resize;
  touch-action: none;
}
.workbench__divider-bar {
  width: 4px;
  height: 48px;
  border-radius: 999px;
  background: var(--el-border-color);
  transition: background 0.15s ease;
}
.workbench__divider:hover .workbench__divider-bar,
.workbench--dragging .workbench__divider-bar {
  background: var(--el-color-primary);
}

.statement-card {
  height: 100%;
}
.statement-card :deep(.el-card__body) {
  max-height: calc(100vh - 260px);
  overflow: auto;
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
.run-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 12px;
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

.testcase-card {
  margin-top: 16px;
}
.testcase-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
}
.testcase-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.testcase-label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.run-alert {
  margin-top: 12px;
}
.run-summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 14px;
  margin-top: 14px;
  font-size: 13px;
  color: var(--el-text-color-regular);
}
.run-block {
  margin-top: 10px;
}
.run-block__title {
  display: block;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-bottom: 4px;
}
.run-block__content {
  margin: 0;
  padding: 10px;
  max-height: 220px;
  overflow: auto;
  border-radius: 6px;
  background: var(--el-fill-color-light);
  color: var(--el-text-color-primary);
  font-family: var(--oj-font-mono, 'JetBrains Mono', Consolas, monospace);
  font-size: 12px;
  white-space: pre-wrap;
  word-break: break-all;
}
.run-block__content--stderr {
  color: var(--el-color-danger);
}
.recent-card {
  margin-top: 16px;
}

@media (max-width: 1100px) {
  .workbench {
    flex-direction: column;
  }
  .workbench__divider {
    display: none;
  }
  .workbench__statement,
  .workbench__code {
    flex: 1 1 auto;
    width: 100%;
  }
  .workbench__code {
    margin-top: 16px;
  }
  .statement-card :deep(.el-card__body) {
    max-height: none;
  }
}
</style>
