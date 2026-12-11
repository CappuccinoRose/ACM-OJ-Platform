import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import {
  applyTheme,
  DEFAULT_THEME,
  loadTheme,
  saveTheme,
  type ThemeMode,
  type ThemeSettings,
  watchSystemTheme,
} from '@/utils/theme'

export const useThemeStore = defineStore('theme', () => {
  const settings = ref<ThemeSettings>(loadTheme())
  const dark = ref(applyTheme(settings.value))
  let unwatchSystem: (() => void) | null = null

  function refresh(): void {
    dark.value = applyTheme(settings.value)
    saveTheme(settings.value)
  }

  function bindSystem(): void {
    unwatchSystem?.()
    unwatchSystem = null
    if (settings.value.mode !== 'system') return
    unwatchSystem = watchSystemTheme(() => {
      dark.value = applyTheme(settings.value)
    })
  }

  function setMode(mode: ThemeMode): void {
    settings.value = { ...settings.value, mode }
    refresh()
    bindSystem()
  }

  function setPrimary(primary: string): void {
    settings.value = { ...settings.value, primary }
    refresh()
  }

  function reset(): void {
    settings.value = { ...DEFAULT_THEME }
    refresh()
    bindSystem()
  }

  const isDark = computed(() => dark.value)
  const isSystem = computed(() => settings.value.mode === 'system')

  bindSystem()

  return { settings, dark, isDark, isSystem, setMode, setPrimary, reset }
})
