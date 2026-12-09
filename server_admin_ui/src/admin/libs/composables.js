import { computed, ref, unref, watch, onMounted, onUnmounted } from 'vue'

import { useAppStore, MOBILE_WIDTH } from '@/admin/store/index.js'
import { measureTableAvailableHeight, tableViewportAncestors } from '@/shared/libs/table_viewport.js'

export const useMobile = () => {
  const appStore = useAppStore()
  const isMobile = computed(() => appStore.device === 'mobile')
  const labelPosition = computed(() => (isMobile.value ? 'top' : 'left'))
  return { isMobile, labelPosition }
}

// 子路由当前顶层 tab:取 base 后第一段,容忍尾斜杠;嵌套路径仍只回第一段.
export const activeTabFromPath = (path, base) => {
  const pathname = String(path ?? '').toLowerCase()
  const basePath = String(base ?? '').replace(/\/+$/, '').toLowerCase()
  if (!basePath || (pathname !== basePath && !pathname.startsWith(`${basePath}/`))) return ''
  return pathname.slice(basePath.length).split('/').find(Boolean) ?? ''
}

// 表格高度动态测量:视口底减 bottomReserve(可传 number / ref / computed,分页 v-if 时跟着变);移动端不限高.
// 列表页绑 :height="tableMaxHeight",分页留在表外,剩余高度由表格内部滚动使用.
// 仅整页滚动或表格下方还有其他内容时绑 :max-height
export const useTableMaxHeight = (tableRef, bottomReserve = 8, mobileScroll = false, minimumHeight = 0) => {
  const tableMaxHeight = ref(undefined)
  let frame = null
  let resizeObserver = null
  let intersectionObserver = null

  const measure = () => {
    const el = tableRef.value?.$el ?? tableRef.value
    // 隐藏中(如非激活子 tab 的 v-show 面板)不测量,保留上次值
    if (!el || !el.getBoundingClientRect || el.offsetParent === null) return
    // 移动端不设限高,交给页面/滚动容器整体滚动(阈值同 appStore.device 的 MOBILE_WIDTH)
    if (window.innerWidth < MOBILE_WIDTH && !mobileScroll) {
      tableMaxHeight.value = undefined
      return
    }
    const reserve = unref(bottomReserve) ?? 8
    tableMaxHeight.value = Math.max(measureTableAvailableHeight(el, reserve), unref(minimumHeight))
  }
  const schedule = () => {
    if (frame) return
    frame = requestAnimationFrame(() => {
      frame = null
      measure()
    })
  }

  // 初次挂载时隐藏的表格(非激活子 tab 面板)被 measure 跳过且切换不一定触发 body resize,靠元素自身可见性变化补测
  const bindVisibilityObserver = () => {
    if (intersectionObserver) {
      intersectionObserver.disconnect()
      intersectionObserver = null
    }
    const el = tableRef.value?.$el ?? tableRef.value
    if (!(el instanceof Element)) return
    intersectionObserver = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) schedule()
    })
    intersectionObserver.observe(el)
  }

  const bindResizeObserver = () => {
    if (resizeObserver) resizeObserver.disconnect()
    resizeObserver = new ResizeObserver(schedule)
    resizeObserver.observe(document.body)
    const el = tableRef.value?.$el ?? tableRef.value
    // 监听表格父容器到可滚动祖先(含)的整条祖先链: 表格上方的同级元素(工具栏换行、统计条展开/收起)改变的是表格位置,
    // 其所在层的尺寸才变; 表格外多套一层布局容器(如左右分栏)时直接父元素尺寸不变, 只观察直接父会漏测.
    // 可滚动祖先(如 admin_tab_page 的 .admin-tab-content)覆盖滚动容器之外的统计条; body 覆盖固定高度外壳之外的变化
    for (const ancestor of tableViewportAncestors(el)) {
      resizeObserver.observe(ancestor)
      for (const sibling of ancestor.children) if (!sibling.contains(el)) resizeObserver.observe(sibling)
    }
  }

  onMounted(() => {
    bindVisibilityObserver()
    bindResizeObserver()
    measure()
    window.addEventListener('resize', schedule, { passive: true })
  })
  // v-if/懒加载场景下表格元素晚于 mounted 出现,ref 变化时重绑可见性观察并补测
  watch(tableRef, () => {
    bindVisibilityObserver()
    bindResizeObserver()
    schedule()
  })
  watch(() => unref(bottomReserve), schedule)
  watch(() => unref(minimumHeight), schedule)
  onUnmounted(() => {
    window.removeEventListener('resize', schedule)
    if (resizeObserver) resizeObserver.disconnect()
    if (intersectionObserver) intersectionObserver.disconnect()
    if (frame) cancelAnimationFrame(frame)
  })
  return tableMaxHeight
}
