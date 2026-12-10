import { ref } from 'vue'

/**
 * 统一多主题引擎注册表（Single-Build Theme Registry）
 *
 * 扩展新风格只需两步：
 *   1. 在 themes.css 中补充 html[data-theme="<id>"] Token 覆写
 *   2. 在下方 THEMES 数组注册预览色板与描述
 */
export const STORAGE_KEY = 'beacontower_preferred_theme'
export const DEFAULT_THEME_ID = 'classic'

export const THEMES = [
  {
    id: 'classic',
    name: 'Sky Glass · 晴空玻璃',
    subtitle: '晨曦极光背景与半透明玻璃卡，轻盈通透的经典主题',
    badge: '默认',
    preview: {
      bg: 'linear-gradient(135deg, #e8f0fd 0%, #f2eefc 100%)',
      sidebar: 'rgba(255, 255, 255, 0.72)',
      card: 'rgba(255, 255, 255, 0.92)',
      border: 'rgba(148, 163, 184, 0.35)',
      accent: '#0ea5e9',
      accent2: '#6366f1',
      ink: '#101a2e',
      themeColor: '#e8f0fd',
    },
  },
  {
    id: 'toy',
    name: 'Toy Studio · 潮玩积木工坊',
    subtitle: '暖白手账底纸搭配积木立体卡与高对比潮玩彩墨，数据清晰锐利',
    badge: '精选',
    preview: {
      bg: '#f6f3eb',
      sidebar: '#ffffff',
      card: '#ffffff',
      border: '#cbd5e1',
      accent: '#2563eb',
      accent2: '#ea580c',
      ink: '#0f172a',
      themeColor: '#f6f3eb',
    },
  },
  {
    id: 'midnight',
    name: 'Obsidian · 极夜深空',
    subtitle: '深靛星空画布与低眩光深色数据卡，适合夜间长时间运维巡检',
    badge: '暗色',
    preview: {
      bg: 'linear-gradient(135deg, #0b1120 0%, #111827 100%)',
      sidebar: '#131d31',
      card: '#182338',
      border: 'rgba(148, 163, 184, 0.25)',
      accent: '#38bdf8',
      accent2: '#818cf8',
      ink: '#f1f5f9',
      themeColor: '#0b1120',
    },
  },
]

const VALID_IDS = new Set(THEMES.map((t) => t.id))

export function normalizeThemeId(raw) {
  return VALID_IDS.has(raw) ? raw : DEFAULT_THEME_ID
}

function readInitialTheme() {
  if (typeof document !== 'undefined') {
    const attr = document.documentElement.dataset.theme
    if (VALID_IDS.has(attr)) return attr
  }
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (VALID_IDS.has(saved)) return saved
  } catch {
    /* ignore */
  }
  return DEFAULT_THEME_ID
}

export const currentThemeId = ref(readInitialTheme())

export function readPreferredTheme() {
  return currentThemeId.value
}

export function writePreferredTheme(id) {
  const safe = normalizeThemeId(id)
  try {
    localStorage.setItem(STORAGE_KEY, safe)
  } catch {
    /* ignore */
  }
  return safe
}

export function applyTheme(id) {
  const safe = writePreferredTheme(id)
  currentThemeId.value = safe
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.theme = safe
    const meta = document.querySelector('meta[name="theme-color"]')
    const themeObj = THEMES.find((t) => t.id === safe)
    if (meta && themeObj) {
      meta.setAttribute('content', themeObj.preview.themeColor)
    }
  }
  return safe
}

export function currentTheme() {
  return THEMES.find((t) => t.id === currentThemeId.value) || THEMES[0]
}

/**
 * 零重载即时换肤（保持当前页面与所有表单草稿状态）
 */
export function switchTheme(id) {
  return applyTheme(id)
}
