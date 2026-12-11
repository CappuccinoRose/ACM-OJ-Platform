// 主题：跟随系统 / 手动浅色深色 / 自定义主色，统一落 localStorage。
// Element Plus 的深色由 html.dark + dark/css-vars.css 驱动。

export type ThemeMode = 'system' | 'light' | 'dark'

export interface ThemeSettings {
  mode: ThemeMode
  primary: string
}

export const THEME_STORAGE_KEY = 'oj.theme'
export const DEFAULT_THEME: ThemeSettings = { mode: 'system', primary: '#409eff' }

const DARK_QUERY = '(prefers-color-scheme: dark)'

export function loadTheme(): ThemeSettings {
  try {
    const raw = localStorage.getItem(THEME_STORAGE_KEY)
    if (!raw) return { ...DEFAULT_THEME }
    const parsed = JSON.parse(raw) as Partial<ThemeSettings>
    const mode: ThemeMode =
      parsed.mode === 'light' || parsed.mode === 'dark' || parsed.mode === 'system' ? parsed.mode : DEFAULT_THEME.mode
    const primary = typeof parsed.primary === 'string' && /^#[0-9a-fA-F]{6}$/.test(parsed.primary) ? parsed.primary : DEFAULT_THEME.primary
    return { mode, primary }
  } catch {
    return { ...DEFAULT_THEME }
  }
}

export function saveTheme(settings: ThemeSettings): void {
  try {
    localStorage.setItem(THEME_STORAGE_KEY, JSON.stringify(settings))
  } catch {
    // 隐私模式下写入失败时仍按内存设置生效。
  }
}

export function systemPrefersDark(): boolean {
  return typeof window !== 'undefined' && window.matchMedia(DARK_QUERY).matches
}

/** 解析出实际生效的明暗。 */
export function resolveDark(mode: ThemeMode): boolean {
  if (mode === 'system') return systemPrefersDark()
  return mode === 'dark'
}

export function watchSystemTheme(handler: (dark: boolean) => void): () => void {
  const media = window.matchMedia(DARK_QUERY)
  const listener = (event: MediaQueryListEvent) => handler(event.matches)
  media.addEventListener('change', listener)
  return () => media.removeEventListener('change', listener)
}

function channel(value: number): number {
  return Math.max(0, Math.min(255, Math.round(value)))
}

function toHex(value: number): string {
  return channel(value).toString(16).padStart(2, '0')
}

/** 按 Element Plus 的 scss mix 规则，把主色与白/黑混合生成浅色/深色梯度。 */
function mix(base: string, target: string, weight: number): string {
  const parse = (hex: string) => [
    Number.parseInt(hex.slice(1, 3), 16),
    Number.parseInt(hex.slice(3, 5), 16),
    Number.parseInt(hex.slice(5, 7), 16),
  ]
  const [br, bg, bb] = parse(base)
  const [tr, tg, tb] = parse(target)
  const ratio = Math.max(0, Math.min(1, weight))
  return `#${toHex(br * (1 - ratio) + tr * ratio)}${toHex(bg * (1 - ratio) + tg * ratio)}${toHex(bb * (1 - ratio) + tb * ratio)}`
}

/** 把主题落到 DOM：深色类名 + 主色 CSS 变量。 */
export function applyTheme(settings: ThemeSettings): boolean {
  const dark = resolveDark(settings.mode)
  const root = document.documentElement
  root.classList.toggle('dark', dark)
  root.style.colorScheme = dark ? 'dark' : 'light'

  const style = root.style
  style.setProperty('--el-color-primary', settings.primary)
  for (const level of [3, 5, 7, 8, 9]) {
    style.setProperty(`--el-color-primary-light-${level}`, mix(settings.primary, '#ffffff', level / 10))
  }
  style.setProperty('--el-color-primary-dark-2', mix(settings.primary, '#000000', 0.2))
  return dark
}
