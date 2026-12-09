import { nextTick, onBeforeUnmount, onMounted, ref, unref, watch } from 'vue'

import { useAdminDisplay } from '@/admin/libs/display.js'
import { useAppStore } from '@/admin/store/index.js'
import { setTableCanvasFont } from '@/admin/libs/virtual_table_layout.js'

// Only date-time columns marked audit-date-time participate. Measure once per table,
// then reuse the width for all rows and both date columns in the online-user list.
export const useTableDateTimeWidth = (tableRef, rowsRef) => {
  const appStore = useAppStore()
  const { preferences } = useAdminDisplay()
  const width = ref(200)
  let mounted = false
  const measure = async () => {
    await nextTick()
    const table = unref(tableRef)?.$el
    if (!mounted || !table) return
    const cell = table.querySelector('td.audit-date-time .cell') ?? table.querySelector('th.audit-date-time .cell')
    if (!cell) return
    const text = cell.querySelector('.copy-text > span') ?? cell
    const style = getComputedStyle(text)
    const cellStyle = getComputedStyle(cell)
    const context = document.createElement('canvas').getContext('2d')
    setTableCanvasFont(context, style)
    const digit = [...'0123456789'].reduce((widest, item) => context.measureText(item).width > context.measureText(widest).width ? item : widest)
    const sample = `${digit.repeat(4)}-${digit.repeat(2)}-${digit.repeat(2)} ${digit.repeat(2)}:${digit.repeat(2)}:${digit.repeat(2)}`
    const letterSpacing = Number.parseFloat(style.letterSpacing) || 0
    const padding = Number.parseFloat(cellStyle.paddingLeft) + Number.parseFloat(cellStyle.paddingRight)
    const copy = cell.querySelector('.copy-text')
    const button = copy?.querySelector('button')
    const buttonWidth = button ? button.getBoundingClientRect().width + (Number.parseFloat(getComputedStyle(copy).columnGap) || 0) : 0
    const textRange = document.createRange()
    textRange.selectNodeContents(text)
    const contentWidth = Math.max(context.measureText(sample).width + 18 * letterSpacing, textRange.getBoundingClientRect().width) + buttonWidth
    let headerWidth = 0
    for (const header of table.querySelectorAll('th.audit-date-time .cell')) {
      const headerStyle = getComputedStyle(header)
      setTableCanvasFont(context, headerStyle)
      const label = header.textContent.trim()
      headerWidth = Math.max(headerWidth, context.measureText(label).width + (header.querySelector('.caret-wrapper')?.getBoundingClientRect().width ?? 0))
    }
    width.value = Math.ceil(Math.max(contentWidth, headerWidth) + padding + 4)
  }
  watch([tableRef, rowsRef, () => appStore.size, () => appStore.baseFontSize, () => preferences.fontFamily, () => preferences.fontWeight, () => preferences.interaction], measure, { flush: 'post' })
  onMounted(() => {
    mounted = true
    void measure()
    document.fonts.addEventListener('loadingdone', measure)
  })
  onBeforeUnmount(() => {
    mounted = false
    document.fonts.removeEventListener('loadingdone', measure)
  })
  return width
}
