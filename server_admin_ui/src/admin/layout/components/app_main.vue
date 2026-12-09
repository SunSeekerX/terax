<template>
  <section class="app-main">
    <router-view v-slot="{ Component, route }">
      <transition name="fade-transform" mode="out-in">
        <keep-alive :include="tagsViewStore.cachedViews">
          <component v-if="!route.meta.link" :is="Component" :key="compKey(route)" />
        </keep-alive>
      </transition>
    </router-view>
    <iframe-toggle />
  </section>
</template>

<script setup>
import { useTagsViewStore } from '@/admin/store/index.js'
import { resolveAnchorPath } from '@/admin/libs/route_anchor.js'
import iframeToggle from './iframe_toggle/index.vue'

const tagsViewStore = useTagsViewStore()

// 带 tagAnchor 的页面(如 relay)其 tab 走子路由, key 收敛到锚点路径,
// 切 tab 时 key 不变, 父页面(统计头/导航)保持挂载, 只换内部 router-view
const compKey = (route) => {
  const anchor = route.matched.find((r) => r.meta && r.meta.tagAnchor)
  if (!anchor) return route.path
  return resolveAnchorPath(anchor.path, route.params)
}
</script>

<style lang="scss" scoped>
.app-main {
  position: relative;
  width: 100%;

  // --admin-header-height 由 layout/index.vue 按标签栏位置派生
  min-height: calc(100vh - var(--admin-header-height));
  overflow: hidden;
}

.fixed-header + .app-main {
  padding-top: var(--admin-header-height);
}
</style>
