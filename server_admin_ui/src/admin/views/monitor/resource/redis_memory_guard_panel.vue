<template>
  <div class="flex-1 min-h-0 flex flex-col">
    <div class="flex-1 min-h-0 overflow-hidden bg-t-surface rounded-lg border flex flex-col md:flex-row">
      <SideTabNav :groups="navGroups" :active-tab="activeTab" @switch="switchTab" />
      <div class="flex-1 min-w-0 min-h-0 overflow-y-auto p-3 md:p-4 flex flex-col gap-3">
        <!-- 基础配置 -->
        <template v-if="activeTab === 'basic'">
          <AdminFilterBar :show-form="false">
            <template #quick>
              <span class="font-semibold text-[var(--el-text-color-primary)]">基础配置</span>
              <AdminStatusDot :type="levelTagType" :label="`内存压力: ${pressureText}`" />
              <span class="text-sm text-t-secondary tabular-nums">已用 {{ formatBytes(snap.usedMemory) }} / 上限 {{ limitGiB }} GiB</span>
              <span class="text-sm text-t-secondary tabular-nums">RSS {{ formatBytes(snap.usedMemoryRss) }}</span>
            </template>
            <template #headerRight>
              <el-button icon="Refresh" :loading="loading" :disabled="saving" @click="reload">刷新</el-button>
              <el-button type="primary" :loading="saving" :disabled="!ready || loading" @click="save">保存</el-button>
            </template>
          </AdminFilterBar>

          <el-form label-position="top" :disabled="formDisabled" class="admin-form-grid max-w-4xl">
            <el-form-item label="运行模式">
              <el-radio-group v-model="form.mode">
                <el-radio-button value="observe">只观察</el-radio-button>
                <el-radio-button value="enforce">真正拦截</el-radio-button>
              </el-radio-group>
            </el-form-item>

            <el-form-item label="护栏开关">
              <el-switch v-model="form.enabled" active-text="开" inactive-text="关" />
            </el-form-item>

            <el-form-item label="容量上限 (GiB)">
              <el-input-number v-model="limitGiB" :min="0.5" :max="64" :step="0.5" class="!field-w-40" />
            </el-form-item>

            <el-form-item label="容量压力阈值（相对上限 0~1）">
              <div class="flex flex-wrap items-center gap-2">
                <span>紧张</span>
                <el-input-number v-model="form.softRatio" :min="0.5" :max="0.95" :step="0.01" class="!field-w-32" />
                <span>很危险</span>
                <el-input-number v-model="form.hardRatio" :min="0.51" :max="1" :step="0.01" class="!field-w-32" />
              </div>
            </el-form-item>

            <el-form-item label="整机剩余内存阈值 (MiB)">
              <div class="flex flex-wrap items-center gap-2">
                <span>开始紧</span>
                <el-input-number v-model="sysSoftMiB" :min="64" :max="65536" :step="64" class="!field-w-32" />
                <span>很危险</span>
                <el-input-number v-model="sysHardMiB" :min="32" :max="65536" :step="64" class="!field-w-32" />
              </div>
            </el-form-item>

            <el-form-item label="降载优先级门槛 (0~100)">
              <div class="flex flex-wrap items-center gap-2">
                <span>紧张门槛</span>
                <el-input-number v-model="form.softFloor" :min="0" :max="100" class="!field-w-32" />
                <span>危险门槛</span>
                <el-input-number v-model="form.hardFloor" :min="0" :max="100" class="!field-w-32" />
              </div>
            </el-form-item>
          </el-form>
        </template>

        <!-- relay: 子模块列表 -->
        <template v-else-if="activeTab === 'relay'">
          <AdminFilterBar :show-form="false">
            <template #quick>
              <span class="font-semibold text-[var(--el-text-color-primary)]">relay 中继子模块</span>
              <span class="text-sm text-t-secondary tabular-nums">共 {{ relaySubRows.length }} 项</span>
            </template>
            <template #headerRight>
              <el-button icon="Refresh" :loading="loading" :disabled="saving" @click="reload">刷新</el-button>
              <el-button type="primary" :loading="saving" :disabled="!ready || loading" @click="save">保存</el-button>
            </template>
          </AdminFilterBar>

          <div class="md:flex-1 md:min-h-0 min-w-0">
            <VirtualTable :data="relaySubRows" border row-key="id" :height="isMobile ? '80dvh' : '100%'" class="monitor-table">
              <VirtualTableColumn prop="label" label="子模块" min-width="140" show-overflow-tooltip />
              <VirtualTableColumn prop="id" label="模块标识" min-width="140">
                <template #default="{ row }"><CopyText :value="row.id" class="font-mono" nowrap /></template>
              </VirtualTableColumn>
              <VirtualTableColumn label="类型" width="100">
                <template #default="{ row }">
                  <AdminStatusDot :type="row.critical ? 'danger' : 'info'" :label="row.critical ? '关键' : '可降载'" />
                </template>
              </VirtualTableColumn>
              <VirtualTableColumn label="优先级 0~100" width="160">
                <template #default="{ row }">
                  <el-input-number
                    v-model="row.priority"
                    :min="0"
                    :max="100"
                    :step="5"
                    :disabled="row.critical || formDisabled"
                    class="!field-w-32"
                  />
                </template>
              </VirtualTableColumn>
              <VirtualTableColumn prop="allow" label="放行" width="90" align="right" show-overflow-tooltip />
              <VirtualTableColumn prop="wouldDeny" label="观察将拒" width="100" align="right" show-overflow-tooltip />
              <VirtualTableColumn prop="deny" label="已拒" width="90" align="right" show-overflow-tooltip />
            </VirtualTable>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'

import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import SideTabNav from '@/admin/components/side_tab_nav/index.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import {
  getRedisMemoryGuardConfigApi,
  getRedisMemoryGuardSnapshotApi,
  updateRedisMemoryGuardConfigApi,
} from '@/admin/libs/http_api.js'
import { formatBytes } from '@/shared/libs/number_format.js'
import * as tabRoutes from './tab_routes.js'

const route = useRoute()
const router = useRouter()
const { isMobile } = useMobile()

const loading = ref(false)
const saving = ref(false)
const ready = ref(false)
const formDisabled = computed(() => !ready.value || loading.value || saving.value)
const activeTab = computed(() => tabRoutes.activeRedisGuardTab(route.path))
const form = reactive({
  enabled: true,
  mode: 'observe',
  softRatio: 0.9,
  hardRatio: 0.98,
  softFloor: 20,
  hardFloor: 50,
  criticalFloor: 90,
  sampleIntervalMs: 2000,
  sampleTimeoutMs: 500,
  staleAfterMs: 10000,
  bgsaveLiftRatio: 0.9,
})
const limitGiB = ref(2.5)
const sysSoftMiB = ref(512)
const sysHardMiB = ref(256)
const snap = ref({})
const relaySubRows = ref([])
let snapshotSeq = 0
let reloadPromise = null
let disposed = false

const navGroups = [
  {
    key: 'main',
    label: '配置',
    icon: 'i-lucide-settings-2',
    items: [
      { name: 'basic', label: '基础配置', icon: 'i-lucide-sliders-horizontal' },
      { name: 'relay', label: 'relay 中继', icon: 'i-lucide-waypoints' },
    ],
  },
]

const pressureText = computed(() => {
  const level = snap.value?.level
  if (level === 'hard') return '很危险'
  if (level === 'soft') return '有点紧'
  if (level === 'ok') return '正常'
  return level || '未知'
})
const levelTagType = computed(() => {
  const level = snap.value?.level
  if (level === 'hard') return 'danger'
  if (level === 'soft') return 'warning'
  return 'success'
})

const switchTab = (name) => {
  if (!tabRoutes.REDIS_GUARD_TABS.includes(name) || name === activeTab.value) return
  router.push(`${tabRoutes.RESOURCE_BASE}/redis_guard/${name}`)
}

const applyConfig = (cfg) => {
  form.enabled = cfg.enabled !== false
  form.mode = cfg.mode || 'observe'
  form.softRatio = cfg.softRatio ?? 0.9
  form.hardRatio = cfg.hardRatio ?? 0.98
  form.softFloor = cfg.softFloor ?? 20
  form.hardFloor = cfg.hardFloor ?? 50
  form.criticalFloor = cfg.criticalFloor ?? 90
  form.sampleIntervalMs = cfg.sampleIntervalMs ?? 2000
  form.sampleTimeoutMs = cfg.sampleTimeoutMs ?? 500
  form.staleAfterMs = cfg.staleAfterMs ?? 10000
  form.bgsaveLiftRatio = cfg.bgsaveLiftRatio ?? 0.9
  limitGiB.value = (Number(cfg.limitBytes) || 2684354560) / 1024 ** 3
  sysSoftMiB.value = (Number(cfg.sysAvailSoftBytes) || 512 * 1024 ** 2) / 1024 ** 2
  sysHardMiB.value = (Number(cfg.sysAvailHardBytes) || 256 * 1024 ** 2) / 1024 ** 2
}

const applySnapshot = (s, config) => {
  snap.value = s || {}
  const mods = (s && s.modules) || []
  const cfgMods = config?.modules ?? s?.config?.modules ?? {}
  relaySubRows.value = mods
    .filter((m) => !m.biz || m.biz === 'relay')
    .map((m) => {
      const ov = cfgMods[m.id] || {}
      return {
        id: m.id,
        label: m.label,
        critical: !!m.critical,
        priority: ov.priority != null ? Number(ov.priority) : m.priority,
        allow: m.allow || 0,
        deny: m.deny || 0,
        wouldDeny: m.wouldDeny || 0,
      }
    })
}

const reload = () => {
  if (disposed || saving.value) return Promise.resolve()
  if (reloadPromise) return reloadPromise
  const generation = ++snapshotSeq
  loading.value = true
  ready.value = false
  reloadPromise = (async () => {
    try {
      const [config, snapshot] = await Promise.all([getRedisMemoryGuardConfigApi(), getRedisMemoryGuardSnapshotApi()])
      if (disposed || generation !== snapshotSeq) return
      const configLoaded = config?.code === 200 && !!config.data
      const snapshotLoaded = snapshot?.code === 200 && !!snapshot.data
      if (configLoaded) applyConfig(config.data)
      if (snapshotLoaded) applySnapshot(snapshot.data, configLoaded ? config.data : undefined)
      ready.value = configLoaded && snapshotLoaded
    } finally {
      loading.value = false
      reloadPromise = null
    }
  })()
  return reloadPromise
}

const save = async () => {
  if (disposed || !ready.value || loading.value || saving.value) return
  saving.value = true
  snapshotSeq++
  const modules = {}
  for (const row of relaySubRows.value) {
    if (row.critical) continue
    modules[row.id] = { priority: Number(row.priority) || 0 }
  }
  const payload = {
    enabled: form.enabled,
    mode: form.mode,
    softRatio: form.softRatio,
    hardRatio: form.hardRatio,
    softFloor: form.softFloor,
    hardFloor: form.hardFloor,
    criticalFloor: form.criticalFloor,
    sampleIntervalMs: form.sampleIntervalMs,
    sampleTimeoutMs: form.sampleTimeoutMs,
    staleAfterMs: form.staleAfterMs,
    bgsaveLiftRatio: form.bgsaveLiftRatio,
    limitBytes: Math.round(limitGiB.value * 1024 ** 3),
    sysAvailSoftBytes: Math.round(sysSoftMiB.value * 1024 ** 2),
    sysAvailHardBytes: Math.round(sysHardMiB.value * 1024 ** 2),
    corpusMaxAccumulateBytes: 0,
    corpusMaxRecordBytes: 0,
    modules,
  }
  const res = await updateRedisMemoryGuardConfigApi(payload)
  saving.value = false
  if (disposed) return
  if (res?.code === 200) {
    ElMessage.success('已保存')
    await reload()
  } else {
    ElMessage.error(res?.message || '保存失败')
  }
}

onMounted(() => { void reload() })
onUnmounted(() => {
  disposed = true
  snapshotSeq++
})

defineExpose({ reload, loading, saving })
</script>
