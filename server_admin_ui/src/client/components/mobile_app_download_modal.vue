<template>
  <el-dialog
    :model-value="visible"
    width="640px"
    class="tx-mobile-download-dialog"
    align-center
    append-to-body
    :close-on-click-modal="true"
    @update:model-value="$emit('update:visible', $event)"
  >
    <template #header>
      <div class="flex items-center gap-2.5">
        <img
          src="/logo.webp"
          alt="TeraX"
          class="w-7 h-7 rounded-[8px] object-contain shrink-0 shadow-sm"
        />
        <div class="min-w-0">
          <div class="font-bold text-[15px] leading-tight" style="color: var(--tx-text)">
            下载 TeraX 移动端 App
          </div>
          <div class="text-[11.5px] leading-tight mt-0.5" style="color: var(--tx-text-muted)">
            Flutter Impeller 原生引擎 · Android 客户端直连下载
          </div>
        </div>
      </div>
    </template>

    <div class="space-y-4 select-text">
      <!-- 加载中 -->
      <div
        v-if="loading"
        class="py-10 flex flex-col items-center justify-center gap-2 text-sm"
        style="color: var(--tx-text-muted)"
      >
        <Icon icon="lucide:loader-2" class="w-6 h-6 animate-spin" :style="{ color: 'var(--tx-accent)' }" />
        <span>正在读取移动端安装包信息...</span>
      </div>

      <!-- 尚未打包或清单缺失 -->
      <div
        v-else-if="loadError || !release"
        class="rounded-xl border p-5 text-center space-y-3"
        style="background: var(--tx-card); border-color: var(--tx-border);"
      >
        <div class="inline-flex items-center justify-center w-11 h-11 rounded-full mx-auto" style="background: var(--tx-accent-soft); color: var(--tx-accent);">
          <Icon icon="lucide:smartphone" class="w-5 h-5" />
        </div>
        <div class="font-semibold text-[14px]" style="color: var(--tx-text)">
          暂未检测到已发布的 Android 安装包
        </div>
        <div class="text-[12.5px] leading-relaxed max-w-md mx-auto" style="color: var(--tx-text-muted)">
          暂未获取到可用的 Android 安装包清单，请稍后点击下方按钮重新检测，或联系站点管理员确认发布源状态。
        </div>
        <div>
          <button type="button" class="tx-btn-ghost text-xs" @click="fetchRelease">
            <Icon icon="lucide:refresh-cw" class="w-3.5 h-3.5" />
            <span>重新检测</span>
          </button>
        </div>
      </div>

      <!-- 正常版本信息 + 扫码 + 下载 -->
      <template v-else>
        <div class="grid grid-cols-1 sm:grid-cols-[1fr_184px] gap-4 items-stretch">
          <!-- 左侧信息与主下载操作 -->
          <div
            class="rounded-xl border p-4 flex flex-col justify-between gap-3.5"
            style="background: var(--tx-card); border-color: var(--tx-border);"
          >
            <div class="space-y-3">
              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11.5px] font-semibold tx-mono"
                  style="background: var(--tx-accent-soft); color: var(--tx-accent);"
                >
                  <Icon icon="lucide:tag" class="w-3 h-3" />
                  v{{ release.versionFull || release.version }}
                </span>
                <span
                  class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11.5px] tx-mono border"
                  style="background: var(--tx-surface); border-color: var(--tx-border); color: var(--tx-text-secondary);"
                >
                  {{ formatBytes(release.sizeBytes) }}
                </span>
                <span
                  class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] uppercase tx-mono border"
                  style="background: var(--tx-surface); border-color: var(--tx-border); color: var(--tx-text-muted);"
                >
                  Android {{ release.abi || 'universal' }}
                </span>
              </div>

              <div class="text-[12px] space-y-1.5" style="color: var(--tx-text-secondary)">
                <div v-for="(note, idx) in releaseNotes" :key="idx" class="flex items-start gap-1.5">
                  <Icon icon="lucide:check-circle-2" class="w-3.5 h-3.5 shrink-0 mt-0.5" :style="{ color: 'var(--tx-accent)' }" />
                  <span>{{ note }}</span>
                </div>
              </div>

              <div class="text-[11.5px] space-y-1 pt-1 border-t" style="border-color: var(--tx-divider); color: var(--tx-text-muted)">
                <div>包名：<span class="tx-mono">{{ release.packageId || 'com.terax.terax_mobile' }}</span></div>
                <div v-if="release.builtAtCST || release.builtAt">
                  构建时间：<span class="tx-mono">{{ release.builtAtCST || release.builtAt }}</span>
                </div>
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-2 pt-1">
              <a
                v-if="downloadHref"
                :href="downloadHref"
                :download="safeDownloadFileName"
                rel="noopener noreferrer"
                class="tx-btn-primary no-underline flex-1 justify-center !py-2 text-[13px]"
              >
                <Icon icon="lucide:download" class="w-4 h-4" />
                <span>下载 Android APK</span>
              </a>
              <button
                type="button"
                class="tx-btn-ghost !py-2 text-[12px]"
                title="复制直链地址"
                @click="copyText(absoluteDownloadUrl, '下载链接已复制')"
              >
                <Icon icon="lucide:link" class="w-3.5 h-3.5" />
                <span>复制链接</span>
              </button>
            </div>
          </div>

          <!-- 右侧手机扫码二维码 -->
          <div
            class="rounded-xl border p-3.5 flex flex-col items-center justify-center gap-2 text-center"
            style="background: var(--tx-card); border-color: var(--tx-border);"
          >
            <div class="p-2 rounded-lg bg-white shadow-sm border border-black/10">
              <img
                v-if="qrDataUrl"
                :src="qrDataUrl"
                alt="手机扫码下载 TeraX APK"
                class="w-[136px] h-[136px] block"
              />
              <div v-else class="w-[136px] h-[136px] flex items-center justify-center text-xs text-slate-400">
                二维码生成中
              </div>
            </div>
            <div class="text-[12px] font-medium" style="color: var(--tx-text)">手机扫码直接下载</div>
            <div class="text-[11px] leading-snug" style="color: var(--tx-text-muted)">
              系统浏览器扫码后即可安装（Android 5.0+）
            </div>
          </div>
        </div>

        <!-- SHA-256 完整性校验条 -->
        <div
          v-if="safeSha256"
          class="rounded-lg border px-3 py-2 flex items-center gap-2 text-[11.5px]"
          style="background: var(--tx-input); border-color: var(--tx-border);"
        >
          <span class="font-semibold shrink-0" style="color: var(--tx-text-muted)">SHA-256</span>
          <span class="tx-mono truncate flex-1" style="color: var(--tx-text-secondary)" :title="safeSha256">
            {{ safeSha256 }}
          </span>
          <button
            type="button"
            class="tx-btn-row shrink-0 text-[11px]"
            @click="copyText(safeSha256, 'SHA-256 校验值已复制')"
          >
            <Icon icon="lucide:copy" class="w-3 h-3" />
            <span>复制</span>
          </button>
        </div>
      </template>
    </div>
  </el-dialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import QRCode from 'qrcode'
import { env } from '@/shared/libs/env.js'

const props = defineProps({
  visible: { type: Boolean, default: false },
})

defineEmits(['update:visible'])

const loading = ref(false)
const loadError = ref(false)
const release = ref(null)
const qrDataUrl = ref('')

const APK_FILENAME_RE = /^[A-Za-z0-9._-]+\.apk$/
const SHA256_HEX_RE = /^[a-f0-9]{64}$/i

const isAllowedProtocol = (protocol) => protocol === 'https:' || (env.isDev && protocol === 'http:')

const releaseBase = computed(() => {
  const raw = String(env.mobileReleaseBaseUrl || '/downloads').trim().replace(/\/+$/, '')
  if (!raw || raw.startsWith('//') || raw.includes('\\')) return '/downloads'
  if (raw.startsWith('/')) return raw
  try {
    const parsed = new URL(raw)
    return isAllowedProtocol(parsed.protocol) ? parsed.href.replace(/\/+$/, '') : '/downloads'
  } catch {
    return '/downloads'
  }
})
const releaseOrigin = computed(() => {
  try {
    return new URL(releaseBase.value, window.location.origin).origin
  } catch {
    return window.location.origin
  }
})
const manifestUrl = computed(() => `${releaseBase.value}/app_release.json`)

const safeDownloadFileName = computed(() => {
  const cand = String(release.value?.fileName || release.value?.latestFileName || '').trim()
  return APK_FILENAME_RE.test(cand) ? cand : 'terax_mobile.apk'
})

const safeSha256 = computed(() => {
  const hash = String(release.value?.sha256 || '').trim()
  return SHA256_HEX_RE.test(hash) ? hash : ''
})

const downloadHref = computed(() => {
  if (!release.value) return ''
  const raw = String(release.value.downloadUrl || '').trim()
  if (raw && !raw.startsWith('//') && !raw.includes('\\')) {
    try {
      const parsed = new URL(raw, `${releaseOrigin.value}/`)
      if (
        isAllowedProtocol(parsed.protocol) &&
        parsed.origin === releaseOrigin.value &&
        APK_FILENAME_RE.test(parsed.pathname.split('/').pop() || '')
      ) {
        return parsed.origin === window.location.origin ? parsed.pathname + parsed.search : parsed.href
      }
    } catch {
      // fall through to validated filename under releaseBase
    }
  }
  const fallbackName = String(release.value.latestFileName || release.value.fileName || '').trim()
  if (!APK_FILENAME_RE.test(fallbackName)) return ''
  return `${releaseBase.value}/${fallbackName}`
})

const absoluteDownloadUrl = computed(() => {
  if (!downloadHref.value) return ''
  try {
    const parsed = new URL(downloadHref.value, window.location.origin)
    return isAllowedProtocol(parsed.protocol) ? parsed.href : ''
  } catch {
    return ''
  }
})

const releaseNotes = computed(() => {
  if (Array.isArray(release.value?.notes) && release.value.notes.length > 0) {
    return release.value.notes
  }
  return [
    '12 大硬件品类全量图谱与变体/魔改血统库掌上检索',
    'AI 算力评估 / 游戏帧率推演 / 装机兼容 / SN 验卡工具箱',
    '10 套日夜护眼主题色板 + 高对比度与字号本地持久化',
  ]
})

function formatBytes(bytes) {
  const n = Number(bytes)
  if (!Number.isFinite(n) || n <= 0) return '未知大小'
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / (1024 * 1024)).toFixed(2)} MB`
}

async function copyText(value, successMsg) {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    ElMessage.success(successMsg)
  } catch {
    ElMessage.warning('当前浏览器不支持自动复制，请手动复制')
  }
}

async function refreshQrCode() {
  if (!absoluteDownloadUrl.value) {
    qrDataUrl.value = ''
    return
  }
  try {
    qrDataUrl.value = await QRCode.toDataURL(absoluteDownloadUrl.value, {
      width: 272,
      margin: 1,
      errorCorrectionLevel: 'M',
      color: { dark: '#0F172A', light: '#FFFFFF' },
    })
  } catch {
    qrDataUrl.value = ''
  }
}

async function fetchRelease() {
  loading.value = true
  loadError.value = false
  try {
    const resp = await fetch(`${manifestUrl.value}?t=${Date.now()}`, { cache: 'no-store' })
    if (!resp.ok) {
      release.value = null
      loadError.value = true
      return
    }
    const data = await resp.json()
    if (!data || typeof data !== 'object' || (!data.downloadUrl && !data.latestFileName)) {
      release.value = null
      loadError.value = true
      return
    }
    release.value = data
    await refreshQrCode()
  } catch {
    release.value = null
    loadError.value = true
  } finally {
    loading.value = false
  }
}

watch(
  () => props.visible,
  (open) => {
    if (open) {
      void fetchRelease()
    }
  },
)
</script>
