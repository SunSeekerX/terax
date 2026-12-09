<script>
import { defineComponent } from 'vue'

import { get } from '@/shared/libs/lib.js'

// 在单元格自己的渲染作用域读取行字段,避免一个运行态变化触发整个表格主体.
export default defineComponent({
  name: 'TableCellScope',
  props: {
    scope: { type: Object, default: undefined },
  },
  setup(props, { slots }) {
    return () => {
      if (slots.default) return slots.default()
      const { row, column, $index } = props.scope
      const value = column.property && get(row, column.property)
      return column.formatter ? column.formatter(row, column, value, $index) : value?.toString?.() || ''
    }
  },
})
</script>
