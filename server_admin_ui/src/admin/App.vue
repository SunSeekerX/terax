<script setup>
import { useRoute } from 'vue-router'

import { useAppStore, useSettingsStore } from '@/admin/store/index.js'
import { isDark } from '@/admin/libs/dark_mode.js'
import { applyTheme } from '@/admin/libs/theme_tokens.js'
import { startVersionCheck, stopVersionCheck } from '@/shared/libs/version_check.js'
import BackendError from '@/admin/views/backend_error.vue'
import VersionBadge from '@/admin/components/version_badge.vue'
import IconLoadNotice from '@/admin/components/icon_select/load_notice.vue'
import { useAdminDisplay } from '@/admin/libs/display.js'
import { useDisplayRoot } from '@/shared/libs/use_display_preferences.js'

// 组件尺寸的 Element Plus 侧收口在 main.js(app.use 传 computed), 覆盖组件树 + 函数式服务;
// 这里只负责 CSS 侧: 把挡位写到 html 属性上驱动控件宽度缩放
const appStore = useAppStore()
const route = useRoute()
const settingsStore = useSettingsStore()
useDisplayRoot('admin', useAdminDisplay(), isDark)
watch(
  () => settingsStore.menuItemHeight,
  (height) => document.documentElement.style.setProperty('--admin-menu-item-height', `${height}px`),
  { immediate: true },
)

// 依赖 store 的主题同步在 Pinia 安装后的组件 setup 中启动.
watch(
  isDark,
  (dark) => {
    if (!document.documentElement.hasAttribute('data-admin-theme')) return
    applyTheme(settingsStore.dataTheme, dark)
  },
  { immediate: true },
)

// 档位同时驱动 CSS 侧的控件宽度缩放(html[data-admin-size] -> --admin-field-scale -> field-w-N)
// 换档时 EP 的横向 padding 与字号一起长, 宽度不跟着放大会截断文本; 推导见 tokens/_base.scss
// 写 html 而非 #app: 弹层 teleport 到 body 外, 挂在 #app 上变量取不到
watch(
  () => appStore.size,
  (size) => document.documentElement.setAttribute('data-admin-size', size),
  { immediate: true },
)

watch(
  () => appStore.baseFontSize,
  (size) => document.documentElement.style.setProperty('--admin-font-reference', `${size}px`),
  { immediate: true },
)

onMounted(() => {
  startVersionCheck()
})

onUnmounted(() => {
  stopVersionCheck()
  document.documentElement.style.removeProperty('--admin-font-reference')
})
</script>

<template>
  <router-view />
  <BackendError />
  <VersionBadge />
  <IconLoadNotice />
</template>

<style lang="scss">
@import url('@/shared/fonts/inter/inter_local.css');

/* 全局字体 - 由 token 驱动,仅管理系统页面生效 */
html[data-admin-theme] {
  font-family: var(--t-font-family) !important;
  font-weight: var(--display-font-weight, 500) !important;
  letter-spacing: var(--t-letter-spacing);
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
}

html[data-admin-theme] body,
html[data-admin-theme] #app {
  font-family: var(--t-font-family);
  font-weight: var(--display-font-weight, 500);
}

html[data-admin-theme] * {
  font-family: inherit;
  font-weight: var(--display-font-weight, 500);
  font-feature-settings: 'tnum';
  text-shadow: var(--admin-text-shadow);
  box-sizing: border-box;
}

/* 金额显示专用样式 */
html[data-admin-theme] .amount {
  font-weight: var(--t-font-weight-medium);
  font-feature-settings: 'tnum';
}
</style>
