<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">全量提交</h2>
        <p class="page-subtitle">管理员可查看所有用户的提交，支持按用户、题目、状态、语言与时间筛选。</p>
      </div>
      <el-button :loading="loading" @click="load(true)">刷新</el-button>
    </div>

    <el-card shadow="never">
      <div class="filter-bar">
        <el-input-number v-model="filters.userId" :min="1" :controls="false" placeholder="用户编号" />
        <el-input-number v-model="filters.problemId" :min="1" :controls="false" placeholder="题目编号" />
        <el-select v-model="filters.status" placeholder="状态" clearable>
          <el-option v-for="item in SUBMISSION_STATUS_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-select v-model="filters.language" placeholder="语言" clearable>
          <el-option v-for="item in LANGUAGE_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-date-picker
          v-model="dateRange"
          type="datetimerange"
          range-separator="至"
          start-placeholder="开始时间"
          end-placeholder="结束时间"
        />
        <el-button type="primary" @click="load(true)">查询</el-button>
        <el-button @click="reset">重置</el-button>
      </div>
    </el-card>

    <el-card shadow="never">
      <SubmissionTable :items="items" :loading="loading" />
      <div class="load-more">
        <el-button v-if="nextCursor" :loading="loading" @click="load(false)">加载更多</el-button>
        <el-text v-else size="small" type="info">没有更多提交了</el-text>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { adminListSubmissions } from '@/api/admin'
import { LANGUAGE_OPTIONS, SUBMISSION_STATUS_OPTIONS } from '@/constants/meta'
import type { Language, SubmissionStatus, SubmissionSummary } from '@/types/api'
import SubmissionTable from '@/components/SubmissionTable/index.vue'

const items = ref<SubmissionSummary[]>([])
const nextCursor = ref<string | null>(null)
const loading = ref(false)
const dateRange = ref<[Date, Date] | null>(null)

const filters = reactive<{
  userId: number | undefined
  problemId: number | undefined
  status: SubmissionStatus | ''
  language: Language | ''
}>({
  userId: undefined,
  problemId: undefined,
  status: '',
  language: '',
})

async function load(reset: boolean): Promise<void> {
  loading.value = true
  try {
    const result = await adminListSubmissions({
      userId: filters.userId && filters.userId > 0 ? filters.userId : undefined,
      problemId: filters.problemId && filters.problemId > 0 ? filters.problemId : undefined,
      status: filters.status || undefined,
      language: filters.language || undefined,
      from: dateRange.value?.[0]?.toISOString(),
      to: dateRange.value?.[1]?.toISOString(),
      cursor: reset ? undefined : nextCursor.value ?? undefined,
      pageSize: 20,
    })
    items.value = reset ? result.items : [...items.value, ...result.items]
    nextCursor.value = result.nextCursor
  } catch {
    if (reset) {
      items.value = []
      nextCursor.value = null
    }
  } finally {
    loading.value = false
  }
}

function reset(): void {
  filters.userId = undefined
  filters.problemId = undefined
  filters.status = ''
  filters.language = ''
  dateRange.value = null
  void load(true)
}

onMounted(() => {
  void load(true)
})
</script>

<style scoped>
.load-more {
  display: flex;
  justify-content: center;
  margin-top: 16px;
}
.filter-bar :deep(.el-input-number) {
  width: 150px;
}
.filter-bar :deep(.el-date-editor) {
  width: 360px;
}
</style>
