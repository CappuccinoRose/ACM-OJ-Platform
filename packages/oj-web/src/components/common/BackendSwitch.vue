<template>
  <div v-if="isDev" class="backend-switch">
    <el-text size="small" type="info">后端</el-text>
    <el-select :model-value="backend" size="small" style="width: 104px" @change="onChange">
      <el-option label="Go" value="go" />
      <el-option label="Spring" value="spring" />
      <el-option label="FastAPI" value="fastapi" />
    </el-select>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { currentBackend, switchBackend, type BackendName } from '@/api/request'

const isDev = import.meta.env.DEV
const backend = ref<BackendName>(currentBackend())

function onChange(value: BackendName): void {
  switchBackend(value)
  // 切换后端后重新拉取页面数据，避免展示上一套后端的缓存结果。
  window.location.reload()
}
</script>

<style scoped>
.backend-switch {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
