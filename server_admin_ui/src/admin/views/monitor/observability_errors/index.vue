<template>
  <div
    class="app-container relative flex flex-col gap-2 min-h-0"
    :class="isMobile ? 'h-auto' : 'md:h-full md:min-h-0'"
    :style="!isMobile ? { height: 'calc(100dvh - var(--admin-header-height))' } : undefined"
  >
    <TimeColumnProbe v-model="timeWidth" />

    <AdminFilterBar
      :applied-key="applied"
      :quick-options="categoryQuickOptions"
      :quick-value="filters.category"
      quick-label="分类"
      :disabled="mutating"
      @quick-change="onCategoryQuickChange"
      @submit="search"
    >
      <el-select
        v-model="filters.hours"
        filterable
        aria-label="时间范围"
        class="!field-w-28"
        :class="{ 'is-filter-active': filters.hours !== defaults().hours }"
        :data-filter-state="filters.hours !== defaults().hours ? 'active' : 'idle'"
        @change="search"
      >
        <el-option :value="24" label="24 小时" />
        <el-option :value="168" label="7 天" />
        <el-option :value="720" label="30 天" />
        <el-option :value="2160" label="90 天" />
      </el-select>
      <el-select v-model="filters.source" filterable clearable value-on-clear="" placeholder="来源" aria-label="错误来源" class="!field-w-28" @change="search">
        <el-option value="frontend" label="前端" />
        <el-option value="backend" label="后端" />
      </el-select>
      <el-select v-model="filters.app" filterable clearable value-on-clear="" placeholder="前端入口" aria-label="前端入口" class="!field-w-32" @change="search">
        <el-option value="admin" label="管理后台" />
        <el-option value="client" label="用户端" />
      </el-select>
      <el-select v-model="filters.runtime" filterable clearable value-on-clear="" placeholder="运行时" aria-label="运行时" class="!field-w-28" @change="search">
        <el-option value="browser" label="浏览器" />
        <el-option value="go" label="Go" />
      </el-select>
      <el-input v-model="filters.path" clearable placeholder="接口或页面路径" aria-label="接口或页面路径" class="!field-w-48" @clear="search" />
      <el-select
        v-model="filters.statusCode"
        clearable
        value-on-clear=""
        filterable
        allow-create
        default-first-option
        placeholder="HTTP 状态码"
        aria-label="HTTP 状态码"
        class="!field-w-32"
        @change="search"
      >
        <el-option v-for="status in statuses" :key="status.value" :value="status.value" :label="status.label" />
      </el-select>

      <template #actions>
        <el-button type="primary" icon="Search" native-type="submit" :loading="loading">搜索</el-button>
        <el-button @click="resetFilters">重置</el-button>
        <el-button icon="Refresh" :loading="loading" @click="refresh">刷新</el-button>
        <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
        <el-popconfirm
          title="确认清空全部已保存的错误观测日志? 不受当前筛选条件限制,尚未保存的记录可能随后出现."
          width="360"
          @confirm="clearLogs"
        >
          <template #reference>
            <el-button type="danger" plain icon="Delete" :disabled="loading || mutating">清空全部</el-button>
          </template>
        </el-popconfirm>
      </template>
    </AdminFilterBar>

    <div class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0">
      <span class="text-t-secondary tabular-nums">已选 {{ selection.length }} 条（当前页）</span>
      <el-button icon="CopyDocument" :disabled="loading || mutating || !selection.length" @click="copySelection">复制选中详情</el-button>
      <el-popconfirm :title="`确认删除选中的 ${selection.length} 条错误日志?`" width="300" @confirm="deleteSelection">
        <template #reference>
          <el-button type="danger" plain icon="Delete" :loading="mutating" :disabled="loading || mutating || !selection.length">删除选中</el-button>
        </template>
      </el-popconfirm>
    </div>

    <div class="shrink-0 flex flex-wrap items-center justify-between gap-2">
      <div :inert="loading">
        <Pagination
          v-model:page="page"
          v-model:limit="pageSize"
          :total="total"
          :auto-scroll="false"
          storage-key="monitor:observability_errors"
          @pagination="paginate"
        />
      </div>
      <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-t-secondary">
        <span>匹配 <TableMetric :value="total" /> 条</span>
        <span>前端 <TableMetric :value="counts.frontend" /></span>
        <span>后端 <TableMetric :value="counts.backend" /></span>
        <span>错误指纹 <TableMetric :value="counts.fingerprints" /></span>
      </div>
    </div>

    <div class="md:flex-1 md:min-h-0 min-w-0">
      <VirtualTable
        ref="table"
        :data="rows"
        v-loading="loading || mutating"
        :row-key="rowKey"
        :height="isMobile ? '80dvh' : '100%'"
        class="monitor-table"
        empty-text="当前筛选下没有错误记录"
        @selection-change="onSelectionChange"
      >
        <VirtualTableColumn type="selection" width="48" :selectable="canSelect" />
        <VirtualTableColumn label="接收时间" :width="timeWidth" class-name="table-single-line">
          <template #default="{ row }">
            <CopyText :value="formatTime(row.event_time)" :title="formatTime(row.event_time)" class="font-mono tabular-nums" nowrap />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="错误摘要 / 路由" min-width="265">
          <template #default="{ row }">
            <div class="monitor-stack">
              <CopyText
                :value="row.message || row.stack"
                :title="row.message || row.stack"
                class="monitor-main monitor-summary"
                :class="categoryClass(row.category)"
              />
              <div class="monitor-sub flex items-center gap-1.5 min-w-0">
                <span v-if="row.method" class="shrink-0 font-mono">{{ row.method }}</span>
                <CopyText :value="row.path || row.route" class="monitor-code min-w-0" nowrap />
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="分类 / 类型" min-width="135">
          <template #default="{ row }">
            <div class="monitor-stack">
              <AdminStatusDot :type="categoryDotType(row.category)" :label="categoryLabel(row.category)" class="self-start" />
              <CopyText :value="row.error_type" class="monitor-sub monitor-code" nowrap />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="来源 / 运行时" min-width="130">
          <template #default="{ row }">
            <div class="monitor-stack">
              <CopyText :value="sourceLabel(row)" class="monitor-main" nowrap />
              <div class="monitor-sub flex items-center gap-1.5 min-w-0">
                <span class="shrink-0">{{ monitorTable.runtimeLabel(row.runtime) }}</span>
                <CopyText v-if="row.release" :value="row.release" class="font-mono min-w-0" nowrap />
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="HTTP / 业务码" width="135">
          <template #default="{ row }">
            <div class="monitor-stack">
              <CopyText
                :value="monitorTable.httpStatusLabel(row.status_code)"
                :copy-value="row.status_code"
                class="monitor-main monitor-number"
                :class="monitorTable.httpStatusClass(row.status_code)"
                nowrap
              />
              <div class="monitor-sub flex gap-1 min-w-0">
                <span class="shrink-0">业务码</span>
                <CopyText :value="row.business_code" class="monitor-number" nowrap />
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="关联 ID / 指纹" min-width="140">
          <template #default="{ row }">
            <div class="monitor-stack">
              <CopyText :value="row.trace_id || row.client_request_id" class="monitor-code" nowrap />
              <div class="monitor-sub flex gap-1 min-w-0">
                <span class="shrink-0">指纹</span>
                <CopyText :value="row.fingerprint" class="monitor-code min-w-0" nowrap />
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn align="left" class-name="table-action-cell" label="操作" width="82" :fixed="isMobile ? false : 'right'">
          <template #default="{ row }">
            <div class="table-action-row" @click="onActionClick($event, row)">
              <button type="button" :class="btn({ plain: true, type: 'primary' })" data-act="detail">详情</button>
            </div>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <AdminDetailDrawer
      :model-value="detailVisible"
      title="错误详情"
      :subtitle="selected ? `${categoryLabel(selected.category)} · ${selected.path || selected.route || selected.event_id}` : ''"
      :mono-subtitle="false"
      size="860px"
      :items="rows"
      :current-item="selected"
      :row-key="rowKey"
      @update:model-value="onDetailVisibleChange"
      @navigate="onDetailNavigate"
    >
      <template v-if="selected" #badge>
        <AdminStatusDot :type="categoryDotType(selected.category)" :label="categoryLabel(selected.category)" />
        <el-tag
          v-if="selected.status_code > 0"
          :type="selected.status_code >= 500 ? 'danger' : selected.status_code >= 400 ? 'warning' : 'info'"
          effect="light"
          class="font-mono"
        >{{ monitorTable.httpStatusLabel(selected.status_code) }}</el-tag>
      </template>

      <template v-if="selected">
        <AdminCodeViewer title="错误消息" :value="selected.message" placeholder="无错误消息" max-height="220px" />
        <AdminKvGrid title="上下文信息" :items="detailKvItems" />
        <AdminCodeViewer title="错误堆栈" :value="selected.stack" placeholder="无堆栈信息" max-height="360px" />
        <AdminCodeViewer title="附加信息" :value="selected.metadata" placeholder="无附加信息" default-tree max-height="360px" />
      </template>

      <template #footer-left>
        <el-button v-if="selected" plain icon="CopyDocument" @click="copyFullDetail">复制完整详情 JSON</el-button>
      </template>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </AdminDetailDrawer>

    <TablePopperHost />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'

import AdminCodeViewer from '@/admin/components/admin_code_viewer.vue'
import AdminDetailDrawer from '@/admin/components/admin_detail_drawer.vue'
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminKvGrid from '@/admin/components/admin_kv_grid.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import Pagination from '@/admin/components/pagination/index.vue'
import TableMetric from '@/admin/components/table_metric/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { clearObservabilityErrorsApi, deleteObservabilityErrorsApi, getObservabilityErrorsApi } from '@/admin/libs/http_api.js'
import { formatDateTime } from '@/admin/libs/index.js'
import { copyToClipboard } from '@/admin/libs/modal.js'
import * as monitorTable from '@/admin/libs/monitor_table.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import { beginFrontendAction, captureFrontendContext, markFrontendRouteReady } from '@/shared/libs/frontend_observability.js'
import { tableValueClass } from '@/shared/libs/table_value.js'

const categories = [
  { value: 'application', label: '程序错误' },
  { value: 'access', label: '访问失败' },
  { value: 'environment', label: '环境异常' },
  { value: 'layout', label: '布局告警' },
]
const categoryQuickOptions = [
  { value: '', label: '全部分类' },
  { value: 'application', label: '程序错误', dot: 'danger' },
  { value: 'access', label: '访问失败', dot: 'danger' },
  { value: 'environment', label: '环境异常', dot: 'warning' },
  { value: 'layout', label: '布局告警', dot: 'warning' },
]
const statuses = [
  { value: '0', label: '0 / 网络失败' },
  { value: '400', label: '400 / 请求错误' },
  { value: '401', label: '401 / 登录失效' },
  { value: '403', label: '403 / 无权限' },
  { value: '404', label: '404 / 地址错误' },
  { value: '408', label: '408 / 超时' },
  { value: '429', label: '429 / 限流' },
  { value: '500', label: '500 / 内部错误' },
  { value: '502', label: '502 / 网关错误' },
  { value: '521', label: '521 / 源站不可用' },
  { value: '529', label: '529 / 可重试失败' },
]
const defaults = () => ({ category: 'application', hours: 168, source: '', runtime: '', app: '', path: '', statusCode: '' })

const appStore = useAppStore()
const { btn, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))
const { isMobile } = useMobile()
const timeWidth = ref(230)
const filters = reactive(defaults())
const applied = ref(defaults())
const rows = ref([])
const total = ref(0)
const counts = ref({ frontend: 0, backend: 0, fingerprints: 0 })
const page = ref(1)
const pageSize = ref(pagePref.initPageSize('monitor:observability_errors', 100))
const loading = ref(false)
const mutating = ref(false)
const table = ref(null)
const selection = ref([])
const snapshotEnd = ref(undefined)
const selected = ref(null)
const detailVisible = ref(false)
let sequence = 0
let lastPageSize = pageSize.value

const formatTime = (value) => value ? formatDateTime(value) : ''
const categoryLabel = (value) => categories.find((category) => category.value === value)?.label ?? value
const categoryClass = (value) => ({ application: 'monitor-danger', access: 'monitor-danger', environment: 'monitor-warning', layout: 'monitor-warning' })[value] ?? 'monitor-sub'
const categoryDotType = (value) => ({ application: 'danger', access: 'danger', environment: 'warning', layout: 'warning' })[value] ?? 'info'
const appLabel = (value) => ({ admin: '管理后台', client: '用户端' })[value] ?? value
const sourceLabel = (row) => (row.source === 'frontend' ? '前端' : '后端') + (row.app ? ' / ' + appLabel(row.app) : '')
const rowKey = (row) => row.listKey
const canSelect = () => !loading.value && !mutating.value
const onSelectionChange = (records) => { selection.value = records }

const detailKvItems = computed(() => {
  const row = selected.value
  if (!row) return []
  return [
    { label: '事件 ID', value: row.event_id, valueClass: 'font-mono' },
    { label: '分类', value: categoryLabel(row.category), dot: true, tagType: categoryDotType(row.category) },
    { label: '发生时间', value: formatTime(row.occurred_at), nowrap: true, valueClass: 'font-mono tabular-nums' },
    { label: '接收时间', value: formatTime(row.event_time), nowrap: true, valueClass: 'font-mono tabular-nums' },
    { label: '来源', value: row.source === 'frontend' ? '前端' : '后端' },
    { label: '前端入口', value: appLabel(row.app) },
    { label: '运行时', value: monitorTable.runtimeLabel(row.runtime) },
    { label: '类型', value: row.error_type, valueClass: 'font-mono' },
    { label: '请求方法', value: row.method, valueClass: 'font-mono' },
    { label: 'HTTP 状态码', value: monitorTable.httpStatusLabel(row.status_code), valueClass: ['font-mono tabular-nums', monitorTable.httpStatusClass(row.status_code)] },
    { label: '业务码', value: row.business_code, valueClass: 'font-mono tabular-nums' },
    { label: '耗时(ms)', value: row.duration_ms, valueClass: ['font-mono tabular-nums', tableValueClass('duration', row.duration_ms)] },
    { label: '请求或资源路径', value: row.path, valueClass: 'font-mono', span: 2 },
    { label: '页面或路由模板', value: row.route, valueClass: 'font-mono', span: 2 },
    { label: 'Trace', value: row.trace_id, valueClass: 'font-mono' },
    { label: '客户端请求 ID', value: row.client_request_id, valueClass: 'font-mono' },
    { label: '错误指纹', value: row.fingerprint, valueClass: 'font-mono' },
    { label: '代码版本', value: row.release, valueClass: 'font-mono' },
    { label: '会话', value: row.session_id, valueClass: 'font-mono' },
    { label: '客户端 IP', value: row.client_ip, valueClass: 'font-mono' },
    { label: '浏览器', value: row.user_agent, span: 2 },
  ]
})

const load = async () => {
  const requestSequence = ++sequence
  const context = { ...captureFrontendContext(), pageSize: pageSize.value }
  const measurement = beginFrontendAction('observability_errors.load', context)
  const query = { ...applied.value, page: page.value, limit: pageSize.value, endTime: snapshotEnd.value }
  for (const key of ['category', 'source', 'runtime', 'app', 'path']) if (!query[key]) delete query[key]
  query.statusCode = query.statusCode === '' ? undefined : Number(query.statusCode)
  loading.value = true
  table.value?.clearSelection()
  selection.value = []
  const response = await getObservabilityErrorsApi(query)
  if (requestSequence !== sequence) { measurement.cancel(); return }
  if (response?.code === 200 && response.data) {
    resetTooltip()
    resetConfirm()
    rows.value = (response.data.rows ?? []).map((row, index) => ({ ...row, listKey: row.event_id || `historic-${query.page}-${index}` }))
    total.value = response.data.total ?? 0
    counts.value = response.data.counts ?? { frontend: 0, backend: 0, fingerprints: 0 }
    snapshotEnd.value = response.data.endTime
  } else measurement.cancel()
  loading.value = false
  if (response?.code === 200 && response.data) {
    void measurement.end()
    void markFrontendRouteReady(context)
  }
}

const search = () => {
  const status = String(filters.statusCode ?? '').trim()
  if (status && (!/^\d+$/.test(status) || Number(status) > 65535)) {
    ElMessage.error('HTTP 状态码需为 0 到 65535 的整数')
    return
  }
  applied.value = { ...filters, path: filters.path.trim(), statusCode: status }
  page.value = 1
  snapshotEnd.value = undefined
  void load()
}

const onCategoryQuickChange = (value) => {
  filters.category = value
  search()
}

const refresh = () => { snapshotEnd.value = undefined; page.value = 1; void load() }
const resetFilters = () => { Object.assign(filters, defaults()); search() }
const paginate = () => {
  if (lastPageSize !== pageSize.value) { page.value = 1; lastPageSize = pageSize.value }
  void load()
}

const deleteSelection = async () => {
  if (loading.value || mutating.value || !selection.value.length) return
  const records = selection.value.map((row) => ({ timestamp: row.timestamp, eventId: row.event_id, fingerprint: row.fingerprint }))
  mutating.value = true
  const response = await deleteObservabilityErrorsApi(records)
  if (response?.code === 200) ElMessage.success('选中的错误日志已删除')
  refresh()
  mutating.value = false
}

const clearLogs = async () => {
  if (loading.value || mutating.value) return
  mutating.value = true
  const response = await clearObservabilityErrorsApi()
  if (response?.code === 200) ElMessage.success('已保存的错误观测日志已清空,日志采集继续')
  refresh()
  mutating.value = false
}

const copySelection = () => copyToClipboard(JSON.stringify(selection.value.map(({ listKey, ...row }) => row), null, 2), { silent: true })
const openDetail = (row) => { selected.value = row; detailVisible.value = true }
const onDetailVisibleChange = (visible) => { detailVisible.value = visible; if (!visible) selected.value = null }
const onDetailNavigate = (row) => { selected.value = row }

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl || actEl.classList.contains('is-disabled')) return
  if (actEl.dataset.act === 'detail') openDetail(row)
}

const copyFullDetail = () => {
  const data = { ...selected.value }
  delete data.listKey
  return copyToClipboard(JSON.stringify(data, null, 2), { silent: true })
}

onMounted(() => { void load() })
onBeforeUnmount(() => { sequence++ })
</script>
