<!-- DEC_20260908_151602 点遮罩不关: 遮罩文案 + 晃动
     替换全局 ElDialog: closeOnClickModal=false 时自动给 overlay 加 dialog-mask-lock -->
<script setup>
import { computed, ref } from 'vue'
import { ElDialog as EpDialog } from 'element-plus'

defineOptions({ inheritAttrs: false })

const props = defineProps({
  closeOnClickModal: { type: [Boolean, String], default: true },
  modalClass: { type: [String, Array, Object], default: '' },
})

const inner = ref(null)
const locked = computed(() => props.closeOnClickModal === false || props.closeOnClickModal === 'false')

const mergedModalClass = computed(() => {
  if (!locked.value) return props.modalClass
  const extra = props.modalClass
  if (!extra) return 'dialog-mask-lock'
  if (typeof extra === 'string') {
    return extra.includes('dialog-mask-lock') ? extra : `${extra} dialog-mask-lock`
  }
  return [extra, 'dialog-mask-lock']
})

// 透传 EP 原公开面:模型页用 dialogContentRef.$el 量宽/聚焦,拿不到会退回 Teleport 占位节点然后炸
defineExpose({
  get visible() {
    return inner.value?.visible
  },
  get dialogContentRef() {
    return inner.value?.dialogContentRef
  },
  resetPosition: (...args) => inner.value?.resetPosition?.(...args),
  handleClose: (...args) => inner.value?.handleClose?.(...args),
})
</script>

<template>
  <EpDialog ref="inner" v-bind="$attrs" :close-on-click-modal="!locked" :modal-class="mergedModalClass">
    <template v-for="(_, name) in $slots" #[name]="slotProps">
      <slot :name="name" v-bind="slotProps || {}" />
    </template>
  </EpDialog>
</template>
