<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">我的收藏</h2>
        <p class="page-subtitle">收藏的题目会显示在这里，取消收藏不会影响题目本身。</p>
      </div>
      <el-button :loading="loading" @click="load">刷新</el-button>
    </div>

    <el-skeleton v-if="loading && items.length === 0" :rows="6" animated />
    <el-empty v-else-if="items.length === 0" description="还没有收藏任何题目">
      <el-button type="primary" @click="router.push('/problems')">去浏览题目</el-button>
    </el-empty>
    <template v-else>
      <el-row :gutter="16">
        <el-col v-for="item in items" :key="item.id" :xs="24" :sm="12" :lg="8" class="favorite-col">
          <ProblemCard :problem="item">
            <template #actions>
              <el-button size="small" @click="unfavorite(item)">取消收藏</el-button>
            </template>
          </ProblemCard>
        </el-col>
      </el-row>
      <div class="pager">
        <el-pagination
          v-model:current-page="page"
          :page-size="pageSize"
          :total="total"
          layout="total, prev, pager, next"
          @current-change="load"
        />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { listFavorites, unfavoriteProblem } from '@/api/problem'
import type { ProblemSummary } from '@/types/api'
import ProblemCard from '@/components/ProblemCard/index.vue'

const router = useRouter()
const items = ref<ProblemSummary[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(12)
const loading = ref(false)

async function load(): Promise<void> {
  loading.value = true
  try {
    const result = await listFavorites({ page: page.value, pageSize: pageSize.value })
    items.value = result.items
    total.value = result.total
  } catch {
    items.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

async function unfavorite(problem: ProblemSummary): Promise<void> {
  try {
    await unfavoriteProblem(problem.id)
    ElMessage.success('已取消收藏')
    if (items.value.length === 1 && page.value > 1) {
      page.value -= 1
    }
    await load()
  } catch {
    // 错误提示由请求层统一处理。
  }
}

onMounted(() => {
  void load()
})
</script>

<style scoped>
.favorite-col {
  margin-bottom: 16px;
}
</style>
