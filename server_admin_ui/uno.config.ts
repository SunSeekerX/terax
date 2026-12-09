import { defineConfig, presetUno, presetIcons, presetTypography, transformerDirectives, transformerVariantGroup } from 'unocss'
import type { CSSEntries, Postprocessor } from 'unocss'

// 定宽控件稳定覆盖组件默认宽度,在important变体处理后统一标记,避免重复!important.
const adminFieldWidths: Postprocessor = (util) => {
  for (const entry of util.entries) {
    if (entry[0] === 'width' && typeof entry[1] === 'string' && entry[1].includes('var(--admin-field-scale)')) {
      entry[1] = `${entry[1].replace(/\s*!important\s*$/, '')} !important`
    }
  }
}

// Flex 已用 gap 分配间距时,相邻按钮不再叠加 EP 默认左边距;显式留白继续由页面控制.
const adminButtonGaps: Postprocessor = (util) => {
  if (util.selector.includes('::') || !util.entries.some(([property]) => property === 'gap' || property === 'column-gap')) return
  return [util, {
    ...util,
    selector: `:where(html[data-admin-theme]) :is(${util.selector}):where(.flex, .inline-flex) > .el-button + .el-button:where(:not([class*="ml-"]):not([class*="mx-"]):not([style*="margin"]))`,
    entries: [['margin-left', '0']],
    sort: (util.sort ?? 0) + 0.005,
    noMerge: true,
  }]
}

// 正文、标题及响应式字号跟随后台基准字号,不改变 rem 布局或组件尺寸.
const adminTypographyUtilities: Postprocessor = (util) => {
  if (util.selector.includes('::')) return
  const entries: CSSEntries = []
  for (const [property, value] of util.entries) {
    if (property !== 'font-size') continue
    const match = String(value).match(/^([\d.]+(?:px|rem))(\s*!important)?$/)
    if (match) entries.push([property, `calc(${match[1]} + var(--admin-font-reference) - 14px)${match[2] ?? ''}`])
  }
  if (!entries.length) return
  return [util, { ...util, selector: `html[data-admin-theme] :is(${util.selector})`, entries, sort: (util.sort ?? 0) + 0.01, noMerge: true }]
}

// 保留原工具类, 只为 client 增加同等特异性的显示偏好规则; 响应式/important 变体沿用 Uno 的上下文.
const clientDisplayUtilities: Postprocessor = (util) => {
  if (util.selector.includes('::')) return
  const typographyAndSpacing: CSSEntries = []
  const padding: CSSEntries = []
  const margins: CSSEntries = []
  const controlSizes: CSSEntries = []
  for (const [property, rawValue] of util.entries) {
    // space-x/space-y 的间距藏在 calc 中, 保留 Uno 的正反方向计算.
    const rawText = String(rawValue)
    if (property === '--un-shadow' && /-?\d*\.?\d+(?:px|rem)/.test(rawText)) {
      typographyAndSpacing.push([property, rawText.replace(/-?\d*\.?\d+(?:px|rem)/g, (length) => `calc(${length} * var(--client-shadow-scale, 1))`)])
      continue
    }
    if (property.startsWith('margin') && rawText.includes('--un-space-') && rawText.startsWith('calc(')) {
      const important = /\s*!important$/.test(rawText) ? ' !important' : ''
      const expression = rawText.replace(/\s*!important$/, '')
      margins.push([property, `calc(${expression} * var(--client-spacing-scale, 1))${important}`])
      continue
    }
    const match = rawText.match(/^(-?\d*\.?\d+)(px|rem)(\s*!important)?$/)
    if (!match || Number(match[1]) === 0) continue
    const value = `${match[1]}${match[2]}`
    const important = match[3] ?? ''
    if (property === 'font-size') {
      typographyAndSpacing.push([property, `max(0px, calc(${value} + var(--client-font-offset, 0px)))${important}`])
    } else if (/^(padding(?:-(?:top|right|bottom|left))?|gap|row-gap|column-gap)$/.test(property)) {
      if (property.startsWith('padding')) {
        padding.push([property, `calc(${value} * var(--client-spacing-scale, 1))${important}`])
        controlSizes.push([property, `max(0px, calc(${value} + var(--client-spacing-offset, 0px)))${important}`])
      } else {
        typographyAndSpacing.push([property, `calc(${value} * var(--client-spacing-scale, 1))${important}`])
      }
    } else if (/^margin(?:-(?:top|right|bottom|left))?$/.test(property)) {
      margins.push([property, `calc(${value} * var(--client-spacing-scale, 1))${important}`])
    } else if (/^border(?:-(?:top-left|top-right|bottom-left|bottom-right))?-radius$/.test(property)) {
      typographyAndSpacing.push([property, `calc(${value} * var(--client-radius-scale, 1))${important}`])
    } else if (/^border(?:-(?:top|right|bottom|left))?-width$/.test(property)) {
      typographyAndSpacing.push([property, `calc(${value} * var(--client-border-scale, 1))${important}`])
    } else if (property === 'height' || property === 'width') {
      controlSizes.push([property, `max(min(${value}, 24px), calc(${value} + var(--client-control-size-offset, 0px)))${important}`])
    }
  }
  const selector = `:where(html[data-client-theme]) :is(${util.selector})`
  // Uno 会按 sort 再按选择器排序, 必须显式让覆盖项位于原规则之后.
  const clientRule = { ...util, sort: (util.sort ?? 0) + 0.01, noMerge: true }
  return [
    util,
    ...(typographyAndSpacing.length ? [{ ...clientRule, selector, entries: typographyAndSpacing }] : []),
    ...(padding.length ? [{ ...clientRule, selector: `${selector}:where(:not([data-client-fixed-spacing]))`, entries: padding }] : []),
    // 固定导航的占位留白和浮层定位间距由各自布局负责.
    ...(margins.length ? [{ ...clientRule, selector: `${selector}:where(:not(.absolute):not(.fixed):not([data-client-fixed-spacing]))`, entries: margins }] : []),
    ...(controlSizes.length ? [{
      ...clientRule,
      sort: (util.sort ?? 0) + 0.02,
      selector: `${selector}:where(button, a, input:not([type='checkbox']):not([type='radio']), select, textarea, [role='button'], [role='tab'], .t-btn, .t-btn-active, .t-btn-primary, .t-btn-danger):where(:not(.glass-card):not(.t-card):not(.home-card))`,
      entries: controlSizes,
    }] : []),
  ]
}

export default defineConfig({
  postprocess: [adminFieldWidths, adminButtonGaps, adminTypographyUtilities, clientDisplayUtilities],
  presets: [
    presetUno({
      dark: 'class',
    }),
    presetIcons({
      scale: 1.2,
      warn: true,
      extraProperties: {
        display: 'inline-block',
        'vertical-align': 'middle',
      },
    }),
    presetTypography(),
  ],
  transformers: [
    transformerDirectives(),
    transformerVariantGroup(),
  ],
  theme: {
    fontFamily: {
      sans: 'var(--t-font-family)',
      mono: 'var(--t-font-mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, Liberation Mono, Courier New, monospace)',
    },
    breakpoints: {
      sm: '640px',
      md: '768px',
      lg: '1200px',
      xl: '1920px',
    },
    colors: {
      t: {
        page: 'var(--t-bg-page)',
        surface: 'var(--t-bg-surface)',
        'surface-alt': 'var(--t-bg-surface-alt)',
        hover: 'var(--t-bg-hover)',
        active: 'var(--t-bg-active)',
        primary: 'var(--t-color-primary)',
        'primary-hover': 'var(--t-color-primary-hover)',
        'primary-light': 'var(--t-color-primary-light)',
        success: 'var(--t-color-success)',
        warning: 'var(--t-color-warning)',
        danger: 'var(--t-color-danger)',
        info: 'var(--t-color-info)',
      },
    },
    textColor: {
      t: {
        DEFAULT: 'var(--t-text-primary)',
        secondary: 'var(--t-text-secondary)',
        muted: 'var(--t-text-muted)',
        disabled: 'var(--t-text-disabled)',
      },
    },
    // 注意: borderColor 不注册 t 前缀, 因为 border-t 在 UnoCSS 是 border-top-width
    // 边框颜色使用 border-[var(--t-border)] 显式写法
  },
  shortcuts: [
    // 管理后台灰色辅助文本(暗色适配)
    ['admin-hint', 'text-t-muted'],
    // 统计小卡片面板
    ['admin-stat-card', 'bg-t-surface-alt rounded-lg p-3'],
    // 工具栏容器
    ['admin-toolbar', 'mb-4 flex flex-wrap justify-between items-center gap-2'],
  ],
  rules: [
    // 控件宽度随"组件尺寸"档位等比缩放 -- 与 w-N 同一刻度(1 单位 = 0.25rem = 4px), 仅多乘一个缩放系数
    // 为什么需要: Element Plus 换档不只变高, 横向 padding(select 16->24->32px)与字号(12->14px)一起长,
    // 硬上限 w-N 在 default/large 档会截断占位符与选项文本.系数与推导见 tokens/_base.scss 的 --admin-field-scale
    // 用在会随档位变形的交互控件上(el-input/el-select/el-input-number/el-date-picker 等), 纯展示容器仍用 w-N
    // 普通和!important变体在postprocess中统一优先级;规则本身保留纯值,供变体正确组合.
    [/^field-w-(\d+)$/, ([, n]) => ({ '--admin-field-w': `calc(${Number(n) * 0.25}rem * var(--admin-field-scale))`, width: `calc(${Number(n) * 0.25}rem * var(--admin-field-scale))` })],
    // 任意值形态: field-w-[200px] / field-w-[18.8rem] -- 单位不限死(px/rem/em/ch 都收),
    // 否则现场写了 rem 会静默不生成类, 宽度直接丢失
    [/^field-w-\[([^\]]+)\]$/, ([, v]) => ({ '--admin-field-w': `calc(${v} * var(--admin-field-scale))`, width: `calc(${v} * var(--admin-field-scale))` })],
  ],
  // menu_icon 组件源码里有 'i-lucide-' 前缀字符串(用于 startsWith 判断 + slice), UnoCSS 会把它误扫成不完整图标类并告警("failed to load icon lucide-").屏蔽这些不完整候选.
  blocklist: ['i-lucide-', 'i-lucide', 'lucide'],
  safelist: [
    // JS 动态返回的 UnoCSS 类(静态分析检测不到)
    // -- text colors
    'text-amber-600', 'text-amber-700', 'text-blue-500', 'text-blue-600',
    'text-emerald-700', 'text-gray-300', 'text-gray-400', 'text-gray-500', 'text-gray-600',
    'text-green-500', 'text-green-600', 'text-orange-500', 'text-orange-600',
    'text-purple-600', 'text-red-400', 'text-red-500', 'text-red-600', 'text-red-700',
    'text-yellow-400', 'text-yellow-500', 'text-yellow-600',
    // -- bg colors
    'bg-amber-50', 'bg-amber-100', 'bg-amber-400',
    'bg-blue-50', 'bg-blue-400', 'bg-blue-900/20', 'bg-orange-50',
    'bg-emerald-100', 'bg-emerald-400',
    'bg-gray-400', 'bg-green-50', 'bg-green-500',
    'bg-red-50', 'bg-red-100', 'bg-red-400', 'bg-red-500', 'bg-red-900/10',
    'bg-yellow-500',
    // -- gradients
    'bg-gradient-to-r', 'from-green-400', 'to-emerald-500',
    'from-red-400', 'to-red-500', 'from-yellow-400', 'to-orange-500',
    // -- borders
    'border-blue-300', 'border-blue-400', 'border-blue-500',
    'border-green-300', 'border-red-300', 'border-red-700',
    'border-white/10', 'border-white/20', 'border-yellow-300', 'border-yellow-600',
    // -- effects
    'shadow-md', 'ring-2', 'ring-blue-500/50', 'opacity-50', 'line-through', 'font-bold',
    // -- dark mode variants
    'dark:text-gray-500', 'dark:text-gray-600',
    'dark:text-blue-400', 'dark:text-orange-400', 'dark:text-purple-400', 'dark:text-red-400',
    'dark:border-red-700', 'dark:border-yellow-600',
    'dark:bg-red-900/10', 'dark:bg-blue-900/20',
    // 动态状态样式由脚本返回值拼接, UnoCSS 默认不扫 .js 字面量, 必须 safelist
    'dark:text-green-300', 'dark:text-orange-300', 'dark:bg-green-950/40', 'dark:bg-orange-950/40',
    // 业务侧边栏菜单图标: UnoCSS 默认不扫动态配置字面量, 必须 safelist
    'i-lucide-activity', 'i-lucide-bar-chart-3', 'i-lucide-bot', 'i-lucide-brain',
    'i-lucide-chart-line', 'i-lucide-clock', 'i-lucide-cpu', 'i-lucide-credit-card',
    'i-lucide-database', 'i-lucide-eye', 'i-lucide-file-text', 'i-lucide-file-warning',
    'i-lucide-fingerprint', 'i-lucide-folder-key', 'i-lucide-gauge', 'i-lucide-git-merge',
    'i-lucide-image', 'i-lucide-key-round', 'i-lucide-layers', 'i-lucide-layout-dashboard',
    'i-lucide-megaphone', 'i-lucide-message-circle', 'i-lucide-message-square', 'i-lucide-monitor',
    'i-lucide-receipt', 'i-lucide-route', 'i-lucide-scan-search', 'i-lucide-scroll-text',
    'i-lucide-server', 'i-lucide-settings', 'i-lucide-settings-2', 'i-lucide-share-2',
    'i-lucide-shield', 'i-lucide-shield-alert', 'i-lucide-shield-check', 'i-lucide-sliders-horizontal',
    'i-lucide-stethoscope', 'i-lucide-tag', 'i-lucide-trophy', 'i-lucide-user',
    'i-lucide-users', 'i-lucide-wallet', 'i-lucide-warehouse', 'i-lucide-wind', 'i-lucide-wrench',
    // Relay 设置导航使用 CSS 图标类,覆盖分组、父菜单和子分区.
    'i-lucide-hard-drive', 'i-lucide-plug', 'i-lucide-code-2', 'i-lucide-code',
    'i-lucide-timer', 'i-lucide-cable', 'i-lucide-radio', 'i-lucide-calculator',
    'i-lucide-heart-pulse', 'i-lucide-video', 'i-lucide-search', 'i-lucide-download',
    'i-lucide-ellipsis', 'i-lucide-tags', 'i-lucide-bell', 'i-lucide-message-square-text',
    'i-lucide-shopping-cart', 'i-lucide-globe', 'i-lucide-sparkles',
    // layout icons
    'i-lucide-sun', 'i-lucide-moon',
    'i-lucide-panel-left-close', 'i-lucide-panel-left-open',
    'i-lucide-x', 'i-lucide-x-circle', 'i-lucide-rotate-cw',
    'i-lucide-arrow-left', 'i-lucide-arrow-right',
    // 后端返回的动态菜单图标改用 @iconify/vue <Icon> 运行时渲染(见 menu_icon 组件), 无需在此 safelist
  ],
})
