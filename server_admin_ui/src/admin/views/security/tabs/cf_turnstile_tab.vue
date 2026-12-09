<template>
  <div class="space-y-4 pb-6">
    <!-- 顶部子配置页签 -->
    <div class="flex flex-wrap items-center gap-2">
      <el-radio-group v-model="section">
        <el-radio-button value="cf">Cloudflare 边缘联防 & WAF 模板</el-radio-button>
        <el-radio-button value="turnstile">全站 Turnstile 校验</el-radio-button>
        <el-radio-button value="engine">引擎熔断 / 焦油坑 / 硬白名单</el-radio-button>
      </el-radio-group>
      <el-button class="ml-auto" icon="Refresh" :loading="loading" @click="loadAll">刷新配置</el-button>
    </div>

    <!-- 1. Cloudflare 边缘联防 -->
    <template v-if="section === 'cf'">
      <section class="rounded-lg border border-[var(--t-border)] bg-t-surface p-4 max-w-3xl">
        <div class="flex items-center justify-between mb-3">
          <span class="font-medium">Cloudflare Account-Level Custom Lists 同步配置</span>
          <el-tag :type="cfSummary.enabled ? 'success' : 'info'" effect="light">
            已同步 {{ cfSummary.synced ?? 0 }} · 待处理 {{ cfSummary.pending ?? 0 }}
          </el-tag>
        </div>
        <el-form label-width="160px" :disabled="saving">
          <el-form-item label="启用 CF 自动联防">
            <el-switch v-model="cfForm.enabled" active-text="开启" inactive-text="关闭" />
          </el-form-item>
          <el-form-item label="CF Account ID">
            <el-input v-model="cfForm.accountId" placeholder="Cloudflare Account ID" />
          </el-form-item>
          <el-form-item label="CF API Token">
            <el-input
              v-model="cfForm.apiToken"
              show-password
              :placeholder="cfForm.apiTokenConfigured ? `已通过加密金库保存（${cfForm.apiTokenMasked || '****'}），留空则保持不变` : '需 Account.Account Filter Lists: Edit 权限'"
            />
          </el-form-item>
          <el-form-item label="IPv4 Custom List ID">
            <el-input v-model="cfForm.listIdV4" placeholder="terax_auto_ban_v4 的 List ID" />
          </el-form-item>
          <el-form-item label="IPv6 Custom List ID">
            <el-input v-model="cfForm.listIdV6" placeholder="terax_auto_ban_v6 的 List ID（可选）" />
          </el-form-item>
          <el-form-item label="最大容量 / 同步间隔">
            <div class="flex flex-wrap items-center gap-2">
              <el-input-number v-model="cfForm.maxListItems" :min="100" :max="50000" />
              <span class="text-xs text-t-secondary">条（超 85% 自动 LRU 淘汰），每</span>
              <el-input-number v-model="cfForm.syncIntervalSec" :min="3" :max="300" />
              <span class="text-xs text-t-secondary">秒批量对账</span>
            </div>
          </el-form-item>
          <el-form-item label="最低自动推送封禁秒数">
            <el-input-number v-model="cfForm.autoPushMinBanSec" :min="0" :max="2592000" />
            <span class="ml-2 text-xs text-t-secondary">秒（仅长周期或永久封禁才上推边缘名单）</span>
          </el-form-item>
          <el-form-item>
            <div class="flex flex-wrap gap-2">
              <el-button v-if="hasPermi('sec:risk:edit')" type="primary" :loading="saving" @click="saveConfig('cf_sync_config', cfForm)">保存 CF 配置</el-button>
              <el-button v-if="hasPermi('sec:risk:edit')" plain :loading="testingCf" @click="onTestCf">测试 Token 连通性</el-button>
              <el-button v-if="hasPermi('sec:risk:edit')" type="warning" plain :loading="reconcilingCf" @click="onReconcileCf">立即全量对账</el-button>
            </div>
          </el-form-item>
        </el-form>
      </section>

      <!-- WAF 表达式模板 -->
      <section class="rounded-lg border border-[var(--t-border)] bg-t-surface p-4 space-y-3">
        <div class="font-medium">推荐 Cloudflare WAF Custom Rules 表达式（自动联动边缘封禁名单并放行回调路径）</div>
        <div v-for="(tpl, idx) in wafTemplates" :key="idx" class="rounded-md border border-[var(--t-border)] bg-t-surface-alt p-3 space-y-1.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="font-medium text-sm">{{ tpl.name }}</span>
            <div class="flex items-center gap-2">
              <el-tag type="warning" effect="light">动作: {{ tpl.action }}</el-tag>
              <el-button size="small" plain icon="CopyDocument" @click="copyExpr(tpl.expression)">复制表达式</el-button>
            </div>
          </div>
          <div class="font-mono text-xs p-2 rounded bg-t-surface border border-[var(--t-border)] break-all">{{ tpl.expression }}</div>
          <div class="text-xs text-t-secondary">{{ tpl.description }}</div>
        </div>
      </section>
    </template>

    <!-- 2. 全站 Turnstile -->
    <section v-else-if="section === 'turnstile'" class="rounded-lg border border-[var(--t-border)] bg-t-surface p-4 max-w-3xl">
      <div class="font-medium mb-3">全站统一 Cloudflare Turnstile 校验（hostname 白名单 + action 绑定 + Redis 防重放）</div>
      <el-form label-width="180px" :disabled="saving">
        <el-form-item label="启用全局 Turnstile">
          <el-switch v-model="turnstileForm.enabled" active-text="开启" inactive-text="关闭" />
        </el-form-item>
        <el-form-item label="Site Key">
          <el-input v-model="turnstileForm.siteKey" placeholder="0x4AAA..." />
        </el-form-item>
        <el-form-item label="Secret Key">
          <el-input
            v-model="turnstileForm.secretKey"
            show-password
            :placeholder="turnstileForm.secretKeyConfigured ? `已通过加密金库保存（${turnstileForm.secretKeyMasked || '****'}），留空则保持不变` : '0x4AAA...'"
          />
        </el-form-item>
        <el-form-item label="允许的 Hostname">
          <el-input v-model="allowedHostnamesText" type="textarea" :rows="2" placeholder="每行或逗号分隔，例如：terax.example.com, cdn.example.com" />
        </el-form-item>
        <el-form-item label="后台登录失败触发次数">
          <el-input-number v-model="turnstileForm.enforceAdminLoginFailCount" :min="0" :max="20" />
          <span class="ml-2 text-xs text-t-secondary">次（0 表示始终要求）</span>
        </el-form-item>
        <el-form-item label="Token 防重放窗口(秒)">
          <el-input-number v-model="turnstileForm.replayProtectionSec" :min="0" :max="3600" />
          <span class="ml-2 text-xs text-t-secondary">默认 300 秒内同一 Token 禁止二次使用</span>
        </el-form-item>
        <el-form-item>
          <el-button v-if="hasPermi('sec:risk:edit')" type="primary" :loading="saving" @click="saveTurnstile">保存 Turnstile 配置</el-button>
        </el-form-item>
      </el-form>
    </section>

    <!-- 3. 引擎总控 / 焦油坑 / 不可封禁硬白名单 -->
    <section v-else class="rounded-lg border border-[var(--t-border)] bg-t-surface p-4 max-w-3xl">
      <div class="font-medium mb-3">整站风控引擎、自动封禁熔断、焦油坑与不可封禁硬白名单</div>
      <el-form label-width="180px" :disabled="saving">
        <el-form-item label="风控引擎总开关">
          <el-switch v-model="engineForm.enabled" active-text="开启" inactive-text="暂停" />
        </el-form-item>
        <el-form-item label="5 分钟自动封禁熔断上限">
          <el-input-number v-model="engineForm.maxAutoBan5m" :min="10" :max="10000" />
          <span class="ml-2 text-xs text-t-secondary">超过即自动熔断，非蜜罐规则降级观察防误封雪崩</span>
        </el-form-item>
        <el-form-item label="有界焦油坑 (Tarpit)">
          <div class="flex flex-wrap items-center gap-2">
            <el-switch v-model="engineForm.tarpitEnabled" active-text="开启" inactive-text="关闭" />
            <span class="text-xs text-t-secondary">最大并发槽位</span>
            <el-input-number v-model="engineForm.tarpitMaxConcurrent" :min="10" :max="1000" />
            <span class="text-xs text-t-secondary">单连接最长(秒)</span>
            <el-input-number v-model="engineForm.tarpitDurationSec" :min="2" :max="60" />
          </div>
        </el-form-item>
        <el-form-item label="动态 /robots.txt 蜜罐诱饵">
          <el-switch v-model="engineForm.robotsBaitEnabled" active-text="开启" inactive-text="关闭" />
        </el-form-item>
        <el-form-item label="不可封禁硬白名单 IP/CIDR">
          <el-input v-model="hardWhitelistText" type="textarea" :rows="5" placeholder="每行或逗号分隔，服务器节点/代理出口/可信 IP，永远不可被任何规则封禁" />
        </el-form-item>
        <el-form-item>
          <el-button v-if="hasPermi('sec:risk:edit')" type="primary" :loading="saving" @click="saveEngine">保存引擎配置</el-button>
        </el-form-item>
      </el-form>
    </section>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'

import { copyToClipboard } from '@/admin/libs/modal.js'
import { hasPermi } from '@/admin/libs/permission.js'
import { getSecCfWafTemplatesApi, getSecConfigsApi, reconcileSecCfApi, saveSecConfigApi, testSecCfApi } from '../http_api.js'

defineProps({
  cfSummary: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['changed'])

const section = ref('cf')
const loading = ref(false)
const saving = ref(false)
const testingCf = ref(false)
const reconcilingCf = ref(false)
const wafTemplates = ref([])

const cfForm = reactive({
  enabled: false,
  accountId: '',
  apiToken: '',
  apiTokenConfigured: false,
  apiTokenMasked: '',
  listIdV4: '',
  listIdV6: '',
  maxListItems: 8000,
  syncIntervalSec: 5,
  autoPushMinBanSec: 3600,
})

const turnstileForm = reactive({
  enabled: false,
  siteKey: '',
  secretKey: '',
  secretKeyConfigured: false,
  secretKeyMasked: '',
  allowedHostnames: [],
  enforceAdminLoginFailCount: 2,
  replayProtectionSec: 300,
})
const allowedHostnamesText = ref('')

const engineForm = reactive({
  enabled: true,
  defaultMode: 'hybrid',
  maxAutoBan5m: 200,
  circuitBreakerActive: false,
  tarpitEnabled: true,
  tarpitMaxConcurrent: 150,
  tarpitDurationSec: 12,
  robotsBaitEnabled: true,
  hardWhitelistIps: [],
})
const hardWhitelistText = ref('')

const parseLines = (raw) =>
  String(raw || '')
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter(Boolean)

const loadAll = async () => {
  loading.value = true
  try {
    const [cfgRes, tplRes] = await Promise.all([getSecConfigsApi(), getSecCfWafTemplatesApi()])
    const d = cfgRes?.data || {}
    if (d.cf_sync_config) Object.assign(cfForm, d.cf_sync_config)
    if (d.turnstile_global_config) {
      Object.assign(turnstileForm, d.turnstile_global_config)
      allowedHostnamesText.value = (turnstileForm.allowedHostnames || []).join('\n')
    }
    if (d.engine_config) {
      Object.assign(engineForm, d.engine_config)
      hardWhitelistText.value = (engineForm.hardWhitelistIps || []).join('\n')
    }
    wafTemplates.value = Array.isArray(tplRes?.data) ? tplRes.data : []
  } finally {
    loading.value = false
  }
}

const saveConfig = async (key, payload) => {
  saving.value = true
  try {
    const res = await saveSecConfigApi(key, { ...payload })
    if (!res || res.code !== 200) return
    ElMessage.success('配置已加密保存并热重载')
    emit('changed')
    await loadAll()
  } finally {
    saving.value = false
  }
}

const saveTurnstile = () => {
  turnstileForm.allowedHostnames = parseLines(allowedHostnamesText.value)
  void saveConfig('turnstile_global_config', turnstileForm)
}

const saveEngine = () => {
  engineForm.hardWhitelistIps = parseLines(hardWhitelistText.value)
  void saveConfig('engine_config', engineForm)
}

const onTestCf = async () => {
  testingCf.value = true
  try {
    const res = await testSecCfApi({ ...cfForm })
    if (!res || res.code !== 200 || !res.data?.connected) return
    ElMessage.success(`Cloudflare Token 校验通过（状态：${res.data.tokenStatus || 'unknown'}）`)
  } finally {
    testingCf.value = false
  }
}

const onReconcileCf = async () => {
  reconcilingCf.value = true
  try {
    const res = await reconcileSecCfApi()
    if (!res || res.code !== 200) return
    ElMessage.success(`已加入对账队列：${res.data?.queued ?? 0} 条生效封禁`)
    emit('changed')
  } finally {
    reconcilingCf.value = false
  }
}

const copyExpr = (expr) => {
  void copyToClipboard(expr, { silent: false })
}

onMounted(() => {
  void loadAll()
})
</script>
