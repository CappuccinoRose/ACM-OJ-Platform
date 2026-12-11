<template>
  <div class="page">
    <div class="page-head">
      <div>
        <el-button text @click="router.back()">← 返回</el-button>
        <h2 class="page-title">提交详情</h2>
      </div>
      <el-button :loading="loading" @click="load()">刷新</el-button>
    </div>

    <el-skeleton v-if="loading && !detail" :rows="8" animated />
    <el-result v-else-if="notFound" icon="warning" title="提交不存在" sub-title="该提交可能不存在，或不属于当前用户。">
      <template #extra>
        <el-button type="primary" @click="router.push('/submissions')">返回我的提交</el-button>
      </template>
    </el-result>

    <template v-else-if="detail">
      <el-card shadow="never">
        <div class="detail-head">
          <div class="detail-head__left">
            <StatusTag :status="detail.status" />
            <span class="detail-id">{{ detail.publicId }}</span>
            <el-tag v-if="!isTerminalStatus(detail.status)" size="small" type="info" effect="plain">
              判题中，结果自动更新
            </el-tag>
          </div>
          <router-link class="detail-link" :to="`/problems/${detail.problemId}`">
            #{{ detail.problemId }} {{ detail.problemTitle }}
          </router-link>
        </div>

        <el-descriptions :column="3" border class="detail-desc">
          <el-descriptions-item label="语言">{{ LANGUAGE_LABEL[detail.language] }}</el-descriptions-item>
          <el-descriptions-item label="提交时间">{{ formatDateTime(detail.createdAt) }}</el-descriptions-item>
          <el-descriptions-item label="耗时">{{ formatDuration(detail.judgeTimeMs) }}</el-descriptions-item>
          <el-descriptions-item label="内存">{{ formatMemory(detail.judgeMemoryKb) }}</el-descriptions-item>
          <el-descriptions-item label="开始判题">{{ formatDateTime(detail.judgeStartedAt) }}</el-descriptions-item>
          <el-descriptions-item label="结束判题">{{ formatDateTime(detail.judgeFinishedAt) }}</el-descriptions-item>
          <el-descriptions-item label="时间限制">{{ detail.timeLimitMs }} ms</el-descriptions-item>
          <el-descriptions-item label="内存限制">{{ detail.memoryLimitMb }} MB</el-descriptions-item>
          <el-descriptions-item label="用例版本">
            v{{ detail.caseVersion }}（{{ detail.caseCount }} 个用例）
          </el-descriptions-item>
        </el-descriptions>

        <el-alert
          v-if="detail.errorMessage"
          class="error-alert"
          type="error"
          :closable="false"
          :title="detail.errorMessage"
        />
        <el-alert
          v-if="detail.detailsTruncated"
          class="error-alert"
          type="warning"
          :closable="false"
          title="逐用例结果超过 50 条，仅展示前 50 条。"
        />
      </el-card>

      <el-card v-if="details.length > 0" shadow="never">
        <template #header>逐用例结果</template>
        <el-table :data="details" size="small">
          <el-table-column prop="caseNo" label="用例" width="100" />
          <el-table-column label="状态" width="140">
            <template #default="{ row }"><StatusTag :status="row.status" /></template>
          </el-table-column>
          <el-table-column label="耗时" width="120">
            <template #default="{ row }">{{ formatDuration(row.timeMs) }}</template>
          </el-table-column>
          <el-table-column label="内存">
            <template #default="{ row }">{{ formatMemory(row.memoryKb) }}</template>
          </el-table-column>
        </el-table>
      </el-card>

      <el-card shadow="never">
        <template #header>
          <div class="code-head">
            <span>提交代码</span>
            <el-text size="small" type="info">{{ detail.codeLength }} 字符</el-text>
          </div>
        </template>
        <CodeEditor :model-value="detail.code" :language="detail.language" readonly height="380px" />
      </el-card>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { getSubmission } from '@/api/submission'
import { isTerminalStatus, subscribeSubmission } from '@/api/ws'
import { LANGUAGE_LABEL } from '@/constants/meta'
import { formatDateTime, formatDuration, formatMemory } from '@/utils/format'
import type { SubmissionDetail } from '@/types/api'
import StatusTag from '@/components/common/StatusTag.vue'
import CodeEditor from '@/components/CodeEditor/index.vue'

const props = defineProps<{ publicId: string }>()

const router = useRouter()
const detail = ref<SubmissionDetail | null>(null)
const loading = ref(false)
const notFound = ref(false)
let stopWatch: (() => void) | null = null

const details = computed(() => detail.value?.details ?? [])

async function load(silent = false): Promise<void> {
  if (!silent) loading.value = true
  try {
    detail.value = await getSubmission(props.publicId, { silentError: silent })
    notFound.value = false
    if (!isTerminalStatus(detail.value.status)) {
      startWatch(detail.value.publicId)
    } else {
      stopWatching()
    }
  } catch {
    if (!silent) {
      detail.value = null
      notFound.value = true
    }
  } finally {
    loading.value = false
  }
}

function stopWatching(): void {
  stopWatch?.()
  stopWatch = null
}

function startWatch(publicId: string): void {
  if (stopWatch) return
  stopWatch = subscribeSubmission(publicId, (update) => {
    if (update.detail) {
      detail.value = update.detail
    } else if (detail.value) {
      detail.value = {
        ...detail.value,
        status: update.status,
        judgeTimeMs: update.judgeTimeMs ?? detail.value.judgeTimeMs,
        judgeMemoryKb: update.judgeMemoryKb ?? detail.value.judgeMemoryKb,
      }
    }
    if (isTerminalStatus(update.status)) {
      stopWatching()
      if (!update.detail) {
        void load(true)
      }
    }
  })
}

onMounted(() => {
  void load()
})

watch(
  () => props.publicId,
  () => {
    stopWatching()
    detail.value = null
    void load()
  },
)

onBeforeUnmount(stopWatching)
</script>

<style scoped>
.detail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}
.detail-head__left {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.detail-id {
  font-family: 'JetBrains Mono', Consolas, monospace;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}
.detail-link {
  color: var(--el-color-primary);
  text-decoration: none;
  font-weight: 500;
}
.detail-link:hover {
  text-decoration: underline;
}
.error-alert {
  margin-top: 16px;
}
.code-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
</style>
