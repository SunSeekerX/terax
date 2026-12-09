<template>
  <div
    class="app-container relative md:h-full md:min-h-0 flex flex-col gap-2"
    :style="isMobile ? undefined : { height: 'calc(100dvh - var(--admin-header-height))' }"
  >
    <TimeColumnProbe v-model="timeColumnWidth" />

    <AdminFilterBar :disabled="loading" @submit="handleQuery">
      <el-input
        v-model="queryParams.userName"
        placeholder="用户名称"
        aria-label="用户名称"
        clearable
        class="!w-[180px] max-w-full"
        @clear="handleQuery"
      />
      <el-input
        v-model="queryParams.ipaddr"
        placeholder="登录地址 / IP"
        aria-label="登录地址"
        clearable
        class="!w-[180px] max-w-full"
        @clear="handleQuery"
      />

      <template #actions>
        <el-button type="primary" icon="Search" native-type="submit" :loading="loading">搜索</el-button>
        <el-button icon="Refresh" :disabled="loading" @click="resetQuery">重置</el-button>
        <el-button :loading="loading" @click="() => getList(true)">刷新</el-button>
      </template>
    </AdminFilterBar>

    <pagination
      v-show="total > 0"
      class="shrink-0"
      :total="total"
      v-model:page="pageNum"
      v-model:limit="pageSize"
      storage-key="system:online"
      :auto-scroll="false"
    />

    <div class="md:flex-1 md:min-h-0">
      <VirtualTable
        v-loading="loading"
        :data="sortedOnlineList.slice((pageNum - 1) * pageSize, pageNum * pageSize)"
        row-key="tokenId"
        :height="isMobile ? '80dvh' : '100%'"
        @sort-change="onSortChange"
      >
        <VirtualTableColumn label="序号" width="52" type="index" align="center">
          <template #default="scope">
            <span class="tabular-nums">{{ (pageNum - 1) * pageSize + scope.$index + 1 }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="135" label="会话 / 指纹" prop="tokenHash">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
              <CopyText :value="row.sessionId || row.tokenId" class="font-mono" nowrap />
              <CopyText :value="row.tokenHash" placeholder="未记录指纹" class="font-mono text-[var(--el-text-color-secondary)]" nowrap />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="125" label="登录名称 / 部门" prop="userName" sortable="custom">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
              <CopyText
                :value="row.userName"
                :placeholder="`历史用户 #${row.userId}`"
                class="font-medium text-[var(--el-text-color-primary)]"
                nowrap
              />
              <CopyText :value="row.deptName" placeholder="未分配部门" class="text-[var(--el-text-color-secondary)]" nowrap />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn width="124" label="凭据 / 记录" prop="credentialState" sortable="custom">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-1 py-0.5">
              <AdminStatusDot :type="credentialType(row.credentialState)" :label="credentialLabel(row.credentialState)" />
              <span :class="row.recordState === 'missing' ? 'text-[var(--el-color-warning)]' : 'text-[var(--el-text-color-secondary)]'" class="whitespace-nowrap">
                {{ row.recordState === 'missing' ? '缺少登录记录' : '有登录记录' }}
              </span>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="130" label="登录地址 / 地点" prop="ipaddr" sortable="custom">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
              <CopyText :value="row.ipaddr" class="font-mono tabular-nums" nowrap />
              <CopyText :value="row.loginLocation" placeholder="未知地点" class="text-[var(--el-text-color-secondary)]" nowrap />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="140" label="浏览器 / 操作系统" prop="userAgent">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
              <CopyText :value="[row.browser, row.os].filter(Boolean).join(' / ')" placeholder="未知设备" nowrap />
              <CopyText
                :value="row.userAgent"
                :copy-value="row.userAgent ?? ''"
                :title="row.userAgent || ''"
                placeholder="未记录 UA"
                class="text-[var(--el-text-color-secondary)]"
                nowrap
              />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="登录 / 过期时间" prop="loginTime" sortable="custom" :width="timeColumnWidth + 36" class-name="audit-date-time">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 py-0.5">
              <div class="flex items-center gap-1.5 w-max max-w-full whitespace-nowrap">
                <span class="w-8 shrink-0 text-[var(--el-text-color-secondary)]">登录</span>
                <CopyText :value="row.loginTime ? libs.formatDateTime(row.loginTime) : ''" placeholder="未记录" class="font-mono tabular-nums" nowrap />
              </div>
              <div class="flex items-center gap-1.5 w-max max-w-full whitespace-nowrap">
                <span class="w-8 shrink-0 text-[var(--el-text-color-secondary)]">过期</span>
                <CopyText :value="row.expireTime ? libs.formatDateTime(row.expireTime) : ''" placeholder="-" class="font-mono tabular-nums" nowrap />
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn semantic="duration" label="剩余有效期" align="center" prop="expireSec" sortable="custom" width="112">
          <template #default="{ row }">
            <AdminStatusDot :type="remainType(row.expireSec)" :label="formatRemain(row.expireSec)" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn
          width="92"
          label="操作"
          align="left"
          class-name="small-padding fixed-width table-action-cell"
          :fixed="isMobile ? false : 'right'"
        >
          <template #default="scope">
            <!-- DEC_20260808_125453 操作列纯 HTML button + 整格委托 机制见 admin/libs/table_popper.js -->
            <div class="table-action-row" @click="onActionClick($event, scope.row)">
              <button
                v-if="libs.hasPermi('monitor:online:forceLogout')"
                type="button"
                :class="btn({ plain: true, type: 'danger' })"
                data-act="forceLogout"
              >
                <el-icon><Delete /></el-icon>
                <span>强退</span>
              </button>
            </div>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <!-- 整表共用的 1 个 tooltip + 1 个 popconfirm.必须在 v-for 之外只挂一份 -->
    <TablePopperHost />
  </div>
</template>

<script setup name="Online">
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import * as libs from '@/admin/libs/index.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'

const appStore = useAppStore()
const { isMobile } = useMobile()
const timeColumnWidth = ref(220)

// DEC_20260808_125453 纯 HTML 按钮的 class + 整格事件委托 机制见 admin/libs/table_popper.js
// btn 尺寸档位从 appStore.size 派生(与 main.js 的 app.use(ElementPlus, computed(...)) 同源),不写死
const { btn, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const actionHandlers = {
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  forceLogout: (row, el) =>
    openConfirm(el, `是否确认强退名称为"${row.userName}"的用户?`, () => handleForceLogout(row), { width: 300 }),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl) return
  if (actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

const onlineList = ref([])
const sortState = ref({ prop: 'loginTime', order: 'descending' })
const sortedOnlineList = computed(() => [...onlineList.value].sort((a, b) => {
  const { prop, order } = sortState.value
  const left = a[prop] ?? ''
  const right = b[prop] ?? ''
  const comparison = typeof left === 'number' && typeof right === 'number' ? left - right : String(left).localeCompare(String(right))
  return (order === 'ascending' ? comparison : -comparison) || String(a.tokenId).localeCompare(String(b.tokenId))
}))
const onSortChange = ({ prop, order }) => {
  sortState.value = order ? { prop, order } : { prop: 'loginTime', order: 'descending' }
  pageNum.value = 1
}

const loading = ref(true)
const total = ref(0)
const pageNum = ref(1)
const pageSize = ref(pagePref.initPageSize('system:online', 100))

const queryParams = ref({
  ipaddr: undefined,
  userName: undefined,
})

const credentialLabel = (state) => ({ valid: '凭据有效', invalid: '凭据失效' })[state] || '凭据未核验'
const credentialType = (state) => ({ valid: 'success', invalid: 'danger' })[state] || 'info'

// 会话剩余有效期:-1=后端未设过期(理论不出现,写入侧恒带 TTL), 0=即将失效
const formatRemain = (sec) => {
  if (sec === undefined || sec === null || sec < 0) return '未记录'
  if (sec === 0) return '已到期'
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  if (d > 0) return `${d}天${h}小时`
  if (h > 0) return `${h}小时${m}分`
  return `${m}分`
}

const remainType = (sec) => {
  if (sec === undefined || sec === null || sec < 0) return 'info'
  if (sec <= 600) return 'danger'
  if (sec <= 3600) return 'warning'
  return 'success'
}

// showLoading 默认 false:变更后刷新静默,不闪整表遮罩;只有导航类(搜索/重置/挂载)显式传 true
const getList = (showLoading = false) => {
  if (showLoading) loading.value = true
  libs.listOnline(queryParams.value).then((response) => {
    loading.value = false
    if (!response) return
    // 整表替换前清共用弹层的行内锚点(见 admin/libs/table_popper.js)
    resetTooltip()
    resetConfirm()
    onlineList.value = response.data?.rows ?? []
    total.value = response.data?.total || 0
  })
}

const handleQuery = () => {
  pageNum.value = 1
  getList(true)
}

const resetQuery = () => {
  queryParams.value.ipaddr = undefined
  queryParams.value.userName = undefined
  handleQuery()
}

const handleForceLogout = async (row) => {
  const res = await libs.forceLogout(row.tokenId)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
}

onBeforeUnmount(() => {
  resetTooltip()
  resetConfirm()
})

getList(true)
</script>
