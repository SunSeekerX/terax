<!-- el-dialog #footer 三按钮: 关闭 / 保存(不关) / 保存并关闭. 调用方 save(closeAfter) 成功后按 closeAfter 决定是否关闭.
     附加按钮(试匹配/预览等)放默认 slot, 排在关闭之后、保存之前. 尺寸随全局挡位, 不写 size. -->
<template>
  <el-button :disabled="saving" @click="emit('close')">{{ closeText }}</el-button>
  <slot />
  <el-button v-if="showSave" type="primary" plain :loading="saving" :disabled="disabled" @click="emit('save', false)">{{ saveText }}</el-button>
  <el-button type="primary" :loading="saving" :disabled="disabled" @click="emit('save', true)">{{ saveCloseText }}</el-button>
</template>

<script setup>
defineProps({
  saving: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  closeText: { type: String, default: '关闭' },
  saveText: { type: String, default: '保存' },
  saveCloseText: { type: String, default: '保存并关闭' },
  // 只保留"保存并关闭"一个提交按钮时传 false
  showSave: { type: Boolean, default: true },
})
const emit = defineEmits(['close', 'save'])
</script>
