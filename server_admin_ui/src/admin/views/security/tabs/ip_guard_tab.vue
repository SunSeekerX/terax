<template>
  <div class="h-full min-h-0 flex flex-col gap-2">
    <TimeColumnProbe v-model="timeWidth" />

    <!-- 全链路 7 层 IP 透视卡 -->
    <section class="rounded-lg border border-[var(--t-border)] bg-t-surface p-3 space-y-2 shrink-0">
      <div class="flex flex-wrap items-center gap-2">
        <span class="font-medium text-t flex items-center gap-1.5">
          <span class="i-lucide-search-check text-[var(--el-color-primary)]" />
          全链路 7 层 IP 透视与一键解封
        </span>
        <el-input
          v-model="inspectIpInput"
          placeholder="输入 IPv4 / IPv6 地址，透视整站/CF/登录/发卡/中转所有封禁与风险分"
          clearable
          class="!field-w-80"
          @keyup.enter="runInspect"
        />
        <el-button type="primary" icon="Search" :loading="inspecting" @click="runInspect">透视排查</el-button>
        <el-button v-if="inspectResult" @click="inspectResult = null">收起结果</el-button>
        <div v-if="inspectResult" class="ml-auto flex flex-wrap items-center gap-2">
          <el-tag :type="inspectResult.whitelisted ? 'success' : 'info'" effect="light">
            {{ inspectResult.whitelisted ? '位于硬白名单' : '非白名单' }}
          </el-tag>
          <span class="text-xs text-t-secondary">
            网段: <span class="font-mono text-t">{{ inspectResult.subnet || '-' }}</span> · 风险分:
            <span class="font-mono font-semibold text-[var(--el-color-primary)]">{{ inspectResult.riskScore ?? 0 }}</span>
          </span>
          <el-button
            v-if="hasPermi('sec:risk:ban')"
            type="danger"
            plain
            :loading="unbanning"
            @click="openUnbanDialog('all')"
          >全链路一键解封</el-button>
        </div>
      </div>

      <div v-if="inspectResult" class="mt-2">
        <VirtualTable :data="inspectResult.sources || []" row-key="source" border :height="250">
          <VirtualTableColumn label="防线层" prop="label" min-width="220" />
          <VirtualTableColumn label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="row.blocked ? 'danger' : 'success'" effect="light">
                {{ row.blocked ? '已拦截/锁定' : '正常放行' }}
              </el-tag>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="计数/风险分" width="110">
            <template #default="{ row }">
              <span class="font-mono tabular-nums text-[var(--el-color-primary)]">{{ row.failureCount ?? 0 }}</span>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="过期时间（北京时间）" :width="timeWidth">
            <template #default="{ row }">
              {{ row.banUntil > 0 ? formatDateTime(row.banUntil) : row.blocked ? '永久' : '-' }}
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="详情" prop="detail" min-width="240" show-overflow-tooltip />
          <VirtualTableColumn label="操作" width="120" align="left" class-name="table-action-cell">
            <template #default="{ row }">
              <el-button
                v-if="row.canRelease && hasPermi('sec:risk:ban')"
                type="warning"
                plain
                @click="openUnbanDialog(row.source)"
              >解除此层</el-button>
              <span v-else class="text-xs text-t-muted">-</span>
            </template>
          </VirtualTableColumn>
        </VirtualTable>
      </div>
    </section>

    <!-- 搜索栏 -->
    <div class="flex flex-wrap items-center gap-2 shrink-0">
      <el-select v-model="query.listType" clearable placeholder="全部名单类型" class="!field-w-36" @change="search">
        <el-option label="封禁名单 (ban)" value="ban" />
        <el-option label="白名单 (whitelist)" value="whitelist" />
      </el-select>
      <el-select v-model="query.source" clearable placeholder="全部来源" class="!field-w-40" @change="search">
        <el-option label="手动添加" value="manual" />
        <el-option label="蜜罐捕获" value="honeypot" />
        <el-option label="金丝雀 Key" value="canary_key" />
        <el-option label="404 扫描" value="scan_404" />
        <el-option label="Webhook 探测" value="webhook_probe" />
        <el-option label="路径穿越" value="path_traversal" />
        <el-option label="扫描器 UA" value="scanner_ua" />
        <el-option label="网段联防" value="subnet_24" />
      </el-select>
      <el-select v-model="query.cfSyncStatus" clearable placeholder="CF 同步状态" class="!field-w-36" @change="search">
        <el-option label="已同步" value="synced" />
        <el-option label="待推送" value="pending_push" />
        <el-option label="待撤回" value="pending_remove" />
        <el-option label="失败" value="failed" />
        <el-option label="未推送" value="none" />
      </el-select>
      <el-input v-model="query.keyword" clearable placeholder="搜索 IP / CIDR / 原因..." class="!field-w-56" @keyup.enter="search" @clear="search" />
      <el-checkbox v-model="query.activeOnly" @change="search">仅看生效中</el-checkbox>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <el-button type="primary" icon="Search" :loading="loading" @click="search">查询</el-button>
        <el-button icon="Refresh" :loading="loading" @click="loadList">刷新</el-button>
        <el-button v-if="hasPermi('sec:risk:ban')" type="primary" plain icon="Plus" @click="openAddDialog">新增封禁 / 白名单</el-button>
      </div>
    </div>

    <!-- 分页 + 统计紧凑居表上方 -->
    <div class="flex flex-wrap items-center justify-between gap-2 py-1 shrink-0">
      <Pagination
        v-model:page="query.pageNum"
        v-model:limit="query.pageSize"
        :total="total"
        storage-key="sec_risk:ip_list"
        :auto-scroll="false"
        @pagination="loadList"
      />
      <div class="text-xs text-t-secondary">
        共 <span class="font-mono font-semibold text-[var(--el-color-primary)]">{{ total }}</span> 条记录
      </div>
    </div>

    <!-- 主虚拟表格 -->
    <div :class="isMobile ? 'h-[80vh]' : 'flex-1 min-h-0'">
      <VirtualTable v-loading="loading" :data="rows" row-key="id" border height="100%">
        <VirtualTableColumn label="类型" width="96">
          <template #default="{ row }">
            <el-tag :type="row.listType === 'whitelist' ? 'success' : 'danger'" effect="light">
              {{ row.listType === 'whitelist' ? '白名单' : '封禁' }}
            </el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="IP / CIDR" min-width="180">
          <template #default="{ row }">
            <CopyText :value="row.subjectValue" nowrap />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="来源" width="128">
          <template #default="{ row }">
            <el-tag type="info" effect="plain">{{ sourceLabel(row.source) }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="风险分" width="84">
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-[var(--el-color-primary)]">{{ row.score ?? 0 }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="原因" prop="reason" min-width="240" show-overflow-tooltip />
        <VirtualTableColumn label="CF 联防" width="110">
          <template #default="{ row }">
            <el-tag :type="cfStatusTag(row.cfSyncStatus)" effect="light">{{ cfStatusLabel(row.cfSyncStatus) }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="到期时间（北京时间）" :width="timeWidth">
          <template #default="{ row }">
            {{ row.expiresAt ? formatDateTime(row.expiresAt) : '永久' }}
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="更新时间（北京时间）" :width="timeWidth">
          <template #default="{ row }">
            {{ formatDateTime(row.updateTime) }}
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="操作" width="170" align="left" class-name="table-action-cell" :fixed="isMobile ? false : 'right'">
          <template #default="{ row }">
            <div class="flex flex-wrap items-center gap-1">
              <el-button type="primary" plain @click="inspectFromRow(row.subjectValue)">透视</el-button>
              <el-popconfirm
                v-if="hasPermi('sec:risk:ban')"
                :title="`确认移除 ${row.subjectValue}？（若已推送至 CF 将异步撤回）`"
                width="300"
                @confirm="onDeleteIp(row)"
              >
                <template #reference>
                  <el-button type="danger" plain>移除</el-button>
                </template>
              </el-popconfirm>
            </div>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <TablePopperHost />

    <!-- 新增封禁 / 白名单弹窗（固定外框 + 保存 / 保存并关闭） -->
    <el-dialog v-model="addVisible" title="新增 IP 封禁 / 不可封禁白名单" width="min(560px, 94vw)" append-to-body>
      <div class="max-h-[65vh] overflow-y-auto pr-1">
        <el-form label-width="110px" :disabled="saving">
          <el-form-item label="名单类型" required>
            <el-radio-group v-model="addForm.listType">
              <el-radio-button value="ban">封禁名单 (ban)</el-radio-button>
              <el-radio-button value="whitelist">白名单 (whitelist)</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="IP 或 CIDR" required>
            <el-input v-model="addForm.subjectValue" placeholder="例如: 1.2.3.4 或 1.2.3.0/24 或 2001:db8::/48" />
          </el-form-item>
          <el-form-item label="生效作用域">
            <el-select v-model="addForm.scope" class="!field-w-44">
              <el-option value="global" label="全站 (global)" />
              <el-option value="admin" label="管理后台 (admin)" />
              <el-option value="terax_api" label="硬件图谱接口 (terax_api)" />
              <el-option value="snapshot" label="离线快照同步 (snapshot)" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="addForm.listType === 'ban'" label="封禁时长">
            <el-select v-model="addForm.banSeconds" class="!field-w-44">
              <el-option :value="3600" label="1 小时" />
              <el-option :value="21600" label="6 小时" />
              <el-option :value="86400" label="24 小时" />
              <el-option :value="604800" label="7 天" />
              <el-option :value="2592000" label="30 天" />
              <el-option :value="0" label="永久封禁" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="addForm.listType === 'ban' && addForm.scope === 'global'" label="同步 Cloudflare">
            <el-switch v-model="addForm.pushCf" active-text="推送至 CF 边缘名单" inactive-text="仅本机拦截" />
          </el-form-item>
          <el-form-item label="封禁/加白原因">
            <el-input v-model="addForm.reason" type="textarea" :rows="3" maxlength="400" placeholder="填写具体原因便于审计追责" />
          </el-form-item>
        </el-form>
      </div>
      <template #footer>
        <DialogSaveFooter :saving="saving" :disabled="!addForm.subjectValue.trim()" @close="addVisible = false" @save="submitAddIp" />
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

import CopyText from '@/admin/components/copy_text/index.vue'
import DialogSaveFooter from '@/admin/components/dialog_save_footer.vue'
import Pagination from '@/admin/components/pagination/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { formatDateTime } from '@/admin/libs/index.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { hasPermi } from '@/admin/libs/permission.js'
import { deleteSecIpApi, inspectSecIpApi, listSecIpApi, saveSecIpApi, unbanSecIpGlobalApi } from '../http_api.js'

const emit = defineEmits(['changed'])
const { isMobile } = useMobile()
const timeWidth = ref(175)

const loading = ref(false)
const rows = ref([])
const total = ref(0)
const query = reactive({
  pageNum: 1,
  pageSize: pagePref.initPageSize('sec_risk:ip_list', 50),
  listType: '',
  source: '',
  cfSyncStatus: '',
  keyword: '',
  activeOnly: true,
})

const inspectIpInput = ref('')
const inspecting = ref(false)
const unbanning = ref(false)
const inspectResult = ref(null)

const addVisible = ref(false)
const saving = ref(false)
const addForm = reactive({
  listType: 'ban',
  subjectValue: '',
  scope: 'global',
  banSeconds: 86400,
  pushCf: true,
  reason: '',
})

const sourceLabel = (s) => ({
  manual: '手动添加',
  honeypot: '蜜罐捕获',
  canary_key: '金丝雀 Key',
  scan_404: '404 扫描',
  webhook_probe: '回调探测',
  path_traversal: '路径穿越',
  scanner_ua: '扫描器 UA',
  subnet_24: '网段联防',
}[s] || s || '-')

const cfStatusLabel = (s) => ({
  synced: '已同步',
  pending_push: '待推送',
  pending_remove: '待撤回',
  failed: '失败',
  none: '未推送',
}[s] || s || '未推送')

const cfStatusTag = (s) => ({
  synced: 'success',
  pending_push: 'warning',
  pending_remove: 'warning',
  failed: 'danger',
  none: 'info',
}[s] || 'info')

const loadList = async () => {
  loading.value = true
  try {
    const res = await listSecIpApi({
      pageNum: query.pageNum,
      pageSize: query.pageSize,
      listType: query.listType || undefined,
      source: query.source || undefined,
      cfSyncStatus: query.cfSyncStatus || undefined,
      keyword: query.keyword.trim() || undefined,
      activeOnly: query.activeOnly ? 'true' : undefined,
    })
    rows.value = res?.data?.rows || []
    total.value = Number(res?.data?.total || 0)
  } finally {
    loading.value = false
  }
}

const search = () => {
  query.pageNum = 1
  void loadList()
}

const runInspect = async () => {
  const ip = inspectIpInput.value.trim()
  if (!ip) {
    ElMessage.warning('请先输入 IP 地址')
    return
  }
  inspecting.value = true
  try {
    const res = await inspectSecIpApi(ip)
    if (!res || res.code !== 200) return
    inspectResult.value = res.data || null
  } finally {
    inspecting.value = false
  }
}

const inspectFromRow = (subject) => {
  inspectIpInput.value = String(subject || '').split('/')[0]
  void runInspect()
}

const openUnbanDialog = async (source) => {
  if (!inspectResult.value?.ip) return
  try {
    const { value } = await ElMessageBox.prompt(
      `请填写解封 ${inspectResult.value.ip}（范围: ${source === 'all' ? '全链路 7 层' : source}）的核验原因（将写入不可篡改安全审计）：`,
      '确认解封 IP',
      { confirmButtonText: '确认解封', cancelButtonText: '取消', inputPattern: /\S+/, inputErrorMessage: '解封原因不能为空' },
    )
    unbanning.value = true
    const res = await unbanSecIpGlobalApi({ ip: inspectResult.value.ip, source, reason: value })
    if (!res || res.code !== 200) return
    inspectResult.value = res.data || inspectResult.value
    ElMessage.success('解封操作已执行')
    emit('changed')
    void loadList()
  } catch {
    // 取消操作
  } finally {
    unbanning.value = false
  }
}

const openAddDialog = () => {
  addForm.listType = 'ban'
  addForm.subjectValue = ''
  addForm.scope = 'global'
  addForm.banSeconds = 86400
  addForm.pushCf = true
  addForm.reason = ''
  addVisible.value = true
}

const submitAddIp = async (closeAfter) => {
  saving.value = true
  try {
    const res = await saveSecIpApi({
      listType: addForm.listType,
      subjectValue: addForm.subjectValue.trim(),
      scope: addForm.scope || 'global',
      banSeconds: addForm.listType === 'ban' ? addForm.banSeconds : 0,
      pushCf: addForm.listType === 'ban' && addForm.scope === 'global' ? addForm.pushCf : false,
      reason: addForm.reason.trim(),
    })
    if (!res || res.code !== 200) return
    ElMessage.success('名单保存成功')
    emit('changed')
    void loadList()
    if (closeAfter) {
      addVisible.value = false
    } else {
      addForm.subjectValue = ''
    }
  } finally {
    saving.value = false
  }
}

const onDeleteIp = async (row) => {
  const res = await deleteSecIpApi(row.id)
  if (!res || res.code !== 200) return
  ElMessage.success('已移除')
  emit('changed')
  void loadList()
}

onMounted(() => {
  void loadList()
})
</script>
