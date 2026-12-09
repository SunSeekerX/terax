<!-- 可复制文本(共享):表格/详情里的标识值(单号,key,AK,来源标记,令牌前缀...)[点文本本身即复制].
     与 copy_json_btn 的分工:那个是"配置块的复制按钮"(整块 JSON,独立成一个按钮),
     这个是行内文本,用在密集表格里不占额外列宽.

DEC_20260802_162041 为什么抽共享件而不是照抄 ch_manager 的行内写法:
     那边把 `navigator.clipboard.writeText + ElMessage` 手抄了 4 份(connections/data/query/structure),
     与 admin/libs/modal.js 里的全局 copyToClipboard 并存,属于"同一能力两个实现".
     复制实现一律走 modal.js 的 copyToClipboard(单一入口,含失败提示与降级),本组件不自己碰剪贴板 API.

DEC_20260802_170235 点击区是[整块文本],不是旁边的小图标:
     初版把点击区收窄成一个悬停浮出的图标(顾虑"拖选文字会误触发复制"),实测是本末倒置 --
     后台表格里这些值 99% 的用途就是"拿去别处搜/贴",为了 1% 的选词场景让主操作多一次瞄准,
     反而每次都要找那个图标.改成整块可点:
        复制入口是文字本身,不额外显示图标;
        "想选词"的退路是 mousedown 位移判定 -- 拖动超过 4px 视为选择文本,不触发复制
          (没有这层的话任何一次拖选都会在 mouseup 时复制掉整个值,比误触发更烦). -->
<template>
  <span
    class="copy-text inline-flex gap-1 max-w-full align-middle"
    :class="[
      hasValue && preferences.interaction === 'copy' ? 'copy-text--clickable' : '',
      // nowrap: 表格窄列单行截断;默认 break-all 长串可折行完整可见
      nowrap ? 'items-center min-w-0' : 'items-start',
    ]"
    :title="
      hasValue
        ? title !== '点击复制'
          ? title
          : preferences.interaction === 'select'
          ? display
          : copyValue !== undefined
            ? title
            : nowrap
              ? display
              : title
        : title === '点击复制' ? '' : title
    "
    :role="hasValue && preferences.interaction === 'copy' ? 'button' : undefined"
    :tabindex="hasValue && preferences.interaction === 'copy' ? 0 : undefined"
    @pointerdown="onMouseDown"
    @click.stop="onClick"
    @keydown="onKeyDown"
  >
    <!-- 保持单个根元素,让调用方的颜色、尺寸和 data 属性正常继承. -->
    <!-- break-all 而非 break-word: 单号/key/AK 都是无空格长串,break-word 对它们不生效仍会溢出
         nowrap+truncate: 显示截断,复制仍走完整 value,title 悬停看全文 -->
    <span :class="nowrap ? 'truncate min-w-0' : 'break-all'">{{ display }}</span>
    <!-- 空值不给复制入口:复制一个 '-' 占位符没有意义,还会让人以为复制成功了
         (判据用 hasValue 而不是 display,display 是补了占位符之后的展示值) -->
    <el-button
      v-if="hasValue && preferences.interaction === 'select'"
      plain
      type="primary"
      class="shrink-0"
      @pointerdown.stop
      @click.stop="copyTextValue"
    >
      复制
    </el-button>
  </span>
</template>

<script setup>
import { computed } from 'vue'

import { copyToClipboard } from '@/admin/libs/modal.js'
import { useAdminDisplay } from '@/admin/libs/display.js'
import { hasTextSelection } from '@/shared/libs/display_preferences.js'

const props = defineProps({
  // 要复制的值.number 也收:表格里的 id/数量列同样有复制需求,调用方不必自己 String()
  value: { type: [String, Number], default: '' },
  // 友好单位只影响显示,复制仍可使用未缩写的原值.
  copyValue: { type: [String, Number], default: undefined },
  // 值为空时的占位符,与项目里表格空值的既有显示一致
  placeholder: { type: String, default: '-' },
  title: { type: String, default: '点击复制' },
  // silent=false 时提示里会带上复制的内容(短值更直观);长值(单号/key)默认静默只说"已复制"
  silent: { type: Boolean, default: true },
  // 表格窄列:显示单行截断不换行;复制内容仍是完整 value
  nowrap: { type: Boolean, default: false },
})
const { preferences } = useAdminDisplay()

const text = computed(() => (props.value === null || props.value === undefined ? '' : String(props.value).trim()))
// 显式 copyValue 是调用方提供的原值,不得裁剪 Redis Key、正文等有效空白.
const copiedText = computed(() => (props.copyValue === undefined ? text.value : String(props.copyValue ?? '')))
const hasValue = computed(() => !!text.value || (props.copyValue != null && copiedText.value.length > 0))
const display = computed(() => text.value || props.placeholder)

// 拖选判定:按下时记坐标,松开(click)时位移超阈值就认为用户在选文本,不复制.
// 4px 是"手抖"与"真的在拖"的经验分界;不用 window.getSelection() 判是因为
// 单击也可能残留上一次的选区,那样会把正常单击也判成选择
let downX = 0
let downY = 0
const DRAG_THRESHOLD_PX = 4

const onMouseDown = (e) => {
  downX = e.clientX
  downY = e.clientY
}

const onClick = (e) => {
  if (preferences.interaction === 'select' || e.detail > 1 || hasTextSelection(e.currentTarget)) return
  if (!hasValue.value) return
  if (Math.abs(e.clientX - downX) > DRAG_THRESHOLD_PX || Math.abs(e.clientY - downY) > DRAG_THRESHOLD_PX) return
  return copyTextValue()
}
const copyTextValue = () => copyToClipboard(copiedText.value, { silent: props.silent })
const onKeyDown = (event) => {
  if (event.target !== event.currentTarget) return
  if (!hasValue.value || preferences.interaction !== 'copy' || !['Enter', ' '].includes(event.key)) return
  event.preventDefault()
  event.stopPropagation()
  return copyTextValue()
}
</script>

<style scoped>
/* 整块可点:光标明确给 pointer,让"这里能点"不依赖那个图标被看见 */
.copy-text--clickable {
  cursor: pointer;
}
</style>
