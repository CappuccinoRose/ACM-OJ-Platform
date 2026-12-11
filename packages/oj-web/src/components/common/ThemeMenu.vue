<template>
  <el-popover placement="bottom-end" :width="264" trigger="click">
    <template #reference>
      <el-button text circle class="theme-trigger" :title="triggerTitle">
        <span class="theme-trigger__glyph">{{ theme.isDark ? '☾' : '☀' }}</span>
      </el-button>
    </template>

    <div class="theme-panel">
      <div class="theme-panel__label">外观</div>
      <el-radio-group :model-value="theme.settings.mode" size="small" @update:model-value="onMode">
        <el-radio-button value="system">跟随系统</el-radio-button>
        <el-radio-button value="light">浅色</el-radio-button>
        <el-radio-button value="dark">深色</el-radio-button>
      </el-radio-group>

      <div class="theme-panel__label">主题色</div>
      <div class="theme-swatches">
        <button
          v-for="color in PRESET_COLORS"
          :key="color"
          type="button"
          class="theme-swatch"
          :class="{ 'theme-swatch--active': theme.settings.primary.toLowerCase() === color }"
          :style="{ background: color }"
          :title="color"
          @click="theme.setPrimary(color)"
        />
        <label class="theme-custom" title="自定义主题色">
          <input
            type="color"
            class="theme-custom__input"
            :value="theme.settings.primary"
            @input="onColor"
          />
        </label>
      </div>

      <div class="theme-panel__footer">
        <el-text size="small" type="info">{{ theme.isSystem ? '当前跟随系统明暗' : '已手动指定明暗' }}</el-text>
        <el-button text size="small" @click="theme.reset()">恢复默认</el-button>
      </div>
    </div>
  </el-popover>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useThemeStore } from '@/store/theme'
import type { ThemeMode } from '@/utils/theme'

const PRESET_COLORS = ['#409eff', '#7c3aed', '#0ea5e9', '#10b981', '#f59e0b', '#ef4444']

const theme = useThemeStore()

const triggerTitle = computed(() => (theme.isDark ? '当前深色，点击切换主题' : '当前浅色，点击切换主题'))

function onMode(value: string | number | boolean | undefined): void {
  if (value === 'system' || value === 'light' || value === 'dark') {
    theme.setMode(value as ThemeMode)
  }
}

function onColor(event: Event): void {
  const value = (event.target as HTMLInputElement).value
  if (/^#[0-9a-fA-F]{6}$/.test(value)) theme.setPrimary(value)
}
</script>

<style scoped>
.theme-trigger {
  font-size: 18px;
  line-height: 1;
}
.theme-trigger__glyph {
  display: inline-block;
  width: 18px;
}
.theme-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.theme-panel__label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.theme-swatches {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.theme-swatch {
  width: 20px;
  height: 20px;
  padding: 0;
  border-radius: 50%;
  border: 2px solid var(--el-border-color);
  cursor: pointer;
}
.theme-swatch--active {
  border-color: var(--el-text-color-primary);
  transform: scale(1.1);
}
.theme-custom {
  position: relative;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  cursor: pointer;
  border: 2px dashed var(--el-border-color);
  background: conic-gradient(#ef4444, #f59e0b, #10b981, #0ea5e9, #7c3aed, #ef4444);
  overflow: hidden;
}
.theme-custom__input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  padding: 0;
  border: none;
  opacity: 0;
  cursor: pointer;
}
.theme-panel__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-top: 1px solid var(--el-border-color-lighter);
  padding-top: 8px;
}
</style>
