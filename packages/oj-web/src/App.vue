<template>
  <el-config-provider :locale="zhCn">
    <div v-if="routePending" class="route-progress" aria-hidden="true">
      <div class="route-progress__bar" />
    </div>
    <router-view />
  </el-config-provider>
</template>

<script setup lang="ts">
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import { routePending } from '@/router/progress'
</script>

<style scoped>
.route-progress {
  position: fixed;
  inset: 0 0 auto;
  height: 2px;
  z-index: 2000;
  background: transparent;
  pointer-events: none;
}
.route-progress__bar {
  height: 100%;
  width: 40%;
  background: var(--el-color-primary);
  box-shadow: 0 0 8px var(--el-color-primary);
  animation: route-progress-slide 1.1s ease-in-out infinite;
}
@keyframes route-progress-slide {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(250%);
  }
}
</style>
