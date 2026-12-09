<template>
  <section class="relative flex flex-col flex-1 min-h-0 gap-2" v-loading="loading">
    <TimeColumnProbe v-model="timeWidth" />

    <AdminFilterBar :show-form="false">
      <template #quick>
        <span class="font-semibold text-[var(--el-text-color-primary)]">Redis 内存历史趋势</span>
        <span v-if="rows.length" class="text-[var(--el-text-color-secondary)] tabular-nums">共 {{ rows.length }} 条采样</span>
      </template>
      <template #headerRight>
        <el-button icon="Refresh" :loading="loading" @click="reload">刷新历史</el-button>
      </template>
    </AdminFilterBar>

    <el-alert v-if="error || stale" :title="error || staleMessage" type="warning" :closable="false" show-icon class="shrink-0" />

    <div class="shrink-0 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
      <div ref="chartElement" class="h-[180px] w-full" role="img" aria-label="Redis 历史内存与 Key 数趋势" />
    </div>

    <div class="md:flex-1 md:min-h-0 min-w-0">
      <VirtualTable
        :data="rows"
        :height="isMobile ? '80dvh' : '100%'"
        class="monitor-table"
        :default-sort="{ prop: 'snapshotAt', order: 'descending' }"
      >
        <VirtualTableColumn label="采集时间" prop="snapshotAt" sortable :width="timeWidth" class-name="table-single-line">
          <template #default="{ row }">
            <CopyText :value="formatDateTime(row.snapshotAt)" class="font-mono tabular-nums" nowrap />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="实例已用内存" prop="usedMemory" sortable min-width="180" align="right">
          <template #default="{ row }"><TableMetric :value="row.usedMemory" kind="bytes" /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="数据库 Key 数" prop="totalKeys" sortable min-width="180" align="right">
          <template #default="{ row }"><TableMetric :value="row.totalKeys" /></template>
        </VirtualTableColumn>
        <template #empty>{{ error ? '历史读取失败,请刷新重试' : '暂无历史记录,等待下一轮定时采集' }}</template>
      </VirtualTable>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'

import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import TableMetric from '@/admin/components/table_metric/index.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import * as api from '@/admin/libs/http_api.js'
import * as chartLib from '@/shared/libs/echarts.js'
import { formatDateTime, fromUtc } from '@/shared/libs/lib.js'
import { formatBytes, formatThousands } from '@/shared/libs/number_format.js'

const { isMobile } = useMobile()
const rows = shallowRef([])
const loading = ref(false)
const error = ref('')
const observedAt = ref(Date.now())
const chartElement = ref(null)
const timeWidth = ref(230)
let chart = null
let observer = null
let disposed = false

const newest = computed(() => rows.value[0]?.snapshotAt)
const stale = computed(() => newest.value && observedAt.value - fromUtc(newest.value).toMillis() > 2 * 3600_000)
const staleMessage = computed(() => `历史采集已超过 2 小时未更新,最后记录: ${formatDateTime(newest.value)}。当前用量请看上方实时总量。`)

const renderChart = () => {
  if (disposed || !chartElement.value) return
  if (!chart) chart = chartLib.echarts.init(chartElement.value)
  const colors = chartLib.getChartColors()
  const points = [...rows.value].reverse()
  chart.setOption({
    animation: false,
    title: { text: points.length ? '' : '暂无历史记录', left: 'center', top: 'center', textStyle: { color: colors.textColor, fontSize: 14 } },
    tooltip: { trigger: 'axis', renderMode: 'richText' },
    color: chartLib.getCategoricalColors(),
    legend: { top: 0, data: ['实例内存', '数据库 Key 数'], textStyle: { color: colors.textColor } },
    grid: { left: 80, right: 65, top: 35, bottom: 30 },
    xAxis: { type: 'time', splitNumber: isMobile.value ? 2 : 6, axisLabel: { color: colors.textColor, hideOverlap: true, formatter: (value) => formatDateTime(value).slice(isMobile.value ? 11 : 5, 16) } },
    yAxis: [
      { type: 'value', axisLabel: { color: colors.textColor, formatter: formatBytes }, splitLine: { lineStyle: { color: colors.gridColor } } },
      { type: 'value', axisLabel: { color: colors.textColor, formatter: formatThousands }, splitLine: { show: false } },
    ],
    series: [
      { name: '实例内存', type: 'line', symbolSize: 7, data: points.map((row) => [fromUtc(row.snapshotAt).toMillis(), row.usedMemory]), tooltip: { valueFormatter: formatBytes } },
      { name: '数据库 Key 数', type: 'line', yAxisIndex: 1, symbolSize: 7, data: points.map((row) => [fromUtc(row.snapshotAt).toMillis(), row.totalKeys]), tooltip: { valueFormatter: formatThousands } },
    ],
  }, true)
}

const reload = async () => {
  if (loading.value) return
  loading.value = true
  const result = await api.getMonRedisMemoryHistoryApi(48)
  if (disposed) return
  loading.value = false
  observedAt.value = Date.now()
  if (result?.code === 200 && result.data) {
    rows.value = result.data
    error.value = ''
  } else error.value = '历史读取失败,请刷新重试;已有记录仍为上次读取结果。'
  await nextTick()
  renderChart()
}

watch(chartLib.chartDarkMode, renderChart)
watch(isMobile, () => nextTick(renderChart))

onMounted(() => {
  observer = new ResizeObserver(() => { chart?.resize() })
  if (chartElement.value) observer.observe(chartElement.value)
  reload()
})

onBeforeUnmount(() => {
  disposed = true
  observer?.disconnect()
  chart?.dispose()
})
</script>
