<template>
  <div class="not-found">
    <el-result icon="warning" title="页面不存在" sub-title="请检查地址是否正确，或返回首页继续浏览。">
      <template #extra>
        <el-button type="primary" @click="router.push('/')">返回首页</el-button>
      </template>
    </el-result>
  </div>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'

const router = useRouter()
</script>

<style scoped>
.not-found {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 70vh;
  background: var(--el-bg-color-page);
}
</style>
