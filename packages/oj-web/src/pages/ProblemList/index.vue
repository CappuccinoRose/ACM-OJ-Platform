<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">题目列表</h2>
        <p class="page-subtitle">按关键字、难度和标签筛选，点击题目开始作答。</p>
      </div>
    </div>

    <el-card shadow="never">
      <div class="filter-bar">
        <el-input v-model="filters.keyword" placeholder="搜索题目标题" clearable @keyup.enter="search" />
        <el-select v-model="filters.difficulty" placeholder="难度" clearable>
          <el-option v-for="item in DIFFICULTY_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-select v-model="filters.tagId" placeholder="标签" clearable filterable>
          <el-option v-for="tag in tags" :key="tag.id" :label="tag.name" :value="tag.id" />
        </el-select>
        <el-button type="primary" :loading="loading" @click="search">查询</el-button>
        <el-button @click="resetFilters">重置</el-button>
      </div>
    </el-card>

    <el-card shadow="never">
      <el-table :data="items" v-loading="loading" empty-text="没有符合条件的题目" @row-click="openProblem">
        <el-table-column prop="id" label="编号" width="90" />
        <el-table-column label="标题" min-width="240">
          <template #default="{ row }">
            <router-link class="table-link" :to="`/problems/${row.id}`" @click.stop>{{ row.title }}</router-link>
          </template>
        </el-table-column>
        <el-table-column label="难度" width="100">
          <template #default="{ row }">
            <DifficultyTag :difficulty="row.difficulty" />
          </template>
        </el-table-column>
        <el-table-column label="标签" min-width="200">
          <template #default="{ row }">
            <div class="tag-list">
              <el-tag v-for="tag in row.tags" :key="tag.id" size="small" effect="plain">{{ tag.name }}</el-tag>
              <span v-if="row.tags.length === 0" class="muted">-</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="通过率" width="110">
          <template #default="{ row }">{{ formatPercent(row.acceptanceRate) }}</template>
        </el-table-column>
        <el-table-column prop="submitCount" label="提交数" width="100" />
        <el-table-column label="更新时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
        </el-table-column>
      </el-table>
      <div class="pager">
        <el-pagination
          v-model:current-page="filters.page"
          v-model:page-size="filters.pageSize"
          :total="total"
          :page-sizes="[10, 20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="onSizeChange"
        />
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { listProblems, listTags } from '@/api/problem'
import { DIFFICULTY_OPTIONS } from '@/constants/meta'
import { formatDateTime, formatPercent } from '@/utils/format'
import type { Difficulty, ProblemSummary, Tag } from '@/types/api'
import DifficultyTag from '@/components/common/DifficultyTag.vue'

const router = useRouter()
const items = ref<ProblemSummary[]>([])
const tags = ref<Tag[]>([])
const total = ref(0)
const loading = ref(false)

const filters = reactive<{
  keyword: string
  difficulty: Difficulty | ''
  tagId: number | ''
  page: number
  pageSize: number
}>({
  keyword: '',
  difficulty: '',
  tagId: '',
  page: 1,
  pageSize: 20,
})

async function load(): Promise<void> {
  loading.value = true
  try {
    const result = await listProblems({
      page: filters.page,
      pageSize: filters.pageSize,
      keyword: filters.keyword || undefined,
      difficulty: filters.difficulty || undefined,
      tagId: filters.tagId || undefined,
    })
    items.value = result.items
    total.value = result.total
  } catch {
    items.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

function search(): void {
  filters.page = 1
  void load()
}

function onSizeChange(): void {
  filters.page = 1
  void load()
}

function resetFilters(): void {
  filters.keyword = ''
  filters.difficulty = ''
  filters.tagId = ''
  filters.page = 1
  void load()
}

function openProblem(row: ProblemSummary): void {
  void router.push(`/problems/${row.id}`)
}

onMounted(async () => {
  void load()
  try {
    tags.value = await listTags()
  } catch {
    tags.value = []
  }
})
</script>

<style scoped>
.table-link {
  color: var(--el-color-primary);
  text-decoration: none;
  font-weight: 500;
}
.table-link:hover {
  text-decoration: underline;
}
.tag-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
</style>
