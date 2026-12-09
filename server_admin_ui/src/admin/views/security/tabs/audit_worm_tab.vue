<template>
  <div class="h-full min-h-0 flex flex-col gap-2">
    <TimeColumnProbe v-model="timeWidth" />

    <!-- 顶部切换与完整性校验条 -->
    <div class="flex flex-wrap items-center gap-2 shrink-0">
      <el-radio-group v-model="subView" @change="reloadCurrent">
        <el-radio-button value="audit">全 8 域不可篡改安全审计</el-radio-button>
        <el-radio-button value="checkpoints">RustFS 异地 WORM 归档检查点</el-radio-button>
        <el-radio-button value="rustfs_cfg">RustFS WORM 接入配置</el-radio-button>
      </el-radio-group>

      <template v-if="subView === 'audit'">
        <el-select v-model="auditQuery.hours" class="!field-w-32" @change="searchAudit">
          <el-option :value="24" label="近 24 小时" />
          <el-option :value="72" label="近 3 天" />
          <el-option :value="168" label="近 7 天" />
          <el-option :value="720" label="近 30 天" />
        </el-select>
        <el-select v-model="auditQuery.domain" clearable placeholder="全部安全域" class="!field-w-44" @change="searchAudit">
          <el-option label="硬件目录管理 (catalog_admin)" value="catalog_admin" />
          <el-option label="敏感只读查询 (sensitive_read)" value="sensitive_read" />
          <el-option label="风控动作 (risk_action)" value="risk_action" />
          <el-option label="权限/系统配置 (rbac_config)" value="rbac_config" />
          <el-option label="认证会话 (auth_session)" value="auth_session" />
          <el-option label="审计自校验 (audit_integrity)" value="audit_integrity" />
        </el-select>
        <el-select v-model="auditQuery.severity" clearable placeholder="全部级别" class="!field-w-28" @change="searchAudit">
          <el-option label="严重" value="critical" />
          <el-option label="高危" value="high" />
          <el-option label="中危" value="medium" />
          <el-option label="提示" value="info" />
        </el-select>
      </template>

      <div class="ml-auto flex flex-wrap items-center gap-2">
        <el-button
          v-if="hasPermi('sec:risk:audit')"
          type="primary"
          plain
          icon="CircleCheck"
          :loading="verifying"
          @click="onVerifyChain"
        >校验哈希链完整性</el-button>
        <el-button
          v-if="hasPermi('sec:risk:audit')"
          type="success"
          plain
          icon="Upload"
          :loading="archiving"
          @click="onArchiveNow"
        >立即归档至 RustFS</el-button>
        <el-button icon="Refresh" :loading="loading" @click="reloadCurrent">刷新</el-button>
      </div>
    </div>

    <!-- 哈希链核验结果横幅 -->
    <el-alert
      v-if="verifyResult"
      :type="verifyResult.valid ? 'success' : 'error'"
      show-icon
      closable
      :title="verifyResult.valid
        ? `哈希链完整性验证通过：已核验 ${verifyResult.checkedCount ?? 0} 条记录（Seq #${verifyResult.firstSeq ?? 0} ~ #${verifyResult.lastSeq ?? 0}），${verifyResult.message || '零篡改零断链'}`
        : `警告！检测到哈希链异常：${verifyResult.message || '存在篡改或断链'}（异常序号：${(verifyResult.brokenSeqs || []).join(', ') || '-'}）`"
      @close="verifyResult = null"
    />

    <!-- 8 域安全审计列表（对齐后端游标分页） -->
    <template v-if="subView === 'audit'">
      <div class="flex flex-wrap items-center justify-between gap-2 py-1 shrink-0">
        <div class="flex flex-wrap items-center gap-2">
          <el-button :disabled="loading || !auditCursorHistory.length" @click="prevAuditPage">上一页</el-button>
          <el-button :disabled="loading || !auditNextCursor" @click="nextAuditPage">下一页</el-button>
          <el-select v-model="auditQuery.pageSize" class="!field-w-28" @change="searchAudit">
            <el-option :value="50" label="50 条/页" />
            <el-option :value="100" label="100 条/页" />
            <el-option :value="200" label="200 条/页" />
          </el-select>
          <span class="text-xs text-t-secondary">第 {{ auditCursorHistory.length + 1 }} 页</span>
        </div>
        <div class="text-xs text-t-secondary">
          共 <span class="font-mono font-semibold text-[var(--el-color-primary)]">{{ auditTotal }}</span> 条 ·
          待封链 <span class="font-mono text-[var(--el-color-primary)]">{{ wormSummary.unsealedAudits ?? 0 }}</span> ·
          待异地归档 <span class="font-mono text-[var(--el-color-warning)]">{{ wormSummary.unshippedAudits ?? 0 }}</span>
        </div>
      </div>

      <div :class="isMobile ? 'h-[80vh]' : 'flex-1 min-h-0'">
        <VirtualTable v-loading="loading" :data="auditRows" row-key="id" border height="100%">
          <VirtualTableColumn label="链序号" width="90">
            <template #default="{ row }">
              <span class="font-mono tabular-nums text-[var(--el-color-primary)]">
                {{ Number(row.seq_no || 0) > 0 ? `#${row.seq_no}` : '待封链' }}
              </span>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="安全域" width="128">
            <template #default="{ row }">
              <el-tag type="info" effect="plain">{{ domainLabel(row.domain) }}</el-tag>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="级别" width="82">
            <template #default="{ row }">
              <el-tag :type="sevTag(row.severity)" effect="light">{{ row.severity || 'info' }}</el-tag>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="操作人" width="120">
            <template #default="{ row }">{{ row.admin_user_name || row.user_name || '-' }}</template>
          </VirtualTableColumn>
          <VirtualTableColumn label="动作 / 路径" min-width="240" show-overflow-tooltip>
            <template #default="{ row }">
              <span class="font-mono text-xs text-t-muted mr-1">{{ row.method }}</span>
              <span class="font-mono text-xs">{{ row._parsedAction || row.security_action || row.path }}</span>
              <span v-if="row._parsedResource || row.security_target" class="mx-1 text-t-muted">·</span>
              <span v-if="row._parsedResource || row.security_target">{{ row._parsedResource || row.security_target }}</span>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="IP" width="145">
            <template #default="{ row }"><CopyText :value="row.client_ip || row.ip" nowrap /></template>
          </VirtualTableColumn>
          <VirtualTableColumn label="HMAC 哈希" width="148">
            <template #default="{ row }">
              <CopyText v-if="row.record_hash" :value="row.record_hash" nowrap />
              <span v-else class="text-xs text-t-muted">-</span>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="异地归档" width="100">
            <template #default="{ row }">
              <el-tag :type="row.shipped_at ? 'success' : 'warning'" effect="light">
                {{ row.shipped_at ? '已 WORM' : '待归档' }}
              </el-tag>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="时间（北京时间）" :width="timeWidth">
            <template #default="{ row }">{{ formatDateTime(row.timestamp || row.event_time) }}</template>
          </VirtualTableColumn>
        </VirtualTable>
      </div>
    </template>

    <!-- RustFS WORM 归档检查点列表 -->
    <template v-else-if="subView === 'checkpoints'">
      <div class="flex flex-wrap items-center justify-between gap-2 py-1 shrink-0">
        <Pagination
          v-model:page="cpQuery.pageNum"
          v-model:limit="cpQuery.pageSize"
          :total="cpTotal"
          storage-key="sec_risk:checkpoints"
          :auto-scroll="false"
          @pagination="loadCheckpoints"
        />
        <span class="text-xs text-t-secondary">
          共 <span class="font-mono font-semibold text-[var(--el-color-primary)]">{{ cpTotal }}</span> 个已锁定异地批次
        </span>
      </div>

      <div :class="isMobile ? 'h-[80vh]' : 'flex-1 min-h-0'">
        <VirtualTable v-loading="loading" :data="checkpoints" row-key="id" border height="100%">
          <VirtualTableColumn label="序号范围" width="150">
            <template #default="{ row }">
              <span class="font-mono tabular-nums text-[var(--el-color-primary)]">#{{ row.startSeq }} ~ #{{ row.endSeq }}</span>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="记录数" width="90">
            <template #default="{ row }">
              <span class="font-mono tabular-nums text-[var(--el-color-primary)]">{{ row.recordCount }}</span>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="归档对象 Key (zstd JSONL)" min-width="280">
            <template #default="{ row }"><CopyText :value="row.objectKey" nowrap /></template>
          </VirtualTableColumn>
          <VirtualTableColumn label="文件 SHA256" width="160">
            <template #default="{ row }"><CopyText :value="row.fileSha256" nowrap /></template>
          </VirtualTableColumn>
          <VirtualTableColumn label="WORM 锁定至（北京时间）" :width="timeWidth">
            <template #default="{ row }">{{ row.retentionUntil ? formatDateTime(row.retentionUntil) : '-' }}</template>
          </VirtualTableColumn>
          <VirtualTableColumn label="归档时间（北京时间）" :width="timeWidth">
            <template #default="{ row }">{{ formatDateTime(row.shippedAt) }}</template>
          </VirtualTableColumn>
        </VirtualTable>
      </div>
    </template>

    <!-- RustFS 配置表单 -->
    <section v-else class="rounded-lg border border-[var(--t-border)] bg-t-surface p-4 max-w-3xl overflow-y-auto">
      <div class="text-sm font-medium mb-3">RustFS 异地只写防删（WORM）归档配置</div>
      <el-alert
        type="info"
        show-icon
        :closable="false"
        class="mb-3"
        title="安全红线：此处仅配置最小权限只写子账号（terax-audit-writer，仅授权 s3:PutObject），严禁填写对象存储管理员超级凭据。"
      />
      <el-form label-width="140px" :disabled="savingCfg">
        <el-form-item label="启用异地 WORM 归档">
          <el-switch v-model="rustfsForm.enabled" active-text="开启" inactive-text="关闭" />
        </el-form-item>
        <el-form-item label="S3 Endpoint">
          <el-input v-model="rustfsForm.endpoint" placeholder="https://oss.example.com" />
        </el-form-item>
        <el-form-item label="Bucket 名称">
          <el-input v-model="rustfsForm.bucket" placeholder="terax-sec-audit" class="!field-w-64" />
        </el-form-item>
        <el-form-item label="只写 Access Key">
          <el-input v-model="rustfsForm.accessKey" placeholder="terax-audit-writer" />
        </el-form-item>
        <el-form-item label="只写 Secret Key">
          <el-input
            v-model="rustfsForm.secretKey"
            show-password
            :placeholder="rustfsForm.secretKeyConfigured ? `已通过加密金库保存（${rustfsForm.secretKeyMasked || '****'}），留空则保持不变` : '填入只写子账号 Secret Key'"
          />
        </el-form-item>
        <el-form-item label="对象前缀 / 区域">
          <div class="flex flex-wrap gap-2">
            <el-input v-model="rustfsForm.prefix" placeholder="audit" class="!field-w-36" />
            <el-input v-model="rustfsForm.region" placeholder="us-east-1" class="!field-w-36" />
          </div>
        </el-form-item>
        <el-form-item label="WORM 对象锁保留期">
          <div class="flex flex-wrap items-center gap-2">
            <el-input-number v-model="rustfsForm.retentionDays" :min="1" :max="3650" />
            <span class="text-xs text-t-secondary">天（每次上传强制附加 Object Lock COMPLIANCE 保留期，失败不降级）</span>
          </div>
        </el-form-item>
        <el-form-item label="桶侧自动清理策略">
          <div class="text-xs text-t-secondary leading-5">
            只写子账号（<span class="font-mono">terax-audit-writer</span>）按最小权限原则禁止修改桶 Lifecycle 规则，过期空间释放由 RustFS 控制台/桶策略单独维护（当前桶策略参考周期：<span class="font-mono text-t">{{ rustfsForm.lifecycleDays || 95 }}</span> 天）。
          </div>
        </el-form-item>
        <el-form-item label="批次间隔 / 单批上限">
          <div class="flex flex-wrap items-center gap-2">
            <el-input-number v-model="rustfsForm.batchIntervalSec" :min="30" :max="86400" />
            <span class="text-xs text-t-secondary">秒 / 批，单批最多</span>
            <el-input-number v-model="rustfsForm.batchMaxRows" :min="10" :max="5000" />
            <span class="text-xs text-t-secondary">条</span>
          </div>
        </el-form-item>
        <el-form-item>
          <div class="flex flex-wrap gap-2">
            <el-button v-if="hasPermi('sec:risk:edit')" type="primary" :loading="savingCfg" @click="saveRustfsConfig">保存配置</el-button>
            <el-button v-if="hasPermi('sec:risk:audit')" type="warning" plain :loading="testingRustfs" @click="onTestRustfs">测试连接 & 验证只写防删</el-button>
          </div>
        </el-form-item>
      </el-form>
      <el-alert
        v-if="testRustfsMsg"
        :type="testRustfsOk ? 'success' : 'warning'"
        show-icon
        :closable="false"
        :title="testRustfsMsg"
      />
    </section>

    <TablePopperHost />
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'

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
import {
  getSecConfigsApi,
  listSecAuditCheckpointsApi,
  listSecurityAuditLogsApi,
  saveSecConfigApi,
  testSecRustfsApi,
  triggerSecAuditArchiveApi,
  verifySecAuditChainApi,
} from '../http_api.js'

defineProps({
  wormSummary: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['changed'])
const { isMobile } = useMobile()
const timeWidth = ref(175)

const subView = ref('audit')
const loading = ref(false)
const verifying = ref(false)
const archiving = ref(false)
const verifyResult = ref(null)

const auditRows = ref([])
const auditTotal = ref(0)
const auditNextCursor = ref('')
const auditEndTime = ref('')
const auditCurrentCursor = ref('')
const auditCursorHistory = ref([])
const auditQuery = reactive({
  pageSize: 50,
  hours: 168,
  domain: '',
  severity: '',
})

const checkpoints = ref([])
const cpTotal = ref(0)
const cpQuery = reactive({
  pageNum: 1,
  pageSize: pagePref.initPageSize('sec_risk:checkpoints', 50),
})

const savingCfg = ref(false)
const testingRustfs = ref(false)
const testRustfsMsg = ref('')
const testRustfsOk = ref(false)
const rustfsForm = reactive({
  enabled: false,
  endpoint: '',
  region: 'us-east-1',
  bucket: 'terax-sec-audit',
  accessKey: '',
  secretKey: '',
  secretKeyConfigured: false,
  secretKeyMasked: '',
  useSSL: true,
  retentionDays: 90,
  lifecycleDays: 95,
  batchIntervalSec: 300,
  batchMaxRows: 500,
  prefix: 'audit',
})

const domainLabel = (d) => ({
  catalog_admin: '硬件目录管理',
  sensitive_read: '敏感只读',
  risk_action: '风控动作',
  rbac_config: '权限/配置',
  auth_session: '认证会话',
  audit_integrity: '审计核验',
}[d] || d || '通用')

const sevTag = (s) => ({ critical: 'danger', high: 'danger', medium: 'warning', info: 'info' }[s] || 'info')

const parseAuditRow = (r, i) => {
  let parsedAction = ''
  let parsedResource = ''
  if (typeof r.audit_detail === 'string' && r.audit_detail) {
    try {
      const obj = JSON.parse(r.audit_detail)
      parsedAction = obj?.action || ''
      parsedResource = obj?.resource || ''
    } catch {
      // ignore
    }
  }
  return {
    ...r,
    id: r.event_id || r.id || `aud_${i}`,
    _parsedAction: parsedAction,
    _parsedResource: parsedResource,
  }
}

const loadAuditLogs = async (cursor = '', endTime = '') => {
  loading.value = true
  try {
    const res = await listSecurityAuditLogsApi({
      pageSize: auditQuery.pageSize,
      hours: auditQuery.hours,
      domain: auditQuery.domain || undefined,
      severity: auditQuery.severity || undefined,
      cursor: cursor || undefined,
      endTime: endTime || undefined,
    })
    const d = res?.data || res || {}
    const rows = Array.isArray(d.rows) ? d.rows : []
    auditRows.value = rows.map(parseAuditRow)
    auditTotal.value = Number(d.total ?? rows.length)
    auditNextCursor.value = d.nextCursor || ''
    auditEndTime.value = d.endTime || endTime
    auditCurrentCursor.value = cursor
  } finally {
    loading.value = false
  }
}

const searchAudit = () => {
  auditCursorHistory.value = []
  auditNextCursor.value = ''
  auditEndTime.value = ''
  void loadAuditLogs('', '')
}

const nextAuditPage = () => {
  if (!auditNextCursor.value) return
  auditCursorHistory.value.push(auditCurrentCursor.value)
  void loadAuditLogs(auditNextCursor.value, auditEndTime.value)
}

const prevAuditPage = () => {
  if (!auditCursorHistory.value.length) return
  const prevCursor = auditCursorHistory.value.pop() || ''
  void loadAuditLogs(prevCursor, prevCursor ? auditEndTime.value : '')
}

const loadCheckpoints = async () => {
  loading.value = true
  try {
    const res = await listSecAuditCheckpointsApi({ pageNum: cpQuery.pageNum, pageSize: cpQuery.pageSize })
    checkpoints.value = res?.data?.rows || []
    cpTotal.value = Number(res?.data?.total || 0)
  } finally {
    loading.value = false
  }
}

const loadRustfsCfg = async () => {
  loading.value = true
  try {
    const res = await getSecConfigsApi()
    const cfg = res?.data?.rustfs_worm_config
    if (cfg && typeof cfg === 'object') Object.assign(rustfsForm, cfg)
  } finally {
    loading.value = false
  }
}

const reloadCurrent = () => {
  if (subView.value === 'audit') searchAudit()
  else if (subView.value === 'checkpoints') void loadCheckpoints()
  else void loadRustfsCfg()
}

const onVerifyChain = async () => {
  verifying.value = true
  try {
    const res = await verifySecAuditChainApi({})
    if (!res || res.code !== 200 || !res.data) return
    verifyResult.value = res.data
    if (verifyResult.value.valid) ElMessage.success('安全审计哈希链全量校验通过')
    else ElMessage.error('警告：检测到安全审计哈希链断链、尾删或篡改！')
  } finally {
    verifying.value = false
  }
}

const onArchiveNow = async () => {
  archiving.value = true
  try {
    const res = await triggerSecAuditArchiveApi()
    if (!res || res.code !== 200) return
    if (res.data?.archived) {
      ElMessage.success('已成功将未归档审计记录压缩并锁存至 RustFS WORM 桶')
    } else {
      ElMessage.info(res.data?.msg || '暂无待归档记录')
    }
    emit('changed')
    reloadCurrent()
  } finally {
    archiving.value = false
  }
}

const saveRustfsConfig = async () => {
  savingCfg.value = true
  try {
    const res = await saveSecConfigApi('rustfs_worm_config', { ...rustfsForm })
    if (!res || res.code !== 200) return
    ElMessage.success('RustFS 异地 WORM 配置已加密保存并广播生效')
    emit('changed')
    await loadRustfsCfg()
  } finally {
    savingCfg.value = false
  }
}

const onTestRustfs = async () => {
  testingRustfs.value = true
  testRustfsMsg.value = ''
  try {
    const res = await testSecRustfsApi({ ...rustfsForm })
    if (!res || res.code !== 200 || !res.data) return
    const d = res.data
    testRustfsOk.value = Boolean(d.connected && d.writeOnlyVerified)
    testRustfsMsg.value = d.deleteCheckMsg || '连通性测试完成'
    if (testRustfsOk.value) ElMessage.success('RustFS 写入与只写防删验证全部通过')
    else ElMessage.warning(testRustfsMsg.value)
  } finally {
    testingRustfs.value = false
  }
}

onMounted(() => {
  searchAudit()
})
</script>
