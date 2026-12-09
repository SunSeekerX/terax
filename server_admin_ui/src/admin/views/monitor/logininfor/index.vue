<template>
  <div
    class="app-container relative flex flex-col gap-2 min-h-0"
    :class="isMobile ? 'h-auto' : 'md:h-full md:min-h-0'"
    :style="!isMobile ? { height: 'calc(100dvh - var(--admin-header-height))' } : undefined"
  >
    <TimeColumnProbe v-model="timeWidth" />

    <AdminFilterBar
      :quick-options="statusQuickOptions"
      :quick-value="queryParams.status ?? ''"
      quick-label="状态"
      @quick-change="onStatusQuickChange"
      @submit="handleQuery"
    >
      <el-input
        v-model="queryParams.userName"
        placeholder="用户名称"
        aria-label="用户名称"
        clearable
        class="!field-w-36"
        @clear="handleQuery"
      />
      <el-input
        v-model="queryParams.ipaddr"
        placeholder="登录地址 / IP"
        aria-label="登录地址"
        clearable
        class="!field-w-36"
        @clear="handleQuery"
      />
      <el-date-picker
        v-model="dateRange"
        value-format="YYYY-MM-DD HH:mm:ss"
        type="daterange"
        range-separator="-"
        start-placeholder="开始日期"
        end-placeholder="结束日期"
        aria-label="登录时间"
        class="!grow-0 max-w-full"
        :default-time="[new Date(2000, 1, 1, 0, 0, 0), new Date(2000, 1, 1, 23, 59, 59)]"
        @change="handleQuery"
      />

      <template #actions>
        <el-button type="primary" icon="Search" native-type="submit" :loading="loading">搜索</el-button>
        <el-button @click="resetQuery">重置</el-button>
        <el-button icon="Refresh" :loading="loading" @click="getList(true)">刷新</el-button>
        <span
          v-if="libs.hasPermi('monitor:logininfor:export') || libs.hasPermi('monitor:logininfor:remove')"
          class="h-4 w-px bg-[var(--el-border-color)] mx-0.5"
          aria-hidden="true"
        />
        <el-button
          v-if="libs.hasPermi('monitor:logininfor:export')"
          type="warning"
          plain
          icon="Upload"
          @click="handleExport"
        >导出</el-button>
        <el-popconfirm
          v-if="libs.hasPermi('monitor:logininfor:remove')"
          title="是否确认清空所有登录日志数据项?"
          width="280"
          @confirm="handleClean"
        >
          <template #reference>
            <el-button type="danger" plain icon="Delete">清空</el-button>
          </template>
        </el-popconfirm>
      </template>
    </AdminFilterBar>

    <div
      v-if="libs.hasPermi('monitor:logininfor:remove') || libs.hasPermi('monitor:logininfor:unlock')"
      class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0"
    >
      <span class="text-t-secondary tabular-nums">已选 {{ ids.length }} 条</span>
      <el-popconfirm
        v-if="libs.hasPermi('monitor:logininfor:unlock')"
        :title="`是否确认解锁用户&quot;${selectName}&quot;数据项?`"
        width="280"
        @confirm="handleUnlock"
      >
        <template #reference>
          <el-button type="primary" plain icon="Unlock" :disabled="single || loading">解锁</el-button>
        </template>
      </el-popconfirm>
      <el-popconfirm
        v-if="libs.hasPermi('monitor:logininfor:remove')"
        :title="`是否确认删除访问编号为&quot;${ids}&quot;的数据项?`"
        width="300"
        @confirm="handleDelete"
      >
        <template #reference>
          <el-button type="danger" plain icon="Delete" :disabled="multiple || loading">删除选中</el-button>
        </template>
      </el-popconfirm>
    </div>

    <Pagination
      v-show="total > 0"
      class="shrink-0"
      :total="total"
      v-model:page="page"
      v-model:limit="pageSize"
      :auto-scroll="false"
      storage-key="monitor:logininfor"
      @pagination="() => getList(true)"
    />

    <div class="md:flex-1 md:min-h-0 min-w-0">
      <VirtualTable
        ref="logininforRef"
        v-loading="loading"
        :data="logininforList"
        :height="isMobile ? '80dvh' : '100%'"
        row-key="infoId"
        :default-sort="defaultSort"
        class="monitor-table"
        @selection-change="handleSelectionChange"
        @sort-change="handleSortChange"
      >
        <VirtualTableColumn type="selection" width="48" align="center" />
        <VirtualTableColumn
          min-width="140"
          label="用户 / 编号"
          prop="userName"
          sortable="custom"
          :sort-orders="['descending', 'ascending', null]"
        >
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
              <CopyText :value="row.userName" class="font-medium text-[var(--el-text-color-primary)]" nowrap />
              <CopyText :value="row.infoId" class="font-mono tabular-nums text-[var(--el-text-color-secondary)]" nowrap />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="155" label="登录 IP / 地点" prop="ipaddr">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
              <CopyText :value="row.ipaddr" class="font-mono" nowrap />
              <CopyText :value="row.loginLocation" placeholder="未知地点" class="text-[var(--el-text-color-secondary)]" nowrap />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="200" label="设备 / 原始 UA" prop="userAgent">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
              <span class="text-t-secondary whitespace-nowrap">{{ row.os || '-' }} / {{ row.browser || '-' }}</span>
              <CopyText
                :value="row.userAgent"
                :copy-value="row.userAgent ?? ''"
                :title="row.userAgent || ''"
                placeholder="未记录"
                class="font-mono max-w-full"
                nowrap
              />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn width="126" label="状态 / 风险" prop="status">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-1 py-0.5">
              <AdminStatusDot :type="isStatusSuccess(row.status) ? 'success' : 'danger'" :label="statusLabel(row.status)" />
              <div class="flex items-center gap-1 text-t-secondary">
                <span>风险</span>
                <!-- :persistent="false" 必补:popover 默认 true,不关则弹层内容为当页每行提前建好 -->
                <el-popover v-if="row.riskDetail" placement="top" :width="220" trigger="hover" :persistent="false">
                  <template #reference>
                    <span :class="riskScoreClass(row.riskScore)" class="cursor-pointer font-medium tabular-nums underline decoration-dotted">{{ row.riskScore }}</span>
                  </template>
                  <div class="text-sm">
                    <div v-for="(v, k) in parseRiskDetail(row.riskDetail)" :key="k" class="flex justify-between py-0.5">
                      <span>{{ riskLabelMap[k] || k }}</span>
                      <span class="font-medium tabular-nums">+{{ v }}</span>
                    </div>
                  </div>
                </el-popover>
                <span v-else :class="riskScoreClass(row.riskScore)" class="tabular-nums">{{ row.riskScore ?? 0 }}</span>
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="150" label="描述" prop="msg">
          <template #default="{ row }">
            <CopyText :value="row.msg" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn
          label="访问时间"
          align="center"
          prop="loginTime"
          sortable="custom"
          :sort-orders="['descending', 'ascending', null]"
          :width="timeWidth"
          class-name="table-single-line"
        >
          <template #default="{ row }">
            <CopyText :value="libs.formatDateTime(row.loginTime)" class="font-mono tabular-nums" nowrap />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn
          label="操作"
          width="88"
          align="left"
          class-name="table-action-cell"
          :fixed="isMobile ? false : 'right'"
        >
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
      title="登录记录详情"
      :subtitle="selected ? `#${selected.infoId} · ${selected.userName || '未知用户'} · ${libs.formatDateTime(selected.loginTime)}` : ''"
      :mono-subtitle="false"
      size="760px"
      :items="logininforList"
      :current-item="selected"
      row-key="infoId"
      @update:model-value="onDrawerVisibleChange"
      @navigate="onDrawerNavigate"
    >
      <template v-if="selected" #badge>
        <AdminStatusDot :type="isStatusSuccess(selected.status) ? 'success' : 'danger'" :label="statusLabel(selected.status)" />
      </template>

      <template v-if="selected">
        <AdminKvGrid title="登录信息" :items="detailItems" />
        <AdminCodeViewer title="原始 UA（客户端自报）" :value="selected.userAgent" placeholder="未记录" max-height="180px" />
        <AdminCodeViewer v-if="selected.riskDetail" title="风险评分明细" :value="selected.riskDetail" default-tree max-height="240px" />
      </template>

      <template #footer-left>
        <el-button v-if="selected" plain icon="CopyDocument" @click="copyDetail">复制完整 JSON</el-button>
      </template>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </AdminDetailDrawer>

    <TablePopperHost />
  </div>
</template>

<script setup name="Logininfor">
import { computed, ref } from 'vue'

import AdminCodeViewer from '@/admin/components/admin_code_viewer.vue'
import AdminDetailDrawer from '@/admin/components/admin_detail_drawer.vue'
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminKvGrid from '@/admin/components/admin_kv_grid.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import Pagination from '@/admin/components/pagination/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { useDict } from '@/admin/libs/dict.js'
import * as libs from '@/admin/libs/index.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { download } from '@/admin/libs/request.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import { useListQuery } from '@/shared/libs/use_list_query.js'

const appStore = useAppStore()
const { isMobile } = useMobile()
const { sys_common_status } = useDict('sys_common_status')
const { btn, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const logininforRef = ref(null)
const timeWidth = ref(230)
const dateRange = ref([])
const detailVisible = ref(false)
const selected = ref(null)
const ids = ref([])
const single = ref(true)
const multiple = ref(true)
const selectName = ref('')
const defaultSort = ref({ prop: 'loginTime', order: 'descending' })

const { loading, rows: logininforList, total, page, pageSize, query: queryParams, load } = useListQuery({
  api: (params) => libs.listLogininfor(libs.addDateRange(params, dateRange.value)),
  defaultQuery: () => ({ ipaddr: undefined, userName: undefined, status: undefined, orderByColumn: undefined, isAsc: undefined }),
  pageSize: 100,
  storageKey: 'monitor:logininfor',
  pagePref,
  onLoaded: () => {
    resetTooltip()
    resetConfirm()
  },
})

const getList = (showLoading = false) => load(undefined, { silent: !showLoading })
const isStatusSuccess = (value) => String(value) === '0'
const statusLabel = (value) => {
  const label = libs.selectDictLabel(sys_common_status.value, value)
  if (label && label !== String(value)) return label
  return isStatusSuccess(value) ? '成功' : '失败'
}

const statusQuickOptions = computed(() => [
  { label: '全部状态', value: '' },
  ...(sys_common_status.value || []).map((dict) => ({
    label: dict.label,
    value: dict.value,
    dot: String(dict.value) === '0' ? 'success' : String(dict.value) === '1' ? 'danger' : 'info',
  })),
])

const riskLabelMap = { newIp: '新IP', oddHour: '异常时间', consecutiveFails: '连续失败' }

const riskScoreClass = (score) => {
  if (!score) return 'text-t-muted'
  if (score <= 30) return 'text-green-500'
  if (score <= 60) return 'text-orange-500'
  return 'text-red-500'
}

const parseRiskDetail = (detail) => {
  if (!detail) return {}
  try {
    return JSON.parse(detail)
  } catch {
    return {}
  }
}

const authMethodLabel = (value) => ({ password: '账号密码', oidc: 'OIDC 单点登录' })[value] ?? (value || '未记录')

const detailItems = computed(() => {
  const row = selected.value
  if (!row) return []
  return [
    { label: '记录编号', value: row.infoId, valueClass: 'font-mono tabular-nums' },
    { label: '登录状态', value: statusLabel(row.status), dot: true, tagType: isStatusSuccess(row.status) ? 'success' : 'danger' },
    { label: '登录名称（当时记录）', value: row.userName, placeholder: '未记录' },
    { label: '认证用户编号', value: row.userId > 0 ? row.userId : '未记录或未认证', valueClass: 'font-mono tabular-nums' },
    { label: '登录 IP', value: row.ipaddr, valueClass: 'font-mono', placeholder: '未记录' },
    { label: '登录地点', value: row.loginLocation, placeholder: '未记录' },
    { label: '设备 / 浏览器', value: `${row.os || '-'} / ${row.browser || '-'}` },
    { label: '风险分', value: String(row.riskScore ?? 0), valueClass: ['font-mono tabular-nums', riskScoreClass(row.riskScore)] },
    { label: '认证方式', value: authMethodLabel(row.authMethod) },
    { label: '访问时间（北京时间）', value: libs.formatDateTime(row.loginTime), nowrap: true, valueClass: 'font-mono tabular-nums' },
    { label: '登录会话编号', value: row.sessionId, valueClass: 'font-mono', placeholder: '未记录', span: 2 },
    { label: '结果说明', value: row.msg, placeholder: '未记录', span: 2 },
  ]
})

const showDetail = (row) => {
  selected.value = row
  detailVisible.value = true
}

const onDrawerVisibleChange = (visible) => {
  detailVisible.value = visible
  if (!visible) selected.value = null
}

const onDrawerNavigate = (row) => {
  selected.value = row
}

const copyDetail = () => libs.copyToClipboard(JSON.stringify(selected.value, null, 2), { silent: true })

const actionHandlers = {
  detail: (row) => showDetail(row),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl || actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

const handleQuery = () => {
  page.value = 1
  getList(true)
}

const onStatusQuickChange = (value) => {
  queryParams.value.status = value === '' ? undefined : value
  handleQuery()
}

const resetQuery = () => {
  dateRange.value = []
  queryParams.value.ipaddr = undefined
  queryParams.value.userName = undefined
  queryParams.value.status = undefined
  page.value = 1
  if (logininforRef.value) logininforRef.value.sort(defaultSort.value.prop, defaultSort.value.order)
  else getList(true)
}

const handleSelectionChange = (selection) => {
  ids.value = selection.map((item) => item.infoId)
  multiple.value = !selection.length
  single.value = selection.length !== 1
  selectName.value = selection.map((item) => item.userName)
}

const handleSortChange = ({ prop, order }) => {
  page.value = 1
  queryParams.value.orderByColumn = order ? prop : defaultSort.value.prop
  queryParams.value.isAsc = order ?? defaultSort.value.order
  getList(true)
}

const handleDelete = async () => {
  const res = await libs.delLogininfor(ids.value)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
}

const handleClean = async () => {
  const res = await libs.cleanLogininfor()
  if (!res) return
  getList()
  libs.msgSuccess('清空成功')
}

const handleUnlock = async () => {
  const username = selectName.value
  const res = await libs.unlockLogininfor(username)
  if (!res) return
  libs.msgSuccess('用户' + username + '解锁成功')
}

const handleExport = () => {
  download(
    'monitor/logininfor/export',
    libs.addDateRange({ ...queryParams.value }, dateRange.value),
    `config_${new Date().getTime()}.xlsx`,
  )
}

getList(true)
</script>
