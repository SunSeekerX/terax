<template>
  <div ref="sidebarRoot" :class="{ 'has-logo': showLogo }">
    <logo v-if="showLogo" :collapse="isCollapse" />
    <el-scrollbar wrap-class="scrollbar-wrapper">
      <el-menu
        :key="menuKey"
        :default-active="activeMenu"
        :collapse="isCollapse"
        :unique-opened="uniqueOpened"
        :default-openeds="defaultOpeneds"
        :collapse-transition="false"
        mode="vertical"
        @open="onMenuOpen"
        @close="onMenuClose"
      >
        <sidebar-item
          v-for="(route, index) in sidebarRouters"
          :key="route.path + index"
          :item="route"
          :base-path="route.path"
        />
      </el-menu>
    </el-scrollbar>
    <div class="sidebar-version">
      <template v-if="isCollapse">v{{ appVersion }}</template>
      <template v-else>
        <div class="whitespace-nowrap">
          v{{ appVersion }}<span v-if="buildHash"> - {{ buildHash }}</span>
        </div>
        <div v-if="buildTime" class="sidebar-build-time whitespace-nowrap">{{ buildTime }}</div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { useAppStore, useSettingsStore, usePermissionStore } from '@/admin/store/index.js'
import { appVersion, buildTime, buildHash, useInlineVersion } from '@/shared/libs/version_check.js'
import { isExternal } from '@/admin/libs/validate.js'
import { getNormalPath } from '@/admin/libs/utils.js'
import { storage, SysKeys } from '@/shared/libs/storage/index.js'
import { useAdaptiveSidebarWidth } from '@/admin/libs/adaptive_nav_width.js'
import Logo from './logo.vue'
import SidebarItem from './sidebar_item.vue'

const route = useRoute()
const appStore = useAppStore()
const settingsStore = useSettingsStore()
const permissionStore = usePermissionStore()

const sidebarRouters = computed(() => permissionStore.sidebarRouters)
const sidebarRoot = ref(null)
useAdaptiveSidebarWidth(sidebarRouters, sidebarRoot)
const showLogo = computed(() => settingsStore.sidebarLogo)
const isCollapse = computed(() => !appStore.sidebar.opened)
// 手风琴与展开全部语义互斥,展开全部优先:兜底旧配置两者同真的情况
const uniqueOpened = computed(() => !settingsStore.menuExpandAll && settingsStore.menuUniqueOpened)

// 移动端收起时整个侧边栏被平移出屏幕,版本号不可见,撤销登记让全局徽章兜底
const versionVisible = computed(() => !(appStore.device === 'mobile' && !appStore.sidebar.opened))
useInlineVersion(versionVisible)

const activeMenu = computed(() => {
  const { meta, path } = route
  if (meta.activeMenu) {
    return meta.activeMenu
  }
  return path
})

// 记住展开的子菜单:索引来自 el-menu 的 open/close 事件,localStorage 持久化
const openedMenus = ref(storage.get(SysKeys.sidebarOpened, []))
const saveOpened = () => storage.set(SysKeys.sidebarOpened, openedMenus.value)

// 存量脏数据收敛:修 onMenuOpen 之前攒下的多链列表(手风琴下不可能同时展开多条链),
// 否则老用户刷新仍是全展开.index 就是路由路径,祖先关系靠前缀判定;
// 取最后压入的那条(时序最近)链,其余丢弃
const pruneToSingleChain = (indexes) => {
  const last = indexes[indexes.length - 1]
  if (!last) return indexes
  return indexes.filter((index) => last === index || last.startsWith(index + '/'))
}
if (uniqueOpened.value && openedMenus.value.length > 1) {
  openedMenus.value = pruneToSingleChain(openedMenus.value)
  saveOpened()
}

// 手风琴模式下 el-menu 打开新菜单时会在内部静默把同级已展开项 filter 掉,不发 close 事件
// (见 menu.mjs 的 openMenu),这里必须同样按 indexPath 收敛;否则持久化列表只增不减,
// 刷新时 default-openeds 把历史攒的全灌回去 = 全部展开(且 initMenu 因 index 已在列表里提前 return,纠正不了)
const onMenuOpen = (index, indexPath) => {
  if (settingsStore.menuExpandAll) return
  if (openedMenus.value.includes(index)) return
  if (uniqueOpened.value) openedMenus.value = openedMenus.value.filter((opened) => indexPath.includes(opened))
  openedMenus.value.push(index)
  saveOpened()
}
const onMenuClose = (index) => {
  if (settingsStore.menuExpandAll) return
  const i = openedMenus.value.indexOf(index)
  if (i !== -1) {
    openedMenus.value.splice(i, 1)
    saveOpened()
  }
}

// 复刻 sidebar_item 的 index 生成规则,收集所有会渲染成 el-sub-menu 的 index
const resolveIndex = (routePath, basePath) => {
  if (isExternal(routePath)) return routePath
  if (isExternal(basePath)) return basePath
  return getNormalPath(basePath + '/' + routePath)
}
const collectSubMenu = (item, basePath, acc) => {
  if (item.hidden) return
  const showingChildren = (item.children || []).filter((child) => !child.hidden)
  const isSubMenu =
    item.alwaysShow || showingChildren.length >= 2 || (showingChildren.length === 1 && !!showingChildren[0].children)
  if (!isSubMenu) return
  acc.push(resolveIndex(item.path, basePath))
  for (const child of showingChildren) {
    collectSubMenu(child, resolveIndex(child.path, basePath), acc)
  }
}
const allSubMenuIndexes = computed(() => {
  const acc = []
  for (const sidebarRoute of sidebarRouters.value) {
    collectSubMenu(sidebarRoute, sidebarRoute.path, acc)
  }
  return acc
})

// default-openeds 仅挂载时生效:展开全部用全部索引,否则用记住的索引
const defaultOpeneds = computed(() => (settingsStore.menuExpandAll ? allSubMenuIndexes.value : openedMenus.value))

// 配置变化或侧边栏路由组变化时强制重挂 el-menu,让 default-openeds 重新应用
// 用 path 列表而非 length: 顶部导航切到另一组同样数量的路由时也能重挂, 避免旧展开状态残留
const menuKey = computed(() => {
  const paths = sidebarRouters.value.map((sidebarRoute) => sidebarRoute.path).join(',')
  return `${settingsStore.menuExpandAll}_${settingsStore.menuUniqueOpened}_${paths}`
})
</script>

<style lang="scss" scoped>
.sidebar-version {
  padding: 8px 12px;
  color: var(--t-sidebar-logo-text, #909399);
  // 比菜单小两号, 但跟着"组件尺寸"档位一起长(见 tokens/_base.scss"字号缩放")
  font-size: calc(var(--admin-font-base) - 2px);
  text-align: center;
  opacity: 0.6;
  user-select: none;
}
.sidebar-build-time {
  margin-top: 2px;
  font-size: calc(var(--admin-font-base) - 4px);
  opacity: 0.85;
}
</style>
