<template>
  <div class="space-y-3 text-sm min-w-0">
    <div class="flex flex-wrap items-center gap-3"><strong>判断结果</strong><span v-if="duration != null">耗时 {{ duration }} ms</span><button type="button" class="border border-solid border-current rounded px-3 py-1 cursor-pointer bg-transparent" @click="copyResult">复制完整结果</button><span role="status">{{ copyStatus }}</span></div>
    <div v-for="(answer, index) in data.answers" :key="index" class="border border-solid border-current/20 rounded-lg p-3 space-y-1">
      <div class="font-medium">{{ questionName(answer.name, index) }}</div>
      <p v-if="answer.type === 'refusal'" class="text-orange-500">未给出判断：模型拒绝回答本题，不能按通过或不通过处理。</p>
      <template v-else-if="answer.type === 'predicate'"><p>条件成立的可能性：<strong>{{ percent(answer.probability) }}</strong></p><p class="opacity-70">概率用于辅助判断，请结合业务要求设定阈值。</p></template>
      <template v-else-if="answer.type === 'choice'"><p>选择结果：<strong>{{ choiceName(answer.choice) }}</strong></p><p>置信度：{{ percent(answer.confidence) }}</p></template>
      <template v-else-if="answer.type === 'score'"><p>评分：<strong>{{ answer.score }}</strong></p><p>置信度：{{ percent(answer.confidence) }}；分数是各等级索引的概率加权平均。</p></template>
      <details v-if="answer.probabilities?.length"><summary class="cursor-pointer">查看各选项概率</summary><div class="mt-2 space-y-1"><p v-for="(item, i) in answer.probabilities" :key="i">{{ item.label || choiceName(item.value) }}：{{ percent(item.probability) }}</p></div></details>
    </div>
    <div v-if="data.usage" class="flex flex-wrap gap-x-4 gap-y-1 opacity-80"><span>总输入 {{ data.usage.input_tokens }} token</span><span>缓存读取 {{ data.usage.input_tokens_details?.cached_tokens ?? 0 }} token</span><span>缓存写入 {{ data.usage.input_tokens_details?.cache_write_tokens ?? 0 }} token</span><span>输出不计费</span></div>
    <p class="opacity-70">缓存读写已包含在总输入中。</p>
    <details><summary class="cursor-pointer">查看完整响应 JSON</summary><pre class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-all">{{ raw }}</pre></details>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { copyTextToClipboard } from '@/shared/libs/clipboard.js'

const props = defineProps({ data: { type: Object, required: true }, duration: { type: Number, default: null } })
const raw = computed(() => JSON.stringify(props.data, null, 2))
const copyStatus = ref('')
const percent = value => typeof value === 'number' && Number.isFinite(value) ? `${(value * 100).toFixed(1)}%` : '未提供'
const questionName = (name, index) => ({ damaged: '商品是否损坏', department: '应交由哪个部门处理', priority: '处理优先级', severity: '严重程度', duplicate_charge: '是否存在重复扣款', coding: '是否属于软件开发问题' })[name] ?? (name || `问题 ${index + 1}`)
const choiceName = value => ({ billing: '账单与退款', technical: '技术支持', shipping: '物流配送', low: '低', medium: '中', high: '高' })[value] ?? (typeof value === 'boolean' ? value ? '是' : '否' : String(value))
const copyResult = async () => {
  try { await copyTextToClipboard(raw.value); copyStatus.value = '已复制' }
  catch (error) { console.error(error); copyStatus.value = '复制失败，可展开 JSON 后选择复制' }
}
</script>
