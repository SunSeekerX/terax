<template>
  <div :class="classObj" class="app-wrapper" :style="bottomDockPadStyle">
    <div v-if="device === 'mobile' && sidebar.opened" class="drawer-bg" @click="handleClickOutside" />
    <sidebar v-if="!sidebar.hide" class="sidebar-container" />
    <div :class="{ hasTagsRow: tagsViewPlacement === 'row', sidebarHide: sidebar.hide }" class="main-container">
      <div :class="{ 'fixed-header': fixedHeader }">
        <navbar @setLayout="setLayout" />
        <tags-view v-if="tagsViewPlacement === 'row'" />
      </div>
      <app-main />
      <settings ref="settingRef" />
    </div>
    <bottom-dock v-if="showBottomDock" />
  </div>
</template>

<script setup>
import { useWindowSize } from '@vueuse/core'

import { useAppStore, MOBILE_WIDTH, useSettingsStore } from '@/admin/store/index.js'
import Sidebar from './components/sidebar/index.vue'
import AppMain from './components/app_main.vue'
import Navbar from './components/navbar.vue'
import Settings from './components/settings/index.vue'
import TagsView from './components/tags_view/index.vue'
import BottomDock from './components/bottom_dock/index.vue'

const settingsStore = useSettingsStore()
const appStore = useAppStore()
const sidebar = computed(() => appStore.sidebar)
const device = computed(() => appStore.device)
const tagsViewPlacement = computed(() => settingsStore.tagsViewPlacement)
const fixedHeader = computed(() => settingsStore.fixedHeader)
// 底部 Dock 仅液态玻璃 + 桌面; 移动端保留侧栏抽屉
const showBottomDock = computed(
  () => settingsStore.bottomDock && settingsStore.dataTheme === 'liquid_glass' && device.value !== 'mobile',
)
const bottomDockPadStyle = computed(() => (showBottomDock.value ? { paddingBottom: '88px' } : undefined))

const classObj = computed(() => ({
  hideSidebar: !sidebar.value.opened,
  openSidebar: sidebar.value.opened,
  withoutAnimation: sidebar.value.withoutAnimation,
  mobile: device.value === 'mobile',
  bottomDock: showBottomDock.value,
}))

const { width } = useWindowSize()

// 只监听宽度变化,避免 sidebar.opened 变化时触发关闭
watch(
  width,
  (newWidth, previousWidth) => {
    if (newWidth < MOBILE_WIDTH) {
      appStore.toggleDevice('mobile')
      appStore.closeSideBar({ withoutAnimation: true })
    } else {
      appStore.toggleDevice('desktop')
      if (previousWidth < MOBILE_WIDTH && !appStore.sidebar.opened) appStore.toggleSideBar(true)
    }
  },
  { immediate: true },
)

watch(
  showBottomDock,
  (enabled) => {
    if (enabled) {
      appStore.toggleSideBarHide(true)
      return
    }
    // 关掉 Dock 且未开 TopNav 时恢复侧栏
    if (!settingsStore.topNav) appStore.toggleSideBarHide(false)
  },
  { immediate: true },
)

function handleClickOutside() {
  appStore.closeSideBar({ withoutAnimation: false })
}

const settingRef = ref(null)
function setLayout() {
  settingRef.value.openSetting()
}
</script>

<style lang="scss" scoped>
@use '@/admin/assets/styles/mixin' as *;
@use '@/admin/assets/styles/variables.module' as *;

.app-wrapper {
  position: relative;
  width: 100%;
  // min-height 而非 height: 背景/内容可随主区长高, 避免液态玻璃等主题视口断层
  min-height: 100%;

  @include clearfix;
}

// 头部总高唯一口径: app_main 占位与各页面固定高度/移动抽屉偏移统一读 --admin-header-height
.main-container {
  --admin-header-height: var(--t-navbar-height);

  &.hasTagsRow {
    --admin-header-height: calc(var(--t-navbar-height) + var(--t-tagsview-height));
  }
}

.drawer-bg {
  // 锚视口而非 wrapper:文档滚动到任意位置打开侧边栏,遮罩都盖住当前屏
  position: fixed;
  z-index: 999;
  top: 0;
  left: 0;
  width: 100%;
  height: 100%;
  opacity: 0.3;
  background: #000;
}

.fixed-header {
  position: fixed;
  z-index: 9;
  top: 0;
  right: 0;
  width: calc(100% - #{$base-sidebar-width});
  transition: width 0.28s;
}

.hideSidebar .fixed-header {
  width: calc(100% - var(--admin-sidebar-collapsed-width));
}

.sidebarHide .fixed-header {
  width: 100%;
}

.mobile .fixed-header {
  width: 100%;
}
</style>
