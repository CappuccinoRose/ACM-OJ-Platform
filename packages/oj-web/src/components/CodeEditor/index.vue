<template>
  <div class="code-editor">
    <div ref="container" class="code-editor__surface" :style="{ height }"></div>
    <div v-if="!ready" class="code-editor__loading">编辑器加载中…</div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type * as Monaco from 'monaco-editor/esm/vs/editor/editor.api'
import { useThemeStore } from '@/store/theme'
import type { Language } from '@/types/api'

const props = withDefaults(
  defineProps<{
    modelValue?: string
    language?: Language
    readonly?: boolean
    height?: string
  }>(),
  {
    modelValue: '',
    language: 'cpp',
    readonly: false,
    height: '420px',
  },
)

const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const LANGUAGE_MODE: Record<Language, string> = {
  c: 'c',
  cpp: 'cpp',
  java: 'java',
  python: 'python',
  go: 'go',
}

const container = ref<HTMLElement | null>(null)
const ready = ref(false)
const themeStore = useThemeStore()

let monaco: typeof Monaco | null = null
let editor: Monaco.editor.IStandaloneCodeEditor | null = null
let applyingValue = false
let disposed = false

async function loadMonaco(): Promise<typeof Monaco> {
  if (monaco) return monaco
  const [api, worker] = await Promise.all([
    import('monaco-editor/esm/vs/editor/editor.api'),
    import('monaco-editor/esm/vs/editor/editor.worker?worker'),
    import('monaco-editor/esm/vs/basic-languages/cpp/cpp.contribution'),
    import('monaco-editor/esm/vs/basic-languages/java/java.contribution'),
    import('monaco-editor/esm/vs/basic-languages/python/python.contribution'),
    import('monaco-editor/esm/vs/basic-languages/go/go.contribution'),
  ])
  ;(self as unknown as { MonacoEnvironment?: unknown }).MonacoEnvironment = {
    getWorker: () => new worker.default(),
  }
  monaco = api
  return api
}

onMounted(async () => {
  const api = await loadMonaco()
  if (disposed || !container.value) return

  editor = api.editor.create(container.value, {
    value: props.modelValue,
    language: LANGUAGE_MODE[props.language],
    theme: themeStore.isDark ? 'vs-dark' : 'vs',
    readOnly: props.readonly,
    automaticLayout: true,
    fontSize: 14,
    tabSize: 4,
    minimap: { enabled: false },
    scrollBeyondLastLine: false,
    renderLineHighlight: 'line',
    padding: { top: 12, bottom: 12 },
    wordWrap: 'off',
  })

  editor.onDidChangeModelContent(() => {
    if (applyingValue || !editor) return
    emit('update:modelValue', editor.getValue())
  })

  ready.value = true
})

watch(
  () => props.modelValue,
  (value) => {
    if (!editor || editor.getValue() === value) return
    applyingValue = true
    editor.setValue(value ?? '')
    applyingValue = false
  },
)

watch(
  () => props.language,
  (language) => {
    if (!editor || !monaco) return
    const model = editor.getModel()
    if (model) {
      monaco.editor.setModelLanguage(model, LANGUAGE_MODE[language])
    }
  },
)

watch(
  () => props.readonly,
  (readonly) => {
    editor?.updateOptions({ readOnly: readonly })
  },
)

watch(
  () => themeStore.isDark,
  (dark) => {
    monaco?.editor.setTheme(dark ? 'vs-dark' : 'vs')
  },
)

onBeforeUnmount(() => {
  disposed = true
  editor?.dispose()
  editor = null
})
</script>

<style scoped>
.code-editor {
  position: relative;
  border: 1px solid var(--el-border-color);
  border-radius: 6px;
  overflow: hidden;
}
.code-editor__surface {
  width: 100%;
}
.code-editor__loading {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-text-color-secondary);
  background: var(--el-bg-color);
}
</style>
