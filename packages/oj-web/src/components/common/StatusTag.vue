<template>
  <el-tag :type="type" size="small" effect="light" :class="customClass">{{ label }}</el-tag>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { SubmissionStatus } from '@/types/api'
import {
  SUBMISSION_STATUS_CUSTOM_CLASS,
  SUBMISSION_STATUS_LABEL,
  SUBMISSION_STATUS_TYPE,
} from '@/constants/meta'

const props = defineProps<{ status: SubmissionStatus }>()

const label = computed(() => SUBMISSION_STATUS_LABEL[props.status] ?? props.status)
const type = computed(() => SUBMISSION_STATUS_TYPE[props.status] ?? 'info')
const customClass = computed(() => SUBMISSION_STATUS_CUSTOM_CLASS[props.status] ?? '')
</script>
