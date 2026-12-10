<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2 class="page-title">健康与死信</h2>
        <p class="page-subtitle">查看队列积压、PEL、心跳缺失与死信摘要；死信不含代码和用例正文。</p>
      </div>
      <div class="head-actions">
        <el-switch v-model="autoRefresh" active-text="每 10 秒自动刷新" @change="onAutoRefreshChange" />
        <el-button :loading="healthLoading" @click="loadHealth">刷新</el-button>
      </div>
    </div>

    <el-card shadow="never">
      <template #header>
        <div class="card-header">
          <span>服务健康</span>
          <span v-if="health" class="muted">检查时间：{{ formatDateTime(health.checkedAt) }}</span>
        </div>
      </template>
      <el-skeleton v-if="healthLoading && !health" :rows="3" animated />
      <template v-else-if="health">
        <el-row :gutter="16">
          <el-col :xs="12" :md="6">
            <div class="health-item">
              <div class="health-item__label">状态</div>
              <el-tag :type="HEALTH_TYPE[health.status]" effect="dark" size="large">{{ health.status }}</el-tag>
            </div>
          </el-col>
          <el-col :xs="12" :md="6">
            <div class="health-item">
              <div class="health-item__label">队列积压</div>
              <div class="health-item__value">{{ health.queueBacklog }}</div>
            </div>
          </el-col>
          <el-col :xs="12" :md="6">
            <div class="health-item">
              <div class="health-item__label">PEL 最老消息</div>
              <div class="health-item__value">{{ health.pelOldestSeconds }} 秒</div>
            </div>
          </el-col>
          <el-col :xs="12" :md="6">
            <div class="health-item">
              <div class="health-item__label">心跳缺失</div>
              <div class="health-item__value">{{ health.heartbeatMissing }}</div>
            </div>
          </el-col>
        </el-row>
        <el-alert
          v-if="health.dlqCount > 0"
          class="health-alert"
          type="error"
          :closable="false"
          :title="`当前死信数量：${health.dlqCount}`"
        />
      </template>
      <el-empty v-else description="健康信息暂不可用" :image-size="70" />
    </el-card>

    <el-card shadow="never">
      <template #header>
        <div class="card-header">
          <span>死信列表</span>
          <div class="head-actions">
            <span class="muted">共 {{ dlqTotal }} 条</span>
            <el-button size="small" :loading="dlqLoading" @click="loadDlq">刷新</el-button>
          </div>
        </div>
      </template>
      <el-table :data="dlqItems" v-loading="dlqLoading" empty-text="暂无死信">
        <el-table-column prop="messageId" label="消息编号" min-width="200" show-overflow-tooltip />
        <el-table-column prop="owner" label="归属后端" width="120" />
        <el-table-column prop="stream" label="队列" min-width="180" />
        <el-table-column prop="reason" label="原因" min-width="220" show-overflow-tooltip />
        <el-table-column label="失败时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.failedAt) }}</template>
        </el-table-column>
      </el-table>
      <div class="pager">
        <el-pagination
          v-model:current-page="dlqPage"
          :page-size="dlqPageSize"
          :total="dlqTotal"
          layout="total, prev, pager, next"
          @current-change="loadDlq"
        />
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { adminGetHealth, adminListDlq } from '@/api/admin'
import { formatDateTime } from '@/utils/format'
import type { DlqEntry, Health } from '@/types/api'
import type { TagType } from '@/constants/meta'

const HEALTH_TYPE: Record<Health['status'], TagType> = {
  UP: 'success',
  DEGRADED: 'warning',
  DOWN: 'danger',
}

const health = ref<Health | null>(null)
const healthLoading = ref(false)
const autoRefresh = ref(true)
let timer: ReturnType<typeof setInterval> | null = null

const dlqItems = ref<DlqEntry[]>([])
const dlqTotal = ref(0)
const dlqPage = ref(1)
const dlqPageSize = ref(20)
const dlqLoading = ref(false)

async function loadHealth(): Promise<void> {
  healthLoading.value = true
  try {
    health.value = await adminGetHealth()
  } catch {
    health.value = null
  } finally {
    healthLoading.value = false
  }
}

async function loadDlq(): Promise<void> {
  dlqLoading.value = true
  try {
    const result = await adminListDlq({ page: dlqPage.value, pageSize: dlqPageSize.value })
    dlqItems.value = result.items
    dlqTotal.value = result.total
  } catch {
    dlqItems.value = []
    dlqTotal.value = 0
  } finally {
    dlqLoading.value = false
  }
}

function stopTimer(): void {
  if (timer) {
    clearInterval(timer)
    timer = null
  }
}

function startTimer(): void {
  stopTimer()
  timer = setInterval(() => {
    void loadHealth()
    void loadDlq()
  }, 10_000)
}

function onAutoRefreshChange(value: boolean | string | number): void {
  if (value) {
    startTimer()
  } else {
    stopTimer()
  }
}

onMounted(async () => {
  await Promise.all([loadHealth(), loadDlq()])
  if (autoRefresh.value) startTimer()
})

onBeforeUnmount(stopTimer)
</script>

<style scoped>
.head-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.health-item {
  padding: 8px 0 16px;
}
.health-item__label {
  color: var(--el-text-color-secondary);
  font-size: 13px;
  margin-bottom: 8px;
}
.health-item__value {
  font-size: 24px;
  font-weight: 600;
  color: var(--el-color-primary);
}
.health-alert {
  margin-top: 12px;
}
</style>
