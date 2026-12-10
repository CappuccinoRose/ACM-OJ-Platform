<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">标签管理</h2>
        <p class="page-subtitle">删除标签只会解除与题目的关联，不会删除题目。</p>
      </div>
      <div class="create-tag">
        <el-input v-model="newTagName" maxlength="32" placeholder="新标签名称" style="width: 200px" @keyup.enter="createTag" />
        <el-button type="primary" :loading="creating" @click="createTag">创建标签</el-button>
      </div>
    </div>

    <el-card shadow="never">
      <el-table :data="tags" v-loading="loading" empty-text="还没有标签">
        <el-table-column prop="id" label="编号" width="100" />
        <el-table-column prop="name" label="名称" min-width="200" />
        <el-table-column label="创建时间" width="200">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button text size="small" @click="openRename(row)">重命名</el-button>
            <el-button text size="small" type="danger" @click="removeTag(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="renameVisible" title="重命名标签" width="420px">
      <el-input v-model="renameValue" maxlength="32" show-word-limit @keyup.enter="submitRename" />
      <template #footer>
        <el-button @click="renameVisible = false">取消</el-button>
        <el-button type="primary" :loading="renaming" @click="submitRename">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { adminCreateTag, adminDeleteTag, adminRenameTag } from '@/api/admin'
import { listTags } from '@/api/problem'
import { formatDateTime } from '@/utils/format'
import type { Tag } from '@/types/api'

const tags = ref<Tag[]>([])
const loading = ref(false)
const creating = ref(false)
const newTagName = ref('')

const renameVisible = ref(false)
const renaming = ref(false)
const renameValue = ref('')
const renameTarget = ref<Tag | null>(null)

async function load(): Promise<void> {
  loading.value = true
  try {
    tags.value = await listTags()
  } catch {
    tags.value = []
  } finally {
    loading.value = false
  }
}

async function createTag(): Promise<void> {
  const name = newTagName.value.trim()
  if (!name) {
    ElMessage.warning('请输入标签名称')
    return
  }
  creating.value = true
  try {
    await adminCreateTag(name)
    ElMessage.success('创建成功')
    newTagName.value = ''
    await load()
  } catch {
    // 错误提示由请求层处理。
  } finally {
    creating.value = false
  }
}

function openRename(tag: Tag): void {
  renameTarget.value = tag
  renameValue.value = tag.name
  renameVisible.value = true
}

async function submitRename(): Promise<void> {
  if (!renameTarget.value) return
  const name = renameValue.value.trim()
  if (!name) {
    ElMessage.warning('请输入标签名称')
    return
  }
  renaming.value = true
  try {
    await adminRenameTag(renameTarget.value.id, name)
    ElMessage.success('重命名成功')
    renameVisible.value = false
    await load()
  } catch {
    // 错误提示由请求层处理。
  } finally {
    renaming.value = false
  }
}

async function removeTag(tag: Tag): Promise<void> {
  try {
    await ElMessageBox.confirm(`确认删除标签「${tag.name}」？只解除关联，不删除题目。`, '删除标签', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
    await adminDeleteTag(tag.id)
    ElMessage.success('已删除')
    await load()
  } catch {
    // 取消或错误提示由请求层处理。
  }
}

onMounted(() => {
  void load()
})
</script>

<style scoped>
.create-tag {
  display: flex;
  gap: 8px;
}
</style>
