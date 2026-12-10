<template>
  <div class="page">
    <div class="page-head">
      <div>
        <el-button text @click="router.push('/admin/problems')">← 返回题目管理</el-button>
        <h2 class="page-title">题目编辑</h2>
        <p class="page-subtitle">题面、限制与用例；用例只保留元信息，修改必须整体重新上传。</p>
      </div>
      <div v-if="problem" class="head-actions">
        <el-tag :type="PROBLEM_STATUS_TYPE[problem.status]" effect="plain">
          {{ PROBLEM_STATUS_LABEL[problem.status] }}
        </el-tag>
        <el-button v-if="problem.status !== 'PUBLISHED'" @click="onPublish">发布</el-button>
        <el-button v-else @click="onUnpublish">下架</el-button>
        <el-button type="danger" plain @click="onDelete">删除</el-button>
      </div>
    </div>

    <el-skeleton v-if="loading && !problem" :rows="10" animated />
    <el-result v-else-if="notFound" icon="warning" title="题目不存在">
      <template #extra>
        <el-button type="primary" @click="router.push('/admin/problems')">返回题目管理</el-button>
      </template>
    </el-result>

    <template v-else-if="problem">
      <el-row :gutter="16">
        <el-col :lg="15" :md="24">
          <el-card shadow="never">
            <template #header>基本信息</template>
            <el-form ref="formRef" :model="form" :rules="rules" label-width="96px">
              <el-form-item label="标题" prop="title">
                <el-input v-model="form.title" maxlength="100" show-word-limit />
              </el-form-item>
              <el-form-item label="难度" prop="difficulty">
                <el-select v-model="form.difficulty" style="width: 180px">
                  <el-option v-for="item in DIFFICULTY_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
                </el-select>
              </el-form-item>
              <el-form-item label="题目描述" prop="description">
                <el-input v-model="form.description" type="textarea" :rows="8" placeholder="支持 Markdown 与 KaTeX" />
              </el-form-item>
              <el-form-item label="输入描述">
                <el-input v-model="form.inputDesc" type="textarea" :rows="3" placeholder="可选" />
              </el-form-item>
              <el-form-item label="输出描述">
                <el-input v-model="form.outputDesc" type="textarea" :rows="3" placeholder="可选" />
              </el-form-item>
              <el-form-item label="样例输入">
                <el-input v-model="form.sampleInput" type="textarea" :rows="3" placeholder="可选" />
              </el-form-item>
              <el-form-item label="样例输出">
                <el-input v-model="form.sampleOutput" type="textarea" :rows="3" placeholder="可选" />
              </el-form-item>
              <el-form-item label="提示">
                <el-input v-model="form.hint" type="textarea" :rows="3" placeholder="可选" />
              </el-form-item>
              <el-form-item label="时间限制">
                <el-input-number v-model="form.timeLimitMs" :min="1" :step="100" />
                <span class="unit">ms</span>
              </el-form-item>
              <el-form-item label="内存限制">
                <el-input-number v-model="form.memoryLimitMb" :min="1" :step="16" />
                <span class="unit">MB</span>
              </el-form-item>
              <el-form-item>
                <el-button type="primary" :loading="saving" @click="onSave">保存</el-button>
                <el-text size="small" type="info">当前版本 v{{ form.version }}，采用乐观锁保存。</el-text>
              </el-form-item>
            </el-form>
          </el-card>
        </el-col>

        <el-col :lg="9" :md="24">
          <el-card shadow="never" class="meta-card">
            <template #header>
              <div class="card-header">
                <span>评测用例</span>
                <el-button size="small" type="primary" @click="openUpload">整体上传</el-button>
              </div>
            </template>
            <el-alert
              type="warning"
              :closable="false"
              title="不提供用例正文读取；每次修改必须整体重新上传，旧版本由后台清理。"
              class="meta-alert"
            />
            <el-descriptions v-if="meta" :column="1" border>
              <el-descriptions-item label="用例版本">v{{ meta.caseVersion }}</el-descriptions-item>
              <el-descriptions-item label="用例数量">{{ meta.caseCount }}</el-descriptions-item>
              <el-descriptions-item label="用例体积">{{ formatBytes(meta.caseBytes) }}</el-descriptions-item>
              <el-descriptions-item label="更新时间">{{ formatDateTime(meta.updatedAt) }}</el-descriptions-item>
            </el-descriptions>
            <el-empty v-else description="尚未上传评测用例" :image-size="70" />
            <el-text size="small" type="info">
              发布前请确认用例数量与题面完整；最终校验以后端为准。
            </el-text>
          </el-card>
        </el-col>
      </el-row>
    </template>

    <el-dialog v-model="uploadVisible" title="整体上传评测用例" width="720px" @closed="resetUpload">
      <el-alert
        type="info"
        :closable="false"
        title="支持 JSON：数组或 { cases: [...] }，每项包含 caseNo、input、output。"
        class="upload-alert"
      />
      <div class="upload-toolbar">
        <el-upload :auto-upload="false" :show-file-list="false" accept=".json,application/json" :on-change="onFileChange">
          <el-button>选择 JSON 文件</el-button>
        </el-upload>
        <el-text size="small" type="info">1–100 条，单条输入/输出不超过 64KB，总量不超过 8MB。</el-text>
      </div>
      <el-input
        v-model="casesText"
        type="textarea"
        :rows="14"
        placeholder='[{"caseNo":1,"input":"1 2\n","output":"3\n"}]'
      />
      <template #footer>
        <el-button @click="uploadVisible = false">取消</el-button>
        <el-button type="primary" :loading="uploading" @click="submitUpload">覆盖上传</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, type FormInstance, type FormRules, type UploadFile } from 'element-plus'
import {
  adminDeleteProblem,
  adminGetProblem,
  adminGetTestCaseMeta,
  adminPublishProblem,
  adminReplaceTestCases,
  adminUnpublishProblem,
  adminUpdateProblem,
} from '@/api/admin'
import { ApiError } from '@/api/request'
import { DIFFICULTY_OPTIONS, PROBLEM_STATUS_LABEL, PROBLEM_STATUS_TYPE } from '@/constants/meta'
import { formatBytes, formatDateTime } from '@/utils/format'
import type { Difficulty, ProblemDetail, TestCaseItem, TestCaseMeta, UpdateProblemRequest } from '@/types/api'

const props = defineProps<{ id: string }>()

const router = useRouter()
const problem = ref<ProblemDetail | null>(null)
const meta = ref<TestCaseMeta | null>(null)
const loading = ref(false)
const saving = ref(false)
const notFound = ref(false)
const formRef = ref<FormInstance>()

const form = reactive<{
  title: string
  difficulty: Difficulty
  description: string
  inputDesc: string
  outputDesc: string
  sampleInput: string
  sampleOutput: string
  hint: string
  timeLimitMs: number
  memoryLimitMb: number
  version: number
}>({
  title: '',
  difficulty: 'MEDIUM',
  description: '',
  inputDesc: '',
  outputDesc: '',
  sampleInput: '',
  sampleOutput: '',
  hint: '',
  timeLimitMs: 1000,
  memoryLimitMb: 256,
  version: 1,
})

const rules: FormRules = {
  title: [{ required: true, message: '请输入标题', trigger: 'blur' }],
  difficulty: [{ required: true, message: '请选择难度', trigger: 'change' }],
  description: [{ required: true, message: '请输入题目描述', trigger: 'blur' }],
}

function fillForm(detail: ProblemDetail): void {
  form.title = detail.title
  form.difficulty = detail.difficulty
  form.description = detail.description
  form.inputDesc = detail.inputDesc ?? ''
  form.outputDesc = detail.outputDesc ?? ''
  form.sampleInput = detail.sampleInput ?? ''
  form.sampleOutput = detail.sampleOutput ?? ''
  form.hint = detail.hint ?? ''
  form.timeLimitMs = detail.timeLimitMs
  form.memoryLimitMb = detail.memoryLimitMb
  form.version = detail.version
}

async function load(): Promise<void> {
  loading.value = true
  notFound.value = false
  try {
    const detail = await adminGetProblem(Number(props.id))
    problem.value = detail
    fillForm(detail)
    meta.value = await adminGetTestCaseMeta(detail.id).catch(() => null)
  } catch {
    problem.value = null
    notFound.value = true
  } finally {
    loading.value = false
  }
}

async function onSave(): Promise<void> {
  if (!problem.value) return
  const formEl = formRef.value
  if (!formEl) return
  const valid = await formEl.validate().catch(() => false)
  if (!valid) return
  const payload: UpdateProblemRequest = {
    title: form.title.trim(),
    difficulty: form.difficulty,
    description: form.description,
    inputDesc: form.inputDesc || null,
    outputDesc: form.outputDesc || null,
    sampleInput: form.sampleInput || null,
    sampleOutput: form.sampleOutput || null,
    hint: form.hint || null,
    timeLimitMs: form.timeLimitMs,
    memoryLimitMb: form.memoryLimitMb,
    version: form.version,
  }
  saving.value = true
  try {
    const updated = await adminUpdateProblem(problem.value.id, payload)
    problem.value = updated
    fillForm(updated)
    ElMessage.success('保存成功')
  } catch (error) {
    if (error instanceof ApiError && error.code === 30003) {
      ElMessage.warning(`版本冲突，当前版本 ${error.currentVersion ?? '-'}，请刷新后重试`)
    }
  } finally {
    saving.value = false
  }
}

async function onPublish(): Promise<void> {
  if (!problem.value) return
  try {
    if (!meta.value || meta.value.caseCount === 0) {
      await ElMessageBox.confirm('尚未上传评测用例，发布可能被后端拒绝。仍要继续吗？', '完整性提示', {
        type: 'warning',
        confirmButtonText: '继续发布',
        cancelButtonText: '取消',
      })
    } else {
      await ElMessageBox.confirm(`确认发布《${problem.value.title}》？`, '发布题目', {
        type: 'info',
        confirmButtonText: '发布',
        cancelButtonText: '取消',
      })
    }
    await adminPublishProblem(problem.value.id)
    ElMessage.success('发布成功')
    await load()
  } catch (error) {
    if (error instanceof ApiError && error.code === 30002 && error.missingFields?.length) {
      ElMessage.warning(`缺少：${error.missingFields.join('、')}`)
    }
  }
}

async function onUnpublish(): Promise<void> {
  if (!problem.value) return
  try {
    await ElMessageBox.confirm('确认下架该题目？下架后普通用户不可见。', '下架题目', {
      type: 'warning',
      confirmButtonText: '下架',
      cancelButtonText: '取消',
    })
    await adminUnpublishProblem(problem.value.id)
    ElMessage.success('已下架')
    await load()
  } catch {
    // 取消或错误提示由请求层处理。
  }
}

async function onDelete(): Promise<void> {
  if (!problem.value) return
  try {
    await ElMessageBox.confirm('确认删除该题目？历史提交仍可查询。', '删除题目', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
    await adminDeleteProblem(problem.value.id)
    ElMessage.success('已删除')
    void router.push('/admin/problems')
  } catch {
    // 取消或错误提示由请求层处理。
  }
}

const uploadVisible = ref(false)
const uploading = ref(false)
const casesText = ref('')

function openUpload(): void {
  uploadVisible.value = true
}

function resetUpload(): void {
  casesText.value = ''
}

async function onFileChange(file: UploadFile): Promise<void> {
  if (!file.raw) return
  casesText.value = await file.raw.text()
}

function parseCases(): TestCaseItem[] {
  let parsed: unknown
  try {
    parsed = JSON.parse(casesText.value)
  } catch {
    throw new Error('JSON 格式不正确')
  }
  const rawCases = Array.isArray(parsed)
    ? parsed
    : parsed && typeof parsed === 'object' && Array.isArray((parsed as { cases?: unknown }).cases)
      ? (parsed as { cases: unknown[] }).cases
      : null
  if (!rawCases) {
    throw new Error('需要 JSON 数组，或包含 cases 数组的对象')
  }
  if (rawCases.length < 1 || rawCases.length > 100) {
    throw new Error('用例数量需为 1–100 条')
  }
  const encoder = new TextEncoder()
  let totalBytes = 0
  const cases: TestCaseItem[] = rawCases.map((item, index) => {
    const record = item as Partial<TestCaseItem>
    if (typeof record.input !== 'string' || typeof record.output !== 'string') {
      throw new Error(`第 ${index + 1} 条用例缺少 input 或 output`)
    }
    const caseNo = typeof record.caseNo === 'number' && record.caseNo >= 1 ? record.caseNo : index + 1
    if (caseNo > 100) {
      throw new Error(`第 ${index + 1} 条用例编号超过 100`)
    }
    const inputBytes = encoder.encode(record.input).length
    const outputBytes = encoder.encode(record.output).length
    if (inputBytes > 65536 || outputBytes > 65536) {
      throw new Error(`第 ${caseNo} 条用例单条输入或输出超过 64KB`)
    }
    totalBytes += inputBytes + outputBytes
    return { caseNo, input: record.input, output: record.output }
  })
  if (totalBytes > 8 * 1024 * 1024) {
    throw new Error('用例总体积超过 8MB')
  }
  return cases
}

async function submitUpload(): Promise<void> {
  if (!problem.value) return
  let cases: TestCaseItem[]
  try {
    cases = parseCases()
  } catch (error) {
    ElMessage.warning(error instanceof Error ? error.message : '用例格式不正确')
    return
  }
  uploading.value = true
  try {
    meta.value = await adminReplaceTestCases(problem.value.id, cases)
    ElMessage.success('用例已整体覆盖，版本已递增')
    uploadVisible.value = false
  } catch {
    // 错误提示由请求层处理。
  } finally {
    uploading.value = false
  }
}

onMounted(() => {
  void load()
})
</script>

<style scoped>
.head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.meta-alert {
  margin-bottom: 14px;
}
.meta-card {
  margin-bottom: 16px;
}
.unit {
  margin-left: 8px;
  color: var(--el-text-color-secondary);
}
.upload-alert {
  margin-bottom: 12px;
}
.upload-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 10px;
}
</style>
