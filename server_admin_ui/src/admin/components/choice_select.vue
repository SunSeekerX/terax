<template>
  <div class="flex flex-wrap items-center gap-2 max-w-full">
    <el-radio-group :model-value="custom ? customChoice : modelValue" :disabled="disabled" class="flex flex-wrap" @change="choose">
      <el-radio-button v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</el-radio-button>
      <el-radio-button v-if="allowCreate" :value="customChoice">自定义</el-radio-button>
    </el-radio-group>
    <el-input v-if="custom" ref="customInput" :model-value="customValue" :disabled="disabled" :maxlength="maxlength" :placeholder="placeholder" class="!field-w-48 max-w-full" @update:model-value="changeCustom" @keydown.enter.stop.prevent="finishCustom" />
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'

const props = defineProps({ modelValue: { type: String, default: '' }, options: { type: Array, required: true }, allowCreate: Boolean, disabled: { type: Boolean, default: undefined }, maxlength: { type: Number, default: undefined }, placeholder: { type: String, default: '填写自定义内容' } })
const emit = defineEmits(['update:modelValue', 'change'])
const customChoice = '__custom_choice__'
const custom = ref(false), customInput = ref(null), customValue = ref('')
const preset = computed(() => props.options.some(option => option.value === props.modelValue))
const update = value => { emit('update:modelValue', value); emit('change', value) }
const choose = async value => {
  custom.value = value === customChoice
  if (!custom.value) { update(value); return }
  customValue.value = preset.value ? '' : props.modelValue
  update(customValue.value)
  await nextTick(); customInput.value?.focus()
}
const changeCustom = value => { customValue.value = value; update(value) }
const finishCustom = () => customInput.value?.blur()
watch(() => props.modelValue, value => {
  if (custom.value && value === customValue.value) return
  custom.value = !!value && !props.options.some(option => option.value === value)
  customValue.value = custom.value ? value : ''
}, { immediate: true })
</script>
