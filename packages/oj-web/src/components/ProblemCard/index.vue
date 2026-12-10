<template>
  <el-card class="problem-card" shadow="hover">
    <div class="problem-card__head">
      <router-link class="problem-card__title" :to="`/problems/${problem.id}`">
        <span class="problem-card__id">#{{ problem.id }}</span>
        {{ problem.title }}
      </router-link>
      <DifficultyTag :difficulty="problem.difficulty" />
    </div>
    <div class="problem-card__meta">
      <el-text size="small" type="info">通过率 {{ formatPercent(problem.acceptanceRate) }}</el-text>
      <el-text size="small" type="info">提交 {{ problem.submitCount }}</el-text>
      <el-text size="small" type="info">通过 {{ problem.acceptedCount }}</el-text>
    </div>
    <div class="problem-card__tags">
      <el-tag v-for="tag in problem.tags" :key="tag.id" size="small" effect="plain">{{ tag.name }}</el-tag>
      <el-text v-if="problem.tags.length === 0" size="small" type="info">暂无标签</el-text>
    </div>
    <div v-if="$slots.actions" class="problem-card__actions">
      <slot name="actions" />
    </div>
  </el-card>
</template>

<script setup lang="ts">
import type { ProblemSummary } from '@/types/api'
import { formatPercent } from '@/utils/format'
import DifficultyTag from '@/components/common/DifficultyTag.vue'

defineProps<{ problem: ProblemSummary }>()
</script>

<style scoped>
.problem-card {
  height: 100%;
}
.problem-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}
.problem-card__title {
  color: var(--el-text-color-primary);
  font-size: 16px;
  font-weight: 600;
  text-decoration: none;
}
.problem-card__title:hover {
  color: var(--el-color-primary);
}
.problem-card__id {
  color: var(--el-text-color-secondary);
  font-weight: 400;
  margin-right: 6px;
}
.problem-card__meta {
  display: flex;
  gap: 16px;
  margin-bottom: 10px;
}
.problem-card__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.problem-card__actions {
  margin-top: 12px;
  border-top: 1px solid var(--el-border-color-lighter);
  padding-top: 10px;
}
</style>
