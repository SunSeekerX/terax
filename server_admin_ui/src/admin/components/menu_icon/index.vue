<template>
  <Icon v-if="resolved.type === 'iconify'" class="menu-icon" :icon="resolved.name" />
  <svg-icon v-else-if="resolved.type === 'svg'" class="menu-icon" :icon-class="resolved.name" />
</template>

<script setup>
import { computed } from 'vue'
import { Icon } from '@iconify/vue'

// svg-icon 名称 -> Lucide 图标类名映射
const ICON_MAP = {
  dashboard: 'i-lucide-layout-dashboard',
  system: 'i-lucide-settings',
  monitor: 'i-lucide-monitor',
  user: 'i-lucide-user',
  people: 'i-lucide-user',
  peoples: 'i-lucide-users',
  tool: 'i-lucide-wrench',
  guide: 'i-lucide-compass',
  tree: 'i-lucide-git-branch',
  post: 'i-lucide-briefcase',
  dict: 'i-lucide-book-open',
  form: 'i-lucide-file-text',
  log: 'i-lucide-scroll-text',
  logininfor: 'i-lucide-log-in',
  online: 'i-lucide-wifi',
  job: 'i-lucide-calendar-clock',
  redis: 'i-lucide-database',
  druid: 'i-lucide-database',
  server: 'i-lucide-server',
  code: 'i-lucide-code',
  build: 'i-lucide-blocks',
  email: 'i-lucide-mail',
  message: 'i-lucide-message-square',
  phone: 'i-lucide-phone',
  date: 'i-lucide-calendar',
  list: 'i-lucide-list',
  edit: 'i-lucide-pencil',
  chart: 'i-lucide-chart-bar',
  bug: 'i-lucide-bug',
  link: 'i-lucide-link',
  table: 'i-lucide-table',
  money: 'i-lucide-banknote',
  shopping: 'i-lucide-shopping-cart',
  star: 'i-lucide-star',
  lock: 'i-lucide-lock',
  password: 'i-lucide-lock',
  search: 'i-lucide-search',
  size: 'i-lucide-maximize-2',
  fullscreen: 'i-lucide-maximize',
  'exit-fullscreen': 'i-lucide-minimize',
  validCode: 'i-lucide-shield-check',
  download: 'i-lucide-download',
  upload: 'i-lucide-upload',
  nested: 'i-lucide-layers',
  documentation: 'i-lucide-book-open-text',
  component: 'i-lucide-component',
  clipboard: 'i-lucide-clipboard',
  example: 'i-lucide-flask-conical',
  icon: 'i-lucide-smile',
  color: 'i-lucide-palette',
  international: 'i-lucide-globe',
  language: 'i-lucide-languages',
  swagger: 'i-lucide-file-code',
  theme: 'i-lucide-paintbrush',
  number: 'i-lucide-hash',
  skill: 'i-lucide-zap',
  education: 'i-lucide-graduation-cap',
  excel: 'i-lucide-file-spreadsheet',
  pdf: 'i-lucide-file-type',
  zip: 'i-lucide-archive',
  question: 'i-lucide-circle-help',
  404: 'i-lucide-file-warning',
  github: 'i-lucide-github',
}

const props = defineProps({
  iconClass: { type: String, default: '' },
})

// 解析图标来源: svg: 前缀强制走本地 svg(所见即所得); prefix:name / i-{set}-{icon-name} / ICON_MAP 别名走 iconify; 其余旧名兜底 svg
const resolved = computed(() => {
  const icon = props.iconClass
  if (!icon || icon === '#') return { type: 'none', name: '' }
  if (icon.startsWith('svg:')) return { type: 'svg', name: icon.slice(4) }
  if (icon.includes(':')) return { type: 'iconify', name: icon }
  // i-{集合}-{名} -> {集合}:{名},图标名可能继续带 -, 只切第一段集合名
  if (icon.startsWith('i-') && icon.slice(2).includes('-')) {
    const raw = icon.slice(2)
    const splitAt = raw.indexOf('-')
    return { type: 'iconify', name: `${raw.slice(0, splitAt)}:${raw.slice(splitAt + 1)}` }
  }
  const mapped = ICON_MAP[icon]
  if (mapped && mapped.startsWith('i-') && mapped.slice(2).includes('-')) {
    const raw = mapped.slice(2)
    const splitAt = raw.indexOf('-')
    return { type: 'iconify', name: `${raw.slice(0, splitAt)}:${raw.slice(splitAt + 1)}` }
  }
  return { type: 'svg', name: icon }
})
</script>

<style scoped>
.menu-icon {
  width: 1em;
  height: 1em;
  fill: currentcolor;
  vertical-align: -2px;
}
</style>
