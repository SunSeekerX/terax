<template>
  <div class="app-container flex flex-col gap-2 md:h-full md:min-h-0" style="height: calc(100dvh - var(--admin-header-height))">
    <div class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-2">
      <el-select v-model="query.category" placeholder="全品类 (18)" clearable class="!w-[170px]" @change="fetchList">
        <el-option v-for="c in categories" :key="c.key" :label="c.label" :value="c.key" />
      </el-select>
      <el-select v-model="query.moddedOnly" placeholder="全部形态" clearable class="!w-[130px]" @change="fetchList">
        <el-option label="仅魔改卡/U" value="true" />
        <el-option label="仅原厂/标准" value="false" />
      </el-select>
      <el-input v-model="query.keyword" placeholder="搜索型号 / 芯片 / 魔改 / 别名" clearable class="!w-[240px]" @keyup.enter="fetchList" @clear="fetchList" />
      <el-button type="primary" :loading="loading" @click="fetchList">查询</el-button>
      <el-button @click="resetQuery">重置</el-button>
      <div class="ml-auto flex items-center gap-3 text-xs tabular-nums">
        <span>总计 <b class="text-blue-600">{{ total }}</b> 条</span>
        <span>品类 <b class="text-blue-600">{{ categories.length }}</b> 类</span>
      </div>
    </div>

    <div class="flex-1 min-h-0">
      <VirtualTable v-loading="loading" :data="rows" row-key="slug" border height="100%">
        <VirtualTableColumn label="封面" width="76" align="center">
          <template #default="{ row }">
            <div
              class="w-[52px] h-[36px] mx-auto rounded-md overflow-hidden border border-solid border-[var(--el-border-color-lighter)] bg-[#141b28] flex items-center justify-center cursor-pointer"
              @click="openDetail(row)"
            >
              <img v-if="row.imageUrl" :src="row.imageUrl" :alt="row.displayName" loading="lazy" class="w-full h-full object-contain p-0.5" />
              <span v-else class="text-[10px] text-slate-400 font-mono">无图</span>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="标识 Slug" prop="slug" min-width="190" sortable>
          <template #default="{ row }">
            <CopyText :value="row.slug" class="font-mono text-xs" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="品名 / 变体" prop="displayName" min-width="230" sortable>
          <template #default="{ row }">
            <div class="flex items-center gap-1.5">
              <span class="font-medium">{{ row.displayName }}</span>
              <el-tag v-if="row.isModded" type="danger" effect="plain">魔改</el-tag>
              <el-tag v-else-if="row.kind === 'variant'" type="info" effect="plain">非公</el-tag>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="品类" prop="category" width="110" sortable />
        <VirtualTableColumn label="架构 / Die" min-width="140">
          <template #default="{ row }">
            <span class="font-mono text-xs">{{ row.dieCode || '-' }} {{ row.architecture }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="天梯分" prop="tierScore" width="96" align="right" sortable semantic="count">
          <template #default="{ row }">
            <span class="font-mono tabular-nums font-semibold">{{ row.tierScore ?? '--' }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="功耗(W)" prop="tdpWatts" width="100" align="right" sortable semantic="duration">
          <template #default="{ row }">
            <span class="font-mono tabular-nums">{{ row.tdpWatts || '--' }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="参考市价" prop="refStreetCny" width="118" align="right" sortable semantic="money">
          <template #default="{ row }">
            <span v-if="row.refStreetCny > 0" class="font-mono tabular-nums font-medium">¥{{ row.refStreetCny }}</span>
            <span v-else class="text-[var(--el-text-color-placeholder)]">--</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="核心能力参数" min-width="240">
          <template #default="{ row }">
            <span class="text-xs font-mono text-[var(--el-text-color-regular)]">{{ summarizeSpecs(row) }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="操作" width="120" align="left">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">血统与详情</el-button>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <el-drawer v-model="drawerVisible" :title="activeItem?.displayName || '硬件详情'" size="520px">
      <div v-if="activeItem" class="flex flex-col gap-3 text-sm">
        <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] p-3 bg-[var(--el-fill-color-light)] flex items-center gap-3">
          <div class="w-[140px] h-[94px] shrink-0 rounded-md overflow-hidden bg-[#141b28] flex items-center justify-center border border-solid border-slate-700/60">
            <img v-if="activeItem.imageUrl" :src="activeCoverPreview" :alt="activeItem.displayName" class="w-full h-full object-contain p-1" />
            <span v-else class="text-xs text-slate-400 font-mono">暂无封面</span>
          </div>
          <div class="flex-1 min-w-0 space-y-1.5">
            <div class="text-xs text-[var(--el-text-color-secondary)] font-mono truncate">
              对象键: {{ activeItem.imageKey || '未设置' }}
            </div>
            <div class="flex items-center gap-2">
              <input ref="fileInputRef" type="file" accept="image/png,image/jpeg,image/webp,image/gif" class="hidden" @change="onFileSelected" />
              <el-button type="primary" size="small" :loading="uploading" @click="triggerUpload">
                上传 / 替换 WebP 封面
              </el-button>
            </div>
            <div class="text-[11px] text-[var(--el-text-color-secondary)]">
              支持 JPG/PNG/WebP，后端自动压缩转码 WebP 并同步至 RustFS CDN
            </div>
          </div>
        </div>
        <el-descriptions :column="2" border size="small">
          <el-descriptions-item label="Slug">{{ activeItem.slug }}</el-descriptions-item>
          <el-descriptions-item label="品类">{{ activeItem.category }}</el-descriptions-item>
          <el-descriptions-item label="形态">{{ activeItem.isModded ? `魔改 (${activeItem.modType})` : activeItem.kind }}</el-descriptions-item>
          <el-descriptions-item label="风险级别">{{ activeItem.modRiskLevel || 'none' }}</el-descriptions-item>
          <el-descriptions-item label="质保政策" :span="2">{{ activeItem.warrantyPolicy || '标准官方质保' }}</el-descriptions-item>
          <el-descriptions-item label="驱动/BIOS 说明" :span="2">{{ activeItem.driverNotes || '标准官方驱动' }}</el-descriptions-item>
        </el-descriptions>

        <div v-if="activeItem.knownPitfalls?.length">
          <div class="font-semibold mb-1 text-red-600">魔改 / 选购已知坑点</div>
          <ul class="list-disc pl-5 text-xs space-y-1">
            <li v-for="(p, i) in activeItem.knownPitfalls" :key="i">{{ p }}</li>
          </ul>
        </div>

        <div v-if="activeThermalPadRows.length" class="space-y-1.5">
          <div class="font-semibold">原厂导热垫厚度规格 ({{ activeThermalPadRows.length }} 项)</div>
          <VirtualTable :data="activeThermalPadRows" row-key="_rowKey" border max-height="220">
            <VirtualTableColumn label="散热区域" prop="zone" min-width="120" />
            <VirtualTableColumn label="厚度 (mm)" prop="thicknessMm" width="95" align="right" semantic="duration" />
            <VirtualTableColumn label="导热 (W/mK)" prop="conductivityWmk" width="105" align="right" />
            <VirtualTableColumn label="说明" prop="notes" min-width="120" />
          </VirtualTable>
        </div>

        <div class="space-y-1.5">
          <div class="font-semibold">合并后有效规格 (Prototype + Delta · {{ activeSpecRows.length }} 项)</div>
          <VirtualTable :data="activeSpecRows" row-key="key" border max-height="300">
            <VirtualTableColumn label="参数键" prop="key" min-width="140">
              <template #default="{ row }"><span class="font-mono text-xs">{{ row.key }}</span></template>
            </VirtualTableColumn>
            <VirtualTableColumn label="有效规格值" prop="value" min-width="140">
              <template #default="{ row }"><span class="font-mono text-xs">{{ row.value }}</span></template>
            </VirtualTableColumn>
            <VirtualTableColumn label="来源" prop="source" width="96" align="center">
              <template #default="{ row }">
                <el-tag :type="row.isDelta ? 'warning' : 'info'" effect="plain">{{ row.source }}</el-tag>
              </template>
            </VirtualTableColumn>
          </VirtualTable>
        </div>
        <details v-if="activeItem.deltaSpecs && Object.keys(activeItem.deltaSpecs).length" class="text-xs">
          <summary class="cursor-pointer font-semibold text-amber-600">查看 Delta 原始 JSON</summary>
          <pre class="mt-1.5 p-2.5 rounded bg-[var(--el-fill-color-light)] text-xs font-mono overflow-auto max-h-[160px]">{{ JSON.stringify(activeItem.deltaSpecs, null, 2) }}</pre>
        </details>
      </div>
    </el-drawer>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import { getCategoriesApi, listItemsApi, uploadMediaApi } from './api.js'

const loading = ref(false)
const uploading = ref(false)
const coverBust = ref(0)
const fileInputRef = ref(null)
const categories = ref([])
const rows = ref([])
const total = ref(0)
const drawerVisible = ref(false)
const activeItem = ref(null)
const query = reactive({ category: '', moddedOnly: '', keyword: '', page: 1, pageSize: 1000 })

const activeCoverPreview = computed(() => {
  const url = activeItem.value?.imageUrl || ''
  if (!url) return ''
  return coverBust.value ? `${url}${url.includes('?') ? '&' : '?'}v=${coverBust.value}` : url
})

const activeThermalPadRows = computed(() =>
  (activeItem.value?.thermalPads || []).map((pad, idx) => ({
    ...pad,
    _rowKey: `${pad.zone || 'pad'}_${idx}`,
  })),
)

const activeSpecRows = computed(() => {
  const specs = activeItem.value?.specs || {}
  const delta = activeItem.value?.deltaSpecs || {}
  return Object.entries(specs).map(([key, val]) => ({
    key,
    value: typeof val === 'object' ? JSON.stringify(val) : String(val),
    isDelta: Object.hasOwn(delta, key),
    source: Object.hasOwn(delta, key) ? 'Delta 覆写' : '原厂基准',
  }))
})

function triggerUpload() {
  fileInputRef.value?.click()
}

async function onFileSelected(ev) {
  const file = ev.target?.files?.[0]
  if (!file || !activeItem.value) return
  uploading.value = true
  try {
    const res = await uploadMediaApi(file, activeItem.value.slug, activeItem.value.kind)
    const d = res.data || {}
    activeItem.value.imageKey = d.imageKey || activeItem.value.imageKey
    activeItem.value.imageUrl = d.imageUrl || activeItem.value.imageUrl
    coverBust.value = Date.now()
    ElMessage.success(`已转码 WebP (${Math.round((d.sizeBytes || 0) / 1024)} KB) 并同步至 ${d.driver === 'rustfs' ? 'RustFS CDN' : '本地存储'}`)
    await fetchList()
  } finally {
    uploading.value = false
    if (ev.target) ev.target.value = ''
  }
}

function summarizeSpecs(row) {
  const s = row.specs || {}
  const cat = row.category || ''
  if (['gpu', 'desktop_gpu', 'laptop_gpu', 'ai_gpu', 'workstation_gpu'].includes(cat)) {
    return `${s.vram_gb || '-'}GB ${s.vram_type || ''} | ${s.memory_bandwidth_gbs || '-'} GB/s | ${s.fp16_tflops ? `FP16 ${s.fp16_tflops}T` : (s.process_nm || '-')}`
  }
  if (['cpu', 'desktop_cpu', 'laptop_cpu', 'server_cpu'].includes(cat)) {
    return `${s.socket || ''} | ${s.cores || '-'}C/${s.threads || '-'}T | ${s.l3_cache_mb ? `L3 ${s.l3_cache_mb}MB` : (s.process_nm || '-')}`
  }
  if (['mobile_soc', 'phone_soc', 'edge_soc'].includes(cat)) {
    return `${s.cpu_cluster || '-'} | ${s.gpu_model || '-'} | ${s.process_nm || '-'}`
  }
  if (cat === 'monitor') return `${s.size_inch || '-'}" | ${s.resolution || '-'} | ${s.refresh_hz || '-'}Hz ${s.panel_type || ''}`
  if (cat === 'psu') return `${s.rated_watts || '-'}W | ${s.efficiency_rating || ''} | ${s.atx_standard || ''}`
  if (cat === 'motherboard') return `${s.socket || ''} | ${s.chipset || ''} | ${s.memory_type || ''}`
  if (cat === 'ram') return `${s.capacity_gb || '-'}GB ${s.memory_type || ''} | ${s.speed_mts || '-'} MT/s | CL${s.cas_latency || '-'}`
  if (cat === 'storage') return `${s.capacity_tb ? (s.capacity_tb < 1 ? `${Math.round(s.capacity_tb * 1000)}GB` : `${s.capacity_tb}TB`) : '-'} | ${s.interface || ''} | 读 ${s.seq_read_mbs || '-'}MB/s`
  if (cat === 'cooler') return `${s.cooler_type || ''} | 解热 ${s.max_tdp_watts || '-'}W | ${s.radiator_mm ? `${s.radiator_mm}冷排` : `高 ${s.height_mm || '-'}mm`}`
  if (cat === 'pc_case') return `${s.form_factor || ''} | ${s.volume_liters ? `${s.volume_liters}L` : '-'} | 限长 ${s.max_gpu_length_mm || '-'}mm`
  return Object.entries(s).slice(0, 3).map(([k, v]) => `${k}:${v}`).join(' | ')
}

function openDetail(row) {
  activeItem.value = row
  drawerVisible.value = true
}

function resetQuery() {
  query.category = ''
  query.moddedOnly = ''
  query.keyword = ''
  fetchList()
}

async function fetchList() {
  loading.value = true
  try {
    const res = await listItemsApi(query)
    rows.value = res.data?.list || []
    total.value = res.data?.total || 0
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  const cres = await getCategoriesApi()
  categories.value = cres.data || []
  await fetchList()
})
</script>
