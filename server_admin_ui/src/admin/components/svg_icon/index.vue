<template>
  <svg :class="svgClass" aria-hidden="true">
    <use :xlink:href="iconName" :fill="color || undefined" />
  </svg>
</template>

<script>
export default defineComponent({
  props: {
    iconClass: {
      type: String,
      required: true,
    },
    className: {
      type: String,
      default: '',
    },
    color: {
      type: String,
      default: '',
    },
  },
  setup(props) {
    return {
      iconName: computed(() => `#icon-${props.iconClass}`),
      svgClass: computed(() => {
        if (props.className) {
          return `svg-icon ${props.className}`
        }
        return 'svg-icon'
      }),
    }
  },
})
</script>

<style scoped lang="scss">
.sub-el-icon,
.nav-icon {
  display: inline-block;
  position: relative;
  margin-right: 12px;
  font-size: 15px;
}

.svg-icon {
  position: relative;
  fill: currentcolor;
  stroke: currentcolor;
  vertical-align: -2px;
}
</style>

<style lang="scss">
// DEC_20260819_164920 默认 1em 放非 scoped 的 :where,保持 0 优先级让 w-32 等工具类能盖住
:where(.svg-icon) {
  width: 1em;
  height: 1em;
}
</style>
