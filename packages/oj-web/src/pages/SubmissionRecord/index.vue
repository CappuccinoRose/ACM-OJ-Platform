<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">我的提交</h2>
        <p class="page-subtitle">按时间倒序展示本人提交记录，支持状态与语言筛选。</p>
      </div>
      <el-button :loading="loading" @click="load(true)">刷新</el-button>
    </div>

    <el-card shadow="never">
      <div class="filter-bar">
        <el-select v-model="filters.status" placeholder="状态" clearable>
          <el-option v-for="item in SUBMISSION_STATUS_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-select v-model="filters.language" placeholder="语言" clearable>
          <el-option v-for="item in LANGUAGE_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-input-number v-model="problemId" :min="1" :controls="false" placeholder="题目编号" />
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
import { useRoute } from 'vue-router'
import { listSubmissions } from '@/api/submission'
import { LANGUAGE_OPTIONS, SUBMISSION_STATUS_OPTIONS } from '@/constants/meta'
import type { Language, SubmissionStatus, SubmissionSummary } from '@/types/api'
import SubmissionTable from '@/components/SubmissionTable/index.vue'

const route = useRoute()

const items = ref<SubmissionSummary[]>([])
const nextCursor = ref<string | null>(null)
const loading = ref(false)
const problemId = ref<number | undefined>(
  route.query.problemId ? Number(route.query.problemId) : undefined,
)

const filters = reactive<{
  status: SubmissionStatus | ''
  language: Language | ''
}>({
  status: '',
  language: '',
})

async function load(reset: boolean): Promise<void> {
  loading.value = true
  try {
    const result = await listSubmissions({
      status: filters.status || undefined,
      language: filters.language || undefined,
      problemId: problemId.value && problemId.value > 0 ? problemId.value : undefined,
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
  filters.status = ''
  filters.language = ''
  problemId.value = undefined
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
</style>
