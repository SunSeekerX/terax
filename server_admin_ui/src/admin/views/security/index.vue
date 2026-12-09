<template>
  <AdminTabPage
    :groups="navGroups"
    :active-tab="activeTab"
    mobile-document-flow
    @switch="switchTab"
  >
    <div class="h-full min-h-0 flex flex-col">
      <DashboardTab
        v-if="activeTab === 'dashboard'"
        :summary="summary"
        :stream-state="streamState"
        :stream-label="streamLabel"
        @navigate="switchTab"
        @refresh="loadSummaryFallback"
      />
      <IpGuardTab
        v-else-if="activeTab === 'ip_guard'"
        @changed="loadSummaryFallback"
      />
      <RulesHoneypotTab
        v-else-if="activeTab === 'rules_honeypot'"
        :circuit-breaker-active="Boolean(summary.circuitBreakerActive)"
        @changed="loadSummaryFallback"
      />
      <IncidentsEventsTab
        v-else-if="activeTab === 'incidents_events'"
        :locked-admins="summary.lockedAdmins || []"
        @changed="loadSummaryFallback"
      />
      <AuditWormTab
        v-else-if="activeTab === 'audit_worm'"
        :worm-summary="summary.worm || {}"
        @changed="loadSummaryFallback"
      />
      <CfTurnstileTab
        v-else-if="activeTab === 'cf_turnstile'"
        :cf-summary="summary.cf || {}"
        @changed="loadSummaryFallback"
      />
    </div>
  </AdminTabPage>
</template>

<script setup name="SecurityRiskCenter">
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import AdminTabPage from '@/admin/components/admin_tab_page/index.vue'
import { useDashboardStream } from '@/admin/libs/use_dashboard_stream.js'
import { useUserStore } from '@/admin/store/index.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { getSecDashboardSummaryApi } from './http_api.js'
import DashboardTab from './tabs/dashboard_tab.vue'
import IpGuardTab from './tabs/ip_guard_tab.vue'
import RulesHoneypotTab from './tabs/rules_honeypot_tab.vue'
import IncidentsEventsTab from './tabs/incidents_events_tab.vue'
import AuditWormTab from './tabs/audit_worm_tab.vue'
import CfTurnstileTab from './tabs/cf_turnstile_tab.vue'

const route = useRoute()
const router = useRouter()
const user = useUserStore()

const VALID_TABS = new Set(['dashboard', 'ip_guard', 'rules_honeypot', 'incidents_events', 'audit_worm', 'cf_turnstile'])

const navGroups = [
  {
    key: 'defense',
    label: '实时防线',
    icon: 'i-lucide-shield-alert',
    items: [
      { name: 'dashboard', label: '安全态势大盘', icon: 'i-lucide-activity' },
      { name: 'ip_guard', label: 'IP 封禁与 7 层透视', icon: 'i-lucide-ban' },
      { name: 'rules_honeypot', label: '策略规则与智能蜜罐', icon: 'i-lucide-radar' },
    ],
  },
  {
    key: 'antifraud',
    label: '业务与事件',
    icon: 'i-lucide-file-warning',
    items: [
      { name: 'incidents_events', label: '反欺诈工单与事件流', icon: 'i-lucide-siren' },
    ],
  },
  {
    key: 'governance',
    label: '审计与边缘联防',
    icon: 'i-lucide-lock-keyhole',
    items: [
      { name: 'audit_worm', label: '不可篡改审计与 WORM', icon: 'i-lucide-database-backup' },
      { name: 'cf_turnstile', label: 'CF 联防 / Turnstile / 阈值', icon: 'i-lucide-cloud-cog' },
    ],
  },
]

const resolveTab = (raw) => {
  const name = typeof raw === 'string' ? raw : ''
  return VALID_TABS.has(name) ? name : 'dashboard'
}

const activeTab = ref(resolveTab(route.query.tab))
const summary = ref({})

const switchTab = (name) => {
  const next = resolveTab(name)
  if (activeTab.value === next) return
  activeTab.value = next
  router.replace({ query: { ...route.query, tab: next } }).catch(() => {})
}

watch(
  () => route.query.tab,
  (val) => {
    activeTab.value = resolveTab(val)
  },
)

const applySummary = (data) => {
  if (data && typeof data === 'object') {
    summary.value = { ...summary.value, ...data }
  }
}

const loadSummaryFallback = async () => {
  try {
    const res = await getSecDashboardSummaryApi()
    if (res?.data && typeof res.data === 'object') {
      summary.value = res.data
    }
  } catch {
    // 忽略瞬时失败，由 SSE 持续推送
  }
}

const { state: streamState, label: streamLabel } = useDashboardStream(applySummary, {
  token: () => user.token,
  source: getBaseApi,
  url: '/sec-risk/dashboard/stream',
})

onMounted(() => {
  void loadSummaryFallback()
})
</script>
