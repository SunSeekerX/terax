<template>
  <div
    class="app-container relative flex flex-col gap-2 min-h-0"
    :class="isMobile ? 'h-auto' : 'md:h-full md:min-h-0'"
    :style="!isMobile ? { height: 'calc(100dvh - var(--admin-header-height))' } : undefined"
  >
    <TimeColumnProbe v-model="timeWidth" />

    <AdminFilterBar
      :applied-key="applied"
      v-if="view === 'logs'"
      :quick-options="recordSource === 'access' ? stateQuickOptions : []"
      :quick-value="filters.state"
      :quick-label="recordSource === 'access' ? '状态' : ''"
      :disabled="mutating"
      @quick-change="onStateQuickChange"
      @submit="search"
    >
      <template #headerRight>
        <el-radio-group v-model="recordSource" @change="switchSource">
          <el-radio-button value="access">API访问记录</el-radio-button>
          <el-radio-button value="security">安全审计</el-radio-button>
        </el-radio-group>
        <el-radio-group :model-value="view" @update:model-value="switchView">
          <el-radio-button v-for="item in apiAccessViews" :key="item.name" :value="item.name">{{ item.label }}</el-radio-button>
        </el-radio-group>
      </template>

      <el-select
        v-model="filters.hours"
        filterable
        aria-label="时间范围"
        class="!field-w-32"
        :class="{ 'is-filter-active': filters.hours !== defaults().hours }"
        :data-filter-state="filters.hours !== defaults().hours ? 'active' : 'idle'"
        data-filter-prefix="时间"
        @change="search"
      >
        <el-option v-for="option in timeOptions" :key="option.value" :value="option.value" :label="option.label" />
      </el-select>
      <el-input v-model="filters.path" placeholder="路径或路由包含..." aria-label="请求路径" clearable class="!field-w-52" @clear="search" />
      <el-input v-model="filters.clientIp" placeholder="客户端 IP (精确)" aria-label="客户端 IP" clearable class="!field-w-40" @clear="search" />
      <el-input v-model="filters.userName" placeholder="认证用户名" aria-label="认证用户名" clearable class="!field-w-32" @clear="search" />
      <el-input v-model="filters.sessionId" placeholder="会话编号 (精确)" aria-label="会话编号" clearable class="!field-w-44" @clear="search" />
      <el-select v-model="filters.method" filterable clearable value-on-clear="" placeholder="全部方法" aria-label="请求方法" class="!field-w-28" @change="search">
        <el-option v-for="method in methods" :key="method" :label="method" :value="method" />
      </el-select>
      <el-select v-if="recordSource === 'access'" v-model="filters.runtime" filterable clearable value-on-clear="" placeholder="全部后端" aria-label="后端运行时" class="!field-w-28" @change="search">
        <el-option label="Go" value="go" />
      </el-select>
      <el-select
        v-if="recordSource === 'access'"
        v-model="filters.statusCode"
        filterable
        allow-create
        default-first-option
        clearable
        value-on-clear=""
        placeholder="HTTP 状态码"
        aria-label="HTTP 状态码"
        class="!field-w-36"
        @change="search"
      >
        <el-option v-for="status in statuses" :key="status" :value="status" :label="status === 0 ? '0 · WS 消息事件' : String(status)" />
      </el-select>
      <div v-if="recordSource === 'access'" class="inline-flex items-center gap-1.5">
        <el-input-number v-model="filters.minDuration" :min="0" :max="4294967295" :precision="0" controls-position="right" aria-label="最小耗时" class="!field-w-28" />
        <span class="text-t-secondary whitespace-nowrap">ms+</span>
      </div>
      <el-select
        v-if="recordSource === 'access'"
        v-model="filters.sort"
        filterable
        aria-label="排序方式"
        class="!field-w-28"
        :class="{ 'is-filter-active': filters.sort !== defaults().sort }"
        :data-filter-state="filters.sort !== defaults().sort ? 'active' : 'idle'"
        data-filter-prefix="排序"
        @change="changeLogSort"
      >
        <el-option label="最新优先" value="time" />
        <el-option label="最慢优先" value="duration" />
      </el-select>

      <template #actions>
        <el-button type="primary" icon="Search" native-type="submit" :loading="loading">查询</el-button>
        <el-button @click="resetFilters">重置</el-button>
        <el-button icon="Refresh" :loading="loading" :disabled="saving" @click="refresh">刷新</el-button>
        <template v-if="recordSource === 'access' && hasPermi('monitor:api_access:edit')">
          <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
          <el-popconfirm
            title="确认清空全部已保存的 API 访问日志? 不受当前筛选条件限制,尚未保存的记录可能随后出现."
            width="360"
            @confirm="clearLogs"
          >
            <template #reference>
              <el-button type="danger" plain icon="Delete" :disabled="loading || mutating">清空全部</el-button>
            </template>
          </el-popconfirm>
        </template>
      </template>
    </AdminFilterBar>

    <AdminFilterBar v-else :show-form="false">
      <template #quick>
        <el-button
          v-if="hasPermi('monitor:api_access:edit')"
          type="primary"
          icon="Check"
          :loading="saving"
          :disabled="!configLoaded || configStale || !dirty || configLoading"
          @click="saveConfig"
        >保存设置</el-button>
        <el-button :disabled="!configLoaded || configStale || !dirty || saving || configLoading" @click="resetConfig">撤销修改</el-button>
        <el-button icon="Refresh" :loading="configLoading" :disabled="saving" @click="refresh">刷新</el-button>
        <AdminStatusDot
          :type="configStale ? 'danger' : !configLoaded ? 'info' : dirty ? 'warning' : 'success'"
          :label="configStatus"
        />
      </template>
      <template #headerRight>
        <el-radio-group :model-value="view" @update:model-value="switchView">
          <el-radio-button v-for="item in apiAccessViews" :key="item.name" :value="item.name">{{ item.label }}</el-radio-button>
        </el-radio-group>
      </template>
    </AdminFilterBar>

    <template v-if="view === 'logs'">
      <div class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0">
        <span class="text-t-secondary tabular-nums">已选 {{ selection.length }} 条（当前页）</span>
        <el-button icon="CopyDocument" :disabled="loading || mutating || !selection.length" @click="copySelection">复制选中记录</el-button>
        <el-button
          v-if="recordSource === 'access' && hasPermi('monitor:api_access:edit')"
          :disabled="loading || mutating || saving || configLoading || !selection.length"
          @click="exemptSelection"
        >批量豁免 API</el-button>
        <el-popconfirm
          v-if="recordSource === 'access' && hasPermi('monitor:api_access:edit')"
          :title="`确认删除选中的 ${selection.length} 条访问日志?`"
          width="300"
          @confirm="deleteSelection"
        >
          <template #reference>
            <el-button type="danger" plain icon="Delete" :loading="mutating" :disabled="loading || mutating || !selection.length">删除选中</el-button>
          </template>
        </el-popconfirm>
      </div>

      <el-alert v-if="logError" title="访问日志读取失败,请重试" type="error" :closable="false" show-icon class="shrink-0" />

      <div class="shrink-0 flex flex-wrap items-center justify-between gap-2">
        <div :inert="loading">
          <Pagination
            v-model:page="page"
            v-model:limit="pageSize"
            :total="total"
            layout="total, sizes, prev, next"
            :auto-scroll="false"
            storage-key="monitor:api_access"
            @pagination="paginate"
          />
        </div>
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-t-secondary">
          <span>匹配 <TableMetric :value="total" /> 条</span>
          <span v-if="recordSource === 'access'">慢请求 <TableMetric :value="summary.slow" /> 条</span>
          <span v-if="recordSource === 'access'">已豁免 <TableMetric :value="summary.exempt" /> 条</span>
          <span v-if="recordSource === 'access'">最大耗时 <TableMetric :value="summary.maxDuration" kind="duration" /></span>
        </div>
      </div>

      <div class="md:flex-1 md:min-h-0 min-w-0">
        <VirtualTable
          ref="table"
          :data="rows"
          v-loading="loading || mutating"
          :height="isMobile ? '80dvh' : '100%'"
          row-key="event_id"
          border
          class="monitor-table"
          :default-sort="{ prop: filters.sort, order: 'descending' }"
          empty-text="当前筛选下没有访问记录"
          @sort-change="headerSort"
          @selection-change="onSelectionChange"
        >
          <VirtualTableColumn type="selection" width="48" :selectable="canSelect" />
          <VirtualTableColumn
            prop="time"
            label="时间"
            :sortable="recordSource === 'access' ? 'custom' : false"
            :sort-orders="['descending']"
            :width="timeWidth"
            class-name="table-single-line"
          >
            <template #default="{ row }">
              <CopyText :value="formatDateTime(row.timestamp)" class="font-mono tabular-nums" nowrap />
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="方法 / 路径" min-width="245">
            <template #default="{ row }">
              <div class="monitor-stack">
                <div class="flex items-center gap-1.5 min-w-0">
                  <span :class="tag({ type: methodTagType(row.method), effect: 'plain' })" class="shrink-0 font-mono">{{ row.method }}</span>
                  <CopyText :value="row.path" class="monitor-main monitor-code min-w-0" nowrap />
                </div>
                <div v-if="recordSource === 'access'" class="monitor-sub flex gap-2 items-center min-w-0">
                  <span class="shrink-0">{{ monitorTable.runtimeLabel(row.runtime) }}</span>
                  <span class="shrink-0">Worker</span>
                  <CopyText :value="row.worker_id" class="monitor-code min-w-0" nowrap />
                </div>
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn v-if="recordSource === 'security'" semantic="status" label="操作 / 结果" min-width="160">
            <template #default="{ row }">
              <div class="monitor-stack">
                <CopyText :value="securityActionLabel(row.security_action)" class="monitor-main" nowrap />
                <CopyText :value="securityPhaseLabel(row.security_phase)" class="monitor-sub" nowrap />
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn v-if="recordSource === 'security'" label="变更对象" min-width="160">
            <template #default="{ row }">
              <CopyText :value="row.security_target" placeholder="未记录对象名称" nowrap />
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn v-if="recordSource === 'access'" label="状态 / 标记" min-width="145">
            <template #default="{ row }">
              <div class="monitor-stack">
                <div class="flex items-center gap-1.5 min-w-0">
                  <CopyText
                    :value="row.method === 'WS' && row.status_code === 0 ? '消息事件' : monitorTable.httpStatusLabel(row.status_code)"
                    :copy-value="row.status_code"
                    class="monitor-main monitor-number shrink-0"
                    :class="row.method === 'WS' ? '' : monitorTable.httpStatusClass(row.status_code)"
                    nowrap
                  />
                  <span class="monitor-sub shrink-0" :class="row.aborted ? 'monitor-danger' : ''">{{ row.aborted ? '已中断' : '已结束' }}</span>
                </div>
                <div class="flex items-center gap-1.5 min-w-0">
                  <AdminStatusDot :type="stateDotType(row)" :label="stateLabel(row)" class="shrink-0" />
                  <CopyText v-if="row.exemption" :value="exemptionLabel(row.exemption)" class="monitor-sub min-w-0" nowrap />
                </div>
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn
            v-if="recordSource === 'access'"
            semantic="duration"
            prop="duration"
            sortable="custom"
            :sort-orders="['descending']"
            label="耗时 / 阈值"
            width="144"
            align="right"
          >
            <template #default="{ row }">
              <div class="monitor-stack items-end">
                <TableMetric :value="row.duration_ms" kind="duration" class="monitor-main" :class="row.is_slow ? 'monitor-warning' : ''" />
                <span class="monitor-sub whitespace-nowrap">阈值 <TableMetric :value="row.threshold_ms" kind="duration" /></span>
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="客户端 / 用户" min-width="155">
            <template #default="{ row }">
              <div class="monitor-stack">
                <CopyText :value="row.client_ip" class="monitor-code" nowrap />
                <div class="monitor-sub flex items-center gap-1.5 min-w-0">
                  <CopyText :value="row.admin_user_name" placeholder="未记录" class="min-w-0" nowrap />
                  <span class="shrink-0" :class="tableValueClass('status', authStateLabel(row.admin_auth_state))">{{ authStateShortLabel(row.admin_auth_state) }}</span>
                </div>
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn align="left" class-name="table-action-cell" label="操作" width="156" :fixed="isMobile ? false : 'right'">
            <template #default="{ row }">
              <div class="table-action-row" @click="onActionClick($event, row)">
                <button type="button" :class="btn({ plain: true, type: 'primary' })" data-act="detail">详情</button>
                <button
                  v-if="recordSource === 'access' && hasPermi('monitor:api_access:edit')"
                  type="button"
                  :class="btn({ plain: true })"
                  data-act="exempt"
                  :disabled="saving"
                >豁免 API</button>
              </div>
            </template>
          </VirtualTableColumn>
        </VirtualTable>
      </div>
    </template>

    <div v-else class="flex-1 min-h-0 overflow-y-auto" v-loading="configLoading">
      <el-alert v-if="!configLoaded && !configLoading" title="配置读取失败,请刷新后再编辑" type="error" :closable="false" show-icon class="mb-3" />
      <el-form
        v-if="configLoaded && !configLoading"
        :model="form"
        :label-position="isMobile ? 'top' : 'left'"
        label-width="150px"
        :disabled="configStale || saving"
        class="max-w-5xl"
      >
        <el-form-item label="访问记录"><el-switch v-model="form.enabled" active-text="启用" inactive-text="暂停采集" /></el-form-item>
        <el-form-item label="慢请求阈值">
          <div class="flex flex-wrap gap-2 items-center">
            <el-input-number v-model="form.thresholdMs" :min="1" :max="4294967295" :precision="0" :step="100" class="!field-w-40" />
            <span>毫秒</span>
          </div>
        </el-form-item>
        <el-form-item label="流式响应"><el-switch v-model="form.ignoreStreams" active-text="不标慢" inactive-text="按阈值标慢" /></el-form-item>
        <el-form-item label="API 豁免">
          <div class="w-full space-y-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button icon="Plus" :disabled="form.exemptions.length >= 100" @click="addExemption">添加豁免</el-button>
              <span class="text-sm text-t-secondary">{{ form.exemptions.length }} / 100 条</span>
            </div>
            <div v-for="(rule, index) in form.exemptions" :key="index" class="flex flex-wrap items-center gap-2 p-2 border rounded">
              <el-select v-model="rule.method" filterable class="!field-w-28">
                <el-option label="全部方法" value="*" />
                <el-option v-for="method in methods" :key="method" :label="method" :value="method" />
              </el-select>
              <el-select
                v-model="rule.path"
                filterable
                allow-create
                default-first-option
                placeholder="选择或输入 /relay/channels*"
                :class="isMobile ? '!w-full' : 'flex-1 min-w-60'"
              >
                <el-option v-for="path in pathOptions" :key="path" :label="path" :value="path" />
              </el-select>
              <el-button type="danger" plain icon="Delete" @click="removeExemption(index)">删除</el-button>
            </div>
          </div>
        </el-form-item>
      </el-form>
    </div>

    <AdminDetailDrawer
      :model-value="detailVisible"
      title="API 访问详情"
      :subtitle="selected ? `${selected.method} ${selected.path}` : ''"
      size="780px"
      :items="rows"
      :current-item="selected"
      row-key="event_id"
      @update:model-value="onDetailVisibleChange"
      @navigate="onDetailNavigate"
    >
      <template v-if="selected" #badge>
        <AdminStatusDot v-if="recordSource === 'access'" :type="stateDotType(selected)" :label="stateLabel(selected)" />
        <el-tag
          v-if="recordSource === 'access'"
          :type="selected.status_code >= 500 ? 'danger' : selected.status_code >= 400 ? 'warning' : 'success'"
          effect="light"
          class="font-mono"
        >{{ selected.method === 'WS' && selected.status_code === 0 ? 'WS 消息事件' : monitorTable.httpStatusLabel(selected.status_code) }}</el-tag>
        <el-tag v-else type="info" effect="light">{{ securityPhaseLabel(selected.security_phase) }}</el-tag>
      </template>

      <template v-if="selected">
        <AdminKvGrid title="请求与执行信息" :items="detailKvItems" />
        <AdminCodeViewer v-if="selected.query" title="查询参数" :value="selected.query" placeholder="无查询参数" max-height="180px" />
        <AdminCodeViewer title="原始 UA（客户端自报）" :value="selected.user_agent" placeholder="未记录" max-height="160px" />
        <AdminCodeViewer v-if="selected.audit_detail" title="审计明细" :value="selected.audit_detail" placeholder="未记录" default-tree max-height="360px" />
      </template>

      <template #footer-left>
        <el-button v-if="selected" plain icon="CopyDocument" @click="copyDetail">复制完整 JSON</el-button>
        <el-button
          v-if="selected && recordSource === 'access' && hasPermi('monitor:api_access:edit')"
          plain
          :disabled="saving"
          @click="exemptFromDetail"
        >豁免此 API</el-button>
      </template>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </AdminDetailDrawer>

    <TablePopperHost />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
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
import * as apis from '@/admin/libs/http_api.js'
import { formatDateTime } from '@/admin/libs/index.js'
import { copyToClipboard } from '@/admin/libs/modal.js'
import * as monitorTable from '@/admin/libs/monitor_table.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { hasPermi } from '@/admin/libs/permission.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import { beginFrontendAction, captureFrontendContext, markFrontendRouteReady } from '@/shared/libs/frontend_observability.js'
import { tableValueClass } from '@/shared/libs/table_value.js'
import { API_ACCESS_BASE, activeApiAccessView, apiAccessViews } from './tab_routes.js'

const methods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS', 'WS']
const statuses = [0, 200, 201, 204, 400, 401, 403, 404, 408, 429, 500, 502, 503, 504, 529]
const stateQuickOptions = [
  { label: '全部记录', value: '' },
  { label: '慢请求', value: 'slow', dot: 'warning' },
  { label: '耗时正常', value: 'normal', dot: 'success' },
  { label: '已豁免', value: 'exempt', dot: 'info' },
]

const recordSource = ref('access')
const securityPhaseLabel = (phase) => ({ started: '执行中或结果未确认', prepared: '已生成,交付待确认', completed: '已完成', failed: '未完成', unknown: '结果未确认' })[phase] ?? '未记录'
const securityActionLabel = (resource) => ({ admin_session: '后台会话', system_role: '角色权限', system_menu: '菜单权限', catalog_admin: '硬件目录' })[resource] ?? (/[\u4e00-\u9fff]/.test(resource ?? '') ? resource : '安全操作')
const timeOptions = computed(() => [
  { value: 1, label: '最近 1 小时' },
  { value: 6, label: '最近 6 小时' },
  { value: 24, label: '最近 24 小时' },
  { value: 168, label: '最近 7 天' },
  { value: 336, label: '最近 14 天' },
  ...(recordSource.value === 'security' ? [{ value: 720, label: '最近 30 天' }, { value: 2160, label: '最近 90 天' }] : []),
])

const defaults = () => ({ hours: 24, path: '', clientIp: '', userName: '', sessionId: '', method: '', runtime: '', state: 'slow', statusCode: '', minDuration: 0, sort: 'time' })
const blankConfig = () => ({ enabled: false, thresholdMs: 2000, ignoreStreams: true, exemptions: [] })
const cloneConfig = (config) => ({ ...config, exemptions: (config.exemptions ?? []).map((rule) => ({ ...rule })) })

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const { tag, btn, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))
const { isMobile } = useMobile()
const view = computed(() => activeApiAccessView(route.path))
const timeWidth = ref(230)
const filters = reactive(defaults())
const applied = ref(defaults())
const rows = ref([])
const total = ref(0)
const summary = ref({ slow: 0, exempt: 0, maxDuration: 0 })
const loading = ref(false)
const mutating = ref(false)
const table = ref(null)
const selection = ref([])
const logError = ref(false)
const page = ref(1)
const pageSize = ref(pagePref.initPageSize('monitor:api_access', 100))
const endTime = ref(undefined)
const cursors = new Map([[1, '']])
const form = reactive(blankConfig())
const configSnapshot = ref(null)
const configLoaded = ref(false)
const configLoading = ref(false)
const configStale = ref(false)
const saving = ref(false)
const dirty = computed(() => configLoaded.value && JSON.stringify(form) !== JSON.stringify(configSnapshot.value))
const configStatus = computed(() => configStale.value ? '保存结果待确认,请刷新读取' : !configLoaded.value ? '配置未加载' : dirty.value ? '有未保存修改' : '设置已保存')
const pathOptions = computed(() => [...new Set([...rows.value.map((row) => row.route), ...form.exemptions.map((rule) => rule.path)].filter(Boolean))])
const selected = ref(null)
const detailVisible = ref(false)
let sequence = 0
let lastPageSize = pageSize.value
let configPending = null
let nextCursor = ''
let loadedPage = 1

const switchView = (name) => router.push(`${API_ACCESS_BASE}/${name}`)
const switchSource = () => {
  if (recordSource.value === 'access' && filters.hours > 336) filters.hours = 24
  search()
}
const stateLabel = (row) => row.is_slow ? '慢请求' : row.exemption ? '已豁免' : '耗时正常'
const stateDotType = (row) => row.is_slow ? 'warning' : row.exemption ? 'info' : 'success'
const exemptionLabel = (value) => value === 'stream' ? '流式响应' : value === 'relay' ? '模型转发' : value
const authStateLabel = (value) => ({ verified: '认证通过', rejected: '认证拒绝' })[value] ?? '未记录后台认证'
const authStateShortLabel = (value) => ({ verified: '已认证', rejected: '已拒绝' })[value] ?? '未认证'
const methodTagType = (method) => ({ GET: 'info', POST: 'primary', PUT: 'warning', PATCH: 'warning', DELETE: 'danger', WS: 'success' })[String(method || '').toUpperCase()] ?? 'info'

const detailKvItems = computed(() => {
  const row = selected.value
  if (!row) return []
  const items = [
    { label: '结束时间（北京时间）', value: formatDateTime(row.timestamp), nowrap: true, valueClass: 'font-mono tabular-nums' },
    { label: '记录 ID', value: row.event_id, valueClass: 'font-mono' },
    { label: '请求方法', value: row.method, tag: Boolean(row.method), tagType: methodTagType(row.method), valueClass: 'font-mono' },
    { label: '响应状态', value: row.aborted ? '已中断' : '已结束', dot: true, tagType: row.aborted ? 'danger' : 'success', hidden: recordSource.value !== 'access' },
    { label: 'HTTP 状态码', value: row.method === 'WS' && row.status_code === 0 ? '0 · WS 消息事件' : monitorTable.httpStatusLabel(row.status_code), valueClass: ['font-mono tabular-nums', row.method === 'WS' ? '' : monitorTable.httpStatusClass(row.status_code)] },
    { label: '业务状态码', value: row.business_code == null ? '未记录' : String(row.business_code), valueClass: 'font-mono tabular-nums' },
    { label: '耗时 / 当时阈值', value: `${row.duration_ms ?? 0} ms / ${row.threshold_ms ?? 0} ms`, valueClass: 'font-mono tabular-nums', hidden: recordSource.value !== 'access' },
    { label: '豁免原因', value: exemptionLabel(row.exemption) || '未豁免', hidden: recordSource.value !== 'access' },
    { label: '安全操作', value: securityActionLabel(row.security_action), hidden: recordSource.value !== 'security' },
    { label: '执行结果', value: securityPhaseLabel(row.security_phase), hidden: recordSource.value !== 'security' },
    { label: '变更对象', value: row.security_target, placeholder: '未记录对象名称', span: 2, hidden: recordSource.value !== 'security' },
    { label: '后端 / Worker', value: `${monitorTable.runtimeLabel(row.runtime) || '-'} · ${row.worker_id || '-'}`, valueClass: 'font-mono' },
    { label: '响应字节（已记录值）', value: row.response_bytes == null ? '未记录' : String(row.response_bytes), valueClass: 'font-mono tabular-nums' },
    { label: '请求路径', value: row.path, valueClass: 'font-mono', span: 2 },
    { label: '路由模板', value: row.route, valueClass: 'font-mono', span: 2 },
    { label: '请求域名', value: row.request_host, valueClass: 'font-mono' },
    { label: '客户端 IP', value: row.client_ip, valueClass: 'font-mono' },
    { label: '直接连接 IP', value: row.peer_ip, valueClass: 'font-mono' },
    { label: '后台认证状态', value: authStateLabel(row.admin_auth_state) },
    { label: '认证用户名（当时记录）', value: row.admin_user_name, placeholder: '未记录' },
    { label: '认证用户编号', value: Number(row.admin_user_id) > 0 ? String(row.admin_user_id) : '未记录或未认证', valueClass: 'font-mono tabular-nums' },
    { label: '认证会话编号', value: row.admin_session_id, valueClass: 'font-mono', span: 2 },
    { label: '会话令牌指纹 (SHA-256)', value: row.admin_token_hash, valueClass: 'font-mono', span: 2 },
    { label: 'Trace ID', value: row.trace_id, valueClass: 'font-mono', span: 2 },
    { label: '客户端请求 ID', value: row.client_request_id, valueClass: 'font-mono', span: 2 },
  ]
  return items
})

const canSelect = () => !loading.value && !mutating.value
const onSelectionChange = (records) => { selection.value = records }
const resetPaging = () => {
  page.value = 1; loadedPage = 1; cursors.clear(); cursors.set(1, ''); endTime.value = undefined; nextCursor = ''
  rows.value = []; total.value = 0; summary.value = { slow: 0, exempt: 0, maxDuration: 0 }
}

const load = async () => {
  const current = ++sequence
  const context = { ...captureFrontendContext(), pageSize: pageSize.value }
  const measurement = beginFrontendAction('api_access.load', context)
  const query = { ...applied.value, pageSize: pageSize.value, cursor: cursors.get(page.value), endTime: endTime.value }
  query.statusCode = query.statusCode === '' ? undefined : Number(query.statusCode)
  for (const field of ['clientIp', 'userName', 'sessionId']) if (query[field] === '') delete query[field]
  loading.value = true
  table.value?.clearSelection()
  selection.value = []
  logError.value = false
  const response = recordSource.value === 'security'
    ? await apis.getSecurityAuditLogsApi(Object.fromEntries(['hours', 'pageSize', 'path', 'clientIp', 'userName', 'sessionId', 'method', 'cursor', 'endTime'].map((field) => [field, query[field]])))
    : await apis.getApiAccessLogsApi(query)
  if (current !== sequence) { measurement.cancel(); return }
  loading.value = false
  if (response?.code !== 200 || !response.data) { measurement.cancel(); page.value = loadedPage; logError.value = true; return }
  resetTooltip()
  resetConfirm()
  loadedPage = page.value
  rows.value = response.data.rows ?? []
  total.value = response.data.total ?? 0
  summary.value = response.data.summary ?? { slow: 0, exempt: 0, maxDuration: 0 }
  endTime.value = response.data.endTime
  nextCursor = response.data.nextCursor ?? ''
  if (nextCursor) cursors.set(page.value + 1, nextCursor)
  void measurement.end()
  void markFrontendRouteReady(context)
}

const search = () => {
  const status = String(filters.statusCode ?? '').trim()
  if (status && (!/^\d+$/.test(status) || Number(status) > 599)) { ElMessage.error('HTTP 状态码需为 0 到 599 的整数'); return }
  applied.value = { ...filters, path: filters.path.trim(), clientIp: filters.clientIp.trim(), userName: filters.userName.trim(), sessionId: filters.sessionId.trim(), statusCode: status, minDuration: filters.minDuration ?? 0 }
  resetPaging()
  void load()
}

const onStateQuickChange = (value) => {
  filters.state = value
  search()
}

const resetFilters = () => { Object.assign(filters, defaults()); search() }
const headerSort = ({ prop }) => {
  if (recordSource.value !== 'access' || mutating.value) return
  filters.sort = prop
  search()
}
const changeLogSort = () => table.value?.sort(filters.sort, 'descending')
const paginate = () => {
  if (pageSize.value !== lastPageSize) { lastPageSize = pageSize.value; resetPaging() }
  if (!cursors.has(page.value)) { page.value = loadedPage; return }
  void load()
}

const deleteSelection = async () => {
  if (loading.value || mutating.value || !selection.value.length) return
  const records = selection.value.map((row) => ({ timestamp: row.timestamp, eventId: row.event_id }))
  mutating.value = true
  const response = await apis.deleteApiAccessLogsApi(records)
  if (response?.code === 200) ElMessage.success('选中的访问日志已删除')
  resetPaging()
  void load()
  mutating.value = false
}

const clearLogs = async () => {
  if (loading.value || mutating.value) return
  mutating.value = true
  const response = await apis.clearApiAccessLogsApi()
  if (response?.code === 200) ElMessage.success('已保存的 API 访问日志已清空,日志采集继续')
  resetPaging()
  void load()
  mutating.value = false
}

const copySelection = () => copyToClipboard(JSON.stringify(selection.value, null, 2), { silent: true })

const loadConfig = () => {
  if (configPending) return configPending
  configLoading.value = true
  configPending = apis.getApiAccessConfigApi().then((response) => {
    if (response?.code !== 200 || !response.data) { configLoaded.value = false; return false }
    const fresh = cloneConfig(response.data)
    configSnapshot.value = cloneConfig(fresh)
    Object.assign(form, fresh)
    configLoaded.value = true
    configStale.value = false
    return true
  }).finally(() => { configLoading.value = false; configPending = null })
  return configPending
}

const resetConfig = () => { if (configSnapshot.value) Object.assign(form, cloneConfig(configSnapshot.value)) }
const refresh = () => {
  if (view.value === 'logs') { resetPaging(); void load() }
  else if (dirty.value && !configStale.value) ElMessage.info('请先保存或撤销修改后再刷新')
  else void loadConfig()
}
const addExemption = () => form.exemptions.push({ method: '*', path: '' })
const removeExemption = (index) => form.exemptions.splice(index, 1)

const saveConfig = async () => {
  if (!configLoaded.value || configStale.value || configLoading.value || saving.value) return
  if (!Number.isInteger(form.thresholdMs) || form.thresholdMs < 1 || form.thresholdMs > 4294967295) { ElMessage.error('阈值须为 1 到 4294967295 毫秒'); return }
  if (form.exemptions.some((rule) => !rule.path.startsWith('/') || /[?\r\n\t ]/.test(rule.path))) { ElMessage.error('豁免路径须以 / 开头,不包含查询参数或空格'); return }
  saving.value = true
  const payload = cloneConfig(form)
  const response = await apis.updateApiAccessConfigApi(payload)
  saving.value = false
  if (response?.code !== 200 || !response.data) { configStale.value = true; return }
  const saved = cloneConfig(response.data)
  configSnapshot.value = cloneConfig(saved)
  Object.assign(form, saved)
  ElMessage.success('设置已保存,后续访问使用新阈值和豁免规则')
}

const exemptApis = async (records) => {
  if (!hasPermi('monitor:api_access:edit') || saving.value) return
  if ((!configLoaded.value || configStale.value) && !(await loadConfig())) return
  const additions = []
  for (const row of records) {
    const path = row.route && !row.route.includes('*') ? row.route : row.path
    if (![...form.exemptions, ...additions].some((rule) => rule.method === row.method && rule.path === path)) additions.push({ method: row.method, path })
  }
  if (form.exemptions.length + additions.length > 100) { ElMessage.warning(`新增 ${additions.length} 条后会超过 100 条豁免上限,请减少选择`); return }
  form.exemptions.push(...additions)
  await switchView('settings')
  ElMessage.info(`已添加 ${additions.length} 条豁免规则,保存后生效`)
}

const exemptApi = (row) => exemptApis([row])
const exemptSelection = () => exemptApis([...selection.value])
const openDetail = (row) => { selected.value = row; detailVisible.value = true }
const onDetailVisibleChange = (visible) => { detailVisible.value = visible; if (!visible) selected.value = null }
const onDetailNavigate = (row) => { selected.value = row }
const exemptFromDetail = () => {
  const target = selected.value
  if (!target) return
  detailVisible.value = false
  void exemptApi(target)
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl || actEl.classList.contains('is-disabled')) return
  const action = actEl.dataset.act
  if (action === 'detail') openDetail(row)
  else if (action === 'exempt') void exemptApi(row)
}

const copyDetail = () => copyToClipboard(JSON.stringify(selected.value, null, 2), { silent: true })

watch(view, (value) => {
  if (value === 'settings' && !configLoaded.value) void loadConfig()
  else if (value === 'logs' && !rows.value.length) void load()
})

onMounted(() => {
  if (view.value === 'settings') void loadConfig()
  else void load()
})

onBeforeUnmount(() => { sequence++ })
</script>
