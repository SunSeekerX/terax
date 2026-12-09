// useTheme composable - 模块级别共享状态
import { ref, computed, watchEffect } from 'vue'

import { setClientThemeVars } from '@/shared/libs/version_check.js'
import { themes, defaultTheme } from './themes.js'
import * as themeUtils from './utils.js'
import { applyClientScrollbarTheme } from './apply_scrollbar.js'
import { useDisplaySettings } from './display.js'
import { storage as preferenceStorage, ClientKeys } from '@/shared/libs/storage/index.js'
import { getDisplayPalette } from '@/shared/libs/display_preferences.js'
import { beginThemeChange } from '@/shared/libs/theme_transition.js'

// 导入全局 CSS
import './theme.css'
import './theme_fx.css'
import './controls.css'
import './filter_highlight.css'

// 安全的 localStorage 访问(兼容 SSR/测试环境)
const storage = typeof window !== 'undefined' && window.localStorage ? window.localStorage : null
const getStorage = (key, fallback) => storage?.getItem(key) ?? fallback
const setStorage = (key, value) => storage?.setItem(key, value)

// 模块级别的响应式状态(所有组件共享)
const currentTheme = ref(getStorage('keyQueryTheme', defaultTheme))
const display = useDisplaySettings()
const storedColorMode = preferenceStorage.get(
  ClientKeys.colorMode,
  getStorage('keyQueryDark', 'false') === 'true' ? 'dark' : 'light',
)
const colorMode = ref(['auto', 'light', 'dark'].includes(storedColorMode) ? storedColorMode : 'light')
const isDark = computed(() => (colorMode.value === 'auto' ? display.systemDark.value : colorMode.value === 'dark'))

// 布局模式
const layoutMode = ref(getStorage('keyQueryLayout', 'dashboard'))
if (layoutMode.value !== 'dashboard' && layoutMode.value !== 'compact') {
  layoutMode.value = 'dashboard'
  setStorage('keyQueryLayout', 'dashboard')
}

// 验证主题
const hasTheme = (key) => Object.prototype.hasOwnProperty.call(themes, key)
if (!hasTheme(currentTheme.value)) {
  currentTheme.value = defaultTheme
  setStorage('keyQueryTheme', defaultTheme)
}

// 当前主题配置
const baseTheme = computed(() => {
  const t = hasTheme(currentTheme.value) ? themes[currentTheme.value] : themes[defaultTheme]
  return isDark.value ? t.dark : t.light
})
const theme = computed(() => {
  const base = baseTheme.value
  const enhanced = display.contrastEnhanced.value
  const darkSurface = enhanced ? isDark.value : isDark.value || themeUtils.getLuminance(base.textPrimary) >= 128
  const palette = getDisplayPalette(darkSurface)
  if (enhanced)
    return {
      ...base,
      primary: palette.accent,
      secondary: palette.secondary,
      accent: palette.accent,
      textPrimary: palette.primary,
      textSecondary: palette.secondary,
      glassBg: palette.surface,
      glassBorder: palette.border,
      gradientStart: palette.page,
      gradientMid: palette.page,
      gradientEnd: palette.page,
      tabActiveBg: palette.selected,
      tabActiveColor: palette.primary,
      noBlur: true,
    }
  if (display.transparency.value === 'theme') return base
  return { ...base, glassBg: display.transparency.value === 'solid' ? palette.surface : themeUtils.compositeSurface(base.glassBg, base.gradientStart) }
})

// 是否浅色背景(通过文字颜色亮度判断,支持 hex/rgb/rgba)
const isLightBg = computed(() => {
  const t = theme.value
  return !isDark.value && themeUtils.getLuminance(t.textPrimary) < 128
})

// 完整主题配置(含 morphology)
const themeConfig = computed(() => (hasTheme(currentTheme.value) ? themes[currentTheme.value] : themes[defaultTheme]))

// CSS 变量(liquid_glass 覆盖在 computeCssVars 内完成, 与 html 行内 style 同源)
const cssVars = computed(() => {
  const vars = themeUtils.computeCssVars(
    theme.value,
    isDark.value,
    isLightBg.value,
    themeConfig.value.morphology,
    currentTheme.value,
  )
  if (display.transparency.value !== 'theme') {
    vars['--glass-bg-dialog'] = theme.value.glassBg
    vars['--liquid-dialog-tint-bg'] = theme.value.glassBg
  } else vars['--liquid-dialog-tint-bg'] = vars['--glass-bg-dialog']
  if (display.contrastEnhanced.value) {
    const palette = getDisplayPalette(isDark.value)
    Object.assign(vars, {
      '--text-muted': palette.muted,
      '--btn-bg': palette.subtle,
      '--btn-bg-hover': palette.hover,
      '--btn-bg-active': palette.selected,
      '--btn-active-color': palette.primary,
      '--btn-primary-color': palette.accentText,
      '--input-bg': palette.surface,
      '--input-bg-focus': palette.subtle,
      '--input-border-focus': palette.accent,
      '--code-bg': palette.subtle,
      '--border-color': palette.border,
      '--card-item-bg': palette.subtle,
      '--stat-green': palette.green,
      '--stat-red': palette.red,
      '--stat-yellow': palette.amber,
      '--stat-orange': palette.amber,
      '--stat-blue': palette.blue,
      '--stat-total': palette.blue,
      '--stat-purple': palette.purple,
      '--stat-pink': palette.pink,
      '--stat-cyan': palette.cyan,
      '--stat-teal': palette.teal,
      '--stat-emerald': palette.green,
      '--stat-gray': palette.muted,
      '--status-green-bg': palette.subtle,
      '--status-red-bg': palette.subtle,
      '--status-amber-bg': palette.subtle,
      '--status-blue-bg': palette.subtle,
      '--status-gray-bg': palette.subtle,
    })
  }
  return vars
})

// 弹窗背景:glassBg 的高不透明度版本,供 inline-style dialog 使用(glass-card dialog 通过 CSS 变量覆盖)
// liquid_glass 与弹窗主题变量同源, 保持各类弹层的阅读底色一致.
const dialogBg = computed(() => cssVars.value['--glass-bg-dialog'])

// 把当前客户端主题 CSS 变量发布给版本提示(body 级浮层),shared 层据此套主题而不反向依赖 biz
setClientThemeVars(() => cssVars.value)

// 在 <html> 上挂 data-client-theme + 主题 CSS 变量:
// 1) theme_fx 选择器依赖属性; 2) 视口滚动条/Teleport 到 body 的弹窗继承变量(只挂页面根 div 时滚动条与弹层吃不到 token 会回退成系统黑条)
watchEffect(() => {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  beginThemeChange()
  root.setAttribute('data-client-theme', currentTheme.value)
  root.classList.toggle('data-client-dark', isDark.value)
  for (const [key, value] of Object.entries(cssVars.value)) {
    if (value == null || value === '') continue
    root.style.setProperty(key, String(value))
  }
  // 滚动条 + html/body 铺与页面相同渐变(滑轨 transparent 透出主题色,避免单色 end 和渐变右侧不一致)
  applyClientScrollbarTheme(theme.value, isDark.value, display.contrastEnhanced.value ? '' : currentTheme.value)
})

// 背景渐变铺在页面根 div(min-h-screen 随内容长高): html/body 被 height:100% 锁视口,
// 渐变若只铺 html 只能盖一屏,滚下去就断层. 视口滑轨条用 apply_scrollbar 的实色近似.
// neonHK: 透明让 BgLayer fixed 实景透出(唯一例外)
// 其它主题(含 liquid_glass): 渐变必须铺在内容根上随 min-h-screen 长高, 否则视口断层
const bgStyle = computed(() => {
  if (display.contrastEnhanced.value) return { background: getDisplayPalette(isDark.value).page }
  if (currentTheme.value === 'neonHK') {
    return { background: 'transparent' }
  }
  const t = theme.value
  if (currentTheme.value === 'liquid_glass') {
    const base = t.gradientMid
      ? `linear-gradient(135deg, ${t.gradientStart} 0%, ${t.gradientMid} 50%, ${t.gradientEnd} 100%)`
      : `linear-gradient(135deg, ${t.gradientStart} 0%, ${t.gradientEnd} 100%)`
    if (isDark.value) {
      return {
        background: [
          'radial-gradient(ellipse 90% 70% at 15% 20%, rgba(50, 65, 85, 0.55) 0%, transparent 58%)',
          'radial-gradient(ellipse 80% 60% at 85% 15%, rgba(40, 55, 75, 0.45) 0%, transparent 52%)',
          'radial-gradient(ellipse 70% 80% at 65% 85%, rgba(35, 50, 70, 0.4) 0%, transparent 55%)',
          base,
        ].join(', '),
      }
    }
    return {
      background: [
        'radial-gradient(ellipse 90% 70% at 15% 20%, rgba(180, 200, 220, 0.55) 0%, transparent 58%)',
        'radial-gradient(ellipse 80% 60% at 85% 15%, rgba(200, 210, 225, 0.45) 0%, transparent 52%)',
        'radial-gradient(ellipse 70% 80% at 65% 85%, rgba(170, 190, 210, 0.4) 0%, transparent 55%)',
        base,
      ].join(', '),
    }
  }
  const gradient = t.gradientMid
    ? `linear-gradient(135deg, ${t.gradientStart} 0%, ${t.gradientMid} 50%, ${t.gradientEnd} 100%)`
    : `linear-gradient(135deg, ${t.gradientStart} 0%, ${t.gradientEnd} 100%)`
  const overlay = t.bgOverlay
  // 静态渐变: 不再持续流动(流动会逼 backdrop-filter 每帧重采样)
  return {
    background: overlay ? `${overlay}, ${gradient}` : gradient,
  }
})

// 切换主题
const setTheme = (key) => {
  if (hasTheme(key)) {
    currentTheme.value = key
    setStorage('keyQueryTheme', key)
  }
}

// 切换暗色模式(支持传入布尔值或切换)
const toggleDark = (val) => {
  setColorMode((typeof val === 'boolean' ? val : !isDark.value) ? 'dark' : 'light')
}
const setColorMode = (value) => {
  if (!['auto', 'light', 'dark'].includes(value)) return
  colorMode.value = value
  preferenceStorage.set(ClientKeys.colorMode, value)
  setStorage('keyQueryDark', isDark.value)
}

// 切换布局模式
const setLayoutMode = (mode) => {
  if (mode === 'dashboard' || mode === 'compact') {
    layoutMode.value = mode
    setStorage('keyQueryLayout', mode)
  }
}

const logoIcon = 'logo'
const logoWordmarkIcon = 'logo_wordmark'

// composable 函数
export const useTheme = () => ({
  themes,
  currentTheme,
  isDark,
  colorMode,
  setColorMode,
  theme,
  isLightBg,
  cssVars,
  dialogBg,
  bgStyle,
  logoIcon,
  logoWordmarkIcon,
  setTheme,
  toggleDark,
  layoutMode,
  setLayoutMode,
  getTagTextColor: themeUtils.getTagTextColor,
  getLuminance: themeUtils.getLuminance,
})

// 导出工具函数供直接使用
export { getLuminance, getTagTextColor } from './utils.js'
export { themes, defaultTheme } from './themes.js'
