<template>
  <div class="h-full min-h-0 flex flex-col gap-2">
    <TimeColumnProbe v-model="timeWidth" />

    <!-- 高频调账锁一键解锁条 -->
    <el-alert
      v-if="lockedAdmins.length > 0"
      type="error"
      show-icon
      :closable="false"
      title="管理员高频调账保护锁处于激活状态"
    >
      <template #default>
        <div class="flex flex-wrap items-center gap-2 mt-1">
          <div v-for="aid in lockedAdmins" :key="aid" class="inline-flex items-center gap-1.5 rounded border border-red-300 px-2 py-1">
            <span class="font-mono text-xs">管理员 #{{ aid }}</span>
            <el-popconfirm
              v-if="hasPermi('sec:risk:edit')"
              :title="`确认核验本人操作并解除管理员 #${aid} 的调账保护锁？`"
              width="300"
              @confirm="onUnlockAdmin(aid)"
            >
              <template #reference>
                <el-button type="danger" plain size="small" :loading="unlockingId === aid">一键解锁</el-button>
              </template>
            </el-popconfirm>
          </div>
        </div>
      </template>
    </el-alert>

    <!-- 顶部子视图切换 + 筛选 -->
    <div class="flex flex-wrap items-center gap-2 shrink-0">
      <el-radio-group v-model="subView" @change="onSwitchSubView">
        <el-radio-button value="incidents">反欺诈与风控工单</el-radio-button>
        <el-radio-button value="events">实时风险事件流 (ClickHouse)</el-radio-button>
      </el-radio-group>

      <template v-if="subView === 'incidents'">
        <el-select v-model="incQuery.status" clearable placeholder="全部状态" class="!field-w-36" @change="searchIncidents">
          <el-option label="待审放行 (hold_review)" value="hold_review" />
          <el-option label="待处理 (open)" value="open" />
          <el-option label="已放行 (approved)" value="approved" />
          <el-option label="已驳回 (rejected)" value="rejected" />
          <el-option label="已结案 (resolved)" value="resolved" />
        </el-select>
        <el-select v-model="incQuery.category" clearable placeholder="全部类别" class="!field-w-44" @change="searchIncidents">
          <el-option label="金丝雀 Key 泄露" value="canary_key" />
          <el-option label="伪造后台撞库" value="decoy_admin" />
          <el-option label="路径穿越探测" value="path_traversal" />
          <el-option label="扫描器高频触发" value="scanner_burst" />
          <el-option label="自动封禁熔断" value="circuit_breaker" />
        </el-select>
      </template>

      <template v-else>
        <el-select v-model="evQuery.hours" class="!field-w-32" @change="loadEvents">
          <el-option :value="1" label="近 1 小时" />
          <el-option :value="6" label="近 6 小时" />
          <el-option :value="24" label="近 24 小时" />
          <el-option :value="72" label="近 3 天" />
          <el-option :value="168" label="近 7 天" />
        </el-select>
        <el-select v-model="evQuery.category" clearable placeholder="事件类别" class="!field-w-36" @change="loadEvents">
          <el-option label="蜜罐 (honeypot)" value="honeypot" />
          <el-option label="封禁拦截 (ban_hit)" value="ban_hit" />
          <el-option label="规则触发 (policy)" value="policy" />
          <el-option label="反欺诈 (antifraud)" value="antifraud" />
        </el-select>
        <el-input v-model="evQuery.clientIp" clearable placeholder="按客户端 IP 筛选..." class="!field-w-44" @keyup.enter="loadEvents" @clear="loadEvents" />
      </template>

      <div class="ml-auto flex items-center gap-2">
        <el-button type="primary" icon="Search" :loading="loading" @click="reloadCurrent">查询</el-button>
        <el-button icon="Refresh" :loading="loading" @click="reloadCurrent">刷新</el-button>
      </div>
    </div>

    <!-- 工单分页 + 统计 -->
    <div v-if="subView === 'incidents'" class="flex flex-wrap items-center justify-between gap-2 py-1 shrink-0">
      <Pagination
        v-model:page="incQuery.pageNum"
        v-model:limit="incQuery.pageSize"
        :total="incTotal"
        storage-key="sec_risk:incidents"
        :auto-scroll="false"
        @pagination="loadIncidents"
      />
      <span class="text-xs text-t-secondary">
        共 <span class="font-mono font-semibold text-[var(--el-color-primary)]">{{ incTotal }}</span> 条工单
      </span>
    </div>

    <!-- 工单虚拟表格 -->
    <div v-if="subView === 'incidents'" :class="isMobile ? 'h-[80vh]' : 'flex-1 min-h-0'">
      <VirtualTable v-loading="loading" :data="incidents" row-key="id" border height="100%">
        <VirtualTableColumn label="级别" width="84">
          <template #default="{ row }">
            <el-tag :type="sevTag(row.severity)" effect="light">{{ sevLabel(row.severity) }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="状态" width="110">
          <template #default="{ row }">
            <el-tag :type="incStatusTag(row.status)" effect="light">{{ incStatusLabel(row.status) }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="标题" prop="title" min-width="210" show-overflow-tooltip />
        <VirtualTableColumn label="主体" min-width="150">
          <template #default="{ row }"><CopyText :value="row.subjectValue" nowrap /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="摘要" prop="summary" min-width="280" show-overflow-tooltip />
        <VirtualTableColumn label="次数" width="76">
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-[var(--el-color-primary)]">{{ row.occurrences ?? 1 }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="最近触发（北京时间）" :width="timeWidth">
          <template #default="{ row }">{{ formatDateTime(row.lastSeenAt) }}</template>
        </VirtualTableColumn>
        <VirtualTableColumn label="操作" width="210" align="left" class-name="table-action-cell" :fixed="isMobile ? false : 'right'">
          <template #default="{ row }">
            <div class="flex flex-wrap items-center gap-1">
              <template v-if="hasPermi('sec:risk:edit') && (row.status === 'hold_review' || row.status === 'open')">
                <el-button v-if="row.status === 'hold_review'" type="success" plain @click="onHandleIncident(row, 'approved')">放行</el-button>
                <el-button v-if="row.status === 'hold_review'" type="danger" plain @click="onHandleIncident(row, 'rejected')">驳回</el-button>
                <el-button v-else type="primary" plain @click="onHandleIncident(row, 'resolved')">结案</el-button>
              </template>
              <el-button plain @click="openEvidence(row)">证据</el-button>
            </div>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <!-- ClickHouse 事件流虚拟表格 -->
    <div v-else :class="isMobile ? 'h-[80vh]' : 'flex-1 min-h-0'">
      <VirtualTable v-loading="loading" :data="events" row-key="eventId" border height="100%">
        <VirtualTableColumn label="时间（北京时间）" :width="timeWidth">
          <template #default="{ row }">{{ formatDateTime(row.eventTime || row.event_time) }}</template>
        </VirtualTableColumn>
        <VirtualTableColumn label="类别 / 规则" min-width="170">
          <template #default="{ row }">
            <el-tag type="info" effect="plain" class="mr-1">{{ row.category }}</el-tag>
            <span class="font-mono text-xs">{{ row.ruleCode || row.rule_code }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="动作" width="110">
          <template #default="{ row }">
            <el-tag :type="actionTag(row.action)" effect="light">{{ row.action }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="客户端 IP" width="150">
          <template #default="{ row }"><CopyText :value="row.clientIp || row.client_ip" nowrap /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="方法 / 原始路径" min-width="240">
          <template #default="{ row }">
            <span class="font-mono text-xs text-t-muted mr-1">{{ row.method }}</span>
            <CopyText :value="row.rawPath || row.raw_path" nowrap />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="详情" min-width="220" show-overflow-tooltip>
          <template #default="{ row }">{{ row.detail || '-' }}</template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <TablePopperHost />

    <!-- 证据详情弹窗 -->
    <el-dialog v-model="evidenceVisible" title="风控工单证据快照" width="min(660px, 94vw)" append-to-body>
      <div class="max-h-[65vh] overflow-y-auto">
        <pre class="m-0 p-3 rounded bg-t-surface-alt font-mono text-xs whitespace-pre-wrap break-all">{{ evidenceText }}</pre>
      </div>
      <template #footer>
        <el-button @click="evidenceVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

import CopyText from '@/admin/components/copy_text/index.vue'
import Pagination from '@/admin/components/pagination/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { formatDateTime } from '@/admin/libs/index.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { hasPermi } from '@/admin/libs/permission.js'
import { handleSecIncidentApi, listSecEventsApi, listSecIncidentsApi, unlockSecAdminLedgerApi } from '../http_api.js'

defineProps({
  lockedAdmins: { type: Array, default: () => [] },
})
const emit = defineEmits(['changed'])
const { isMobile } = useMobile()
const timeWidth = ref(175)

const subView = ref('incidents')
const loading = ref(false)
const unlockingId = ref(null)

const incidents = ref([])
const incTotal = ref(0)
const incQuery = reactive({
  pageNum: 1,
  pageSize: pagePref.initPageSize('sec_risk:incidents', 50),
  status: '',
  category: '',
})

const events = ref([])
const evQuery = reactive({
  hours: 24,
  category: '',
  clientIp: '',
  pageSize: 200,
})

const evidenceVisible = ref(false)
const evidenceText = ref('')

const sevLabel = (s) => ({ critical: '严重', high: '高危', medium: '中危', low: '低危', info: '提示' }[s] || s)
const sevTag = (s) => ({ critical: 'danger', high: 'danger', medium: 'warning', low: 'info', info: 'info' }[s] || 'info')
const incStatusLabel = (s) => ({
  hold_review: '待审放行',
  open: '待处理',
  approved: '已放行',
  rejected: '已驳回',
  resolved: '已结案',
  ignored: '已忽略',
}[s] || s)
const incStatusTag = (s) => ({
  hold_review: 'warning',
  open: 'danger',
  approved: 'success',
  rejected: 'info',
  resolved: 'success',
}[s] || 'info')
const actionTag = (a) => (['block', 'ban', 'instant_ban', 'perm_ban'].includes(a) ? 'danger' : a === 'tarpit' ? 'warning' : 'info')

const loadIncidents = async () => {
  loading.value = true
  try {
    const res = await listSecIncidentsApi({
      pageNum: incQuery.pageNum,
      pageSize: incQuery.pageSize,
      status: incQuery.status || undefined,
      category: incQuery.category || undefined,
    })
    incidents.value = res?.data?.rows || []
    incTotal.value = Number(res?.data?.total || 0)
  } finally {
    loading.value = false
  }
}

const searchIncidents = () => {
  incQuery.pageNum = 1
  void loadIncidents()
}

const loadEvents = async () => {
  loading.value = true
  try {
    const res = await listSecEventsApi({
      hours: evQuery.hours,
      category: evQuery.category || undefined,
      clientIp: evQuery.clientIp.trim() || undefined,
      pageSize: evQuery.pageSize,
    })
    const rows = res?.data?.rows || []
    events.value = rows.map((r, i) => ({ ...r, eventId: r.eventId || r.event_id || `ev_${i}` }))
  } finally {
    loading.value = false
  }
}

const reloadCurrent = () => {
  if (subView.value === 'incidents') void loadIncidents()
  else void loadEvents()
}

const onSwitchSubView = () => {
  reloadCurrent()
}

const onHandleIncident = async (row, nextStatus) => {
  try {
    const { value } = await ElMessageBox.prompt(
      `请填写处置备注（目标状态：${incStatusLabel(nextStatus)}）：`,
      '处置风控工单',
      { confirmButtonText: '确认提交', cancelButtonText: '取消', inputValue: '' },
    )
    const res = await handleSecIncidentApi(row.id, { status: nextStatus, remark: value || '' })
    if (!res || res.code !== 200) return
    ElMessage.success(nextStatus === 'approved' && row.category === 'rebate_review' ? '返利已放行并完成余额补发' : '工单处置已记录')
    emit('changed')
    void loadIncidents()
  } catch {
    // 取消
  }
}

const onUnlockAdmin = async (adminId) => {
  unlockingId.value = adminId
  try {
    const res = await unlockSecAdminLedgerApi(adminId)
    if (!res || res.code !== 200) return
    ElMessage.success(`已解除管理员 #${adminId} 的调账保护锁`)
    emit('changed')
  } finally {
    unlockingId.value = null
  }
}

const openEvidence = (row) => {
  evidenceText.value = JSON.stringify(row.evidenceJson || row, null, 2)
  evidenceVisible.value = true
}

onMounted(() => {
  void loadIncidents()
})
</script>
