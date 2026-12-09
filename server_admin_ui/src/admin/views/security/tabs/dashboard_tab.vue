<template>
  <div class="space-y-3">
    <!-- 顶部运行状态栏（SSE 实时推送，无轮询进度条） -->
    <section class="rounded-lg border border-[var(--t-border)] bg-t-surface">
      <header class="flex flex-wrap items-center gap-2 border-b border-[var(--t-border)] px-3 py-2">
        <span class="flex items-center gap-1.5 font-medium text-t">
          <span class="i-lucide-shield-check text-[var(--el-color-primary)]" />
          整站风控实时态势
        </span>
        <el-tag :type="summary.engineEnabled !== false ? 'success' : 'info'" effect="light">
          {{ summary.engineEnabled !== false ? '防线运行中' : '引擎已暂停' }}
        </el-tag>
        <el-tag v-if="summary.circuitBreakerActive" type="danger" effect="dark">
          自动熔断已触发（非蜜罐规则降级观察）
        </el-tag>
        <span class="text-xs text-t-muted" v-if="summary.serverTime">
          最新推送（北京时间）: <span class="font-mono text-t">{{ formatDateTime(summary.serverTime) }}</span>
        </span>
        <div class="ml-auto flex items-center gap-2">
          <span
            class="flex items-center gap-1.5 text-xs"
            :class="streamState === 'live' ? 'text-[var(--el-color-success)]' : streamState === 'error' ? 'text-[var(--el-color-danger)]' : 'text-[var(--el-color-warning)]'"
          >
            <span class="h-2 w-2 rounded-full bg-current" />
            {{ streamLabel }}
          </span>
          <el-button icon="Refresh" @click="emit('refresh')">刷新快照</el-button>
          <el-popconfirm
            v-if="summary.circuitBreakerActive && hasPermi('sec:risk:edit')"
            title="确认解除 5 分钟自动封禁熔断锁并恢复策略执行？"
            width="320"
            @confirm="onResetCircuitBreaker"
          >
            <template #reference>
              <el-button type="danger" :loading="resettingCb">解除熔断</el-button>
            </template>
          </el-popconfirm>
        </div>
      </header>

      <!-- 核心 KPI 卡片（3×2 对称栅格，无孤儿卡片） -->
      <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-2.5 p-3">
        <div class="rounded-md bg-t-surface-alt px-3 py-2.5 cursor-pointer hover:ring-1 hover:ring-[var(--el-color-primary)]" @click="emit('navigate', 'ip_guard')">
          <div class="text-xs text-t-muted">当前生效封禁 IP / CIDR</div>
          <div class="mt-1 font-mono tabular-nums text-2xl font-semibold text-[var(--el-color-primary)]">
            {{ summary.activeBans ?? 0 }}
          </div>
          <div class="mt-1 text-xs text-t-secondary">L1 内存零延迟拦截 · Redis 实时同步</div>
        </div>

        <div class="rounded-md bg-t-surface-alt px-3 py-2.5 cursor-pointer hover:ring-1 hover:ring-[var(--el-color-primary)]" @click="emit('navigate', 'incidents_events')">
          <div class="text-xs text-t-muted">24h 风控命中 / 拦截</div>
          <div class="mt-1 flex items-baseline gap-1.5 font-mono tabular-nums">
            <span class="text-2xl font-semibold text-[var(--el-color-primary)]">{{ summary.events24h ?? 0 }}</span>
            <span class="text-xs text-t-muted">/ 拦截</span>
            <span class="text-base font-semibold text-[var(--el-color-danger)]">{{ summary.blocked24h ?? 0 }}</span>
          </div>
          <div class="mt-1 text-xs text-t-secondary">
            蜜罐 24h: <span class="font-mono text-[var(--el-color-primary)]">{{ summary.honeypot24h ?? 0 }}</span>
            · Webhook 探测: <span class="font-mono text-[var(--el-color-primary)]">{{ summary.webhookProbe24h ?? 0 }}</span>
          </div>
        </div>

        <div class="rounded-md bg-t-surface-alt px-3 py-2.5 cursor-pointer hover:ring-1 hover:ring-[var(--el-color-primary)]" @click="emit('navigate', 'rules_honeypot')">
          <div class="text-xs text-t-muted">5 合 1 蜜罐 & 金丝雀</div>
          <div class="mt-1 flex items-baseline gap-1.5 font-mono tabular-nums">
            <span class="text-2xl font-semibold text-[var(--el-color-primary)]">{{ summary.honeypotTotalHits ?? 0 }}</span>
            <span class="text-xs text-t-muted">累计捕获</span>
          </div>
          <div class="mt-1 text-xs text-t-secondary">
            规则 <span class="font-mono text-[var(--el-color-primary)]">{{ summary.honeypotRules ?? 0 }}</span> 条
            · 金丝雀 Key <span class="font-mono text-[var(--el-color-primary)]">{{ summary.canaryKeys ?? 0 }}</span> 个
          </div>
        </div>

        <div class="rounded-md bg-t-surface-alt px-3 py-2.5 cursor-pointer hover:ring-1 hover:ring-[var(--el-color-primary)]" @click="emit('navigate', 'incidents_events')">
          <div class="text-xs text-t-muted">待处理风控工单 / 待审返利</div>
          <div class="mt-1 flex items-baseline gap-1.5 font-mono tabular-nums">
            <span class="text-2xl font-semibold" :class="(summary.openIncidents ?? 0) > 0 ? 'text-[var(--el-color-danger)]' : 'text-[var(--el-color-success)]'">
              {{ summary.openIncidents ?? 0 }}
            </span>
            <span class="text-xs text-t-muted">/ 待审</span>
            <span class="text-base font-semibold text-[var(--el-color-warning)]">{{ summary.holdReviews ?? 0 }}</span>
          </div>
          <div class="mt-1 text-xs text-t-secondary">包含发卡多 IP 提取、同源返利、调账熔断</div>
        </div>

        <div class="rounded-md bg-t-surface-alt px-3 py-2.5">
          <div class="text-xs text-t-muted">焦油坑 (Tarpit) 并发槽位</div>
          <div class="mt-1 flex items-baseline gap-1 font-mono tabular-nums">
            <span class="text-2xl font-semibold text-cyan-600">{{ summary.tarpitActive ?? 0 }}</span>
            <span class="text-xs text-t-muted">/ {{ summary.tarpitMax ?? 150 }}</span>
          </div>
          <div class="mt-1 text-xs text-t-secondary">
            累计拖延扫描器 <span class="font-mono text-[var(--el-color-primary)]">{{ summary.tarpitTotal ?? 0 }}</span> 次
          </div>
        </div>

        <div class="rounded-md bg-t-surface-alt px-3 py-2.5 cursor-pointer hover:ring-1 hover:ring-[var(--el-color-primary)]" @click="emit('navigate', 'rules_honeypot')">
          <div class="text-xs text-t-muted">策略规则运行态</div>
          <div class="mt-1 flex items-center gap-2 font-mono tabular-nums text-sm">
            <el-tag type="success" effect="light">拦截 {{ summary.rules?.enforce ?? 0 }}</el-tag>
            <el-tag type="warning" effect="light">观察 {{ summary.rules?.observe ?? 0 }}</el-tag>
            <el-tag type="info" effect="light">停用 {{ summary.rules?.disabled ?? 0 }}</el-tag>
          </div>
          <div class="mt-1 text-xs text-t-secondary">零误伤规则默认拦截，行为规则支持灰度观察</div>
        </div>
      </div>
    </section>

    <!-- 管理员高频调账熔断锁提醒 -->
    <el-alert
      v-if="(summary.lockedAdmins || []).length > 0"
      type="error"
      show-icon
      :closable="false"
      title="检测到管理员资金调账高频熔断保护锁已激活"
    >
      <template #default>
        <div class="flex flex-wrap items-center gap-2 mt-1">
          <span>当前已锁定管理员 ID：</span>
          <el-tag v-for="aid in summary.lockedAdmins" :key="aid" type="danger" class="font-mono">
            Admin #{{ aid }}
          </el-tag>
          <el-button type="primary" plain @click="emit('navigate', 'incidents_events')">
            前往反欺诈工单核验并解锁
          </el-button>
        </div>
      </template>
    </el-alert>

    <!-- 三大子系统健康卡片：Cloudflare 联防 / RustFS WORM 审计 / AI Relay 联邦风控 -->
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-3">
      <!-- Cloudflare 边缘联防 -->
      <section class="rounded-lg border border-[var(--t-border)] bg-t-surface p-3 space-y-2">
        <div class="flex items-center justify-between">
          <span class="font-medium flex items-center gap-1.5">
            <span class="i-lucide-cloud text-[var(--el-color-primary)]" />
            Cloudflare 边缘联防
          </span>
          <el-tag :type="summary.cf?.enabled ? 'success' : 'info'" effect="light">
            {{ summary.cf?.enabled ? '已启用' : '未启用' }}
          </el-tag>
        </div>
        <div class="grid grid-cols-3 gap-2 text-center">
          <div class="rounded bg-t-surface-alt p-2">
            <div class="text-xs text-t-muted">已同步</div>
            <div class="font-mono tabular-nums text-lg font-semibold text-[var(--el-color-success)]">{{ summary.cf?.synced ?? 0 }}</div>
          </div>
          <div class="rounded bg-t-surface-alt p-2">
            <div class="text-xs text-t-muted">待推送/撤回</div>
            <div class="font-mono tabular-nums text-lg font-semibold text-[var(--el-color-warning)]">{{ summary.cf?.pending ?? 0 }}</div>
          </div>
          <div class="rounded bg-t-surface-alt p-2">
            <div class="text-xs text-t-muted">同步失败</div>
            <div class="font-mono tabular-nums text-lg font-semibold" :class="(summary.cf?.failed ?? 0) > 0 ? 'text-[var(--el-color-danger)]' : 'text-t-secondary'">
              {{ summary.cf?.failed ?? 0 }}
            </div>
          </div>
        </div>
        <div class="flex items-center justify-between text-xs text-t-secondary pt-1">
          <span>Account Custom Lists 边缘联动拦截</span>
          <el-button link type="primary" @click="emit('navigate', 'cf_turnstile')">配置联防</el-button>
        </div>
      </section>

      <!-- RustFS 异地 WORM 审计 -->
      <section class="rounded-lg border border-[var(--t-border)] bg-t-surface p-3 space-y-2">
        <div class="flex items-center justify-between">
          <span class="font-medium flex items-center gap-1.5">
            <span class="i-lucide-database-backup text-[var(--el-color-primary)]" />
            RustFS 异地 WORM 审计
          </span>
          <el-tag :type="summary.worm?.enabled ? 'success' : 'info'" effect="light">
            {{ summary.worm?.enabled ? '已启用' : '未启用' }}
          </el-tag>
        </div>
        <div class="grid grid-cols-2 gap-2 text-center">
          <div class="rounded bg-t-surface-alt p-2">
            <div class="text-xs text-t-muted">待封链记录</div>
            <div class="font-mono tabular-nums text-lg font-semibold text-[var(--el-color-primary)]">{{ summary.worm?.unsealedAudits ?? 0 }}</div>
          </div>
          <div class="rounded bg-t-surface-alt p-2">
            <div class="text-xs text-t-muted">待归档至 RustFS</div>
            <div class="font-mono tabular-nums text-lg font-semibold text-[var(--el-color-warning)]">{{ summary.worm?.unshippedAudits ?? 0 }}</div>
          </div>
        </div>
        <div class="flex items-center justify-between text-xs text-t-secondary pt-1">
          <span>桶: <span class="font-mono text-t">{{ summary.worm?.bucket || 'terax-sec-audit' }}</span></span>
          <el-button link type="primary" @click="emit('navigate', 'audit_worm')">审计与归档</el-button>
        </div>
      </section>

      <!-- AI Relay 联邦风控汇总 -->
      <section class="rounded-lg border border-[var(--t-border)] bg-t-surface p-3 space-y-2">
        <div class="flex items-center justify-between">
          <span class="font-medium flex items-center gap-1.5">
            <span class="i-lucide-cpu text-[var(--el-color-primary)]" />
            AI Relay 联邦风控视图
          </span>
          <el-tag type="primary" effect="light">只读聚合</el-tag>
        </div>
        <div class="grid grid-cols-2 gap-2 text-center">
          <div class="rounded bg-t-surface-alt p-2">
            <div class="text-xs text-t-muted">Key 多源异常待核</div>
            <div class="font-mono tabular-nums text-lg font-semibold text-[var(--el-color-primary)]">
              {{ summary.federated?.openKeySourceRisks ?? 0 }}
            </div>
          </div>
          <div class="rounded bg-t-surface-alt p-2">
            <div class="text-xs text-t-muted">对话风控观察事件</div>
            <div class="font-mono tabular-nums text-lg font-semibold text-[var(--el-color-primary)]">
              {{ summary.federated?.openContentObservations ?? 0 }}
            </div>
          </div>
        </div>
        <div class="flex items-center justify-between text-xs text-t-secondary pt-1">
          <span>已锁 Key: <span class="font-mono">{{ summary.federated?.lockedRelayKeys ?? 0 }}</span> · 阻断会话: <span class="font-mono">{{ summary.federated?.blockedRelaySessions ?? 0 }}</span></span>
          <el-button link type="primary" @click="emit('navigate', 'incidents_events')">查看事件</el-button>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { ElMessage } from 'element-plus'

import { formatDateTime } from '@/admin/libs/index.js'
import { hasPermi } from '@/admin/libs/permission.js'
import { resetSecCircuitBreakerApi } from '../http_api.js'

defineProps({
  summary: { type: Object, default: () => ({}) },
  streamState: { type: String, default: 'connecting' },
  streamLabel: { type: String, default: '正在连接' },
})

const emit = defineEmits(['navigate', 'refresh'])
const resettingCb = ref(false)

const onResetCircuitBreaker = async () => {
  resettingCb.value = true
  try {
    const res = await resetSecCircuitBreakerApi()
    if (!res || res.code !== 200) return
    ElMessage.success('已解除自动封禁熔断锁')
    emit('refresh')
  } finally {
    resettingCb.value = false
  }
}
</script>
