<!--
  表格弹层单实例宿主:整表共用的 1 个 tooltip + 1 个 popconfirm 就渲染在这里.
  放在 el-table 同级(不在 v-for 内),一个表格挂一个,替代每行每格各建一份弹层组件.
  机制,判据与用法见 @/admin/libs/table_popper.js 头注释.
  DEC_20260808_125453 改配套 libs 前必读 表格单元格禁堆组件的完整判据
  DEC_20260905_220516 权威在 admin/libs 与 admin/components;biz 侧禁止再镜像 table_popper;import 一律 @/admin/libs/table_popper.js 与 @/admin/components/table_popper_host.vue

  两处刻意写法:
     :visible + 不给 @update:visible --
       EP 的 controlled = isBoolean(props.visible) && !hasUpdateHandler(tooltip.vue...mjs:46).
       controlled 为真时 EP 内部自发的开关全部短路,开关权完全归 table_popper.js 的状态.
       补上 @update:visible 会让 controlled 变 false,EP 自己关弹层,与我们的状态打架(闪一下就没).
     建在 ElTooltip 而非 ElPopover --
       popover 不转发 virtualRef(只有 tooltip/popconfirm 转发),换成它会静默失去虚拟锚点能力,
       弹层定位到左上角.popover 的观感靠 popper-class 复刻即可.
-->
<template>
  <!-- 只有"第一个挂载的"实例真正渲染,见 script 里 isPrimary 的注释 -->
  <template v-if="isPrimary">
    <!-- 共用 tooltip:内容支持纯文本与渲染函数两种,后者用于"按模型统计"这类多行结构 -->
    <el-tooltip
      :visible="tooltipState.visible"
      :virtual-ref="tooltipState.triggerEl"
      virtual-triggering
      :placement="tooltipState.placement"
      :fallback-placements="['bottom', 'top', 'right', 'left']"
      :teleported="true"
      :popper-class="tooltipState.popperClass"
      :show-arrow="true"
      :offset="tooltipState.offset ?? 8"
      :persistent="false"
    >
      <template #content>
        <!-- enterable tip:内容区 mouseenter 取消延迟关,mouseleave 再排一次,才能移上去复制 -->
        <div :style="tipContentStyle" @mouseenter="onTipContentEnter" @mouseleave="onTipContentLeave">
          <component :is="tooltipState.render" v-if="tooltipState.render" />
          <!-- white-space:pre-line 让后端带 \n 的错误原因按行显示,不用调用方自己拆 -->
          <span v-else class="whitespace-pre-line">{{ tooltipState.content }}</span>
        </div>
      </template>
    </el-tooltip>

    <!-- 共用 popconfirm:破坏性操作二次确认.DOM 结构照 EP 的 el-popconfirm 复刻,样式直接命中它的 CSS -->
    <el-tooltip
      :visible="confirmState.visible"
      :virtual-ref="confirmState.triggerEl"
      virtual-triggering
      trigger="click"
      effect="light"
      placement="top"
      popper-class="el-popover"
      :popper-style="{ width: typeof confirmState.width === 'number' ? `${confirmState.width}px` : confirmState.width }"
      :fallback-placements="['bottom', 'top', 'right', 'left']"
      :persistent="false"
    >
      <template #content>
        <div class="el-popconfirm">
          <div class="el-popconfirm__main">
            <el-icon class="el-popconfirm__icon" style="color: #f90"><QuestionFilled /></el-icon>
            {{ confirmState.title }}
          </div>
          <div class="el-popconfirm__action">
            <el-button text @click="closeConfirm">{{ confirmState.cancelButtonText }}</el-button>
            <el-button :type="confirmState.confirmButtonType" @click="runConfirm">
              {{ confirmState.confirmButtonText }}
            </el-button>
          </div>
        </div>
      </template>
    </el-tooltip>
  </template>
</template>

<script setup>
import { computed, onMounted, onUnmounted } from 'vue'

import {
  getTableTooltipState,
  getTableConfirmState,
  closeTableConfirm,
  closeTableTooltip,
  runTableConfirm,
  resetTableTooltip,
  resetTableConfirm,
  registerPopperHost,
  unregisterPopperHost,
  isPrimaryHost,
  popperHostCount,
  cancelCloseTableTooltip,
  scheduleCloseTableTooltip,
  openTableTooltip,
} from '@/admin/libs/table_popper.js'

const tooltipState = getTableTooltipState()
const confirmState = getTableConfirmState()
const closeConfirm = closeTableConfirm
const runConfirm = runTableConfirm

// enterable tip 内容区可移入复制:进内容取消关,出内容再延迟关(sticky 时 scheduleClose 直接空操作)
const onTipContentEnter = () => {
  if (tooltipState.enterable) cancelCloseTableTooltip()
}
const onTipContentLeave = () => {
  if (tooltipState.enterable) scheduleCloseTableTooltip()
}
// 默认宽度兜底 + 长词折行: URL/token 这类无空格长串不撑出视口, 窄屏按视口收窄
const TIP_DEFAULT_MAX_WIDTH = 480
const tipContentStyle = computed(() => ({
  userSelect: 'text',
  overflowWrap: 'anywhere',
  maxWidth: `min(${tooltipState.maxWidth ?? TIP_DEFAULT_MAX_WIDTH}px, calc(100vw - 64px))`,
  maxHeight: 'min(480px, calc(100dvh - 96px))',
  overflow: 'auto',
  overscrollBehavior: 'contain',
}))

// DEC_20260808_125453 多实例只让最早 host 干活
// keep-alive 下多页共存会叠弹层;登记放 onMounted,isPrimary 用 computed 接班
const token = Symbol('table-popper-host')
const isPrimary = computed(() => isPrimaryHost(token))

// 点击别处收起:popconfirm + sticky tip.EP controlled 模式自带 outside 被短路,自己接
// 捕获阶段:业务 click 在冒泡阶段跑,冒泡判断会把"刚点开"当成"点了外面"立刻关掉
const onDocClick = (event) => {
  if (confirmState.visible) {
    if (!event.target.closest('.el-popconfirm') && !confirmState.triggerEl?.contains(event.target)) {
      closeTableConfirm()
    }
  }
  // sticky tip:点弹层外才关,方便移开鼠标复制;点 tip 内不关
  if (tooltipState.visible && tooltipState.sticky) {
    if (event.target.closest('.el-popper') || tooltipState.triggerEl?.contains(event.target)) return
    closeTableTooltip()
  }
}
const onDocPointerDown = event => {
  if (!isPrimary.value || event.pointerType === 'mouse') return
  const trigger = event.target.closest?.('[data-tip]')
  if (!trigger?.dataset.tip) { onDocClick(event); return }
  if (tooltipState.visible && tooltipState.sticky && tooltipState.triggerEl === trigger) {
    closeTableTooltip()
    return
  }
  openTableTooltip(trigger, trigger.dataset.tip, {
    sticky: true, placement: trigger.dataset.tipPlacement ?? 'top',
    maxWidth: trigger.dataset.tipMaxWidth ? Number(trigger.dataset.tipMaxWidth) : null,
  })
}
const onEscape = event => {
  if (event.key !== 'Escape') return
  closeTableTooltip()
  closeTableConfirm()
}
// 滚动时锚点跟着走但弹层不重算位置,会飘在半空;表格内滚动很常见,直接收起
const onScroll = event => {
  if (event?.target?.closest?.('.el-popper')) return
  if (confirmState.visible) closeTableConfirm()
  if (tooltipState.visible) resetTableTooltip()
}

// 监听器每份实例都挂:它们只操作共享状态,幂等,且 primary 换人时不必重新接.
// 唯一代价是同一次点击/滚动被处理 N 次,而 closeTableConfirm 重复调用无副作用
onMounted(() => {
  registerPopperHost(token)
  document.addEventListener('click', onDocClick, true)
  document.addEventListener('pointerdown', onDocPointerDown, true)
  document.addEventListener('keydown', onEscape, true)
  document.addEventListener('scroll', onScroll, true)
  window.addEventListener('resize', onScroll)
})
onUnmounted(() => {
  document.removeEventListener('click', onDocClick, true)
  document.removeEventListener('pointerdown', onDocPointerDown, true)
  document.removeEventListener('keydown', onEscape, true)
  document.removeEventListener('scroll', onScroll, true)
  window.removeEventListener('resize', onScroll)
  // 先读当值状态再注销:注销后 isPrimaryHost 已经指向接班的那份,读到的必然是 false
  const wasPrimary = isPrimaryHost(token)
  unregisterPopperHost(token)
  // 只有"最后一份"卸载,或卸载的正是当值那份时才清共享状态:state 是模块级单例,
  // 不清会把已卸载的 DOM 锚点留给下一张表.反过来,多 host 共存时不能无条件清 --
  // 那会把另一页正在显示的弹层一起关掉.当值者交接时也清:锚点 DOM 大概率随那页一起没了
  if (popperHostCount() === 0 || wasPrimary) {
    resetTableTooltip()
    resetTableConfirm()
  }
})
</script>
