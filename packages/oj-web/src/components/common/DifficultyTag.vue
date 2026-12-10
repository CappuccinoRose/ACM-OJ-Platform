<template>
  <el-tag :type="type" size="small" effect="plain">{{ label }}</el-tag>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { Difficulty } from '@/types/api'
import { DIFFICULTY_LABEL, DIFFICULTY_TYPE } from '@/constants/meta'

const props = defineProps<{ difficulty: Difficulty }>()

const label = computed(() => DIFFICULTY_LABEL[props.difficulty] ?? props.difficulty)
const type = computed(() => DIFFICULTY_TYPE[props.difficulty] ?? 'info')
</script>
