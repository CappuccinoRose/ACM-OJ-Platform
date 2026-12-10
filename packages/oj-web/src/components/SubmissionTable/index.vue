<template>
  <el-table :data="items" v-loading="loading" empty-text="暂无提交记录" @row-click="openDetail">
    <el-table-column label="状态" width="120">
      <template #default="{ row }">
        <StatusTag :status="row.status" />
      </template>
    </el-table-column>
    <el-table-column v-if="showProblem" label="题目" min-width="200">
      <template #default="{ row }">
        <router-link class="table-link" :to="`/problems/${row.problemId}`" @click.stop>
          #{{ row.problemId }} {{ row.problemTitle }}
        </router-link>
      </template>
    </el-table-column>
    <el-table-column label="语言" width="100">
      <template #default="{ row }">{{ languageLabel(row.language) }}</template>
    </el-table-column>
    <el-table-column label="耗时" width="110">
      <template #default="{ row }">{{ formatDuration(row.judgeTimeMs) }}</template>
    </el-table-column>
    <el-table-column label="内存" width="120">
      <template #default="{ row }">{{ formatMemory(row.judgeMemoryKb) }}</template>
    </el-table-column>
    <el-table-column label="提交时间" width="180">
      <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
    </el-table-column>
    <el-table-column label="操作" width="90" fixed="right">
      <template #default="{ row }">
        <router-link class="table-link" :to="`/submissions/${row.publicId}`" @click.stop>详情</router-link>
      </template>
    </el-table-column>
  </el-table>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'
import type { SubmissionSummary } from '@/types/api'
import { languageLabel } from '@/constants/meta'
import { formatDateTime, formatDuration, formatMemory } from '@/utils/format'
import StatusTag from '@/components/common/StatusTag.vue'

withDefaults(
  defineProps<{
    items: SubmissionSummary[]
    loading?: boolean
    showProblem?: boolean
  }>(),
  {
    loading: false,
    showProblem: true,
  },
)

const router = useRouter()

function openDetail(row: SubmissionSummary): void {
  void router.push(`/submissions/${row.publicId}`)
}
</script>

<style scoped>
.table-link {
  color: var(--el-color-primary);
  text-decoration: none;
}
.table-link:hover {
  text-decoration: underline;
}
</style>
