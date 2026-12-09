import { computed, reactive } from 'vue'
import { ACCENT_OVERRIDES, THEME_GROUPS, THEME_PRESETS, resolveThemeTokens } from './themeCatalog.js'

const STORAGE_KEY = 'terax_client_display_prefs_v3'
const LEGACY_STORAGE_KEY_V2 = 'terax_client_display_prefs_v2'
const LEGACY_STORAGE_KEY = 'terax_client_display_prefs_v1'

export { THEME_GROUPS, THEME_PRESETS, ACCENT_OVERRIDES }

export const FONT_SIZE_MIN = 12
export const FONT_SIZE_MAX = 20
export const FONT_SIZE_BASELINE = 14
export const DEFAULT_FONT_SIZE = 16

export const BRIGHTNESS_MIN = 80
export const BRIGHTNESS_MAX = 125
export const BRIGHTNESS_PRESETS = Object.freeze([
  { value: 80, label: '暗柔 80%' },
  { value: 90, label: '柔和 90%' },
  { value: 100, label: '标准 100%' },
  { value: 112, label: '明亮 112%' },
  { value: 125, label: '通透 125%' },
])

export const UI_SCALE_MIN = 85
export const UI_SCALE_MAX = 140
export const UI_SCALE_PRESETS = Object.freeze([85, 95, 100, 110, 125, 140])

export const FONT_SIZE_PRESETS = Object.freeze([
  { size: 13, label: '极紧' },
  { size: 14, label: '紧凑' },
  { size: 15, label: '标准' },
  { size: 16, label: '舒适' },
  { size: 17, label: '大字' },
  { size: 18, label: '特大' },
  { size: 20, label: '超大' },
])

export const COLOR_MODE_OPTIONS = Object.freeze([
  { id: 'system', label: '跟随系统', icon: 'lucide:monitor' },
  { id: 'light', label: '柔和日间', icon: 'lucide:sun' },
  { id: 'dark', label: '深邃夜间', icon: 'lucide:moon' },
])

export const FONT_STYLE_OPTIONS = Object.freeze([
  {
    id: 'rounded',
    label: '圆润无衬线 (Nunito)',
    stack: "'Nunito', 'HarmonyOS Sans SC', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei UI', system-ui, sans-serif",
  },
  {
    id: 'inter',
    label: 'Inter 现代几何',
    stack: "'Inter', 'HarmonyOS Sans SC', 'PingFang SC', 'Microsoft YaHei UI', system-ui, sans-serif",
  },
  {
    id: 'varela_round',
    label: 'Varela Round 柔圆',
    stack: "'Varela Round', 'YouYuan', 'Microsoft YaHei UI', sans-serif",
  },
  {
    id: 'quicksand',
    label: 'Quicksand 轻灵',
    stack: "'Quicksand', 'HarmonyOS Sans SC', 'Microsoft YaHei UI', sans-serif",
  },
  {
    id: 'harmony',
    label: '鸿蒙 / 微软雅黑',
    stack: "'HarmonyOS Sans SC', 'Microsoft YaHei UI', 'PingFang SC', 'Segoe UI', sans-serif",
  },
  {
    id: 'wenkai',
    label: '霞鹜文楷',
    stack: "'LXGW WenKai', '霞鹜文楷', 'Kaiti SC', 'Microsoft YaHei UI', serif",
  },
  {
    id: 'system',
    label: '系统原生',
    stack: "system-ui, -apple-system, 'Segoe UI', 'Microsoft YaHei UI', sans-serif",
  },
  {
    id: 'mono',
    label: '极客等宽 (Maple)',
    stack: "'Maple Mono', 'JetBrains Mono', 'Cascadia Code', Consolas, 'Microsoft YaHei UI', monospace",
  },
])

export const CODE_FONT_OPTIONS = Object.freeze([
  { id: 'maple_mono', label: 'Maple Mono', stack: "'Maple Mono', 'JetBrains Mono', 'Cascadia Code', Consolas, monospace" },
  { id: 'jetbrains_mono', label: 'JetBrains Mono', stack: "'JetBrains Mono', 'Cascadia Code', Consolas, monospace" },
  { id: 'cascadia', label: 'Cascadia Code', stack: "'Cascadia Code', 'JetBrains Mono', Consolas, monospace" },
  { id: 'consolas', label: 'Consolas', stack: "Consolas, 'Liberation Mono', ui-monospace, monospace" },
  { id: 'system_mono', label: '系统等宽', stack: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace' },
])

export const FONT_WEIGHT_OPTIONS = Object.freeze([
  { id: '400', label: '常规 400' },
  { id: '500', label: '中等 500' },
  { id: '600', label: '偏粗 600' },
  { id: '700', label: '醒目 700' },
])

export const LINE_HEIGHT_OPTIONS = Object.freeze([
  { id: '1.38', label: '紧凑 1.38' },
  { id: '1.52', label: '标准 1.52' },
  { id: '1.7', label: '舒适 1.70' },
  { id: '1.9', label: '宽松 1.90' },
])

export const DENSITY_OPTIONS = Object.freeze([
  { id: 'compact', label: '紧凑', spacingScale: 0.88, radiusScale: 0.9 },
  { id: 'standard', label: '标准', spacingScale: 1, radiusScale: 1 },
  { id: 'spacious', label: '宽松', spacingScale: 1.14, radiusScale: 1.06 },
])

export const RADIUS_STYLE_OPTIONS = Object.freeze([
  { id: 'theme', label: '跟随主题', px: null },
  { id: 'sharp', label: '硬朗方角', px: 6 },
  { id: 'smooth', label: '标准圆角', px: 14 },
  { id: 'pill', label: '大圆润角', px: 22 },
])

export const GLASS_MODE_OPTIONS = Object.freeze([
  { id: 'theme', label: '跟随主题' },
  { id: 'solid', label: '纯粹实色' },
  { id: 'translucent', label: '轻度通透' },
  { id: 'glass', label: '液态毛玻璃' },
])

export const CONTENT_WIDTH_OPTIONS = Object.freeze([
  { id: 'focused', label: '专注居中 (1240px)', maxWidth: '1240px' },
  { id: 'standard', label: '工作台 (1440px)', maxWidth: '1440px' },
  { id: 'full', label: '铺满宽屏 (100%)', maxWidth: '100%' },
])

export const CARD_GRID_OPTIONS = Object.freeze([
  { id: 'dense', label: '高密 5 列', minPx: 252 },
  { id: 'balanced', label: '均衡 4 列', minPx: 292 },
  { id: 'spacious', label: '宽幅 3 列', minPx: 360 },
])

export const DEFAULT_PREFS = Object.freeze({
  colorMode: 'dark',
  themePreset: 'default',
  brightness: 100,
  accentOverride: 'auto',
  customAccentHex: '#3B82F6',
  uiScale: 100,
  fontSize: DEFAULT_FONT_SIZE,
  fontStyle: 'rounded',
  codeFont: 'maple_mono',
  fontWeight: '500',
  lineHeight: '1.52',
  density: 'standard',
  radiusStyle: 'theme',
  glassMode: 'theme',
  contentWidth: 'full',
  cardGrid: 'balanced',
  contrast: 'standard',
  reducedMotion: false,
  hoverElevation: true,
  showTopbarFontControl: false,
})

function clamp(val, min, max, fallback) {
  const n = Math.round(Number(val))
  if (!Number.isFinite(n)) return fallback
  return Math.min(max, Math.max(min, n))
}

function normalizePrefs(raw) {
  const out = { ...DEFAULT_PREFS }
  if (!raw || typeof raw !== 'object') return out

  // 兼容旧版 theme 字段
  const rawMode = raw.colorMode ?? raw.theme
  if (rawMode === 'light' || rawMode === 'dark' || rawMode === 'system') out.colorMode = rawMode
  if (THEME_PRESETS.some((t) => t.id === raw.themePreset)) out.themePreset = raw.themePreset
  if (raw.brightness != null) out.brightness = clamp(raw.brightness, BRIGHTNESS_MIN, BRIGHTNESS_MAX, 100)

  const rawAccent = raw.accentOverride ?? raw.accent
  if (ACCENT_OVERRIDES.some((a) => a.id === rawAccent)) out.accentOverride = rawAccent
  if (typeof raw.customAccentHex === 'string' && /^#[0-9a-fA-F]{6}$/.test(raw.customAccentHex)) {
    out.customAccentHex = raw.customAccentHex
  }

  if (raw.uiScale != null) out.uiScale = clamp(raw.uiScale, UI_SCALE_MIN, UI_SCALE_MAX, 100)
  if (raw.fontSize != null) out.fontSize = clamp(raw.fontSize, FONT_SIZE_MIN, FONT_SIZE_MAX, DEFAULT_FONT_SIZE)
  if (FONT_STYLE_OPTIONS.some((f) => f.id === raw.fontStyle)) out.fontStyle = raw.fontStyle
  if (CODE_FONT_OPTIONS.some((f) => f.id === raw.codeFont)) out.codeFont = raw.codeFont
  if (FONT_WEIGHT_OPTIONS.some((w) => w.id === raw.fontWeight)) out.fontWeight = raw.fontWeight
  if (LINE_HEIGHT_OPTIONS.some((l) => l.id === raw.lineHeight)) out.lineHeight = raw.lineHeight
  if (DENSITY_OPTIONS.some((d) => d.id === raw.density)) out.density = raw.density
  if (RADIUS_STYLE_OPTIONS.some((r) => r.id === raw.radiusStyle)) out.radiusStyle = raw.radiusStyle
  if (GLASS_MODE_OPTIONS.some((g) => g.id === raw.glassMode)) out.glassMode = raw.glassMode
  if (CONTENT_WIDTH_OPTIONS.some((w) => w.id === raw.contentWidth)) out.contentWidth = raw.contentWidth
  if (CARD_GRID_OPTIONS.some((g) => g.id === raw.cardGrid)) out.cardGrid = raw.cardGrid
  if (raw.contrast === 'standard' || raw.contrast === 'enhanced') out.contrast = raw.contrast
  if (typeof raw.reducedMotion === 'boolean') out.reducedMotion = raw.reducedMotion
  if (typeof raw.hoverElevation === 'boolean') out.hoverElevation = raw.hoverElevation
  if (typeof raw.showTopbarFontControl === 'boolean') out.showTopbarFontControl = raw.showTopbarFontControl
  return out
}

function loadInitialPrefs() {
  try {
    const v3 = localStorage.getItem(STORAGE_KEY)
    if (v3) return normalizePrefs(JSON.parse(v3))
    const v2 = localStorage.getItem(LEGACY_STORAGE_KEY_V2)
    if (v2) {
      const parsed = JSON.parse(v2)
      // v2 默认 1440px 居中留白改为 v3 默认全宽铺满（显式选过 focused 仍保留）
      if (parsed && parsed.contentWidth === 'standard') parsed.contentWidth = 'full'
      return normalizePrefs(parsed)
    }
    const v1 = localStorage.getItem(LEGACY_STORAGE_KEY)
    if (v1) {
      const parsed = JSON.parse(v1)
      if (parsed && parsed.contentWidth === 'standard') parsed.contentWidth = 'full'
      return normalizePrefs(parsed)
    }
    const legacyTheme = localStorage.getItem('terax_client_theme')
    const legacyAccent = localStorage.getItem('terax_client_accent')
    if (legacyTheme || legacyAccent) {
      return normalizePrefs({ colorMode: legacyTheme, accentOverride: legacyAccent })
    }
  } catch { /* ignore storage errors */ }
  return { ...DEFAULT_PREFS }
}

const state = reactive(loadInitialPrefs())
let systemMediaBound = false

function detectSystemDark() {
  if (typeof window === 'undefined' || !window.matchMedia) return true
  return window.matchMedia('(prefers-color-scheme: dark)').matches
}

export function isResolvedDark() {
  if (state.colorMode === 'dark') return true
  if (state.colorMode === 'light') return false
  return detectSystemDark()
}

function savePrefs() {
  try {
    const snapshot = { ...state }
    localStorage.setItem(STORAGE_KEY, JSON.stringify(snapshot))
    localStorage.setItem('terax_client_theme', isResolvedDark() ? 'dark' : 'light')
    localStorage.setItem('terax_client_accent', state.accentOverride)
  } catch { /* ignore storage errors */ }
}

export function applyDisplayPrefs() {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const dark = isResolvedDark()
  const resolved = resolveThemeTokens(state.themePreset, dark, {
    brightness: state.brightness,
    accentOverride: state.accentOverride,
    customAccentHex: state.customAccentHex,
    contrast: state.contrast,
    glassMode: state.glassMode,
  })

  const fontOpt = FONT_STYLE_OPTIONS.find((f) => f.id === state.fontStyle) || FONT_STYLE_OPTIONS[0]
  const codeOpt = CODE_FONT_OPTIONS.find((f) => f.id === state.codeFont) || CODE_FONT_OPTIONS[0]
  const densityOpt = DENSITY_OPTIONS.find((d) => d.id === state.density) || DENSITY_OPTIONS[1]
  const radiusOpt = RADIUS_STYLE_OPTIONS.find((r) => r.id === state.radiusStyle) || RADIUS_STYLE_OPTIONS[0]
  const widthOpt = CONTENT_WIDTH_OPTIONS.find((w) => w.id === state.contentWidth) || CONTENT_WIDTH_OPTIONS[2]
  const gridOpt = CARD_GRID_OPTIONS.find((g) => g.id === state.cardGrid) || CARD_GRID_OPTIONS[1]

  // 全局缩放折算到字号与间距，避免破坏浏览器 fixed/popover 坐标
  const scaleDeltaPx = Math.round(((state.uiScale - 100) / 100) * 14 * 2) / 2
  const effectiveFontOffset = Math.max(-3, state.fontSize - FONT_SIZE_BASELINE + scaleDeltaPx)
  const effectiveFontScale = Number(Math.max(0.82, Math.min(1.55, (FONT_SIZE_BASELINE + effectiveFontOffset) / FONT_SIZE_BASELINE)).toFixed(3))
  const effectiveColScale = Number(Math.max(1, Math.min(1.45, (FONT_SIZE_BASELINE + effectiveFontOffset) / DEFAULT_FONT_SIZE)).toFixed(3))
  const effectiveSpacingScale = Number((densityOpt.spacingScale * (state.uiScale / 100)).toFixed(3))
  const cardRadiusPx = radiusOpt.px != null ? radiusOpt.px : resolved.preset.radius

  root.setAttribute('data-client-theme', '')
  root.setAttribute('data-terax-theme', dark ? 'dark' : 'light')
  root.setAttribute('data-terax-preset', state.themePreset)
  root.setAttribute('data-terax-contrast', state.contrast)
  root.setAttribute('data-terax-motion', state.reducedMotion ? 'reduced' : 'normal')
  root.setAttribute('data-terax-hover-lift', state.hoverElevation ? 'on' : 'off')
  root.classList.toggle('dark', dark)
  root.style.colorScheme = dark ? 'dark' : 'light'

  for (const [k, v] of Object.entries(resolved.vars)) {
    root.style.setProperty(k, v)
  }

  // 直接同步 Element Plus 核心令牌到 root 内联样式，避免 element-plus/theme-chalk/dark/css-vars.css 覆盖高对比暗色
  root.style.setProperty('--el-bg-color', resolved.vars['--tx-card-solid'])
  root.style.setProperty('--el-bg-color-page', resolved.vars['--tx-canvas'])
  root.style.setProperty('--el-bg-color-overlay', resolved.vars['--tx-card-solid'])
  root.style.setProperty('--el-fill-color', resolved.vars['--tx-surface-sub'])
  root.style.setProperty('--el-fill-color-light', resolved.vars['--tx-card-hover'])
  root.style.setProperty('--el-fill-color-lighter', resolved.vars['--tx-surface-sub'])
  root.style.setProperty('--el-fill-color-blank', resolved.vars['--tx-input'])
  root.style.setProperty('--el-border-color', resolved.vars['--tx-border'])
  root.style.setProperty('--el-border-color-light', resolved.vars['--tx-border'])
  root.style.setProperty('--el-border-color-lighter', resolved.vars['--tx-divider'])
  root.style.setProperty('--el-border-color-hover', resolved.vars['--tx-accent-border'])
  root.style.setProperty('--el-text-color-primary', resolved.vars['--tx-text'])
  root.style.setProperty('--el-text-color-regular', resolved.vars['--tx-text-secondary'])
  root.style.setProperty('--el-text-color-secondary', resolved.vars['--tx-text-muted'])
  root.style.setProperty('--el-text-color-placeholder', resolved.vars['--tx-text-muted'])
  root.style.setProperty('--el-color-primary', resolved.vars['--tx-accent'])
  root.style.setProperty('--el-color-primary-light-9', resolved.vars['--tx-accent-soft'])

  root.style.setProperty('--tx-card-radius', `${cardRadiusPx}px`)
  root.style.setProperty('--tx-content-max-width', widthOpt.maxWidth)
  root.style.setProperty('--tx-grid-min-width', `${gridOpt.minPx}px`)
  root.style.setProperty('--tx-font-sans', fontOpt.stack)
  root.style.setProperty('--tx-font-mono', codeOpt.stack)
  root.style.setProperty('--tx-font-weight', state.fontWeight)
  root.style.setProperty('--tx-line-height', state.lineHeight)
  root.style.setProperty('--tx-font-scale', String(effectiveFontScale))
  root.style.setProperty('--tx-col-scale', String(effectiveColScale))

  root.style.setProperty('--t-font-family', fontOpt.stack)
  root.style.setProperty('--t-font-mono', codeOpt.stack)

  root.style.setProperty('--client-base-font-size', `${state.fontSize}px`)
  root.style.setProperty('--client-font-offset', `${effectiveFontOffset}px`)
  root.style.setProperty('--client-spacing-scale', String(effectiveSpacingScale))
  root.style.setProperty('--client-radius-scale', String(densityOpt.radiusScale))
  root.style.setProperty('--client-border-scale', state.contrast === 'enhanced' ? '1.35' : '1')
  root.style.setProperty('--client-shadow-scale', '1')
  root.style.setProperty('--client-spacing-offset', '0px')
  root.style.setProperty('--client-control-size-offset', `${Math.round(effectiveFontOffset * 1.4)}px`)
}

export function initClientDisplayPrefs() {
  applyDisplayPrefs()
  if (!systemMediaBound && typeof window !== 'undefined' && window.matchMedia) {
    systemMediaBound = true
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    mq.addEventListener?.('change', () => {
      if (state.colorMode === 'system') applyDisplayPrefs()
    })
  }
}

export function useDisplayPrefs() {
  const effectiveTheme = computed(() => (isResolvedDark() ? 'dark' : 'light'))
  const currentPresetMeta = computed(() => THEME_PRESETS.find((t) => t.id === state.themePreset) || THEME_PRESETS[0])
  const fontSizeLabel = computed(() => {
    const preset = FONT_SIZE_PRESETS.find((p) => p.size === state.fontSize)
    return preset ? `${state.fontSize}px · ${preset.label}` : `${state.fontSize}px`
  })
  const accentLabel = computed(() => {
    if (state.accentOverride === 'auto') return `跟随主题 (${currentPresetMeta.value.name})`
    if (state.accentOverride === 'custom') return `自定义 (${state.customAccentHex})`
    return ACCENT_OVERRIDES.find((a) => a.id === state.accentOverride)?.label || '跟随主题'
  })
  const changedCount = computed(() => {
    let n = 0
    for (const k of Object.keys(DEFAULT_PREFS)) {
      if (state[k] !== DEFAULT_PREFS[k]) n++
    }
    return n
  })
  const displayRevision = computed(
    () =>
      `${state.fontSize}:${state.uiScale}:${state.density}:${state.fontStyle}:${state.codeFont}:${state.fontWeight}:${state.lineHeight}:${state.colorMode}:${state.themePreset}:${state.contrast}`,
  )

  function patch(updates) {
    Object.assign(state, normalizePrefs({ ...state, ...updates }))
    applyDisplayPrefs()
    savePrefs()
  }

  function setColorMode(mode) { patch({ colorMode: mode }) }
  function toggleTheme() { patch({ colorMode: isResolvedDark() ? 'light' : 'dark' }) }
  function setThemePreset(id) { patch({ themePreset: id }) }
  function setBrightness(v) { patch({ brightness: v }) }
  function setAccentOverride(id) { patch({ accentOverride: id }) }
  function setCustomAccentHex(hex) { patch({ accentOverride: 'custom', customAccentHex: hex }) }
  function cycleAccent() {
    const cycle = ['auto', 'blue', 'emerald', 'violet', 'amber', 'rose', 'cyan']
    const idx = cycle.indexOf(state.accentOverride)
    patch({ accentOverride: cycle[(idx + 1) % cycle.length] })
  }
  function setUiScale(v) { patch({ uiScale: v }) }
  function setFontSize(size) { patch({ fontSize: size }) }
  function stepFontSize(delta) { patch({ fontSize: state.fontSize + delta }) }
  function setFontStyle(id) { patch({ fontStyle: id }) }
  function setCodeFont(id) { patch({ codeFont: id }) }
  function setFontWeight(w) { patch({ fontWeight: w }) }
  function setLineHeight(lh) { patch({ lineHeight: lh }) }
  function setDensity(id) { patch({ density: id }) }
  function setRadiusStyle(id) { patch({ radiusStyle: id }) }
  function setGlassMode(id) { patch({ glassMode: id }) }
  function setContentWidth(id) { patch({ contentWidth: id }) }
  function setCardGrid(id) { patch({ cardGrid: id }) }
  function setContrast(v) { patch({ contrast: v }) }
  function setReducedMotion(v) { patch({ reducedMotion: Boolean(v) }) }
  function setHoverElevation(v) { patch({ hoverElevation: Boolean(v) }) }
  function setShowTopbarFontControl(v) { patch({ showTopbarFontControl: Boolean(v) }) }

  function resetDisplayPrefs() {
    Object.assign(state, DEFAULT_PREFS)
    applyDisplayPrefs()
    savePrefs()
  }

  function exportPrefsJSON() {
    return JSON.stringify({ ...state }, null, 2)
  }

  function importPrefsJSON(text) {
    const parsed = JSON.parse(text)
    Object.assign(state, normalizePrefs(parsed))
    applyDisplayPrefs()
    savePrefs()
  }

  return {
    prefs: state,
    effectiveTheme,
    currentPresetMeta,
    fontSizeLabel,
    accentLabel,
    changedCount,
    displayRevision,
    patch,
    setColorMode,
    toggleTheme,
    setThemePreset,
    setBrightness,
    setAccentOverride,
    setCustomAccentHex,
    cycleAccent,
    setUiScale,
    setFontSize,
    stepFontSize,
    setFontStyle,
    setCodeFont,
    setFontWeight,
    setLineHeight,
    setDensity,
    setRadiusStyle,
    setGlassMode,
    setContentWidth,
    setCardGrid,
    setContrast,
    setReducedMotion,
    setHoverElevation,
    setShowTopbarFontControl,
    resetDisplayPrefs,
    exportPrefsJSON,
    importPrefsJSON,
  }
}
