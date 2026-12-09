<template>
  <Teleport to="body">
    <Transition name="overlay-fade">
      <div v-if="backendUnavailable" class="backend-overlay dialog-mask-lock">
        <div
          class="dialog-mask-lock-panel max-w-md w-full mx-4 p-8 rounded-xl flex flex-col max-h-[calc(100dvh-2rem)]"
          style="background: #16213e; border: 1px solid rgba(15, 52, 96, 0.5)"
        >
          <div class="text-center mb-8 shrink-0">
            <div
              class="w-16 h-16 mx-auto mb-4 rounded-full flex items-center justify-center"
              :style="{ background: recovered ? 'rgba(34, 197, 94, 0.1)' : 'rgba(239, 68, 68, 0.1)' }"
            >
              <Icon
                :icon="recovered ? 'lucide:circle-check' : 'lucide:triangle-alert'"
                class="w-8 h-8"
                :style="{ color: recovered ? '#4ade80' : '#f87171' }"
              />
            </div>
            <h1 style="font-size: calc(var(--admin-font-reference, 14px) + 6px); font-weight: 600; margin-bottom: 8px">
              {{ recovered ? '连接已恢复' : '暂时无法连接服务' }}
            </h1>
            <div class="min-h-16 flex items-center justify-center" aria-live="polite">
            <p v-if="recovered" class="m-0" style="font-size: var(--admin-font-reference, 14px); color: #9ca3af">
              {{ autoRecovered ? '正在返回页面,数据可能已过期,请按需手动刷新' : '正在返回页面...' }}
            </p>
            <p v-else class="m-0" style="font-size: var(--admin-font-reference, 14px); color: #9ca3af">
              正在自动重连
              <span
                class="inline-flex items-center gap-1 mx-1 px-2 rounded"
                style="padding-top: 2px; padding-bottom: 2px; background: rgba(255, 255, 255, 0.06)"
              >
                <span class="w-2 h-2 rounded-full inline-block" :style="{ background: current.color }" />
                {{ current.label }}
              </span>
              ，也可以选择下方其他线路。
            </p>
            </div>
          </div>

          <div class="min-h-0 overflow-y-auto" style="display: flex; flex-direction: column; gap: 8px; margin-bottom: 16px">
            <button
              v-for="item of backendConfig.BACKEND_OPTIONS"
              :key="item.id"
              @click="switchTo(item.id)"
              class="backend-btn shrink-0"
              :class="{ active: item.id === current.id }"
              :disabled="busy"
            >
              <span class="w-2.5 h-2.5 rounded-full flex-shrink-0" :style="{ background: item.color }" />
              <!-- 竖排 label/URL:窄屏 URL 较长,与右侧状态同行会挤爆,min-w-0 + truncate 让它自行截断 -->
              <span class="flex flex-col min-w-0" style="flex: 1">
                <span class="flex items-center gap-1.5">
                  {{ item.label }}
                  <span v-if="item.id === current.id" style="font-size: calc(var(--admin-font-reference, 14px) - 2px); color: #6b7280">(当前)</span>
                </span>
                <span class="truncate" style="font-size: calc(var(--admin-font-reference, 14px) - 2px); color: #6b7280">{{ getUrl(item) }}</span>
              </span>
              <!-- 常驻转圈表达"正在持续监测",不显延迟/不可用文字(逐行摆状态词反而让用户去读去比对).
                   不绑单轮 probing:连接被拒时一轮探测只有几毫秒,绑上去等于永远看不见 -->
              <Icon v-if="isAlive(item)" icon="lucide:check" class="w-3.5 h-3.5 flex-shrink-0" style="color: #4ade80" />
              <Icon
                v-else
                icon="lucide:loader-circle"
                class="w-3.5 h-3.5 flex-shrink-0 animate-spin"
                style="color: #6b7280"
              />
            </button>
          </div>

          <!-- 自动探测在后台持续跑,按钮上带出下一轮倒计时,用户知道不点也会自己恢复 -->
          <button @click="retry" class="retry-btn h-11 shrink-0" :disabled="busy">
            <Icon v-if="retrying" icon="lucide:loader-circle" class="w-4 h-4 animate-spin" />
            {{ retrying ? '连接中...' : '立即重试' }}
            <span v-if="!retrying && !recovered" style="opacity: 0.6">({{ countdown }}s)</span>
          </button>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import * as backendConfig from '@/shared/libs/backend_config.js'
import { sanitizeAdminRedirect } from '@/admin/libs/auth.js'
import { useSettingsStore } from '@/admin/store/index.js'
import { backendUnavailable } from '@/shared/libs/backend_state.js'
import { env } from '@/shared/libs/env.js'

const route = useRoute()
const router = useRouter()
const settingsStore = useSettingsStore()

const isProd = env.appEnv === 'production'

// 探测间隔退避(秒):开局密集(比浮动坞测速的 30s 灵敏得多,抖动恢复几乎无感),连续失败后拉长封顶 15s--
// 停机发布可能持续十几分钟,固定 3s 会持续打上百次无效请求;停留在最后一档不再增长,恢复后最多等 15s
const PROBE_STEPS = [3, 3, 3, 5, 5, 8, 8, 15]
// 探测到恢复后停留时长,让用户看清"已恢复"再跳转
const RECOVER_DELAY = 1500
// 手动操作的 loading 最短可见时长,见 attempt
const MIN_SPIN = 450

const getBackendUrl = (item) => {
  const path = isProd ? item.prodPath : item.devPath
  return location.origin + path
}

const getUrl = (item) => {
  if (item.id === backendConfig.backendId.value && backendConfig.customUrl.value) return backendConfig.customUrl.value
  return getBackendUrl(item)
}

const current = computed(
  () =>
    backendConfig.BACKEND_OPTIONS.find((b) => b.id === backendConfig.backendId.value) ||
    backendConfig.BACKEND_OPTIONS[0],
)

const retrying = ref(false)
const probing = ref(false)
const probeCount = ref(0)
const countdown = ref(PROBE_STEPS[0])
const recovered = ref(false)
const autoRecovered = ref(false)

// 连续失败轮数决定退避档位,超出步长表停在最后一档;手动重试视为用户要求加急,归零回到最密档
const failStreak = ref(0)
const nextInterval = () => PROBE_STEPS[Math.min(failStreak.value, PROBE_STEPS.length - 1)]

// 手动操作与恢复动画期间锁按钮;自动探测不锁,否则每轮都闪一次没法点
const busy = computed(() => retrying.value || recovered.value)

// latencyMap 的键:当前后端配了自定义地址时走 'custom'(refreshLatency 单独 ping 该地址),否则用后端 id
const statusKey = (item) =>
  item.id === backendConfig.backendId.value && backendConfig.customUrl.value ? 'custom' : item.id
// latencyMap 是全局共享态(浮动坞测速也写),蒙层弹出瞬间里面可能还是几十秒前的旧值;
// probeCount===0 表示本蒙层还没跑完一轮,此时不采信里面的数值
const isAlive = (item) => probeCount.value > 0 && backendConfig.latencyMap.value[statusKey(item)] >= 0
const currentAlive = computed(() => isAlive(current.value))

const recover = (auto = false) => {
  backendUnavailable.value = false
  // backend_error 路由是空白占位页(router.js 里 render:()=>null),必须导航到真实页面
  if (route.path === '/admin/backend_error') {
    const raw = Array.isArray(route.query.redirect) ? route.query.redirect[0] : route.query.redirect
    router.replace(sanitizeAdminRedirect(raw))
    return
  }
  // 手动重试/切后端是用户显式动作,reload 拿到干净状态;自动恢复不 reload,见 markRecovered
  if (!auto) location.reload()
}

// 探测到当前后端恢复:显示成功态短暂停留后放行;不自动切后端(切后端会改写用户的后端偏好,属于用户决策)
// auto=true 是自动探测触发:蒙层直接盖在业务页上时(非 backend_error 路由)只收起蒙层不整页 reload--
// 用户没做任何操作,reload 会毁掉页面上未提交的表单输入;页面数据陈旧由用户自行刷新,恢复提示里说明
const markRecovered = (auto = false) => {
  if (recovered.value) return
  recovered.value = true
  // 只有"盖在业务页上且自动恢复"才不 reload,需提示数据陈旧;占位路由上是重新导航,页面本来就是新拉的
  autoRecovered.value = auto && route.path !== '/admin/backend_error'
  recoverTimer = setTimeout(() => recover(auto), RECOVER_DELAY)
}

// 一轮探测:走 refreshLatencyFresh(并发 ping 全部后端 + 自定义地址;不复用在途旧轮,见其注释)
const probeOnce = async () => {
  if (probing.value || recovered.value) return
  probing.value = true
  try {
    await backendConfig.refreshLatencyFresh()
    probeCount.value++
  } finally {
    probing.value = false
  }
  if (currentAlive.value) {
    markRecovered(true)
    return
  }
  failStreak.value++
}

let tickTimer = null
let recoverTimer = null

const tick = () => {
  if (recovered.value || probing.value || retrying.value) return
  // 后台标签页暂停倒计时,切回来由 visibilitychange 立即补一轮
  if (document.hidden) return
  countdown.value--
  if (countdown.value > 0) return
  probeOnce().then(() => {
    countdown.value = nextInterval()
  })
}

// 标签页切回前台:用户在看这一页,重置退避立刻补一轮(后台期间倒计时是暂停的,不算退避进度)
const onVisible = () => {
  if (document.visibilityState !== 'visible' || !backendUnavailable.value) return
  failStreak.value = 0
  probeOnce().then(() => {
    countdown.value = nextInterval()
  })
}

const startProbing = () => {
  if (tickTimer) return
  recovered.value = false
  autoRecovered.value = false
  probeCount.value = 0
  failStreak.value = 0
  countdown.value = PROBE_STEPS[0]
  probeOnce().then(() => {
    countdown.value = nextInterval()
  })
  tickTimer = setInterval(tick, 1000)
  document.addEventListener('visibilitychange', onVisible)
}

const stopProbing = () => {
  if (tickTimer) clearInterval(tickTimer)
  tickTimer = null
  document.removeEventListener('visibilitychange', onVisible)
  // 成功态不在此清:蒙层此刻正在淡出(0.25s),清了会闪回红色错误态;下次故障由 startProbing 归零
}

watch(
  backendUnavailable,
  (unavailable) => {
    if (unavailable) startProbing()
    else stopProbing()
  },
  { immediate: true },
)

onUnmounted(() => {
  stopProbing()
  if (recoverTimer) clearTimeout(recoverTimer)
})

// 手动重试/切换统一走一轮探测后按结果判定,不再另写一份 probe
const attempt = async (id) => {
  const target = backendConfig.BACKEND_OPTIONS.find((b) => b.id === id)
  const isSwitching = id !== backendConfig.backendId.value
  retrying.value = true
  failStreak.value = 0
  countdown.value = PROBE_STEPS[0]
  // 最短可见时长:连接被拒时 ping 只要几毫秒,不垫一下按钮的"连接中"根本闪不出来,
  // 用户会以为点击没生效而反复点.Promise.all 而非串行,不额外拖慢真实探测
  await Promise.all([backendConfig.refreshLatencyFresh(), new Promise((r) => setTimeout(r, MIN_SPIN))])
  probeCount.value++
  retrying.value = false
  if (!isAlive(target)) {
    return
  }
  if (isSwitching) {
    if (backendConfig.customUrl.value) backendConfig.setCustomUrl('')
    backendConfig.setBackendId(id)
    settingsStore.backendId = id
  }
  markRecovered()
}

const switchTo = (id) => attempt(id)
const retry = () => attempt(backendConfig.backendId.value)
</script>

<style scoped>
.backend-overlay {
  position: fixed;
  inset: 0;
  z-index: 9999;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.7);
  backdrop-filter: blur(4px);
  color: #fff;
}
.overlay-fade-enter-active,
.overlay-fade-leave-active {
  transition: opacity 0.25s ease;
}
.overlay-fade-enter-from,
.overlay-fade-leave-to {
  opacity: 0;
}
.backend-btn {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 12px 16px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.08);
  background: rgba(255, 255, 255, 0.03);
  color: #d1d5db;
  font-size: var(--admin-font-reference, 14px);
  text-align: left;
  cursor: pointer;
  transition: all 0.15s;
}
.backend-btn:hover {
  background: rgba(255, 255, 255, 0.08);
  border-color: rgba(255, 255, 255, 0.15);
  color: #fff;
}
.backend-btn.active {
  background: rgba(255, 255, 255, 0.1);
  border-color: rgba(255, 255, 255, 0.2);
  color: #fff;
}
.retry-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 100%;
  padding: 10px 0;
  border-radius: 8px;
  border: none;
  background: #2563eb;
  color: #fff;
  font-size: var(--admin-font-reference, 14px);
  font-weight: 500;
  cursor: pointer;
  transition: background 0.15s;
}
.retry-btn:hover:not(:disabled) {
  background: #3b82f6;
}
.retry-btn:disabled,
.backend-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
