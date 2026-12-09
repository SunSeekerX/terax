<template>
  <!-- 液态玻璃主题专属底部 Dock: 居中; 悬停/点击上弹子菜单; iOS 弹簧动画 -->
  <nav ref="dockRef" class="admin-bottom-dock" aria-label="Bottom dock">
    <div class="admin-bottom-dock__track">
      <div
        v-for="item in dockItems"
        :key="item.key"
        class="admin-bottom-dock__slot"
        @mouseenter="onItemEnter(item)"
        @mouseleave="onItemLeave"
      >
        <button
          :ref="(el) => setItemRef(item.key, el)"
          type="button"
          class="admin-bottom-dock__item"
          :class="{ active: isItemActive(item), open: openKey === item.key }"
          :title="item.title"
          @click="onItemClick(item)"
        >
          <menu-icon v-if="item.icon" :icon-class="item.icon" />
          <span class="admin-bottom-dock__label">{{ item.title }}</span>
          <span v-if="item.children?.length" class="admin-bottom-dock__caret" aria-hidden="true">▴</span>
        </button>
      </div>
    </div>

    <Teleport to="body">
      <Transition name="admin-dock-panel">
        <div
          v-if="openItem?.children?.length"
          class="admin-bottom-dock__panel"
          :style="panelFixedStyle"
          @mouseenter="onPanelEnter"
          @mouseleave="onItemLeave"
          @click.stop
        >
          <template v-for="child in openItem.children" :key="child.key">
            <button
              v-if="!child.children?.length"
              type="button"
              class="admin-bottom-dock__panel-item"
              :class="{ active: isPathActive(child.path) }"
              @click="navigate(child)"
            >
              <menu-icon v-if="child.icon" :icon-class="child.icon" />
              <span>{{ child.title }}</span>
            </button>
            <div v-else class="admin-bottom-dock__group">
              <div class="admin-bottom-dock__group-title">
                <menu-icon v-if="child.icon" :icon-class="child.icon" />
                <span>{{ child.title }}</span>
              </div>
              <button
                v-for="grand in child.children"
                :key="grand.key"
                type="button"
                class="admin-bottom-dock__panel-item nested"
                :class="{ active: isPathActive(grand.path) }"
                @click="navigate(grand)"
              >
                <menu-icon v-if="grand.icon" :icon-class="grand.icon" />
                <span>{{ grand.title }}</span>
              </button>
            </div>
          </template>
        </div>
      </Transition>
    </Teleport>
  </nav>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { isExternal } from '@/admin/libs/validate.js'
import { getNormalPath } from '@/admin/libs/utils.js'
import { usePermissionStore } from '@/admin/store/index.js'
import MenuIcon from '@/admin/components/menu_icon/index.vue'

const route = useRoute()
const router = useRouter()
const permissionStore = usePermissionStore()
const openKey = ref('')
const dockRef = ref(null)
const itemRefs = ref({})
const panelFixedStyle = ref({})
let closeTimer = null

const setItemRef = (key, el) => {
  if (el) itemRefs.value[key] = el
  else delete itemRefs.value[key]
}

const showingChildren = (children = []) => (children || []).filter((child) => !child.hidden)

const resolvePath = (routePath, basePath) => {
  if (isExternal(routePath)) return routePath
  if (isExternal(basePath)) return basePath
  return getNormalPath(`${basePath}/${routePath}`)
}

const mapLeaf = (routeItem, basePath) => {
  const path = resolvePath(routeItem.path, basePath)
  return {
    key: path || routeItem.name || routeItem.meta?.title,
    title: routeItem.meta?.title || routeItem.name || path,
    icon: routeItem.meta?.icon,
    path,
    query: routeItem.query,
  }
}

const mapNode = (routeItem, basePath = '') => {
  if (routeItem.hidden) return null
  const kids = showingChildren(routeItem.children)
  const selfBase = basePath ? resolvePath(routeItem.path, basePath) : routeItem.path

  // 与 sidebar_item 一致: 仅一个可见子节点且非 alwaysShow 时, 提升为叶子
  if (kids.length === 1 && !routeItem.alwaysShow && (!kids[0].children || !showingChildren(kids[0].children).length)) {
    const only = kids[0]
    return {
      ...mapLeaf(only, selfBase),
      icon: only.meta?.icon || routeItem.meta?.icon,
      title: only.meta?.title || routeItem.meta?.title || only.name,
      children: null,
    }
  }

  if (kids.length === 0) {
    return {
      key: selfBase || routeItem.name || routeItem.meta?.title,
      title: routeItem.meta?.title || routeItem.name || selfBase,
      icon: routeItem.meta?.icon,
      path: selfBase,
      query: routeItem.query,
      children: null,
    }
  }

  return {
    key: selfBase || routeItem.name || routeItem.meta?.title,
    title: routeItem.meta?.title || routeItem.name || selfBase,
    icon: routeItem.meta?.icon,
    path: selfBase,
    children: kids.map((child) => mapNode(child, selfBase)).filter(Boolean),
  }
}

const dockItems = computed(() => {
  const routes = permissionStore.sidebarRouters || []
  return routes.map((item) => mapNode(item, '')).filter(Boolean)
})

const openItem = computed(() => dockItems.value.find((item) => item.key === openKey.value) || null)

const isPathActive = (path) => {
  if (!path || typeof path !== 'string') return false
  if (route.path === path) return true
  return route.path.startsWith(path.endsWith('/') ? path : path + '/')
}

const isItemActive = (item) => {
  if (!item.children?.length) return isPathActive(item.path)
  return item.children.some((child) => {
    if (child.children?.length) return child.children.some((grand) => isPathActive(grand.path))
    return isPathActive(child.path)
  })
}

const clearCloseTimer = () => {
  if (!closeTimer) return
  clearTimeout(closeTimer)
  closeTimer = null
}

const openPanel = (key) => {
  clearCloseTimer()
  openKey.value = key
  placePanel()
  // 过渡/字体度量后再校一次, 避免首帧高度偏大顶出视口
  requestAnimationFrame(() => placePanel())
}

const scheduleClose = () => {
  clearCloseTimer()
  closeTimer = setTimeout(() => {
    openKey.value = ''
    closeTimer = null
  }, 160)
}

const navigate = (item) => {
  clearCloseTimer()
  openKey.value = ''
  if (!item?.path) return
  if (isExternal(item.path)) {
    window.open(item.path, '_blank', 'noopener,noreferrer')
    return
  }
  if (item.query) {
    try {
      const query = typeof item.query === 'string' ? JSON.parse(item.query) : item.query
      router.push({ path: item.path, query })
      return
    } catch (e) {
      console.error(e)
    }
  }
  router.push(item.path)
}

const placePanel = async () => {
  await nextTick()
  const key = openKey.value
  const trigger = itemRefs.value[key]
  if (!trigger || !openItem.value?.children?.length) {
    panelFixedStyle.value = {}
    return
  }
  const rect = trigger.getBoundingClientRect()
  const margin = 10
  const gap = 8
  const maxW = Math.min(280, window.innerWidth - margin * 2)
  const preferRight = rect.left + rect.width / 2 > window.innerWidth * 0.45
  // 贴在触发器上方, 高度严格不超过上方剩余空间
  const bottom = Math.max(margin, Math.round(window.innerHeight - rect.top + gap))
  const spaceAbove = Math.max(96, Math.round(rect.top - margin - gap))
  const maxH = Math.min(380, Math.round(window.innerHeight * 0.55), spaceAbove)

  if (preferRight) {
    const right = Math.max(margin, window.innerWidth - rect.right)
    const width = Math.min(maxW, Math.max(160, rect.right - margin))
    panelFixedStyle.value = {
      position: 'fixed',
      left: 'auto',
      right: `${Math.round(right)}px`,
      bottom: `${bottom}px`,
      width: `${Math.round(width)}px`,
      maxWidth: `calc(100vw - ${margin * 2}px)`,
      maxHeight: `${maxH}px`,
      zIndex: 1100,
    }
    return
  }

  const width = maxW
  let left = rect.left + rect.width / 2 - width / 2
  left = Math.max(margin, Math.min(left, window.innerWidth - width - margin))
  panelFixedStyle.value = {
    position: 'fixed',
    left: `${Math.round(left)}px`,
    right: 'auto',
    bottom: `${bottom}px`,
    width: `${Math.round(width)}px`,
    maxWidth: `calc(100vw - ${margin * 2}px)`,
    maxHeight: `${maxH}px`,
    zIndex: 1100,
  }
}

// 桌面悬停打开; 点击仍保留(触控/切换关)
const onItemEnter = (item) => {
  if (!item.children?.length) return
  openPanel(item.key)
}

const onItemLeave = () => scheduleClose()
const onPanelEnter = () => clearCloseTimer()

const onItemClick = (item) => {
  if (item.children?.length) {
    if (openKey.value === item.key) {
      openKey.value = ''
      return
    }
    openPanel(item.key)
    return
  }
  navigate(item)
}

watch(openKey, (key) => {
  if (key) placePanel()
})

watch(
  () => route.fullPath,
  () => {
    clearCloseTimer()
    openKey.value = ''
  },
)

const onPointerDown = (event) => {
  if (!openKey.value) return
  const inDock = event.target?.closest?.('.admin-bottom-dock')
  const inPanel = event.target?.closest?.('.admin-bottom-dock__panel')
  if (!inDock && !inPanel) openKey.value = ''
}

const onViewportChange = () => {
  if (openKey.value) placePanel()
}

onMounted(() => {
  document.addEventListener('pointerdown', onPointerDown)
  window.addEventListener('resize', onViewportChange, { passive: true })
  window.addEventListener('scroll', onViewportChange, { passive: true, capture: true })
})
onUnmounted(() => {
  clearCloseTimer()
  document.removeEventListener('pointerdown', onPointerDown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
})
</script>

<style lang="scss" scoped>
.admin-bottom-dock {
  position: fixed;
  z-index: 1002;
  left: 50%;
  bottom: 16px;
  transform: translateX(-50%);
  width: fit-content;
  max-width: min(96vw, 980px);
  border-radius: 28px;
  padding: 8px 10px;
}

.admin-bottom-dock__track {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  overflow-x: auto;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    width: 0;
    height: 0;
    display: none;
  }
}

.admin-bottom-dock__slot {
  position: relative;
  flex: 0 0 auto;
  display: flex;
  align-items: center;
}

.admin-bottom-dock__item {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-width: 72px;
  max-width: 110px;
  min-height: 64px;
  padding: 8px 10px 6px;
  border: none;
  border-radius: 18px;
  background: transparent;
  color: var(--t-sidebar-text, var(--t-text-secondary));
  cursor: pointer;
  transition:
    transform 180ms cubic-bezier(0.22, 1, 0.36, 1),
    background-color 180ms ease,
    color 180ms ease;

  :deep(.menu-icon) {
    width: 20px;
    height: 20px;
    margin: 0;
  }

  &:hover {
    transform: translateY(-2px) scale(1.04);
    background: var(--t-dock-item-hover, var(--t-bg-hover));
  }

  &.open {
    background: var(--t-dock-item-hover, var(--t-bg-hover));
  }

  &.active {
    background: var(--t-dock-item-active, var(--t-bg-active));
    color: var(--t-sidebar-text-active, var(--t-color-primary));
  }
}

.admin-bottom-dock__label {
  font-size: var(--admin-font-base);
  line-height: 1.15;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.admin-bottom-dock__caret {
  position: absolute;
  top: 4px;
  right: 6px;
  font-size: var(--admin-font-tag);
  line-height: 1;
  opacity: 0.55;
}

@media (prefers-reduced-motion: reduce) {
  .admin-bottom-dock__item {
    transition: none;
  }

  .admin-bottom-dock__item:hover {
    transform: none;
  }
}
</style>

<style lang="scss">
.admin-bottom-dock__panel {
  min-width: 160px;
  max-height: min(60vh, 420px);
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 8px;
  border-radius: 18px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  box-sizing: border-box;
  transform-origin: bottom center;
  background: var(--t-dock-panel-bg, var(--t-bg-surface, rgba(255, 255, 255, 0.92)));
  border: 1px solid var(--t-dock-border, var(--t-border, rgba(0, 0, 0, 0.08)));
  box-shadow: var(--t-dock-shadow, var(--t-shadow-lg, 0 12px 40px rgba(0, 0, 0, 0.16)));
  backdrop-filter: saturate(200%) blur(36px);
  -webkit-backdrop-filter: saturate(200%) blur(36px);
  scrollbar-width: thin;
}

.admin-bottom-dock__panel-item,
.admin-bottom-dock__group-title {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  border: none;
  background: transparent;
  color: var(--t-text-primary);
  text-align: left;
  border-radius: 12px;
  padding: 8px 10px;
  cursor: pointer;
  font-size: var(--admin-font-base);
  box-sizing: border-box;
  min-width: 0;

  .menu-icon {
    width: 16px;
    height: 16px;
    margin: 0;
    flex-shrink: 0;
  }

  > span {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.admin-bottom-dock__panel-item:hover,
.admin-bottom-dock__panel-item.active {
  background: var(--t-dock-item-active, var(--t-bg-active));
  color: var(--t-sidebar-text-active, var(--t-color-primary));
}

.admin-bottom-dock__panel-item.nested {
  padding-left: 28px;
  color: var(--t-text-secondary);
}

.admin-bottom-dock__group-title {
  cursor: default;
  font-weight: 600;
  color: var(--t-text-secondary);
  font-size: var(--admin-font-base);
}

/* iOS 风格弹簧弹出: 不用 scale/blur, 避免顶边视觉裁切 */
.admin-dock-panel-enter-active {
  transition:
    opacity 0.22s ease,
    transform 0.28s cubic-bezier(0.22, 1, 0.36, 1);
}
.admin-dock-panel-leave-active {
  transition:
    opacity 0.16s ease,
    transform 0.18s ease;
}
.admin-dock-panel-enter-from,
.admin-dock-panel-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

@media (prefers-reduced-motion: reduce) {
  .admin-dock-panel-enter-active,
  .admin-dock-panel-leave-active {
    transition: opacity 0.12s ease !important;
  }
  .admin-dock-panel-enter-from,
  .admin-dock-panel-leave-to {
    transform: none !important;
  }
}
</style>
