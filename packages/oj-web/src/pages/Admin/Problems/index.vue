<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">题目管理</h2>
        <p class="page-subtitle">支持草稿、发布、下架与逻辑删除；发布前请确认题面完整且已上传用例。</p>
      </div>
      <el-button type="primary" @click="openCreate">新建题目</el-button>
    </div>

    <el-card shadow="never">
      <div class="filter-bar">
        <el-input v-model="filters.keyword" placeholder="搜索标题" clearable @keyup.enter="search" />
        <el-select v-model="filters.status" placeholder="状态" clearable>
          <el-option v-for="item in PROBLEM_STATUS_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-select v-model="filters.difficulty" placeholder="难度" clearable>
          <el-option v-for="item in DIFFICULTY_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
        <el-button type="primary" :loading="loading" @click="search">查询</el-button>
        <el-button @click="resetFilters">重置</el-button>
      </div>
    </el-card>

    <el-card shadow="never">
      <el-table :data="items" v-loading="loading" empty-text="暂无题目">
        <el-table-column prop="id" label="编号" width="80" />
        <el-table-column label="标题" min-width="220">
          <template #default="{ row }">
            <router-link class="table-link" :to="`/admin/problems/${row.id}`">{{ row.title }}</router-link>
          </template>
        </el-table-column>
        <el-table-column label="难度" width="90">
          <template #default="{ row }"><DifficultyTag :difficulty="row.difficulty" /></template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag size="small" :type="problemStatusType(row.status)" effect="plain">
              {{ problemStatusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="标签" min-width="160">
          <template #default="{ row }">
            <div class="tag-list">
              <el-tag v-for="tag in row.tags" :key="tag.id" size="small" effect="plain">{{ tag.name }}</el-tag>
              <span v-if="row.tags.length === 0" class="muted">-</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="submitCount" label="提交" width="80" />
        <el-table-column label="更新时间" width="170">
          <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{ row }">
            <el-button text size="small" @click="router.push(`/admin/problems/${row.id}`)">编辑</el-button>
            <el-button v-if="row.status !== 'PUBLISHED'" text size="small" @click="onPublish(row as ProblemSummary)">发布</el-button>
            <el-button v-else text size="small" @click="onUnpublish(row as ProblemSummary)">下架</el-button>
            <el-button text size="small" type="danger" @click="onDelete(row as ProblemSummary)">删除</el-button>
          </template>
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

    <el-dialog v-model="createVisible" title="新建题目草稿" width="520px">
      <el-form ref="createFormRef" :model="createForm" :rules="createRules" label-width="90px">
        <el-form-item label="标题" prop="title">
          <el-input v-model="createForm.title" maxlength="100" show-word-limit placeholder="题目名称" />
        </el-form-item>
        <el-form-item label="难度" prop="difficulty">
          <el-select v-model="createForm.difficulty" style="width: 100%">
            <el-option v-for="item in DIFFICULTY_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="题目描述" prop="description">
          <el-input
            v-model="createForm.description"
            type="textarea"
            :rows="6"
            placeholder="支持 Markdown 与 KaTeX 公式"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">创建并编辑</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import {
  adminCreateProblem,
  adminDeleteProblem,
  adminGetTestCaseMeta,
  adminListProblems,
  adminPublishProblem,
  adminUnpublishProblem,
} from '@/api/admin'
import { ApiError } from '@/api/request'
import {
  DIFFICULTY_OPTIONS,
  PROBLEM_STATUS_OPTIONS,
  problemStatusLabel,
  problemStatusType,
} from '@/constants/meta'
import { formatDateTime } from '@/utils/format'
import type { Difficulty, ProblemStatus, ProblemSummary, ProblemUpsertRequest } from '@/types/api'
import DifficultyTag from '@/components/common/DifficultyTag.vue'

const router = useRouter()
const items = ref<ProblemSummary[]>([])
const total = ref(0)
const loading = ref(false)

const filters = reactive<{
  keyword: string
  status: ProblemStatus | ''
  difficulty: Difficulty | ''
  page: number
  pageSize: number
}>({
  keyword: '',
  status: '',
  difficulty: '',
  page: 1,
  pageSize: 20,
})

async function load(): Promise<void> {
  loading.value = true
  try {
    const result = await adminListProblems({
      page: filters.page,
      pageSize: filters.pageSize,
      keyword: filters.keyword || undefined,
      status: filters.status || undefined,
      difficulty: filters.difficulty || undefined,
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
  filters.status = ''
  filters.difficulty = ''
  filters.page = 1
  void load()
}

async function onPublish(row: ProblemSummary): Promise<void> {
  try {
    const meta = await adminGetTestCaseMeta(row.id).catch(() => null)
    if (!meta || meta.caseCount === 0) {
      await ElMessageBox.confirm('当前题目尚未上传评测用例，发布可能被后端拒绝。仍要继续吗？', '完整性提示', {
        type: 'warning',
        confirmButtonText: '继续发布',
        cancelButtonText: '取消',
      })
    } else {
      await ElMessageBox.confirm(`确认发布《${row.title}》？`, '发布题目', {
        type: 'info',
        confirmButtonText: '发布',
        cancelButtonText: '取消',
      })
    }
    await adminPublishProblem(row.id)
    ElMessage.success('发布成功')
    await load()
  } catch (error) {
    if (error instanceof ApiError && error.code === 30002 && error.missingFields?.length) {
      ElMessage.warning(`缺少：${error.missingFields.join('、')}`)
    }
  }
}

async function onUnpublish(row: ProblemSummary): Promise<void> {
  try {
    await ElMessageBox.confirm(`确认下架《${row.title}》？下架后普通用户不可见。`, '下架题目', {
      type: 'warning',
      confirmButtonText: '下架',
      cancelButtonText: '取消',
    })
    await adminUnpublishProblem(row.id)
    ElMessage.success('已下架')
    await load()
  } catch {
    // 取消或错误提示由请求层处理。
  }
}

async function onDelete(row: ProblemSummary): Promise<void> {
  try {
    await ElMessageBox.confirm(`确认删除《${row.title}》？历史提交仍可查询。`, '删除题目', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
    await adminDeleteProblem(row.id)
    ElMessage.success('已删除')
    await load()
  } catch {
    // 取消或错误提示由请求层处理。
  }
}

const createVisible = ref(false)
const creating = ref(false)
const createFormRef = ref<FormInstance>()
const createForm = reactive<ProblemUpsertRequest>({
  title: '',
  difficulty: 'MEDIUM',
  description: '',
  timeLimitMs: 1000,
  memoryLimitMb: 256,
})

const createRules: FormRules = {
  title: [{ required: true, message: '请输入标题', trigger: 'blur' }],
  difficulty: [{ required: true, message: '请选择难度', trigger: 'change' }],
  description: [{ required: true, message: '请输入题目描述', trigger: 'blur' }],
}

function openCreate(): void {
  createForm.title = ''
  createForm.difficulty = 'MEDIUM'
  createForm.description = ''
  createForm.timeLimitMs = 1000
  createForm.memoryLimitMb = 256
  createVisible.value = true
}

async function submitCreate(): Promise<void> {
  const form = createFormRef.value
  if (!form) return
  const valid = await form.validate().catch(() => false)
  if (!valid) return
  creating.value = true
  try {
    const created = await adminCreateProblem({
      title: createForm.title.trim(),
      difficulty: createForm.difficulty,
      description: createForm.description,
      timeLimitMs: createForm.timeLimitMs,
      memoryLimitMb: createForm.memoryLimitMb,
    })
    ElMessage.success('草稿已创建')
    createVisible.value = false
    void router.push(`/admin/problems/${created.id}`)
  } catch {
    // 错误提示由请求层处理。
  } finally {
    creating.value = false
  }
}

onMounted(() => {
  void load()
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
