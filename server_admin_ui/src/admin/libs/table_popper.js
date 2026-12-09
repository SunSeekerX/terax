// src/admin/libs/table_popper.js
// 表格弹层共用单实例收口(tooltip/popconfirm/popover),减少每行隐身组件实例
// DEC_20260808_125453 改本文件前必读 表格单元格禁堆组件的完整判据
// DEC_20260905_220516 权威在 admin/libs 与 admin/components;biz 侧禁止再镜像 table_popper;import 一律 @/admin/libs/table_popper.js 与 @/admin/components/table_popper_host.vue
import { computed, reactive, ref } from 'vue'

// ========== tooltip 单实例 ==========

// 全表共用的一份状态.content 支持字符串或渲染函数(复杂内容用后者,见 useTablePopper 注释)
const tooltipState = reactive({
  visible: false,
  triggerEl: null,
  content: '',
  render: null,
  placement: 'top',
  popperClass: '',
  maxWidth: null,
  // enterable=true 时内容区可移入;sticky=true 时钉住,点外面/滚动才关(方便复制)
  enterable: false,
  sticky: false,
  offset: 8,
})

// enterable tip 的延迟关:离开触发器后不立刻关,等鼠标有机会移进内容区
// sticky tip 不走延迟关,只靠点外面/滚动/reset 关
let closeTimer = null
export const cancelCloseTableTooltip = () => {
  if (closeTimer == null) return
  clearTimeout(closeTimer)
  closeTimer = null
}
export const scheduleCloseTableTooltip = (delayMs = 180) => {
  if (tooltipState.sticky) return
  cancelCloseTableTooltip()
  closeTimer = setTimeout(() => {
    closeTimer = null
    closeTableTooltip()
  }, delayMs)
}

// 打开:把锚点换成当前元素.同一元素重复调用只更新内容不重建
// options.render 传函数时优先于 content,用于表格统计这类多行结构
// options.enterable=true:内容可移入;options.sticky=true:钉住,点外面才关
export const openTableTooltip = (el, content, options = {}) => {
  if (!el) return
  cancelCloseTableTooltip()
  tooltipState.triggerEl = el
  tooltipState.content = typeof content === 'string' ? content : ''
  tooltipState.render = typeof content === 'function' ? content : (options.render ?? null)
  tooltipState.placement = options.placement ?? 'top'
  tooltipState.popperClass = options.popperClass ?? ''
  tooltipState.maxWidth = options.maxWidth ?? null
  tooltipState.sticky = options.sticky === true
  tooltipState.enterable = options.enterable === true || tooltipState.sticky
  tooltipState.offset = options.offset ?? 8
  tooltipState.visible = true
}

// 关闭只置 visible,保留 triggerEl:EP 的离场过渡还要读锚点算位置,立刻清会让弹层跳到左上角再消失
export const closeTableTooltip = () => {
  cancelCloseTableTooltip()
  tooltipState.visible = false
  tooltipState.sticky = false
}

// 行数据被整表替换(翻页/重拉)时锚点 DOM 已被卸载,必须清掉,否则单实例指向游离节点
export const resetTableTooltip = () => {
  cancelCloseTableTooltip()
  tooltipState.visible = false
  tooltipState.triggerEl = null
  tooltipState.render = null
  tooltipState.enterable = false
  tooltipState.sticky = false
}

export const getTableTooltipState = () => tooltipState

// ========== popconfirm 单实例 ==========

// 破坏性操作的二次确认.onConfirm 存在 state 里而不是每行绑一份组件,回调在确认时才取
const confirmState = reactive({
  visible: false,
  triggerEl: null,
  title: '',
  width: 240,
  confirmButtonText: '确定',
  cancelButtonText: '取消',
  confirmButtonType: 'primary',
  onConfirm: null,
})

// 点击破坏性按钮时调用.同一元素再点一次=收起(对齐 el-popconfirm 的点击切换语义)
export const openTableConfirm = (el, title, onConfirm, options = {}) => {
  if (!el) return
  if (confirmState.visible && confirmState.triggerEl === el) {
    closeTableConfirm()
    return
  }
  confirmState.triggerEl = el
  confirmState.title = title
  confirmState.width = options.width ?? 240
  confirmState.confirmButtonText = options.confirmButtonText ?? '确定'
  confirmState.cancelButtonText = options.cancelButtonText ?? '取消'
  confirmState.confirmButtonType = options.confirmButtonType ?? 'primary'
  confirmState.onConfirm = onConfirm
  confirmState.visible = true
}

export const closeTableConfirm = () => {
  confirmState.visible = false
  confirmState.onConfirm = null
}

// 确认:先关弹层再执行.顺序反了的话业务回调里若弹 ElMessageBox,会与本弹层的离场过渡叠在一起
export const runTableConfirm = () => {
  const handler = confirmState.onConfirm
  closeTableConfirm()
  if (handler) handler()
}

export const resetTableConfirm = () => {
  confirmState.visible = false
  confirmState.triggerEl = null
  confirmState.onConfirm = null
}

// 整表替换前清共用 tooltip/confirm 的行内锚点;列表在 store 内整体替换时调用
export const resetTablePoppers = () => {
  resetTableTooltip()
  resetTableConfirm()
}

export const getTableConfirmState = () => confirmState

// ========== 宿主单例注册 ==========
// DEC_20260808_125453 先到者当值登记:keep-alive 与多 tab 会同时存活多份 TablePopperHost
// 只有 primary 渲染弹层与清状态,primary 卸载后位子让给下一份;用 ref 数组让接班者重新渲染
const hostTokens = ref([])

export const registerPopperHost = (token) => {
  if (!hostTokens.value.includes(token)) hostTokens.value = [...hostTokens.value, token]
}

export const unregisterPopperHost = (token) => {
  hostTokens.value = hostTokens.value.filter((t) => t !== token)
}

// 该 token 是否当值.组件里用 computed 包一层即可随注册表变化重算
export const isPrimaryHost = (token) => hostTokens.value[0] === token

export const popperHostCount = () => hostTokens.value.length

// ========== 单元格事件委托 ==========
// 操作列/标签列整列一个监听器,靠 data-* 分发到具体动作,替代每个按钮各绑一个 @click
// 委托必须用 closest('[data-act]') 而不是 event.target.dataset,因为按钮内可能嵌 <span>/<i>
export const createCellDelegate = (handlers, rowOf) => (event) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl) return
  const act = actEl.dataset.act
  const handler = handlers[act]
  if (!handler) return
  const row = rowOf(actEl)
  if (!row) return
  handler(row, actEl, event)
}

// hover 委托:进出带 data-tip 的元素时开关共用 tooltip.
// 用 mouseover/mouseout(冒泡)而非 mouseenter/mouseleave(不冒泡,委托拿不到)
export const createTipDelegate = (resolveTip) => ({
  onMouseover: (event) => {
    const el = event.target.closest('[data-tip]')
    if (!el) return
    if (tooltipState.visible && tooltipState.sticky) return
    const tip = resolveTip ? resolveTip(el) : el.dataset.tip
    if (!tip) return
    openTableTooltip(el, tip, {
      placement: el.dataset.tipPlacement ?? 'top',
      maxWidth: el.dataset.tipMaxWidth ? Number(el.dataset.tipMaxWidth) : null,
    })
  },
  onMouseout: (event) => {
    if (!tooltipState.sticky && event.target.closest('[data-tip]')) closeTableTooltip()
  },
})

// ========== 纯 HTML 按钮/标签的 class 组装 ==========
// 纯 HTML 加 el-button/el-tag 同 class 视觉一致但 0 个组件实例
// 尺寸档位从 appStore.size 派生禁写死,与 main.js 的全局配置读同源

// 由 useTableCellClass 注入,避免这个纯函数模块直接依赖 store
const sizeModifier = (size, base) => (size && size !== 'default' ? `${base}--${size}` : '')

// 纯 HTML 按钮的 class.type/plain/link/danger 与 el-button 同名同义
// loading 用 class 顶:EP 的 .el-button.is-loading 只做 pointer-events:none + 半透明遮罩,纯 CSS 可复刻,
// 唯一失去的是转圈图标(表格里一行 24 个按钮,转圈本就不是主要反馈手段,按钮变灰+不可点已足够)
export const buttonClass = (size, options = {}) => {
  const { type = '', plain = false, link = false, loading = false, disabled = false } = options
  const classes = ['el-button', sizeModifier(size, 'el-button')]
  if (type) classes.push(`el-button--${type}`)
  if (plain) classes.push('is-plain')
  if (link) classes.push('is-link')
  if (loading) classes.push('is-loading')
  if (disabled || loading) classes.push('is-disabled')
  return classes.filter(Boolean).join(' ')
}

// 纯 HTML 标签的 class.effect 默认 light,与 el-tag 的默认值一致
export const tagClass = (size, options = {}) => {
  const { type = 'primary', effect = 'light', round = false } = options
  const classes = ['el-tag', sizeModifier(size, 'el-tag'), `el-tag--${type}`, `el-tag--${effect}`]
  if (round) classes.push('is-round')
  return classes.filter(Boolean).join(' ')
}

// ========== 组合式入口 ==========
// 在表格组件里 const { tooltip, confirm, btn, tag, tipDelegate } = useTablePopper()
// 模板同级放 <TablePopperHost />,单元格按钮不再用 el-button,需 tooltip 的元素只挂 data-tip
export const useTablePopper = (appSize) => {
  const size = computed(() => (typeof appSize === 'function' ? appSize() : (appSize?.value ?? appSize)))
  return {
    tooltipState,
    confirmState,
    openTooltip: openTableTooltip,
    closeTooltip: closeTableTooltip,
    scheduleCloseTooltip: scheduleCloseTableTooltip,
    cancelCloseTooltip: cancelCloseTableTooltip,
    resetTooltip: resetTableTooltip,
    openConfirm: openTableConfirm,
    closeConfirm: closeTableConfirm,
    runConfirm: runTableConfirm,
    resetConfirm: resetTableConfirm,
    btn: (options) => buttonClass(size.value, options),
    tag: (options) => tagClass(size.value, options),
    delegate: createCellDelegate,
    tipDelegate: createTipDelegate,
  }
}
