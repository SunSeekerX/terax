<!-- 管理长表单页通用保存按钮:以实际高度占位并吸附内容区底部. -->
<!-- 用法: <SaveFab :loading="saving" :disabled="!ready" @save="handleSave" /> -->
<!-- 移动端左侧留出导航按钮的区域; 不放进带 overflow:hidden 的 el-tab-pane -->
<template>
  <div
    class="sticky bottom-0 z-20 mt-3 flex shrink-0 justify-start bg-t-surface py-2 pl-16 md:pl-0"
  >
    <el-button
      type="primary"
      round
      class="shadow-sm"
      :loading="loading"
      :disabled="disabled"
      @click="emit('save')"
    >
      <i class="i-lucide-save w-4 h-4 mr-1" />
      {{ text }}
    </el-button>
  </div>
</template>

<script setup>
defineProps({
  loading: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  text: { type: String, default: '保存' },
})
const emit = defineEmits(['save'])
</script>
