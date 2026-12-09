<template>
  <section class="flex flex-col flex-1 min-h-0 gap-2">
    <div v-loading="overviewLoading" class="shrink-0 grid grid-cols-2 lg:grid-cols-4 gap-2">
      <div
        v-for="metric in metrics"
        :key="metric.label"
        class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-2 min-w-0"
      >
        <div class="text-t-secondary">{{ metric.label }}</div>
        <CopyText :value="metric.value" :copy-value="metric.raw ?? metric.value" class="font-semibold text-base font-mono tabular-nums mt-0.5" nowrap />
      </div>
    </div>

    <el-alert v-if="overviewError" :title="overviewError" type="error" :closable="false" show-icon class="shrink-0" />

    <AdminFilterBar
      :quick-options="panelQuickOptions"
      :quick-value="panel"
      quick-label="Redis 视图"
      :show-form="panel !== 'history'"
      @quick-change="onPanelChange"
      @submit="startScan"
    >
      <template #headerRight>
        <span class="text-t-secondary tabular-nums">DB {{ overview?.db ?? '-' }}</span>
        <span v-if="overview" class="text-t-secondary tabular-nums whitespace-nowrap">{{ formatDateTime(overview.sampledAt) }}</span>
        <AdminStatusDot v-if="panel !== 'history'" :type="statusDotType" :pulse="running" :label="statusText" />
        <span v-if="panel !== 'history' && scannedCount" class="text-t-secondary tabular-nums">
          {{ formatThousands(scannedCount) }} Key · {{ formatBytes(scannedBytes) }}
        </span>
        <el-button icon="Refresh" :loading="overviewLoading" @click="refreshOverview">刷新总量</el-button>
      </template>

      <el-select
        v-model="prefixInput"
        :empty-values="[null, undefined]"
        class="!field-w-64 max-w-full"
        filterable
        allow-create
        default-first-option
        :disabled="running || mutating"
        placeholder="选择或输入 Key 前缀"
        aria-label="扫描前缀"
      >
        <el-option label="整个当前数据库" value="" />
        <el-option label="terax: 全部应用数据" value="terax:" />
        <el-option label="terax:admin: 管理后台" value="terax:admin:" />
        <el-option label="terax:sec: 安全风控" value="terax:sec:" />
      </el-select>
      <el-input
        v-model="keyword"
        clearable
        placeholder="在已扫描 Key 中搜索"
        aria-label="搜索已扫描 Key"
        class="!field-w-52 max-w-full"
        @input="resetPages"
      />
      <el-select
        v-model="typeFilter"
        :empty-values="[null, undefined]"
        filterable
        class="!field-w-32"
        aria-label="类型筛选"
        @change="resetPages"
      >
        <el-option label="全部类型" value="" />
        <el-option v-for="type in keyTypes" :key="type" :label="model.keyTypeLabel(type)" :value="type" />
      </el-select>
      <el-select
        v-model="ttlFilter"
        :empty-values="[null, undefined]"
        filterable
        class="!field-w-36"
        aria-label="过期时间筛选"
        @change="resetPages"
      >
        <el-option label="全部有效期" value="" />
        <el-option label="无过期时间" value="persistent" />
        <el-option label="有过期时间" value="expiring" />
      </el-select>

      <template #actions>
        <el-button type="primary" native-type="submit" :disabled="!isAdmin || running || mutating">开始分析</el-button>
        <el-button :disabled="!running" @click="stopScan">停止扫描</el-button>
        <el-button :disabled="!canResume || mutating" @click="resumeScan">继续扫描</el-button>
        <el-button type="warning" plain icon="Upload" :disabled="!scannedCount || running" @click="exportSnapshot">导出分析</el-button>
      </template>
    </AdminFilterBar>

    <RedisMemoryHistory v-if="panel === 'history'" />

    <div v-show="panel !== 'history'" class="flex flex-col flex-1 min-h-0 gap-2">
      <el-alert
        v-if="!isAdmin || status === 'error' || status === 'limit'"
        :title="scanWarningMessage"
        :type="status === 'error' ? 'error' : 'warning'"
        :closable="false"
        show-icon
        class="shrink-0"
      />

      <div class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0">
        <div class="flex flex-wrap items-center gap-1 min-w-0">
          <el-button
            v-for="breadcrumb in breadcrumbs"
            :key="breadcrumb.prefix"
            link
            type="primary"
            @click="navigate(breadcrumb.prefix)"
          >{{ breadcrumb.label }}</el-button>
        </div>
        <span class="text-t-secondary tabular-nums">
          {{ formatBytes(scopeData.bytes) }} · {{ formatThousands(scopeData.entries.length) }} Key
        </span>
        <span class="text-t-secondary tabular-nums">
          无过期 {{ formatThousands(scopeData.persistentCount) }} ({{ formatBytes(scopeData.persistentBytes) }})
        </span>
        <span v-if="skippedCount" class="text-[var(--el-color-warning)] tabular-nums">跳过超长 Key {{ formatThousands(skippedCount) }} 次</span>
        <el-button
          class="ml-auto"
          plain
          icon="Refresh"
          :disabled="running || mutating || !isAdmin"
          @click="scanCurrentPrefix"
        >重新分析此目录</el-button>
      </div>

      <div v-show="panel === 'prefixes'" class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
        <div class="flex flex-col min-h-0 min-w-0 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-2 gap-1.5">
          <div class="shrink-0 flex flex-wrap items-center justify-between gap-2 px-1">
            <span class="font-semibold">前缀与 Key 树</span>
            <el-alert
              v-if="treeData.truncated"
              title="展开行数已达 2000 上限，请收起部分分支或缩小前缀"
              type="warning"
              :closable="false"
              show-icon
            />
          </div>
          <Pagination
            class="shrink-0"
            v-model:page="groupPage"
            v-model:limit="groupPageSize"
            :total="rootData.groups.length"
            :auto-scroll="false"
            storage-key="monitor:redis_memory:groups"
            @pagination="resetSelection"
          />
          <div class="md:flex-1 md:min-h-0 min-w-0">
            <VirtualTable
              :data="treeData.rows"
              row-key="id"
              :height="isMobile ? '80dvh' : '100%'"
              :row-class-name="treeRowClass"
              class="cursor-pointer monitor-table"
              role="treegrid"
              @row-click="openGroup"
            >
              <VirtualTableColumn label="目录 / Key" min-width="200">
                <template #default="{ row }">
                  <div v-if="row.pager" class="flex flex-wrap items-center gap-1" :style="treeIndent(row)">
                    <button
                      type="button"
                      :class="btn({ plain: true })"
                      :disabled="row.page <= 1"
                      @click.stop="changeChildPage(row, -1)"
                    >上一页</button>
                    <span class="tabular-nums">{{ row.page }} / {{ row.pageCount }} ({{ row.total }} 项)</span>
                    <button
                      type="button"
                      :class="btn({ plain: true })"
                      :disabled="row.page >= row.pageCount"
                      @click.stop="changeChildPage(row, 1)"
                    >下一页</button>
                  </div>
                  <div v-else class="flex items-start gap-1" :style="treeIndent(row)">
                    <button
                      v-if="row.folder"
                      type="button"
                      :class="btn({ plain: true })"
                      :aria-expanded="row.expanded"
                      :aria-label="(row.expanded ? '收起 ' : '展开 ') + row.prefix"
                      @click.stop="toggleTree(row)"
                    >{{ row.expanded ? '收起' : '展开' }}</button>
                    <span v-else class="text-t-muted shrink-0">Key</span>
                    <button
                      type="button"
                      class="text-left text-[var(--el-color-primary)] bg-transparent border-0 cursor-pointer break-all"
                      :aria-level="row.depth + 1"
                      @click.stop="openGroup(row)"
                    >{{ row.name || '(空名称)' }}</button>
                  </div>
                </template>
              </VirtualTableColumn>
              <VirtualTableColumn label="内存 / 占父级" width="145" align="right">
                <template #default="{ row }">
                  <template v-if="!row.pager">
                    <div class="tabular-nums whitespace-nowrap">{{ formatBytes(row.bytes) }} · {{ treePercentage(row) }}%</div>
                    <div class="h-1 bg-[var(--el-fill-color)] mt-1">
                      <div class="h-1 bg-[var(--el-color-primary)]" :style="{ width: treePercentage(row) + '%' }" />
                    </div>
                  </template>
                </template>
              </VirtualTableColumn>
              <VirtualTableColumn semantic="count" label="Key / 无过期" width="112" align="right">
                <template #default="{ row }">
                  <div v-if="!row.pager" class="monitor-stack items-end tabular-nums">
                    <span class="monitor-main">{{ formatThousands(row.count) }}</span>
                    <span class="monitor-sub">无过期 {{ formatThousands(row.persistentCount) }}</span>
                  </div>
                </template>
              </VirtualTableColumn>
            </VirtualTable>
          </div>
        </div>

        <div class="flex flex-col min-h-0 min-w-0 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-2 gap-1.5">
          <div class="shrink-0 font-semibold px-1">内存矩形树图</div>
          <div
            ref="chartElement"
            class="flex-1 min-h-[240px] w-full"
            role="img"
            aria-label="Redis 内存占用矩形树图,同一数据可在左侧列表中操作"
          />
        </div>
      </div>

      <div v-show="panel === 'keys'" class="flex flex-col flex-1 min-h-0 gap-2">
        <div class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0">
          <span class="font-semibold tabular-nums">当前结果 {{ formatThousands(scopeData.entries.length) }} 个</span>
          <span class="text-t-secondary tabular-nums">已选 {{ selected.length }} / {{ model.MUTATION_LIMIT }}</span>
          <el-button :disabled="!canMutate" @click="openTTL">设置过期时间</el-button>
          <el-popconfirm
            title="删除选中的 Key? 相关会话、缓存或运行状态将立即失效,无法撤销。"
            width="320"
            confirm-button-text="删除"
            confirm-button-type="danger"
            @confirm="deleteSelected"
          >
            <template #reference>
              <el-button type="danger" plain :disabled="!canMutate" :loading="mutating">删除已选</el-button>
            </template>
          </el-popconfirm>
        </div>

        <Pagination
          class="shrink-0"
          v-model:page="keyPage"
          v-model:limit="keyPageSize"
          :total="scopeData.entries.length"
          :auto-scroll="false"
          storage-key="monitor:redis_memory:keys"
        />

        <div class="md:flex-1 md:min-h-0 min-w-0">
          <VirtualTable
            ref="keyTable"
            :data="pagedKeys"
            row-key="id"
            :height="isMobile ? '80dvh' : '100%'"
            :default-sort="{ prop: 'bytes', order: 'descending' }"
            class="monitor-table"
            @sort-change="sortKeys"
            @selection-change="setSelection"
          >
            <VirtualTableColumn type="selection" width="48" :selectable="selectable" reserve-selection />
            <VirtualTableColumn label="Key" prop="key" sortable="custom" min-width="260">
              <template #default="{ row }">
                <CopyText :value="row.key || '(空 Key)'" :copy-value="row.binary ? row.id : row.key" placeholder="(空白 Key)" class="font-mono" nowrap />
              </template>
            </VirtualTableColumn>
            <VirtualTableColumn label="内存" prop="bytes" sortable="custom" width="140" align="right">
              <template #default="{ row }"><TableMetric :value="row.bytes" kind="bytes" /></template>
            </VirtualTableColumn>
            <VirtualTableColumn label="类型" prop="type" sortable="custom" width="105">
              <template #default="{ row }">{{ model.keyTypeLabel(row.type) }}</template>
            </VirtualTableColumn>
            <VirtualTableColumn label="剩余有效期" prop="ttl" sortable="custom" min-width="160">
              <template #default="{ row }"><span class="tabular-nums">{{ formatTTL(row.ttl) }}</span></template>
            </VirtualTableColumn>
            <VirtualTableColumn align="left" class-name="table-action-cell" label="操作" width="85" :fixed="isMobile ? false : 'right'">
              <template #default="{ row }">
                <div class="table-action-row" @click="onKeyAction($event, row)">
                  <button type="button" :class="btn({ plain: true, type: 'primary' })" data-act="detail">详情</button>
                </div>
              </template>
            </VirtualTableColumn>
          </VirtualTable>
        </div>
      </div>
    </div>

    <AdminDetailDrawer
      :model-value="detailVisible"
      title="Key 内存详情"
      :subtitle="detail ? (detail.key || '(空 Key)') : ''"
      size="620px"
      :items="pagedKeys"
      :current-item="detail"
      row-key="id"
      :loading="detailLoading"
      @update:model-value="onDetailVisibleChange"
      @navigate="openDetail"
    >
      <template v-if="detail" #badge>
        <AdminStatusDot :type="detailExists ? 'success' : 'danger'" :label="detailExists ? '存在' : '已删除或过期'" />
      </template>

      <template v-if="detail">
        <AdminKvGrid title="Key 内存信息" :items="detailKvItems" />
        <AdminCodeViewer v-if="detail.binary" title="精确标识 (base64)" :value="detail.id" max-height="140px" />
      </template>

      <template #footer-left>
        <el-button :disabled="!detail" plain icon="CopyDocument" @click="copyDetail">
          {{ detail?.binary ? '复制 base64 标识' : '复制完整 Key' }}
        </el-button>
        <el-button
          type="primary"
          plain
          icon="Refresh"
          :disabled="!detail || mutating"
          :loading="detailLoading"
          @click="refreshDetail"
        >刷新此 Key</el-button>
      </template>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </AdminDetailDrawer>

    <el-dialog
      v-model="ttlVisible"
      title="设置过期时间"
      width="min(480px, calc(100vw - 24px))"
      align-center
      append-to-body
    >
      <div class="flex flex-col gap-3">
        <p class="m-0">对 {{ ttlTargets.length }} 个已选 Key 设置 TTL，缩短过期时间会使对应数据提前失效。</p>
        <el-select v-model="ttlSeconds" filterable allow-create default-first-option class="w-full" aria-label="过期秒数">
          <el-option label="5 分钟 (300 秒)" :value="300" />
          <el-option label="1 小时 (3600 秒)" :value="3600" />
          <el-option label="1 天 (86400 秒)" :value="86400" />
          <el-option label="7 天 (604800 秒)" :value="604800" />
          <el-option label="永久保留 (取消过期)" :value="-1" />
        </el-select>
      </div>
      <template #footer>
        <el-button @click="closeTTL">取消</el-button>
        <el-popconfirm title="确认修改这些 Key 的过期时间?" width="270" @confirm="applyTTL">
          <template #reference>
            <el-button type="primary" :loading="mutating" :disabled="mutating">确认设置</el-button>
          </template>
        </el-popconfirm>
      </template>
    </el-dialog>

    <TablePopperHost />
  </section>
</template>

<script setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, shallowRef, watch } from 'vue'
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
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import * as api from '@/admin/libs/http_api.js'
import { copyToClipboard } from '@/admin/libs/modal.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { hasRole } from '@/admin/libs/permission.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import * as chartLib from '@/shared/libs/echarts.js'
import { formatDateTime } from '@/shared/libs/lib.js'
import { formatBytes, formatThousands } from '@/shared/libs/number_format.js'
import RedisMemoryHistory from './redis_memory_history.vue'
import * as model from './redis_memory_model.js'

const appStore = useAppStore()
const { isMobile } = useMobile()
const isAdmin = computed(() => hasRole('admin'))
const { btn } = useTablePopper(computed(() => appStore.size))
const formatTTL = (ttl) => (ttl === -1 ? '无过期时间' : ttl === -2 ? '已过期' : `${formatThousands(ttl)} 秒`)

const panelQuickOptions = [
  { value: 'keys', label: '大 Key 明细' },
  { value: 'prefixes', label: '前缀分布' },
  { value: 'history', label: '历史趋势' },
]
const panel = ref('keys')
const onPanelChange = (value) => { panel.value = value }

const overview = shallowRef(null)
const overviewError = ref('')
const overviewLoading = ref(false)
let overviewSequence = 0
let disposed = false

const metricBytes = (field) => (overview.value?.[field] == null ? '-' : formatBytes(overview.value[field]))
const metrics = computed(() => [
  { label: '实例已用内存', value: metricBytes('usedMemory'), raw: overview.value?.usedMemory },
  { label: '进程驻留内存 (RSS)', value: metricBytes('rss'), raw: overview.value?.rss },
  { label: '内存峰值', value: metricBytes('peak'), raw: overview.value?.peak },
  { label: '内存上限', value: overview.value?.maxMemory === 0 ? '未限制' : metricBytes('maxMemory') },
  { label: '数据 / 管理开销', value: `${metricBytes('dataset')} / ${metricBytes('overhead')}` },
  { label: '碎片率 / 字节', value: `${overview.value?.fragmentationRatio ?? '-'} / ${metricBytes('fragmentationBytes')}` },
  { label: '当前数据库 Key 数', value: overview.value ? formatThousands(overview.value.totalKeys) : '-', raw: overview.value?.totalKeys },
  { label: '淘汰策略 / 待释放对象', value: `${model.evictionPolicyLabel(overview.value?.policy)} / ${overview.value?.lazyFreePending ?? '-'}` },
])

const refreshOverview = async () => {
  if (overviewLoading.value) return
  const sequence = ++overviewSequence
  overviewLoading.value = true
  const result = await api.getRedisMemoryOverviewApi()
  if (disposed || sequence !== overviewSequence) return
  overviewLoading.value = false
  if (result?.code === 200 && result.data) {
    overview.value = result.data
    overviewError.value = ''
  } else {
    overviewError.value = overview.value ? '刷新失败,当前显示上次读取值' : '读取失败,请刷新重试'
  }
}

let snapshot = model.createMemorySnapshot()
const version = ref(0)
const scannedCount = ref(0)
const scannedBytes = ref(0)
const skippedCount = ref(0)
const prefixInput = ref('')
const scanPrefix = ref('')
const scope = ref('')
const cursor = ref('0')
const status = ref('idle')
const failure = ref('')
const running = ref(false)
let scanSequence = 0
let scanController = null
let scanStartedAt = ''
let lastPublished = 0

const statusText = computed(() => ({
  idle: '尚未扫描',
  running: '扫描中',
  paused: '已停止',
  complete: '扫描完成',
  limit: '达到上限',
  error: '扫描失败',
})[status.value])

const statusDotType = computed(() => ({
  idle: 'info',
  running: 'primary',
  paused: 'warning',
  complete: 'success',
  limit: 'warning',
  error: 'danger',
})[status.value] ?? 'info')

const scanWarningMessage = computed(() => {
  if (!isAdmin.value) return '全库 Key 分析和管理仅限超级管理员。'
  if (status.value === 'error') return failure.value
  if (status.value === 'limit') return '达到单次 25 万个 Key 或 128 MiB 元数据预算，当前仅为部分结果，请选择具体前缀重新分析。'
  return ''
})

const canResume = computed(() => !running.value && ['paused', 'error'].includes(status.value) && prefixInput.value === scanPrefix.value)

const publish = () => {
  scannedCount.value = snapshot.entries.size
  scannedBytes.value = snapshot.totalBytes
  version.value++
  lastPublished = Date.now()
}

const scanLoop = async () => {
  const sequence = ++scanSequence
  running.value = true
  status.value = 'running'
  failure.value = ''
  scanController = new AbortController()
  const signal = scanController.signal
  while (sequence === scanSequence && !disposed) {
    const result = await api.scanRedisMemoryApi({ cursor: cursor.value, prefix: scanPrefix.value }, signal)
    if (sequence !== scanSequence || disposed) return
    if (result?.code !== 200 || !result.data) {
      failure.value = result?.msg ?? '扫描请求失败,可以继续扫描或重新开始。'
      status.value = 'error'
      break
    }
    skippedCount.value += result.data.skipped
    for (const entry of result.data.entries) {
      if (!model.putMemoryEntry(snapshot, entry)) {
        status.value = 'limit'
        break
      }
    }
    if (status.value === 'limit') break
    cursor.value = result.data.cursor
    if (cursor.value === '0') {
      status.value = 'complete'
      break
    }
    if (Date.now() - lastPublished >= 1000) publish()
    await new Promise((resolve) => setTimeout(resolve, 75))
  }
  if (sequence !== scanSequence || disposed) return
  running.value = false
  scanController = null
  publish()
}

const stopScan = () => {
  if (!running.value) return
  scanSequence++
  scanController?.abort()
  scanController = null
  running.value = false
  status.value = 'paused'
  publish()
}

const startScan = async () => {
  if (running.value || mutating.value || !isAdmin.value) return
  snapshot = model.createMemorySnapshot()
  scanPrefix.value = prefixInput.value
  scope.value = scanPrefix.value
  expandedPrefixes.value = new Set()
  childPages.value = new Map()
  cursor.value = '0'
  skippedCount.value = 0
  scanStartedAt = new Date().toISOString()
  detailSequence++
  detailLoading.value = false
  detail.value = null
  detailVisible.value = false
  resetPages()
  publish()
  await scanLoop()
}

const resumeScan = async () => {
  if (canResume.value && !mutating.value) await scanLoop()
}

const scanCurrentPrefix = async () => {
  prefixInput.value = scope.value
  await startScan()
}

const keyword = ref('')
const typeFilter = ref('')
const ttlFilter = ref('')
const scopeData = computed(() => {
  version.value
  return model.memoryScope(snapshot, scope.value, { keyword: keyword.value, type: typeFilter.value, ttl: ttlFilter.value })
})
const rootData = computed(() => {
  version.value
  return model.memoryScope(snapshot, scanPrefix.value, { keyword: keyword.value, type: typeFilter.value, ttl: ttlFilter.value })
})
const expandedPrefixes = shallowRef(new Set())
const childPages = shallowRef(new Map())
const keyTypes = computed(() => {
  version.value
  return [
    ...new Set([
      'string', 'hash', 'list', 'set', 'zset', 'stream',
      ...Array.from(snapshot.entries.values(), (entry) => entry.type),
    ]),
  ].sort()
})
const breadcrumbs = computed(() => model.memoryBreadcrumbs(scanPrefix.value, scope.value))
const groupPage = ref(1)
const keyPage = ref(1)
const groupPageSize = ref(pagePref.initPageSize('monitor:redis_memory:groups', 20))
const keyPageSize = ref(pagePref.initPageSize('monitor:redis_memory:keys', 50))
const treeData = computed(() => model.memoryTreeRows(rootData.value, scanPrefix.value, expandedPrefixes.value, childPages.value, groupPage.value, groupPageSize.value))
const keySort = ref({ prop: 'bytes', order: 'descending' })
const sortedKeys = computed(() => model.sortMemoryEntries(scopeData.value.entries, keySort.value))
const pagedKeys = computed(() => sortedKeys.value.slice((keyPage.value - 1) * keyPageSize.value, keyPage.value * keyPageSize.value))
const sortKeys = (sort) => {
  keySort.value = sort.order ? sort : { prop: 'bytes', order: 'descending' }
  keyPage.value = 1
}
const keyTable = ref(null)
const selected = shallowRef([])
const setSelection = (rows) => { selected.value = rows }
const resetSelection = () => {
  keyTable.value?.clearSelection()
  selected.value = []
}
watch([keyPage, keyPageSize], resetSelection, { flush: 'sync' })
const resetPages = () => {
  groupPage.value = 1
  keyPage.value = 1
  childPages.value = new Map()
  resetSelection()
}
const navigate = (prefix) => {
  scope.value = prefix
  const expanded = new Set(expandedPrefixes.value)
  for (const breadcrumb of model.memoryBreadcrumbs(scanPrefix.value, prefix)) expanded.add(breadcrumb.prefix)
  expandedPrefixes.value = expanded
  keyPage.value = 1
  resetSelection()
}
const toggleTree = (row) => {
  const expanded = new Set(expandedPrefixes.value)
  if (expanded.has(row.prefix)) expanded.delete(row.prefix)
  else expanded.add(row.prefix)
  expandedPrefixes.value = expanded
}
const changeChildPage = (row, delta) => {
  const pages = new Map(childPages.value)
  pages.set(row.prefix, Math.max(1, Math.min(row.pageCount, row.page + delta)))
  childPages.value = pages
}
const treeIndent = (row) => ({ paddingLeft: `${row.depth * 18}px` })
const treeRowClass = ({ row }) => (row.folder && row.prefix === scope.value ? 'current-row' : '')
const treePercentage = (row) => (row.parentBytes ? ((row.bytes / row.parentBytes) * 100).toFixed(1) : '0.0')
const openGroup = (group) => {
  if (group.folder) navigate(group.prefix)
  else if (group.entry) openDetail(group.entry)
}
const onKeyAction = (event, row) => {
  const element = event.target.closest('[data-act]')
  if (element?.dataset.act === 'detail') openDetail(row)
}

const chartElement = ref(null)
let chart = null
let resizeObserver = null
const renderChart = () => {
  if (!chartElement.value || disposed || panel.value !== 'prefixes') return
  if (!chart) {
    chart = chartLib.echarts.init(chartElement.value)
    chart.on('click', (event) => {
      if (event.data?.group) openGroup(event.data.group)
    })
  }
  const colors = chartLib.getChartColors()
  chart.setOption(
    {
      animation: false,
      textStyle: { fontFamily: getComputedStyle(chartElement.value).fontFamily },
      color: chartLib.getCategoricalColors(),
      title: {
        text: scopeData.value.groups.length ? '' : '暂无已扫描 Key',
        left: 'center',
        top: 'center',
        textStyle: { color: colors.textColor, fontSize: 14 },
      },
      tooltip: { renderMode: 'richText', formatter: (item) => `${item.name}\n${formatBytes(item.value)}` },
      series: [
        {
          type: 'treemap',
          animation: false,
          data: model.memoryTreemap(scopeData.value.groups),
          roam: false,
          nodeClick: false,
          breadcrumb: { show: false },
          left: 0,
          right: 0,
          top: 0,
          bottom: 0,
          label: { show: true, fontSize: 14, formatter: (item) => `${item.name}\n${formatBytes(item.value)}` },
          itemStyle: { borderColor: chartLib.chartDarkMode.value ? '#303133' : '#ffffff', borderWidth: 2, gapWidth: 2 },
        },
      ],
    },
    true,
  )
}
watch([scopeData, chartLib.chartDarkMode], () => nextTick(renderChart))
watch(panel, async (value) => {
  if (value === 'history') stopScan()
  await nextTick()
  if (value === 'prefixes') {
    renderChart()
    chart?.resize()
  }
})
watch(rootData, (view) => {
  groupPage.value = Math.min(groupPage.value, Math.max(1, Math.ceil(view.groups.length / groupPageSize.value)))
})
watch(scopeData, (view) => {
  keyPage.value = Math.min(keyPage.value, Math.max(1, Math.ceil(view.entries.length / keyPageSize.value)))
})

const detail = shallowRef(null)
const detailVisible = ref(false)
const detailLoading = ref(false)
const detailExists = ref(true)
let detailSequence = 0

const detailKvItems = computed(() => {
  const row = detail.value
  if (!row) return []
  return [
    { label: 'Key', value: row.key || '(空 Key)', valueClass: 'font-mono', span: 2 },
    { label: '状态', value: detailExists.value ? '存在' : '已删除或过期', dot: true, tagType: detailExists.value ? 'success' : 'danger' },
    { label: '内存', value: detailExists.value ? formatBytes(row.bytes ?? 0) : '-', valueClass: 'font-mono tabular-nums' },
    { label: '类型', value: model.keyTypeLabel(row.type) },
    { label: 'TTL', value: detailExists.value ? formatTTL(row.ttl ?? -2) : '-', valueClass: 'font-mono tabular-nums' },
    { label: '读取时间', value: formatDateTime(row.sampledAt), nowrap: true, valueClass: 'font-mono tabular-nums' },
    { label: '管理权限', value: row.mutable ? '可删除或设置 TTL' : '迁移锁，禁止修改' },
  ]
})

const openDetail = (entry) => {
  detailSequence++
  detail.value = entry
  detailExists.value = true
  detailLoading.value = false
  detailVisible.value = true
}
const onDetailVisibleChange = (visible) => {
  detailVisible.value = visible
  if (!visible) {
    detailSequence++
    detailLoading.value = false
  }
}
const copyDetail = () => {
  if (detail.value) copyToClipboard(detail.value.binary ? detail.value.id : detail.value.key, { silent: true })
}
const refreshDetail = async () => {
  if (!detail.value || detailLoading.value || mutating.value) return
  const sequence = ++detailSequence
  const id = detail.value.id
  detailLoading.value = true
  const result = await api.getRedisMemoryKeyApi(id)
  if (disposed || sequence !== detailSequence) return
  detailLoading.value = false
  if (result?.code !== 200) return
  detailExists.value = result.data !== null
  if (result.data) {
    detail.value = result.data
    model.putMemoryEntry(snapshot, result.data)
  } else model.removeMemoryEntry(snapshot, id)
  publish()
}

const mutating = ref(false)
const canMutate = computed(
  () =>
    isAdmin.value &&
    !running.value &&
    !mutating.value &&
    selected.value.length > 0 &&
    selected.value.length <= model.MUTATION_LIMIT &&
    selected.value.every((entry) => entry.mutable),
)
const selectable = (entry) => entry.mutable && !running.value && !mutating.value
const deleteSelected = async () => {
  if (!canMutate.value) return
  const ids = selected.value.map((entry) => entry.id)
  detailSequence++
  detailLoading.value = false
  mutating.value = true
  const result = await api.unlinkRedisMemoryKeysApi(ids)
  if (disposed) return
  mutating.value = false
  if (result?.code !== 200 || !result.data) {
    ElMessage.warning('操作未确认完成,可能部分执行,请重新分析相关前缀。')
    return
  }
  for (const id of result.data.ids) model.removeMemoryEntry(snapshot, id)
  if (detail.value && ids.includes(detail.value.id)) detailExists.value = false
  resetSelection()
  publish()
  ElMessage.success(`已删除 ${result.data.changed} 个 Key,内存将异步释放`)
  await refreshOverview()
}

const ttlVisible = ref(false)
const ttlTargets = shallowRef([])
const ttlSeconds = ref(3600)
const openTTL = () => {
  if (canMutate.value) {
    ttlTargets.value = selected.value.map((entry) => entry.id)
    ttlVisible.value = true
  }
}
const closeTTL = () => { ttlVisible.value = false }
const applyTTL = async () => {
  if (mutating.value || running.value) return
  const seconds = Number(ttlSeconds.value)
  if (!Number.isInteger(seconds) || (seconds !== -1 && (seconds < 1 || seconds > 2147483647))) {
    ElMessage.warning('请输入 1 到 2147483647 的整数秒数,或选择永久保留')
    return
  }
  detailSequence++
  detailLoading.value = false
  mutating.value = true
  const result = await api.expireRedisMemoryKeysApi(ttlTargets.value, seconds)
  if (disposed) return
  mutating.value = false
  if (result?.code !== 200 || !result.data) {
    ElMessage.warning('操作未确认完成,可能部分执行,请刷新相关 Key。')
    return
  }
  const refreshed = new Map(result.data.entries.map((entry) => [entry.id, entry]))
  for (const id of result.data.ids) {
    const entry = refreshed.get(id)
    if (entry) model.putMemoryEntry(snapshot, entry)
    else model.removeMemoryEntry(snapshot, id)
  }
  if (detail.value && result.data.ids.includes(detail.value.id)) {
    detailExists.value = refreshed.has(detail.value.id)
    if (detailExists.value) detail.value = refreshed.get(detail.value.id)
  }
  ttlVisible.value = false
  resetSelection()
  publish()
  ElMessage.success(`已更新 ${result.data.changed} 个 Key 的过期设置`)
}

const exportSnapshot = () => {
  const payload = {
    startedAt: scanStartedAt,
    exportedAt: new Date().toISOString(),
    status: status.value,
    prefix: scanPrefix.value,
    skipped: skippedCount.value,
    overview: overview.value,
    entries: [...snapshot.entries.values()],
  }
  const url = URL.createObjectURL(new Blob([JSON.stringify(payload)], { type: 'application/json' }))
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = `redis_memory_${Date.now()}.json`
  anchor.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

onMounted(async () => {
  resizeObserver = new ResizeObserver(() => chart?.resize())
  if (chartElement.value) resizeObserver.observe(chartElement.value)
  renderChart()
  await refreshOverview()
})
onActivated(() => { nextTick(() => chart?.resize()) })
onDeactivated(() => { stopScan() })
onBeforeUnmount(() => {
  stopScan()
  disposed = true
  overviewSequence++
  detailSequence++
  resizeObserver?.disconnect()
  chart?.dispose()
})
</script>
