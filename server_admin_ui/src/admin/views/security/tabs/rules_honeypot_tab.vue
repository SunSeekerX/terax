<template>
  <div class="h-full min-h-0 flex flex-col gap-2">
    <TimeColumnProbe v-model="timeWidth" />

    <!-- 顶部子视图切换 -->
    <div class="flex flex-wrap items-center gap-2 shrink-0">
      <el-radio-group v-model="subView">
        <el-radio-button value="rules">策略评分规则 ({{ rules.length }})</el-radio-button>
        <el-radio-button value="honeypots">5 合 1 智能蜜罐 & 金丝雀 ({{ honeypots.length }})</el-radio-button>
      </el-radio-group>

      <el-tag v-if="circuitBreakerActive" type="danger" effect="dark">
        熔断已激活：非蜜罐规则自动降级为观察
      </el-tag>

      <template v-if="subView === 'honeypots'">
        <el-select v-model="hpKindFilter" clearable placeholder="全部蜜罐类型" class="!field-w-44" @change="loadHoneypots">
          <el-option label="静态漏扫陷阱 (path_trap)" value="path_trap" />
          <el-option label="伪造后台登录页 (decoy_admin)" value="decoy_admin" />
          <el-option label="Robots 诱饵路径 (robots_bait)" value="robots_bait" />
          <el-option label="金丝雀诱饵 Key (canary_key)" value="canary_key" />
        </el-select>
      </template>

      <div class="ml-auto flex flex-wrap items-center gap-2">
        <el-button icon="Refresh" :loading="loading" @click="reloadCurrent">刷新</el-button>
        <template v-if="subView === 'honeypots' && hasPermi('sec:risk:edit')">
          <el-button type="warning" plain icon="Key" :loading="generatingCanary" @click="onGenerateCanary">生成金丝雀 Key</el-button>
          <el-button type="primary" icon="Plus" @click="openHoneypotModal(null)">新增蜜罐规则</el-button>
        </template>
      </div>
    </div>

    <!-- 策略规则虚拟表 -->
    <div v-if="subView === 'rules'" :class="isMobile ? 'h-[80vh]' : 'flex-1 min-h-0'">
      <VirtualTable v-loading="loading" :data="rules" row-key="id" border height="100%">
        <VirtualTableColumn label="规则代号" min-width="180">
          <template #default="{ row }"><CopyText :value="row.code" nowrap /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="规则名称" prop="name" min-width="180" show-overflow-tooltip />
        <VirtualTableColumn label="运行模式" width="210">
          <template #default="{ row }">
            <el-segmented
              v-if="hasPermi('sec:risk:edit')"
              :model-value="row.enabled ? row.mode : 'disabled'"
              :options="modeOptions"
              size="small"
              @change="(val) => quickChangeRuleMode(row, val)"
            />
            <el-tag v-else :type="modeTag(row.enabled ? row.mode : 'disabled')" effect="light">
              {{ modeLabel(row.enabled ? row.mode : 'disabled') }}
            </el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="加分" width="84">
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-[var(--el-color-primary)]">+{{ row.scoreDelta }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="窗口 / 阈值" width="140">
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-cyan-600">{{ row.windowSec }}s</span>
            <span class="mx-1 text-t-muted">/</span>
            <span class="font-mono tabular-nums text-[var(--el-color-primary)]">{{ row.threshold }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="说明" prop="description" min-width="260" show-overflow-tooltip />
        <VirtualTableColumn label="操作" width="110" align="left" class-name="table-action-cell" :fixed="isMobile ? false : 'right'">
          <template #default="{ row }">
            <el-button v-if="hasPermi('sec:risk:edit')" type="primary" plain @click="openRuleModal(row)">编辑参数</el-button>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <!-- 5 合 1 智能蜜罐虚拟表 -->
    <div v-else :class="isMobile ? 'h-[80vh]' : 'flex-1 min-h-0'">
      <VirtualTable v-loading="loading" :data="honeypots" row-key="id" border height="100%">
        <VirtualTableColumn label="名称" prop="name" min-width="160" show-overflow-tooltip />
        <VirtualTableColumn label="类型" width="136">
          <template #default="{ row }">
            <el-tag :type="hpKindTag(row.kind)" effect="light">{{ hpKindLabel(row.kind) }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="诱饵路径 / 金丝雀 Key" min-width="230">
          <template #default="{ row }"><CopyText :value="row.pattern" nowrap /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="响应策略" width="120">
          <template #default="{ row }">
            <el-tag type="info" effect="plain">{{ respModeLabel(row.responseMode) }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="命中封禁" width="110">
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-cyan-600">
              {{ row.banSeconds > 0 ? formatDuration(row.banSeconds) : '永久封禁' }}
            </span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="累计命中" width="100">
          <template #default="{ row }">
            <span class="font-mono tabular-nums font-semibold text-[var(--el-color-primary)]">{{ row.hitCount ?? 0 }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="最近命中（北京时间）" :width="timeWidth">
          <template #default="{ row }">
            {{ row.lastHitAt ? formatDateTime(row.lastHitAt) : '-' }}
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="状态" width="84">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" effect="light">{{ row.enabled ? '启用' : '停用' }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="操作" width="160" align="left" class-name="table-action-cell" :fixed="isMobile ? false : 'right'">
          <template #default="{ row }">
            <div class="flex flex-wrap items-center gap-1">
              <el-button v-if="hasPermi('sec:risk:edit')" type="primary" plain @click="openHoneypotModal(row)">编辑</el-button>
              <el-popconfirm
                v-if="hasPermi('sec:risk:edit')"
                :title="`确认删除蜜罐「${row.name}」？`"
                width="260"
                @confirm="onDeleteHoneypot(row)"
              >
                <template #reference>
                  <el-button type="danger" plain>删除</el-button>
                </template>
              </el-popconfirm>
            </div>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <TablePopperHost />

    <!-- 编辑策略规则弹窗 -->
    <el-dialog v-model="ruleDialogVisible" :title="`编辑风控规则：${ruleForm.code}`" width="min(560px, 94vw)" append-to-body>
      <div class="max-h-[65vh] overflow-y-auto pr-1">
        <el-form label-width="100px" :disabled="savingRule">
          <el-form-item label="规则名称" required>
            <el-input v-model="ruleForm.name" maxlength="100" />
          </el-form-item>
          <el-form-item label="运行模式">
            <el-radio-group v-model="ruleForm.mode">
              <el-radio-button value="enforce">拦截 (enforce)</el-radio-button>
              <el-radio-button value="observe">仅观察 (observe)</el-radio-button>
              <el-radio-button value="disabled">停用 (disabled)</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="风险加分">
            <el-input-number v-model="ruleForm.scoreDelta" :min="0" :max="1000" />
          </el-form-item>
          <el-form-item label="统计窗口(秒)">
            <el-input-number v-model="ruleForm.windowSec" :min="1" :max="86400" />
          </el-form-item>
          <el-form-item label="触发阈值">
            <el-input-number v-model="ruleForm.threshold" :min="1" :max="10000" />
          </el-form-item>
          <el-form-item label="封禁秒数">
            <el-input-number v-model="ruleForm.banSeconds" :min="0" :max="31536000" />
            <span class="ml-2 text-xs text-t-secondary">0 表示永久封禁</span>
          </el-form-item>
          <el-form-item label="说明">
            <el-input v-model="ruleForm.description" type="textarea" :rows="3" maxlength="500" />
          </el-form-item>
        </el-form>
      </div>
      <template #footer>
        <DialogSaveFooter :saving="savingRule" @close="ruleDialogVisible = false" @save="submitRule" />
      </template>
    </el-dialog>

    <!-- 新增/编辑蜜罐规则弹窗 -->
    <el-dialog v-model="hpDialogVisible" :title="hpForm.id ? '编辑蜜罐规则' : '新增蜜罐规则'" width="min(620px, 94vw)" append-to-body>
      <div class="max-h-[65vh] overflow-y-auto pr-1">
        <el-form label-width="110px" :disabled="savingHp">
          <el-form-item label="规则名称" required>
            <el-input v-model="hpForm.name" maxlength="100" placeholder="例如：.env 密钥泄露诱饵" />
          </el-form-item>
          <el-form-item label="蜜罐类型" required>
            <el-select v-model="hpForm.kind" class="!field-w-56">
              <el-option label="静态漏扫陷阱 (path_trap)" value="path_trap" />
              <el-option label="伪造后台登录页 (decoy_admin)" value="decoy_admin" />
              <el-option label="Robots 诱饵路径 (robots_bait)" value="robots_bait" />
              <el-option label="金丝雀诱饵 Key (canary_key)" value="canary_key" />
            </el-select>
          </el-form-item>
          <el-form-item :label="hpForm.kind === 'canary_key' ? '金丝雀 Key' : '诱饵路径'" required>
            <el-input v-model="hpForm.pattern" placeholder="路径以 / 开头（如 /.env 或 /manage/login）" />
          </el-form-item>
          <el-form-item label="匹配模式" v-if="hpForm.kind !== 'canary_key'">
            <el-radio-group v-model="hpForm.matchMode">
              <el-radio-button value="exact">精确匹配</el-radio-button>
              <el-radio-button value="prefix">前缀匹配</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="诱饵响应策略">
            <el-select v-model="hpForm.responseMode" class="!field-w-56">
              <el-option label="伪装 404 (fake_404)" value="fake_404" />
              <el-option label="虚假 .env + 金丝雀 (fake_env)" value="fake_env" />
              <el-option label="伪造登录页捕获凭据 (decoy_login)" value="decoy_login" />
              <el-option label="有界焦油坑拖延 (tarpit)" value="tarpit" />
            </el-select>
          </el-form-item>
          <el-form-item label="封禁时长">
            <el-select v-model="hpForm.banSeconds" class="!field-w-44">
              <el-option :value="3600" label="1 小时" />
              <el-option :value="86400" label="24 小时" />
              <el-option :value="604800" label="7 天" />
              <el-option :value="2592000" label="30 天" />
              <el-option :value="0" label="永久封禁" />
            </el-select>
          </el-form-item>
          <el-form-item label="自定义诱饵内容" v-if="hpForm.responseMode === 'fake_env' || hpForm.responseMode === 'decoy_login'">
            <el-input v-model="hpForm.decoyBody" type="textarea" :rows="4" placeholder="留空则使用系统内置高仿真响应体（自动嵌入金丝雀 Key）" />
          </el-form-item>
          <el-form-item label="启用状态">
            <el-switch v-model="hpForm.enabled" active-text="启用" inactive-text="停用" />
          </el-form-item>
        </el-form>
      </div>
      <template #footer>
        <DialogSaveFooter :saving="savingHp" :disabled="!hpForm.name.trim() || !hpForm.pattern.trim()" @close="hpDialogVisible = false" @save="submitHoneypot" />
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'

import CopyText from '@/admin/components/copy_text/index.vue'
import DialogSaveFooter from '@/admin/components/dialog_save_footer.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { formatDateTime } from '@/admin/libs/index.js'
import { hasPermi } from '@/admin/libs/permission.js'
import {
  createSecHoneypotApi,
  deleteSecHoneypotApi,
  generateSecCanaryKeyApi,
  listSecHoneypotsApi,
  listSecRulesApi,
  updateSecHoneypotApi,
  updateSecRuleApi,
} from '../http_api.js'

defineProps({
  circuitBreakerActive: { type: Boolean, default: false },
})
const emit = defineEmits(['changed'])
const { isMobile } = useMobile()
const timeWidth = ref(175)

const subView = ref('rules')
const loading = ref(false)
const rules = ref([])
const honeypots = ref([])
const hpKindFilter = ref('')
const generatingCanary = ref(false)

const modeOptions = [
  { label: '拦截', value: 'enforce' },
  { label: '观察', value: 'observe' },
  { label: '停用', value: 'disabled' },
]

const modeLabel = (m) => ({ enforce: '拦截', observe: '观察', disabled: '停用' }[m] || m)
const modeTag = (m) => ({ enforce: 'success', observe: 'warning', disabled: 'info' }[m] || 'info')
const hpKindLabel = (k) => ({
  path_trap: '漏扫陷阱',
  decoy_admin: '伪造后台',
  robots_bait: 'Robots 诱饵',
  canary_key: '金丝雀 Key',
}[k] || k)
const hpKindTag = (k) => ({
  path_trap: 'warning',
  decoy_admin: 'danger',
  robots_bait: 'primary',
  canary_key: 'danger',
}[k] || 'info')
const respModeLabel = (m) => ({
  fake_404: '伪装 404',
  fake_env: '虚假 .env',
  decoy_login: '伪造登录页',
  tarpit: '焦油坑拖延',
}[m] || m)

const formatDuration = (sec) => {
  if (sec >= 86400) return `${Math.round(sec / 86400)} 天`
  if (sec >= 3600) return `${Math.round(sec / 3600)} 小时`
  return `${sec} 秒`
}

const loadRules = async () => {
  loading.value = true
  try {
    const res = await listSecRulesApi()
    rules.value = Array.isArray(res?.data) ? res.data : []
  } finally {
    loading.value = false
  }
}

const loadHoneypots = async () => {
  loading.value = true
  try {
    const res = await listSecHoneypotsApi({ kind: hpKindFilter.value || undefined })
    honeypots.value = Array.isArray(res?.data) ? res.data : []
  } finally {
    loading.value = false
  }
}

const reloadCurrent = async () => {
  await Promise.all([loadRules(), loadHoneypots()])
}

const quickChangeRuleMode = async (row, nextMode) => {
  const res = await updateSecRuleApi(row.id, {
    name: row.name,
    mode: nextMode === 'disabled' ? 'disabled' : nextMode,
    enabled: nextMode !== 'disabled',
    scoreDelta: row.scoreDelta,
    windowSec: row.windowSec,
    threshold: row.threshold,
    actionJson: row.actionJson,
    description: row.description,
  })
  if (!res || res.code !== 200) return
  ElMessage.success(`规则 ${row.code} 已切换为「${modeLabel(nextMode)}」`)
  emit('changed')
  void loadRules()
}

// 规则编辑弹窗
const ruleDialogVisible = ref(false)
const savingRule = ref(false)
const ruleForm = reactive({
  id: '',
  code: '',
  name: '',
  mode: 'observe',
  scoreDelta: 20,
  windowSec: 60,
  threshold: 10,
  banSeconds: 3600,
  description: '',
  actionJson: {},
})

const openRuleModal = (row) => {
  ruleForm.id = row.id
  ruleForm.code = row.code
  ruleForm.name = row.name
  ruleForm.mode = row.enabled ? row.mode : 'disabled'
  ruleForm.scoreDelta = row.scoreDelta ?? 20
  ruleForm.windowSec = row.windowSec ?? 60
  ruleForm.threshold = row.threshold ?? 10
  ruleForm.actionJson = { ...(row.actionJson || {}) }
  ruleForm.banSeconds = Number(ruleForm.actionJson.banSeconds ?? 3600)
  ruleForm.description = row.description || ''
  ruleDialogVisible.value = true
}

const submitRule = async (closeAfter) => {
  savingRule.value = true
  try {
    const res = await updateSecRuleApi(ruleForm.id, {
      name: ruleForm.name.trim(),
      mode: ruleForm.mode,
      enabled: ruleForm.mode !== 'disabled',
      scoreDelta: ruleForm.scoreDelta,
      windowSec: ruleForm.windowSec,
      threshold: ruleForm.threshold,
      actionJson: { ...ruleForm.actionJson, banSeconds: ruleForm.banSeconds },
      description: ruleForm.description,
    })
    if (!res || res.code !== 200) return
    ElMessage.success('策略规则已保存并热生效')
    emit('changed')
    void loadRules()
    if (closeAfter) ruleDialogVisible.value = false
  } finally {
    savingRule.value = false
  }
}

// 蜜罐编辑弹窗
const hpDialogVisible = ref(false)
const savingHp = ref(false)
const hpForm = reactive({
  id: '',
  name: '',
  kind: 'path_trap',
  pattern: '',
  matchMode: 'prefix',
  responseMode: 'fake_404',
  action: 'instant_ban',
  banSeconds: 86400,
  decoyBody: '',
  enabled: true,
})

const openHoneypotModal = (row) => {
  if (row) {
    hpForm.id = row.id
    hpForm.name = row.name || ''
    hpForm.kind = row.kind || 'path_trap'
    hpForm.pattern = row.pattern || ''
    hpForm.matchMode = row.matchMode || 'prefix'
    hpForm.responseMode = row.responseMode || 'fake_404'
    hpForm.action = row.action || 'instant_ban'
    hpForm.banSeconds = Number(row.banSeconds ?? 86400)
    hpForm.decoyBody = row.decoyBody || ''
    hpForm.enabled = row.enabled !== false
  } else {
    hpForm.id = ''
    hpForm.name = ''
    hpForm.kind = 'path_trap'
    hpForm.pattern = ''
    hpForm.matchMode = 'prefix'
    hpForm.responseMode = 'fake_404'
    hpForm.action = 'instant_ban'
    hpForm.banSeconds = 86400
    hpForm.decoyBody = ''
    hpForm.enabled = true
  }
  hpDialogVisible.value = true
}

const submitHoneypot = async (closeAfter) => {
  savingHp.value = true
  try {
    const payload = {
      name: hpForm.name.trim(),
      kind: hpForm.kind,
      pattern: hpForm.pattern.trim(),
      matchMode: hpForm.kind === 'canary_key' ? 'exact' : hpForm.matchMode,
      responseMode: hpForm.responseMode,
      action: hpForm.banSeconds === 0 ? 'perm_ban' : 'instant_ban',
      banSeconds: hpForm.banSeconds,
      decoyBody: hpForm.decoyBody || null,
      enabled: hpForm.enabled,
    }
    const res = hpForm.id
      ? await updateSecHoneypotApi(hpForm.id, payload)
      : await createSecHoneypotApi(payload)
    if (!res || res.code !== 200) return
    if (!hpForm.id && res.data?.id) hpForm.id = res.data.id
    ElMessage.success('蜜罐规则已保存并广播生效')
    emit('changed')
    void loadHoneypots()
    if (closeAfter) hpDialogVisible.value = false
  } finally {
    savingHp.value = false
  }
}

const onDeleteHoneypot = async (row) => {
  const res = await deleteSecHoneypotApi(row.id)
  if (!res || res.code !== 200) return
  ElMessage.success('已删除蜜罐规则')
  emit('changed')
  void loadHoneypots()
}

const onGenerateCanary = async () => {
  generatingCanary.value = true
  try {
    const res = await generateSecCanaryKeyApi({})
    if (!res || res.code !== 200) return
    ElMessage.success(`已生成金丝雀 Key：${res.data?.pattern || '成功'}`)
    emit('changed')
    void loadHoneypots()
  } finally {
    generatingCanary.value = false
  }
}

onMounted(() => {
  void reloadCurrent()
})
</script>
