// TeraX 17 套精选日夜双模主题色板库（现代质感 + 国风雅韵 + 管理端经典）

export const THEME_GROUPS = Object.freeze([
  { id: 'modern', label: '现代质感', desc: '护眼默认、液态玻璃、苹果极简与霓虹港风' },
  { id: 'guofeng', label: '国风雅韵', desc: '青瓷、朱砂、墨玉、藏蓝、琥珀、胭脂传统色谱' },
  { id: 'classic', label: '管理端经典', desc: '高对比工程色板，长盯数据表格零疲劳' },
])

export const THEME_PRESETS = Object.freeze([
  // 现代质感 (6)
  {
    id: 'default',
    name: '护眼默认',
    group: 'modern',
    hint: '柔和雾白 / 深空曜石',
    preview: { bg: '#ECEFF4', card: '#F5F7FA', accent: '#2563EB' },
    radius: 14,
    glass: false,
    light: {
      canvas: '#ECEFF4', rail: '#E4E8F0', card: '#F5F7FA', border: '#D5DCE7',
      text: '#1B2230', textSecondary: '#4D596E', textMuted: '#748096',
      accent: '#2563EB', accentHover: '#1D4ED8', accentGradEnd: '#0284C7',
      cyan: '#0369A1', success: '#0E8A5D', warning: '#B45309', danger: '#C81E1E',
    },
    dark: {
      canvas: '#121722', rail: '#0E131D', card: '#1A2130', border: '#2E3B52',
      text: '#EEF3FA', textSecondary: '#C2CEE0', textMuted: '#94A6C2',
      accent: '#3B82F6', accentHover: '#60A5FA', accentGradEnd: '#2563EB',
      cyan: '#56CCF2', success: '#4ADE80', warning: '#FCD34D', danger: '#FB7185',
    },
  },
  {
    id: 'liquid_glass',
    name: '液态玻璃',
    group: 'modern',
    hint: '高透毛玻璃 · 折射高光',
    preview: { bg: '#DCE9F8', card: '#FFFFFF', accent: '#007AFF' },
    radius: 20,
    glass: true,
    light: {
      canvas: '#E7EEF6', rail: '#DDE6F1', card: '#F7FAFE', border: '#B9CCE0',
      text: '#0A1628', textSecondary: '#3A4A66', textMuted: '#62748E',
      accent: '#007AFF', accentHover: '#0066D6', accentGradEnd: '#0EA5E9',
      cyan: '#0284C7', success: '#0E9F6E', warning: '#C27803', danger: '#DC2626',
    },
    dark: {
      canvas: '#0A111A', rail: '#070C13', card: '#132033', border: '#355178',
      text: '#F5F9FF', textSecondary: '#C8D8EE', textMuted: '#9AB2D0',
      accent: '#4DA3FF', accentHover: '#7CC0FF', accentGradEnd: '#38BDF8',
      cyan: '#38BDF8', success: '#4ADE80', warning: '#FCD34D', danger: '#FCA5A5',
    },
  },
  {
    id: 'macos',
    name: '苹果极简',
    group: 'modern',
    hint: 'Sonoma 柔灰层次',
    preview: { bg: '#F5F5F7', card: '#FFFFFF', accent: '#007AFF' },
    radius: 14,
    glass: true,
    light: {
      canvas: '#EFEFF2', rail: '#E6E6EB', card: '#F9F9FB', border: '#D4D4DA',
      text: '#1D1D1F', textSecondary: '#636369', textMuted: '#86868B',
      accent: '#007AFF', accentHover: '#0066D6', accentGradEnd: '#3B82F6',
      cyan: '#0284C7', success: '#16A34A', warning: '#CA8A04', danger: '#DC2626',
    },
    dark: {
      canvas: '#151518', rail: '#101013', card: '#1E1E23', border: '#3E3E47',
      text: '#F5F5F7', textSecondary: '#C6C6CE', textMuted: '#9A9AA4',
      accent: '#4DA3FF', accentHover: '#7CC0FF', accentGradEnd: '#60A5FA',
      cyan: '#38BDF8', success: '#4ADE80', warning: '#FDE047', danger: '#FF6961',
    },
  },
  {
    id: 'azure',
    name: '晴空蔚蓝',
    group: 'modern',
    hint: '清透冰蓝通透质感',
    preview: { bg: '#DFF1FE', card: '#F8FCFF', accent: '#2563EB' },
    radius: 14,
    glass: false,
    light: {
      canvas: '#E8F4FE', rail: '#DCEEFB', card: '#F6FBFF', border: '#BEDBF5',
      text: '#1E3A5F', textSecondary: '#4E6B8A', textMuted: '#6E89A6',
      accent: '#2563EB', accentHover: '#1D4ED8', accentGradEnd: '#0EA5E9',
      cyan: '#0284C7', success: '#0D9488', warning: '#D97706', danger: '#DC2626',
    },
    dark: {
      canvas: '#10182C', rail: '#0B1222', card: '#1A2542', border: '#364A78',
      text: '#F3F7FD', textSecondary: '#C5D5EE', textMuted: '#95ACC9',
      accent: '#60A5FA', accentHover: '#93C5FD', accentGradEnd: '#38BDF8',
      cyan: '#38BDF8', success: '#4ADE80', warning: '#FCD34D', danger: '#FCA5A5',
    },
  },
  {
    id: 'smartisan',
    name: '锤子拟物',
    group: 'modern',
    hint: '暖胡桃纸感 · 锐利方角',
    preview: { bg: '#3C3028', card: '#F5F0EB', accent: '#C0392B' },
    radius: 7,
    glass: false,
    light: {
      canvas: '#E8E0D8', rail: '#DDD3C8', card: '#F4EFE9', border: '#C4B9AE',
      text: '#2C2016', textSecondary: '#6B5B4F', textMuted: '#8D7D70',
      accent: '#C0392B', accentHover: '#A93226', accentGradEnd: '#E74C3C',
      cyan: '#2E7D8A', success: '#22884D', warning: '#B8740A', danger: '#C0392B',
    },
    dark: {
      canvas: '#18120E', rail: '#110C08', card: '#281E17', border: '#46382B',
      text: '#E4DAD0', textSecondary: '#A99A8D', textMuted: '#7E6F62',
      accent: '#E74C3C', accentHover: '#F06A5E', accentGradEnd: '#FF6B6B',
      cyan: '#4DB6AC', success: '#2ECC71', warning: '#F1C40F', danger: '#F06A5E',
    },
  },
  {
    id: 'neon_hk',
    name: '霓虹港风',
    group: 'modern',
    hint: '赛博深紫 · 霓虹绯红',
    preview: { bg: '#110D1E', card: '#1E1530', accent: '#E63950' },
    radius: 15,
    glass: true,
    light: {
      canvas: '#FCECEF', rail: '#F7DEE4', card: '#FFF8FA', border: '#EBBAC6',
      text: '#3A0D1A', textSecondary: '#8B5060', textMuted: '#A67080',
      accent: '#C8385A', accentHover: '#A62343', accentGradEnd: '#E8637A',
      cyan: '#0891B2', success: '#0E9F6E', warning: '#D97706', danger: '#E11D48',
    },
    dark: {
      canvas: '#0B0814', rail: '#080510', card: '#161026', border: '#38224A',
      text: '#FFF0F4', textSecondary: '#D49AA8', textMuted: '#96687A',
      accent: '#E63950', accentHover: '#FF6B81', accentGradEnd: '#F43F5E',
      cyan: '#22D3EE', success: '#34D399', warning: '#FBBF24', danger: '#FB7185',
    },
  },

  // 国风雅韵 (6)
  {
    id: 'celadon',
    name: '天青青瓷',
    group: 'guofeng',
    hint: '雨过天青 · 温润瓷釉',
    preview: { bg: '#D4EAEC', card: '#F6FBFC', accent: '#52858A' },
    radius: 16,
    glass: false,
    light: {
      canvas: '#E2F0F1', rail: '#D5E9EB', card: '#F4FAFB', border: '#B9D6D9',
      text: '#1A3A3C', textSecondary: '#4B787D', textMuted: '#6D959A',
      accent: '#4C8489', accentHover: '#3C6D72', accentGradEnd: '#6FA6AB',
      cyan: '#0F766E', success: '#15803D', warning: '#B45309', danger: '#BE123C',
    },
    dark: {
      canvas: '#0D1D1F', rail: '#091517', card: '#152C30', border: '#274C52',
      text: '#DCF5F8', textSecondary: '#9CC8CD', textMuted: '#6D9BA1',
      accent: '#7EC4CA', accentHover: '#A1DBE0', accentGradEnd: '#58A4AB',
      cyan: '#5EEAD4', success: '#4ADE80', warning: '#FBBF24', danger: '#FB7185',
    },
  },
  {
    id: 'cinnabar',
    name: '宫墙朱砂',
    group: 'guofeng',
    hint: '绛红宣纸 · 古典雅致',
    preview: { bg: '#E8DBD5', card: '#F8F0EB', accent: '#B84A4A' },
    radius: 10,
    glass: false,
    light: {
      canvas: '#EFE4DF', rail: '#E6D7D0', card: '#F8F0EB', border: '#D4BEB6',
      text: '#3A1515', textSecondary: '#825042', textMuted: '#9E7366',
      accent: '#B84A4A', accentHover: '#963737', accentGradEnd: '#D97878',
      cyan: '#0E7490', success: '#1E7F4B', warning: '#B45309', danger: '#B91C1C',
    },
    dark: {
      canvas: '#180907', rail: '#100505', card: '#291311', border: '#4C2822',
      text: '#F0DCD2', textSecondary: '#C29A87', textMuted: '#916D5E',
      accent: '#E47A7A', accentHover: '#F09898', accentGradEnd: '#C85A5A',
      cyan: '#67E8F9', success: '#4ADE80', warning: '#FBBF24', danger: '#F87171',
    },
  },
  {
    id: 'jade',
    name: '竹林墨玉',
    group: 'guofeng',
    hint: '深翠玉质 · 沉浸护眼',
    preview: { bg: '#1F4A30', card: '#356649', accent: '#7EB08C' },
    radius: 12,
    glass: true,
    light: {
      canvas: '#E3EFE7', rail: '#D5E6DB', card: '#F2F8F4', border: '#B5D0BF',
      text: '#163222', textSecondary: '#3E654E', textMuted: '#5D846D',
      accent: '#2D6E49', accentHover: '#205436', accentGradEnd: '#4B966B',
      cyan: '#0F766E', success: '#15803D', warning: '#B45309', danger: '#C81E1E',
    },
    dark: {
      canvas: '#0A1A0E', rail: '#071208', card: '#122B1B', border: '#254C33',
      text: '#EEFFF4', textSecondary: '#9CC8AC', textMuted: '#6A947A',
      accent: '#6FB888', accentHover: '#8DD1A3', accentGradEnd: '#4A9666',
      cyan: '#5EEAD4', success: '#4ADE80', warning: '#FBBF24', danger: '#FB7185',
    },
  },
  {
    id: 'indigo',
    name: '靛青藏蓝',
    group: 'guofeng',
    hint: '素宣米白 / 深夜靛蓝',
    preview: { bg: '#F0ECE4', card: '#FFFDF8', accent: '#3A5A8C' },
    radius: 13,
    glass: false,
    light: {
      canvas: '#F4F0E9', rail: '#ECE6DC', card: '#FCF9F2', border: '#D4CCBF',
      text: '#1A2A44', textSecondary: '#526384', textMuted: '#7686A4',
      accent: '#3A5A8C', accentHover: '#2A4066', accentGradEnd: '#6A8AB8',
      cyan: '#0369A1', success: '#15803D', warning: '#B45309', danger: '#BE123C',
    },
    dark: {
      canvas: '#0A0B1B', rail: '#070814', card: '#151836', border: '#2A335C',
      text: '#EDF2FF', textSecondary: '#A2B6DC', textMuted: '#6F84AE',
      accent: '#6A8EC4', accentHover: '#89A9D8', accentGradEnd: '#4F72A8',
      cyan: '#67E8F9', success: '#4ADE80', warning: '#FBBF24', danger: '#FB7185',
    },
  },
  {
    id: 'amber',
    name: '松烟琥珀',
    group: 'guofeng',
    hint: '暖金茶色 · 夜间低蓝光',
    preview: { bg: '#F0E4CC', card: '#FFFAEB', accent: '#C49A3A' },
    radius: 14,
    glass: false,
    light: {
      canvas: '#F4EBD7', rail: '#ECE0C7', card: '#FCF6E6', border: '#D8C59B',
      text: '#3A2A08', textSecondary: '#7B6124', textMuted: '#9C8245',
      accent: '#B38620', accentHover: '#8B6914', accentGradEnd: '#D9AE4E',
      cyan: '#0E7490', success: '#1E7F4B', warning: '#B45309', danger: '#B91C1C',
    },
    dark: {
      canvas: '#171307', rail: '#100D04', card: '#26200E', border: '#493D1E',
      text: '#FFF5D4', textSecondary: '#CEB172', textMuted: '#9A824E',
      accent: '#E4BA5A', accentHover: '#F2CF78', accentGradEnd: '#C89836',
      cyan: '#67E8F9', success: '#4ADE80', warning: '#FCD34D', danger: '#F87171',
    },
  },
  {
    id: 'rouge',
    name: '樱岚胭脂',
    group: 'guofeng',
    hint: '柔粉丝绸 · 温婉清透',
    preview: { bg: '#FCE8EC', card: '#FFFCFE', accent: '#B85A6A' },
    radius: 18,
    glass: true,
    light: {
      canvas: '#FCEBF0', rail: '#F7DFE6', card: '#FFF7FA', border: '#E4C0CC',
      text: '#4A2030', textSecondary: '#8B5B6B', textMuted: '#AA7D8D',
      accent: '#B85A6A', accentHover: '#943E4E', accentGradEnd: '#D88292',
      cyan: '#0891B2', success: '#0E9F6E', warning: '#B45309', danger: '#DC2626',
    },
    dark: {
      canvas: '#190D13', rail: '#12080E', card: '#28151F', border: '#4B2A3A',
      text: '#FFF0F5', textSecondary: '#CCA0B2', textMuted: '#997082',
      accent: '#D87A8A', accentHover: '#E896A4', accentGradEnd: '#BA5B6D',
      cyan: '#67E8F9', success: '#4ADE80', warning: '#FBBF24', danger: '#FB7185',
    },
  },

  // 管理端经典 (5)
  {
    id: 'slate',
    name: '岩灰靛紫',
    group: 'classic',
    hint: 'Tailwind Slate · 线性极客',
    preview: { bg: '#1E293B', card: '#F6F7F9', accent: '#585CE5' },
    radius: 11,
    glass: false,
    light: {
      canvas: '#E7ECF2', rail: '#DCE3EC', card: '#F6F7F9', border: '#D1DAE5',
      text: '#1A2230', textSecondary: '#465366', textMuted: '#6D7B8F',
      accent: '#585CE5', accentHover: '#484BD1', accentGradEnd: '#7679EE',
      cyan: '#0284C7', success: '#1B8A4B', warning: '#B36B09', danger: '#CF3D3D',
    },
    dark: {
      canvas: '#0F172A', rail: '#0B1120', card: '#1C273B', border: '#3E4F69',
      text: '#F1F5F9', textSecondary: '#CBD5E1', textMuted: '#99A8BE',
      accent: '#93A3FB', accentHover: '#B4BFFD', accentGradEnd: '#818CF8',
      cyan: '#38BDF8', success: '#4ADE80', warning: '#FCD34D', danger: '#FCA5A5',
    },
  },
  {
    id: 'zinc',
    name: '极简石墨',
    group: 'classic',
    hint: '纯粹无彩干扰 · 专业仪器',
    preview: { bg: '#E2E3E7', card: '#F2F2F4', accent: '#32353E' },
    radius: 10,
    glass: false,
    light: {
      canvas: '#E2E3E7', rail: '#D9DBE0', card: '#F2F2F4', border: '#C9CBD3',
      text: '#1C1D22', textSecondary: '#464852', textMuted: '#6F7280',
      accent: '#32353E', accentHover: '#454956', accentGradEnd: '#525665',
      cyan: '#0E7490', success: '#1A7F46', warning: '#A4650C', danger: '#C53636',
    },
    dark: {
      canvas: '#14151A', rail: '#101116', card: '#1E2026', border: '#383C48',
      text: '#E3E4E8', textSecondary: '#A9ACB8', textMuted: '#787C8A',
      accent: '#94A3B8', accentHover: '#CBD5E1', accentGradEnd: '#64748B',
      cyan: '#38BDF8', success: '#34D399', warning: '#FBBF24', danger: '#F87171',
    },
  },
  {
    id: 'emerald',
    name: '松烟翡翠',
    group: 'classic',
    hint: 'BetterWX 护眼绿调',
    preview: { bg: '#192D24', card: '#EEF4F0', accent: '#167554' },
    radius: 12,
    glass: false,
    light: {
      canvas: '#DDE7E1', rail: '#D1DFD7', card: '#EEF4F0', border: '#BFD1C6',
      text: '#182820', textSecondary: '#40564B', textMuted: '#637A6E',
      accent: '#167554', accentHover: '#115D42', accentGradEnd: '#249C71',
      cyan: '#0F766E', success: '#1A7F4B', warning: '#A5650C', danger: '#C53A3A',
    },
    dark: {
      canvas: '#0F1714', rail: '#0B110F', card: '#17231E', border: '#2F453B',
      text: '#DCE8E1', textSecondary: '#A2B9AD', textMuted: '#708A7C',
      accent: '#10B981', accentHover: '#34D399', accentGradEnd: '#14B8A6',
      cyan: '#2DD4BF', success: '#34D399', warning: '#FBBF24', danger: '#F87171',
    },
  },
  {
    id: 'classic',
    name: '工程经典蓝',
    group: 'classic',
    hint: '稳重工具软件蓝灰',
    preview: { bg: '#283647', card: '#F2F4F7', accent: '#1F64BA' },
    radius: 8,
    glass: false,
    light: {
      canvas: '#E1E5EC', rail: '#D5DCE6', card: '#F2F4F7', border: '#C7CFD9',
      text: '#202630', textSecondary: '#4B5563', textMuted: '#6B7280',
      accent: '#1F64BA', accentHover: '#195299', accentGradEnd: '#3B82D6',
      cyan: '#0369A1', success: '#227C40', warning: '#A5630B', danger: '#C73A3A',
    },
    dark: {
      canvas: '#13161C', rail: '#0E1117', card: '#1C222D', border: '#3D485C',
      text: '#F1F5FA', textSecondary: '#C5D0E0', textMuted: '#96A5BC',
      accent: '#60A5FA', accentHover: '#93C5FD', accentGradEnd: '#38BDF8',
      cyan: '#38BDF8', success: '#4ADE80', warning: '#FCD34D', danger: '#FCA5A5',
    },
  },
  {
    id: 'muted',
    name: '莫兰迪暖石',
    group: 'classic',
    hint: '低饱和暖灰 · 久看舒缓',
    preview: { bg: '#282522', card: '#F3F0EA', accent: '#675E56' },
    radius: 9,
    glass: false,
    light: {
      canvas: '#E5E1DB', rail: '#DAD4CC', card: '#F3F0EA', border: '#CAC4BB',
      text: '#292522', textSecondary: '#544E49', textMuted: '#7B746E',
      accent: '#675E56', accentHover: '#514A43', accentGradEnd: '#857A70',
      cyan: '#2E7682', success: '#307650', warning: '#9E6514', danger: '#B4423D',
    },
    dark: {
      canvas: '#171514', rail: '#12100F', card: '#221F1D', border: '#433E39',
      text: '#E0DCD6', textSecondary: '#AEA79F', textMuted: '#827B73',
      accent: '#A3978A', accentHover: '#BEB3A6', accentGradEnd: '#7E746A',
      cyan: '#5FA8B5', success: '#49B178', warning: '#D9A03C', danger: '#E0726C',
    },
  },
])

export const ACCENT_OVERRIDES = Object.freeze([
  { id: 'auto', label: '跟随主题', swatch: 'conic-gradient(#3b82f6, #10b981, #f59e0b, #ec4899, #8b5cf6, #3b82f6)' },
  { id: 'blue', label: '科技青蓝', hexLight: '#2563EB', hexDark: '#60A5FA', gradEnd: '#38BDF8', swatch: '#3B82F6' },
  { id: 'emerald', label: '翡翠绿', hexLight: '#0E9F6E', hexDark: '#34D399', gradEnd: '#2DD4BF', swatch: '#10B981' },
  { id: 'violet', label: '星云靛紫', hexLight: '#6366F1', hexDark: '#A5B4FC', gradEnd: '#C4B5FD', swatch: '#818CF8' },
  { id: 'amber', label: '赛博琥珀', hexLight: '#D97706', hexDark: '#FBBF24', gradEnd: '#FDE047', swatch: '#F59E0B' },
  { id: 'rose', label: '绯红珊瑚', hexLight: '#E11D48', hexDark: '#FB7185', gradEnd: '#FDA4AF', swatch: '#F43F5E' },
  { id: 'cyan', label: '极光青', hexLight: '#0891B2', hexDark: '#38BDF8', gradEnd: '#67E8F9', swatch: '#06B6D4' },
  { id: 'custom', label: '自定义色', swatch: '' },
])

export function hexToRgb(hex) {
  const clean = String(hex || '#3b82f6').replace('#', '').trim()
  const full = clean.length === 3 ? clean.split('').map((c) => c + c).join('') : clean.padEnd(6, '0').slice(0, 6)
  const n = parseInt(full, 16)
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 }
}

export function rgbToHex({ r, g, b }) {
  const clamp = (v) => Math.max(0, Math.min(255, Math.round(v)))
  return '#' + [clamp(r), clamp(g), clamp(b)].map((v) => v.toString(16).padStart(2, '0')).join('')
}

export function rgba(hex, alpha) {
  const { r, g, b } = hexToRgb(hex)
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}

export function mixHex(hexA, hexB, weightB) {
  const a = hexToRgb(hexA)
  const b = hexToRgb(hexB)
  const w = Math.max(0, Math.min(1, weightB))
  return rgbToHex({
    r: a.r * (1 - w) + b.r * w,
    g: a.g * (1 - w) + b.g * w,
    b: a.b * (1 - w) + b.b * w,
  })
}

function relativeLuminance(hex) {
  const { r, g, b } = hexToRgb(hex)
  const toLinear = (c) => {
    const s = c / 255
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * toLinear(r) + 0.7152 * toLinear(g) + 0.0722 * toLinear(b)
}

function contrastRatio(hexA, hexB) {
  const l1 = relativeLuminance(hexA)
  const l2 = relativeLuminance(hexB)
  return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05)
}

// 暗色模式最低 WCAG 对比度保底：保留主题原色相的同时，杜绝暗底暗字看不清
function ensureDarkContrast(fgHex, bgHex, minRatio, mixTarget = '#F8FAFC') {
  if (contrastRatio(fgHex, bgHex) >= minRatio) return fgHex
  let lo = 0
  let hi = 0.88
  for (let i = 0; i < 8; i++) {
    const mid = (lo + hi) / 2
    if (contrastRatio(mixHex(fgHex, mixTarget, mid), bgHex) >= minRatio) hi = mid
    else lo = mid
  }
  return mixHex(fgHex, mixTarget, hi)
}

// 平滑亮度映射（80%~125%），只调整界面层次表面明度，绝不破坏 fixed 浮层与文字对比度
export function adjustBrightness(hex, brightness, isDark) {
  const delta = (brightness - 100) / 100 // -0.20 .. +0.25
  if (Math.abs(delta) < 0.005) return hex
  if (delta > 0) {
    // 调亮：暗色主题适度提亮基面，浅色主题提亮向纯白靠拢
    return mixHex(hex, '#FFFFFF', delta * (isDark ? 0.24 : 0.62))
  }
  // 调暗：向深灰收敛，减少屏幕刺眼感
  return mixHex(hex, isDark ? '#020408' : '#1E293B', Math.abs(delta) * (isDark ? 0.55 : 0.26))
}

export function resolveThemeTokens(presetId, isDark, { brightness = 100, accentOverride = 'auto', customAccentHex = '#3B82F6', contrast = 'standard', glassMode = 'theme' } = {}) {
  const preset = THEME_PRESETS.find((t) => t.id === presetId) || THEME_PRESETS[0]
  const raw = isDark ? preset.dark : preset.light

  const canvas = adjustBrightness(raw.canvas, brightness, isDark)
  const rail = adjustBrightness(raw.rail, brightness, isDark)
  const cardSolid = adjustBrightness(raw.card, brightness, isDark)
  const cardHoverSolid = mixHex(cardSolid, '#FFFFFF', isDark ? 0.08 : 0.5)
  const surfaceSub = isDark ? mixHex(cardSolid, '#FFFFFF', 0.04) : mixHex(canvas, cardSolid, 0.35)
  const tableHeaderBg = isDark ? mixHex(cardSolid, '#FFFFFF', 0.055) : mixHex(canvas, cardSolid, 0.22)
  const tableStripe = isDark ? mixHex(cardSolid, '#FFFFFF', 0.025) : mixHex(cardSolid, '#0F172A', 0.022)
  // ObsidianDarkPalette：暗色输入框略沉于卡片形成真实层次，聚焦时轻抬亮
  const input = isDark ? mixHex(canvas, '#000000', 0.14) : mixHex(canvas, '#0F172A', 0.03)
  const inputFocus = isDark ? mixHex(cardSolid, '#FFFFFF', 0.04) : mixHex(cardSolid, '#FFFFFF', 0.45)

  let text = contrast === 'enhanced' ? (isDark ? '#FFFFFF' : '#090D16') : raw.text
  let textSecondary = contrast === 'enhanced' ? mixHex(raw.textSecondary, text, 0.35) : raw.textSecondary
  let textMuted = contrast === 'enhanced' ? mixHex(raw.textMuted, textSecondary, 0.35) : raw.textMuted
  if (isDark) {
    text = ensureDarkContrast(text, cardSolid, contrast === 'enhanced' ? 14.5 : 12.0, '#FFFFFF')
    textSecondary = ensureDarkContrast(textSecondary, cardSolid, contrast === 'enhanced' ? 10.5 : 8.2, '#F1F5F9')
    textMuted = ensureDarkContrast(textMuted, cardSolid, contrast === 'enhanced' ? 7.5 : 5.8, '#E2E8F0')
  }

  const baseBorder = adjustBrightness(raw.border, brightness, isDark)
  const border = contrast === 'enhanced'
    ? mixHex(baseBorder, text, isDark ? 0.36 : 0.32)
    : isDark
      ? mixHex(baseBorder, cardSolid, 0.12)
      : baseBorder
  const borderStrong = mixHex(border, text, isDark ? 0.22 : 0.18)
  const divider = isDark ? mixHex(border, cardSolid, 0.38) : mixHex(border, canvas, 0.35)

  // 解析强调色（跟随主题 / 预设色 / 自定义拾色器）：分离主按钮饱满填色 vs 暗底高亮文字色
  let rawAccent = raw.accent
  let accentHover = raw.accentHover
  let accentGradEnd = raw.accentGradEnd
  if (accentOverride === 'custom' && /^#[0-9a-fA-F]{6}$/.test(customAccentHex)) {
    rawAccent = customAccentHex
    accentHover = mixHex(customAccentHex, isDark ? '#FFFFFF' : '#000000', 0.16)
    accentGradEnd = mixHex(customAccentHex, '#1D4ED8', 0.25)
  } else if (accentOverride && accentOverride !== 'auto') {
    const ov = ACCENT_OVERRIDES.find((a) => a.id === accentOverride)
    if (ov) {
      rawAccent = isDark ? ov.hexDark : ov.hexLight
      accentHover = mixHex(rawAccent, isDark ? '#FFFFFF' : '#000000', 0.15)
      accentGradEnd = ov.gradEnd
    }
  }
  // 主按钮填色：暗色保持浓郁饱和的电光色与清晰纯白文字，绝不发灰发白
  let btnAccent = rawAccent
  if (isDark && relativeLuminance(btnAccent) > 0.36) {
    btnAccent = mixHex(btnAccent, '#1D4ED8', 0.28)
  }
  const btnPrimaryTop = mixHex(btnAccent, '#FFFFFF', isDark ? 0.14 : 0.1)
  const btnPrimaryBottom = mixHex(btnAccent, '#000000', isDark ? 0.16 : 0.1)
  const btnPrimaryBorder = rgba(mixHex(btnAccent, '#FFFFFF', 0.36), isDark ? 0.42 : 0.24)
  const btnPrimaryText = relativeLuminance(btnAccent) > 0.52 ? '#0B1120' : '#FFFFFF'

  // 文本/图标强调色：在暗色卡片上始终保持高对比清晰可读
  let accent = rawAccent
  if (isDark) {
    accent = ensureDarkContrast(rawAccent, cardSolid, contrast === 'enhanced' ? 7.2 : 5.8, '#F0F7FF')
    accentHover = mixHex(accent, '#FFFFFF', 0.18)
  }

  // 解析语义色：暗色模式全量保障 >= 6.5:1 可读对比度
  const cyan = isDark ? ensureDarkContrast(raw.cyan, cardSolid, 7.0, '#E0F7FF') : raw.cyan
  const purple = isDark ? ensureDarkContrast('#D8B4FE', cardSolid, 7.5, '#F5E8FF') : '#7C3AED'
  const orange = isDark ? ensureDarkContrast('#FDBA74', cardSolid, 7.5, '#FFF0DD') : '#D97706'
  const success = isDark ? ensureDarkContrast(raw.success, cardSolid, 7.2, '#DCFCE7') : raw.success
  const warning = isDark ? ensureDarkContrast(raw.warning, cardSolid, 8.0, '#FEF9C3') : raw.warning
  const danger = isDark ? ensureDarkContrast(raw.danger, cardSolid, 6.8, '#FFE4E6') : raw.danger

  // 解析卡片毛玻璃材质
  const useGlass = glassMode === 'glass' || (glassMode === 'theme' && preset.glass)
  const useTranslucent = glassMode === 'translucent'
  const card = useGlass
    ? rgba(cardSolid, isDark ? 0.78 : 0.8)
    : useTranslucent
      ? rgba(cardSolid, isDark ? 0.88 : 0.9)
      : cardSolid
  const cardHover = useGlass
    ? rgba(cardHoverSolid, isDark ? 0.88 : 0.92)
    : cardHoverSolid
  const cardBlur = useGlass ? '18px' : useTranslucent ? '8px' : '0px'

  return {
    preset,
    isDark,
    vars: {
      '--tx-canvas': canvas,
      '--tx-canvas-bg': useGlass
        ? (isDark
          ? `radial-gradient(900px circle at 12% 8%, ${rgba(accent, 0.14)}, transparent 55%), radial-gradient(760px circle at 88% 92%, ${rgba(cyan, 0.11)}, transparent 55%), ${canvas}`
          : `radial-gradient(960px circle at 10% 6%, ${rgba(accent, 0.1)}, transparent 56%), radial-gradient(780px circle at 90% 90%, ${rgba(cyan, 0.08)}, transparent 56%), ${canvas}`)
        : canvas,
      '--tx-rail': rail,
      '--tx-topbar': useGlass ? rgba(canvas, isDark ? 0.82 : 0.84) : canvas,
      '--tx-card': card,
      '--tx-card-solid': cardSolid,
      '--tx-card-hover': cardHover,
      '--tx-card-selected': mixHex(cardSolid, accent, isDark ? 0.2 : 0.1),
      '--tx-card-blur': cardBlur,
      '--tx-surface-sub': surfaceSub,
      '--tx-table-header-bg': tableHeaderBg,
      '--tx-table-stripe': tableStripe,
      '--tx-input': input,
      '--tx-input-focus': inputFocus,
      '--tx-drawer': mixHex(canvas, cardSolid, 0.55),
      '--tx-statusbar': rail,
      '--tx-media-bg': isDark ? mixHex(canvas, '#000000', 0.18) : '#182030',

      '--tx-border': border,
      '--tx-border-strong': borderStrong,
      '--tx-divider': divider,
      '--tx-inner-glow': isDark
        ? (useGlass ? 'rgba(220, 235, 255, 0.16)' : 'rgba(255, 255, 255, 0.07)')
        : (useGlass ? 'rgba(255, 255, 255, 0.9)' : 'rgba(255, 255, 255, 0.72)'),

      '--tx-text': text,
      '--tx-text-secondary': textSecondary,
      '--tx-text-muted': textMuted,

      '--tx-accent': accent,
      '--tx-accent-hover': accentHover,
      '--tx-accent-pressed': mixHex(btnAccent, '#000000', 0.18),
      '--tx-accent-soft': rgba(accent, isDark ? 0.16 : 0.11),
      '--tx-accent-border': rgba(accent, isDark ? 0.46 : 0.34),
      '--tx-accent-text': btnPrimaryText,
      '--tx-accent-grad-end': accentGradEnd,
      '--tx-btn-primary-top': btnPrimaryTop,
      '--tx-btn-primary-bottom': btnPrimaryBottom,
      '--tx-btn-primary-border': btnPrimaryBorder,
      '--tx-btn-primary-text': btnPrimaryText,
      '--tx-btn-primary-shadow': `0 2px 10px -2px ${rgba(btnAccent, isDark ? 0.5 : 0.34)}, 0 1px 2px rgba(0, 0, 0, ${isDark ? 0.32 : 0.12})`,

      '--tx-cyan': cyan,
      '--tx-cyan-soft': rgba(cyan, isDark ? 0.17 : 0.11),
      '--tx-purple': purple,
      '--tx-purple-soft': rgba(purple, isDark ? 0.18 : 0.11),
      '--tx-orange': orange,
      '--tx-orange-soft': rgba(orange, isDark ? 0.18 : 0.12),
      '--tx-success': success,
      '--tx-success-soft': rgba(success, isDark ? 0.17 : 0.12),
      '--tx-warning': warning,
      '--tx-warning-soft': rgba(warning, isDark ? 0.17 : 0.13),
      '--tx-danger': danger,
      '--tx-danger-soft': rgba(danger, isDark ? 0.18 : 0.11),

      '--tx-shadow-card': isDark
        ? (useGlass ? '0 8px 28px rgba(0, 0, 0, 0.36)' : '0 2px 10px rgba(0, 0, 0, 0.28)')
        : (useGlass ? '0 6px 24px rgba(15, 23, 42, 0.07)' : '0 1px 3px rgba(15, 23, 42, 0.05)'),
      '--tx-shadow-hover': isDark
        ? `0 12px 30px ${rgba(accent, 0.22)}`
        : `0 8px 24px ${rgba(accent, 0.12)}`,
      '--tx-shadow-drawer': isDark ? '-12px 0 36px rgba(0, 0, 0, 0.54)' : '-8px 0 28px rgba(15, 23, 42, 0.14)',
    },
  }
}
