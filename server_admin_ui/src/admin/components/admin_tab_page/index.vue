<!-- admin/components 共享外壳: monitor + biz 共用 -->
<!-- 顶部统计槽(可选) + 左侧折叠导航(SideTabNav) + 右侧内容槽 -->
<!-- 桌面端固定高度各自滚动, 移动端正常文档流; 固定高度/导航移动抽屉全部内置 -->
<!-- 用法:
       <AdminTabPage :groups="navGroups" :active-tab="activeTab" @switch="switchTab">
         <template #stats>...统计区(可选)...</template>
         <router-view />            // 默认插槽 = 右侧内容
       </AdminTabPage>
       // 页面级弹窗作为兄弟根节点放在 <AdminTabPage> 之后(el-dialog teleport 到 body) -->
<template>
  <div class="admin-tab-page p-2 md:p-4" :class="{ 'admin-tab-page--fill-viewport': fillViewport }">
    <div v-if="$slots.stats" :class="limitStatsHeight ? 'shrink-0 min-h-0 max-h-[30%] overflow-y-auto' : 'shrink-0'">
      <slot name="stats" />
    </div>
    <!-- 主内容区: 侧边栏 + 内容 -->
    <div
      class="flex-1 min-h-0 bg-t-surface rounded-lg shadow-md border flex flex-col md:flex-row"
      :class="mobileDocumentFlow ? 'overflow-visible md:overflow-hidden' : 'overflow-hidden'"
    >
      <SideTabNav :groups="groups" :active-tab="activeTab" :width="navWidth" @switch="(name) => emit('switch', name)" />
      <div
        class="admin-tab-content flex-1 min-w-0 p-2 md:p-4"
        :class="mobileDocumentFlow ? 'overflow-visible md:overflow-y-auto' : 'overflow-y-auto'"
      >
        <slot />
      </div>
    </div>
    <!-- 页面级弹窗等浮层: 在根内,滚动内容外, 保证页面单一根节点(供 RouterView Transition 动画) -->
    <slot name="overlay" />
  </div>
</template>

<script setup>
import SideTabNav from '@/admin/components/side_tab_nav/index.vue'

const props = defineProps({
  groups: { type: Array, required: true },
  activeTab: { type: String, default: '' },
  navWidth: { type: String, default: 'admin-business-nav' },
  mobileDocumentFlow: { type: Boolean, default: false },
  fillViewport: { type: Boolean, default: false },
  limitStatsHeight: { type: Boolean, default: false },
})
const emit = defineEmits(['switch'])
</script>

<style scoped lang="scss">
// 桌面端: 固定高度, 侧栏与内容各自独立滚动; 移动端: 正常文档流
// --admin-header-height 由 layout/index.vue 按标签栏位置派生, 与 app_main 的 padding-top 同一口径
.admin-tab-page {
  display: flex;
  flex-direction: column;
  @media (min-width: 768px) {
    height: calc(100vh - var(--admin-header-height) - 16px);
    overflow: hidden;
  }
}
.admin-tab-page.admin-tab-page--fill-viewport {
  height: calc(100dvh - var(--admin-header-height) - 16px);
  overflow: hidden;
}
// scrollbar 美化(UnoCSS 无法覆盖)
.admin-tab-content {
  scrollbar-width: thin;
  scrollbar-color: #cbd5e1 transparent;
}
html.dark .admin-tab-content {
  scrollbar-color: #555 transparent;
}
</style>
