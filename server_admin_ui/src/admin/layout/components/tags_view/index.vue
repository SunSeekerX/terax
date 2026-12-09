<template>
  <div id="tags-view-container" ref="tagsViewContainer" class="tags-view-container" :class="{ 'is-inline': inline }">
    <scroll-pane ref="scrollPaneRef" class="tags-view-wrapper" @scroll="handleScroll">
      <router-link
        v-for="tag in visitedViews"
        :key="tag.path"
        :data-path="tag.path"
        :class="isActive(tag) ? 'active' : ''"
        :to="{ path: tag.path, query: tag.query, fullPath: tag.fullPath }"
        class="tags-view-item"
        @click.middle="!isAffix(tag) ? closeSelectedTag(tag) : ''"
        @contextmenu.prevent="openMenu(tag, $event)"
      >
        {{ tag.title }}
        <span v-if="!isAffix(tag)" class="tag-close" @click.prevent.stop="closeSelectedTag(tag)">
          <i class="i-lucide-x w-3 h-3" />
        </span>
      </router-link>
    </scroll-pane>
    <Teleport to="body">
      <ul ref="contextMenuRef" v-show="visible" :style="{ left: left + 'px', top: top + 'px' }" class="contextmenu">
        <li @click="refreshSelectedTag(selectedTag)">
          <i class="i-lucide-rotate-cw w-3.5 h-3.5" />
          刷新页面
        </li>
        <li v-if="!isAffix(selectedTag)" @click="closeSelectedTag(selectedTag)">
          <i class="i-lucide-x w-3.5 h-3.5" />
          关闭当前
        </li>
        <li @click="closeOthersTags">
          <i class="i-lucide-x-circle w-3.5 h-3.5" />
          关闭其他
        </li>
        <li v-if="!isFirstView()" @click="closeLeftTags">
          <i class="i-lucide-arrow-left w-3.5 h-3.5" />
          关闭左侧
        </li>
        <li v-if="!isLastView()" @click="closeRightTags">
          <i class="i-lucide-arrow-right w-3.5 h-3.5" />
          关闭右侧
        </li>
        <li @click="closeAllTags(selectedTag)">
          <i class="i-lucide-x-circle w-3.5 h-3.5" />
          全部关闭
        </li>
      </ul>
    </Teleport>
  </div>
</template>

<script setup>
import { useResizeObserver } from '@vueuse/core'

import { getNormalPath } from '@/admin/libs/utils.js'
import * as libs from '@/admin/libs/index.js'
import { useTagsViewStore, usePermissionStore } from '@/admin/store/index.js'
import ScrollPane from './scroll_pane.vue'

// inline: 嵌在 navbar 面包屑右侧, 否则为 navbar 下方独立一行
defineProps({
  inline: { type: Boolean, default: false },
})

const visible = ref(false)
const top = ref(0)
const left = ref(0)
const selectedTag = ref({})
const affixTags = ref([])
const scrollPaneRef = ref(null)
const tagsViewContainer = ref(null)
const contextMenuRef = ref(null)
const menuAnchor = ref({ x: 0, y: 0 })

const route = useRoute()
const router = useRouter()

const visitedViews = computed(() => useTagsViewStore().visitedViews)
const routes = computed(() => usePermissionStore().routes)

watch(route, () => {
  closeMenu()
  addTags()
  moveToCurrentTag()
})
watch(visible, (value) => {
  if (value) {
    document.body.addEventListener('click', closeMenu)
    window.addEventListener('resize', closeMenu)
    window.addEventListener('scroll', closeMenu)
  } else {
    document.body.removeEventListener('click', closeMenu)
    window.removeEventListener('resize', closeMenu)
    window.removeEventListener('scroll', closeMenu)
  }
})
// 切换位置/TopNav/跨 992px 会重建本组件(独立行与内嵌是两个实例), 挂载时按路由切换同一口径定位当前标签
onMounted(() => {
  initTags()
  addTags()
  moveToCurrentTag()
})
// 挂载后容器尺寸变化(侧栏收展/窗口缩放/右侧菜单宽度变化)可能把当前标签挤出视口; 只做最小滚动, 已可见时不动
// 容器宽度只由布局决定, 增删标签不会触发
useResizeObserver(tagsViewContainer, () => moveToCurrentTag(false))
onUnmounted(() => {
  document.body.removeEventListener('click', closeMenu)
  window.removeEventListener('resize', closeMenu)
  window.removeEventListener('scroll', closeMenu)
})

function isActive(r) {
  return r.path === route.path
}
function isAffix(tag) {
  return tag.meta && tag.meta.affix
}
function isFirstView() {
  try {
    return (
      selectedTag.value.fullPath === '/admin/dashboard' || selectedTag.value.fullPath === visitedViews.value[1].fullPath
    )
  } catch (err) {
    return false
  }
}
function isLastView() {
  try {
    return selectedTag.value.fullPath === visitedViews.value[visitedViews.value.length - 1].fullPath
  } catch (err) {
    return false
  }
}
function filterAffixTags(routes, basePath = '') {
  let tags = []
  routes.forEach((route) => {
    if (route.meta && route.meta.affix) {
      const tagPath = getNormalPath(basePath + '/' + route.path)
      tags.push({
        fullPath: tagPath,
        path: tagPath,
        name: route.name,
        meta: { ...route.meta },
      })
    }
    if (route.children) {
      const tempTags = filterAffixTags(route.children, route.path)
      if (tempTags.length >= 1) {
        tags = [...tags, ...tempTags]
      }
    }
  })
  return tags
}
function initTags() {
  const res = filterAffixTags(routes.value)
  affixTags.value = res
  for (const tag of res) {
    // Must have tag name
    if (tag.name) {
      useTagsViewStore().addVisitedView(tag)
    }
  }
}
function addTags() {
  // 锚点页面(如 relay): tab 走子路由, 收敛成单标签(绑定当前真实子路由, 切 tab 原位更新)
  const anchor = route.matched.find((r) => r.meta && r.meta.tagAnchor)
  if (anchor) {
    useTagsViewStore().addAnchoredView(route, anchor)
    return false
  }
  const { name } = route
  if (name) {
    useTagsViewStore().addView(route)
    if (route.meta.link) {
      useTagsViewStore().addIframeView(route)
    }
  }
  return false
}
function moveToCurrentTag(revealNeighbors = true) {
  nextTick(() => {
    for (const r of visitedViews.value) {
      if (r.path === route.path) {
        scrollPaneRef.value.moveToTarget(r, revealNeighbors)
        // when query is different then update
        if (r.fullPath !== route.fullPath) {
          useTagsViewStore().updateVisitedView(route)
        }
      }
    }
  })
}
function refreshSelectedTag(view) {
  libs.refreshPage(view)
  if (route.meta.link) {
    useTagsViewStore().delIframeView(route)
  }
}
function closeSelectedTag(view) {
  libs.closePage(view).then(({ visitedViews }) => {
    if (isActive(view)) {
      toLastView(visitedViews, view)
    }
  })
}
function closeRightTags() {
  libs.closeRightPage(selectedTag.value).then((visitedViews) => {
    if (!visitedViews.find((i) => i.fullPath === route.fullPath)) {
      toLastView(visitedViews)
    }
  })
}
function closeLeftTags() {
  libs.closeLeftPage(selectedTag.value).then((visitedViews) => {
    if (!visitedViews.find((i) => i.fullPath === route.fullPath)) {
      toLastView(visitedViews)
    }
  })
}
function closeOthersTags() {
  router.push(selectedTag.value).catch(() => {})
  libs.closeOtherPage(selectedTag.value).then(() => {
    moveToCurrentTag()
  })
}
function closeAllTags(view) {
  libs.closeAllPage().then(({ visitedViews }) => {
    if (affixTags.value.some((tag) => tag.path === route.path)) {
      return
    }
    toLastView(visitedViews, view)
  })
}
function toLastView(visitedViews, view) {
  const latestView = visitedViews.slice(-1)[0]
  if (latestView) {
    router.push(latestView.fullPath)
  } else {
    // now the default is to redirect to the home page if there is no tags-view,
    // you can adjust it according to your needs.
    if (view.name === 'Dashboard') {
      // to reload home page
      router.replace({ path: '/admin/redirect' + view.fullPath })
    } else {
      router.push('/')
    }
  }
}
async function openMenu(tag, e) {
  menuAnchor.value = { x: e.clientX + 12, y: e.clientY }
  left.value = menuAnchor.value.x
  top.value = menuAnchor.value.y
  selectedTag.value = tag
  visible.value = true
  await nextTick()
  if (!visible.value || !contextMenuRef.value) return
  const { width, height } = contextMenuRef.value.getBoundingClientRect()
  left.value = Math.max(8, Math.min(menuAnchor.value.x, window.innerWidth - width - 8))
  top.value = Math.max(8, Math.min(menuAnchor.value.y, window.innerHeight - height - 8))
}
function closeMenu() {
  visible.value = false
}
function handleScroll() {
  closeMenu()
}
</script>

<style lang="scss" scoped>
.tags-view-container {
  width: 100%;
  height: var(--t-tagsview-height);
  border-bottom: 1px solid var(--t-border);
  background: var(--t-bg-surface);
  box-shadow: none;

  .tags-view-wrapper {
    .tags-view-item {
      display: inline-block;
      position: relative;
      height: var(--t-tag-height);
      margin-top: calc((var(--t-tagsview-height) - var(--t-tag-height)) / 2);
      margin-left: 3px;
      padding: 0 calc(var(--admin-navbar-item-padding) + 2px);
      border: none;
      border-radius: var(--t-tag-radius);
      background: transparent;
      color: var(--t-text-muted);
      font-size: var(--t-tag-font-size);
      line-height: var(--t-tag-height);
      cursor: pointer;
      transition: all var(--t-transition-fast) ease;

      &:first-of-type {
        margin-left: calc(var(--admin-navbar-item-padding) * 1.5);
      }

      &:last-of-type {
        margin-right: calc(var(--admin-navbar-item-padding) * 1.5);
      }

      &:hover {
        background: var(--t-bg-hover);
        color: var(--t-text-primary);
      }

      &.active {
        background-color: var(--t-color-primary);
        color: #fff;

        &::before {
          display: none;
        }
      }
    }
  }

  // 嵌入 navbar: 去掉独立行的高度/底边/底色, 占满面包屑与右侧菜单之间的剩余宽度, 标签垂直居中
  // basis 与面包屑同为 320px(见 navbar.vue .with-tags), 空间不足时两者等比收缩
  &.is-inline {
    flex: 1 1 320px;
    min-width: 0;
    height: 100%;
    border-bottom: none;
    background: transparent;

    // 内嵌标签栏继承 navbar 的最终高度.
    .tags-view-wrapper :deep(.el-scrollbar__wrap) {
      height: 100%;
    }

    .tags-view-wrapper .tags-view-item {
      margin-top: calc((var(--t-navbar-height) - var(--t-tag-height)) / 2);

      &:first-of-type {
        margin-left: 0;
      }
    }
  }
}

.contextmenu {
  position: fixed;
  z-index: 3000;
  width: max-content;
  max-width: calc(100vw - 16px);
  max-height: calc(100dvh - 16px);
  overflow: auto;
  margin: 0;
  padding: 4px;
  list-style-type: none;
  border: 1px solid var(--t-border);
  border-radius: var(--t-radius-md);
  background: var(--t-bg-surface);
  box-shadow: var(--t-shadow-md);
  color: var(--t-text-primary);
  font-size: calc(var(--admin-font-base) - 1px);
  font-weight: 500;

  li {
    margin: 0;
    padding: 6px 12px;
    display: flex;
    align-items: center;
    gap: 8px;
    border-radius: var(--t-radius-sm);
    cursor: pointer;

    &:hover {
      background: var(--t-bg-hover);
    }
  }
}
</style>

<style lang="scss">
.tags-view-wrapper {
  .tags-view-item {
    .tag-close {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 14px;
      height: 14px;
      margin-left: 4px;
      border-radius: 50%;
      transition: all var(--t-transition-fast) ease;
      vertical-align: middle;

      &:hover {
        background-color: var(--t-text-muted);
        color: #fff;
      }
    }

    &.active .tag-close:hover {
      background-color: rgba(255, 255, 255, 0.3);
    }
  }
}
</style>
