<!-- src/views/monitor/diagnostics/index.vue 性能诊断(CPU 采样 / 实时指标 / AI 诊断 Key) -->
<template>
  <div class="app-container flex flex-col gap-3 min-h-0">
    <!-- 实时指标 -->
    <section class="shrink-0 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] overflow-hidden">
      <header class="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2 border-0 border-b border-solid border-[var(--el-border-color-extra-light)] bg-[var(--el-fill-color-lighter)]">
        <div class="flex flex-wrap items-center gap-2 min-w-0">
          <h4 class="m-0 font-semibold text-[var(--el-text-color-primary)]">实时指标</h4>
          <template v-if="realtime">
            <CopyText :value="`${realtime.workerId} (pid ${realtime.pid})`" class="font-mono text-[var(--el-text-color-secondary)]" />
            <span class="text-[var(--el-text-color-secondary)] tabular-nums">· 运行 {{ formatUptime(realtime.uptimeSec) }}</span>
          </template>
        </div>
        <div class="flex flex-wrap items-center gap-2 [&_.el-button+_.el-button]:!ml-0">
          <el-button icon="Refresh" :loading="realtimeLoading" @click="loadRealtime">刷新实时指标</el-button>
        </div>
      </header>
      <div class="p-3.5">
        <div v-if="realtime" class="grid grid-cols-2 md:grid-cols-4 gap-3">
          <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] px-3 py-2.5">
            <div class="text-[var(--el-text-color-secondary)] mb-1">进程 CPU</div>
            <div
              class="text-2xl font-bold tabular-nums"
              :class="realtime.cpuPercent > 80 ? 'text-[var(--el-color-danger)]' : realtime.cpuPercent > 50 ? 'text-[var(--el-color-warning)]' : 'text-[var(--el-text-color-primary)]'"
            >
              {{ realtime.cpuPercent }}%
            </div>
          </div>
          <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] px-3 py-2.5">
            <div class="text-[var(--el-text-color-secondary)] mb-1">事件循环利用率 ELU</div>
            <div
              class="text-2xl font-bold tabular-nums"
              :class="realtime.eventLoopUtilization > 0.9 ? 'text-[var(--el-color-danger)]' : realtime.eventLoopUtilization > 0.7 ? 'text-[var(--el-color-warning)]' : 'text-[var(--el-text-color-primary)]'"
            >
              {{ realtime.eventLoopUtilization }}
            </div>
          </div>
          <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] px-3 py-2.5">
            <div class="text-[var(--el-text-color-secondary)] mb-1">RSS</div>
            <div class="text-2xl font-bold tabular-nums text-[var(--el-text-color-primary)]">{{ formatBytes(realtime.memory.rss) }}</div>
          </div>
          <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] px-3 py-2.5">
            <div class="text-[var(--el-text-color-secondary)] mb-1">Heap 已用 / 总计</div>
            <div class="text-2xl font-bold tabular-nums text-[var(--el-text-color-primary)]">
              {{ formatBytes(realtime.memory.heapUsed) }} / {{ formatBytes(realtime.memory.heapTotal) }}
            </div>
          </div>
        </div>
        <div v-else-if="!realtimeLoading" class="py-6 text-center text-sm text-t-muted">点击刷新获取实时指标</div>
      </div>
    </section>

    <!-- CPU 采样 -->
    <AdminFilterBar @submit="runProfile(false)">
      <template #quick>
        <span class="font-semibold text-[var(--el-text-color-primary)]">CPU 采样（函数级热点）</span>
        <AdminStatusDot v-if="profileLoading" type="warning" pulse :label="`采样中，约 ${profileSeconds} 秒`" />
      </template>

      <el-select v-model="selectedWorker" filterable class="!field-w-52 min-w-0 max-w-full" aria-label="目标进程">
        <el-option label="全部进程" value="all" />
        <el-option v-for="worker in workers" :key="worker.id" :label="`${worker.lang} · pid ${worker.pid}`" :value="worker.id" />
      </el-select>
      <el-select v-model="profileSeconds" data-filter-ignore class="!field-w-28" aria-label="采样时长">
        <el-option v-for="seconds in [5, 10, 30, 60]" :key="seconds" :label="`${seconds} 秒`" :value="seconds" />
      </el-select>

      <template #actions>
        <el-button type="primary" native-type="submit" :loading="profileLoading">开始采样</el-button>
        <el-button type="warning" plain icon="Download" :loading="profileLoading" @click="runProfile(true)">采样并下载原始</el-button>
      </template>
    </AdminFilterBar>

    <section class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3.5">
      <template v-if="profileResults.length">
        <div
          v-for="(result, index) in profileResults"
          :key="result.workerId || index"
          :class="index > 0 ? 'mt-4 pt-4 border-0 border-t border-solid border-[var(--el-border-color-lighter)]' : ''"
          class="flex flex-col gap-2.5"
        >
          <div class="flex flex-wrap items-center gap-2 text-[var(--el-text-color-secondary)]">
            <AdminStatusDot :type="langTagType(result.lang)" :label="result.lang || '?'" />
            <CopyText :value="result.workerId" class="font-mono font-medium text-[var(--el-text-color-primary)]" />
            <span v-if="result.pid" class="tabular-nums">pid {{ result.pid }}</span>
            <template v-if="!result.error">
              <span class="tabular-nums">· 样本 {{ result.totalSamples }} · 墙钟 {{ result.wallMs ?? result.totalMs }}ms</span>
              <span v-if="result.cpuMs != null" class="tabular-nums">
                · CPU {{ result.cpuMs }}ms<span v-if="result.approxCPU != null"> · ~{{ result.approxCPU }}%</span>
              </span>
              <span v-if="result.special" class="tabular-nums">
                · GC {{ result.special.gcPct }}% · 空闲 {{ result.special.idlePct }}%
              </span>
              <el-button v-if="result.raw" plain type="warning" icon="Download" class="ml-auto" @click="downloadRaw(result)">下载原始</el-button>
            </template>
          </div>
          <el-alert v-if="result.error" :title="result.error" type="warning" :closable="false" show-icon />
          <template v-else>
            <AdminCodeViewer v-if="result.summary" title="AI 可读摘要" :value="result.summary" max-height="240px" />
            <div v-if="!result.hot || !result.hot.length" class="text-[var(--el-text-color-secondary)]">
              {{ result.note || '无热点数据' }}{{ result.raw ? '，可点上方“下载原始”用工具分析' : '' }}
            </div>
            <VirtualTable v-else :data="result.hot" border height="min(420px, 50dvh)" class="monitor-table">
              <VirtualTableColumn label="自身占比" width="160" align="left">
                <template #default="{ row }">
                  <el-progress
                    :percentage="Math.min(100, row.pct)"
                    :stroke-width="14"
                    :format="() => row.pct + '%'"
                    :status="row.pct > 30 ? 'exception' : row.pct > 10 ? 'warning' : ''"
                  />
                </template>
              </VirtualTableColumn>
              <VirtualTableColumn label="CPU ms" width="105" align="right" prop="ms" sortable />
              <VirtualTableColumn label="函数" min-width="240" prop="fn">
                <template #default="{ row }">
                  <CopyText :value="row.fn" class="font-mono" nowrap />
                </template>
              </VirtualTableColumn>
              <VirtualTableColumn label="位置" min-width="320" prop="loc">
                <template #default="{ row }">
                  <CopyText :value="row.loc" class="font-mono" nowrap />
                </template>
              </VirtualTableColumn>
            </VirtualTable>
          </template>
        </div>
      </template>
      <div v-else-if="!profileLoading" class="py-6 text-center text-sm text-t-muted">选择目标进程后开始采样</div>
    </section>

    <!-- AI 诊断 Key(管理 diag key,仅超管) -->
    <section v-if="isAdmin" class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] overflow-hidden">
      <header class="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2 border-0 border-b border-solid border-[var(--el-border-color-extra-light)] bg-[var(--el-fill-color-lighter)]">
        <div class="flex items-center gap-2">
          <h4 class="m-0 font-semibold text-[var(--el-text-color-primary)]">AI 诊断接入</h4>
          <AdminStatusDot :type="diagKey ? 'success' : 'info'" :label="diagKey ? '已配置 Key' : '未配置'" />
        </div>
        <div class="flex flex-wrap items-center gap-2 [&_.el-button+_.el-button]:!ml-0">
          <el-button v-if="!diagKey" type="primary" :loading="keyLoading" @click="regenerateKey">生成 Key</el-button>
          <el-popconfirm v-else title="重置后旧 Key 立即失效,确定?" width="260" @confirm="regenerateKey">
            <template #reference>
              <el-button type="danger" plain :loading="keyLoading">重置 Key</el-button>
            </template>
          </el-popconfirm>
        </div>
      </header>
      <div class="p-3.5 flex flex-col gap-3">
        <el-alert type="warning" :closable="false" show-icon>
          免登录公开通道：持 Key 者可拉取生产内部状态并触发 CPU 采样。默认关闭，需后端设 MON_DIAG_PUBLIC_ENABLED=true
          才生效；Key 走请求头 X-Diag-Key（勿放进 URL），泄露后立即重置。
        </el-alert>
        <template v-if="diagKey">
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-[var(--el-text-color-secondary)]">诊断 Key：</span>
            <CopyText
              :value="keyVisible ? diagKey : diagKey.slice(0, 10) + '****'"
              :copy-value="diagKey"
              class="font-mono"
            />
            <el-button plain @click="keyVisible = !keyVisible">{{ keyVisible ? '隐藏' : '显示' }}</el-button>
          </div>
          <AdminCodeViewer title="AI 诊断接入提示词" :value="aiPrompt" max-height="260px" />
        </template>
        <div v-else class="py-6 text-center text-sm text-t-muted">未配置 Key,AI 诊断接口处于关闭状态</div>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'

import AdminCodeViewer from '@/admin/components/admin_code_viewer.vue'
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import * as libs from '@/admin/libs/index.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { formatBytes, formatUptime } from '@/shared/libs/number_format.js'

const isAdmin = computed(() => libs.hasRole('admin'))

const realtime = ref(null)
const realtimeLoading = ref(false)

const loadRealtime = async () => {
  realtimeLoading.value = true
  const res = await libs.getMonRealtimeStatsApi()
  realtimeLoading.value = false
  if (res?.code === 200) realtime.value = res.data
}

const profileSeconds = ref(10)
const profileResults = ref([])
const profileLoading = ref(false)
const selectedWorker = ref('all')
const workers = ref([])

const loadWorkers = async () => {
  const res = await libs.getMonDiagWorkersApi()
  if (res?.code === 200) workers.value = res.data ?? []
}

const langTagType = (lang) => (lang === 'go' ? 'success' : 'info')

const runProfile = async (withRaw) => {
  profileLoading.value = true
  const params = {
    seconds: profileSeconds.value,
    top: 50,
    worker: selectedWorker.value,
    ...(withRaw ? { format: 'raw' } : {}),
  }
  const res = await libs.runMonCpuProfileApi(params)
  profileLoading.value = false
  if (res?.code !== 200 || !res.data) return
  profileResults.value = res.data.results ?? [res.data]
  if (withRaw) {
    profileResults.value.forEach((item) => {
      if (item.raw) downloadRaw(item)
    })
  }
}

const downloadRaw = (result) => {
  if (!result.raw) return
  let blob
  let name
  if (result.lang === 'go') {
    const bytes = Uint8Array.from(atob(result.raw), (c) => c.charCodeAt(0))
    blob = new Blob([bytes], { type: 'application/octet-stream' })
    name = `${result.workerId}_${Date.now()}.pb.gz`
  } else {
    blob = new Blob([JSON.stringify(result.raw)], { type: 'application/json' })
    name = `${result.workerId}_${Date.now()}.cpuprofile`
  }
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = name
  link.click()
  URL.revokeObjectURL(link.href)
}

const diagKey = ref(null)
const keyVisible = ref(false)
const keyLoading = ref(false)

const aiPrompt = computed(() => {
  const raw = getBaseApi() || ''
  const apiRoot = /^https?:\/\//i.test(raw)
    ? raw.replace(/\/+$/, '')
    : `${window.location.origin}${raw.startsWith('/') ? raw : `/${raw}`}`.replace(/\/+$/, '')
  const entry = `${apiRoot}/monitor/diag/index`
  return `帮我分析这个 TeraX Go 服务的性能问题。性能诊断接口均为 GET，鉴权只走请求头 X-Diag-Key（不要把 Key 放进 URL）：\n入口：${entry} ，请求头 X-Diag-Key: ${diagKey.value}\n先调 index，后续一律使用 index 返回的 endpoints[].path 完整路径。\n推荐：report -> realtime -> cpu-profile?seconds=10&top=30（看 summary + hot；Go 的 hot.ms 分母=cpuMs，totalMs/wallMs=墙钟，approxCPU=cpuMs/wallMs*100 且 100%=一核）。需要原始 profile 再传 format=raw。\n入口已绑定当前管理端后端（${apiRoot}）。\n注：通道需 mon_diag_public_enabled / MON_DIAG_PUBLIC_ENABLED=true。`
})

const loadKey = async () => {
  const res = await libs.getMonDiagKeyApi()
  if (res?.code === 200) diagKey.value = res.data.key
}

const regenerateKey = async () => {
  keyLoading.value = true
  const res = await libs.regenerateMonDiagKeyApi()
  keyLoading.value = false
  if (res?.code === 200) {
    diagKey.value = res.data.key
    keyVisible.value = true
    ElMessage.success('Key 已生成')
  }
}

onMounted(() => {
  loadRealtime()
  loadWorkers()
  if (isAdmin.value) loadKey()
})
</script>
