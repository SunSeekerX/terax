<template>
  <div class="app-container space-y-2">
    <!-- 主机: 资源指标 + 磁盘 -->
    <section :class="panelClass">
      <header :class="panelHeaderClass">
        <span class="flex items-center gap-1.5 font-medium">
          <span class="i-lucide-server" />
          主机
        </span>
        <span class="rounded px-1.5 text-xs" :class="scopeBadgeClass">
          {{ server.mem?.scope === 'container' ? '容器' : '整机' }}
        </span>
        <span class="text-xs text-t-muted">
          名称
          <span class="ml-1 break-all text-t">{{ server.sys?.computerName ?? '-' }}</span>
        </span>
        <span class="text-xs text-t-muted">
          IP
          <span class="ml-1 font-mono text-t">{{ server.sys?.computerIp ?? '-' }}</span>
        </span>
        <span class="text-xs text-t-muted">
          系统
          <span class="ml-1 text-t">{{ server.sys?.osName ?? '-' }} / {{ server.sys?.osArch ?? '-' }}</span>
        </span>
        <span class="ml-auto flex items-center gap-1.5 text-xs" :class="streamState === 'live' ? 'text-green-600' : streamState === 'partial' ? 'text-orange-500' : streamState === 'error' ? 'text-red-500' : 'text-t-muted'">
          <span class="h-2 w-2 rounded-full bg-current" />
          {{ streamLabel }}
        </span>
      </header>
      <div class="space-y-2 p-2">
        <div class="grid grid-cols-[repeat(auto-fit,minmax(min(160px,100%),1fr))] gap-2">
          <!-- CPU -->
          <div class="min-w-0 rounded-md bg-t-surface-alt px-3 py-2">
            <div class="flex flex-wrap items-center justify-between gap-x-2 text-xs text-t-muted">
              <span>CPU</span>
              <span class="min-w-0 break-words">{{ server.cpu?.brand }}</span>
            </div>
            <div class="flex items-baseline gap-0.5">
              <span class="font-mono text-xl font-semibold">{{ cpuMeter.total }}</span>
              <span class="text-xs text-t-muted">%</span>
            </div>
            <div class="mt-1 flex h-1.5 gap-px overflow-hidden rounded-full bg-[var(--t-border)]">
              <div class="h-full bg-t-primary" :style="{ width: clampPct(cpuMeter.user) + '%' }" />
              <div class="h-full bg-purple-400" :style="{ width: clampPct(cpuMeter.sys) + '%' }" />
            </div>
            <div class="mt-1 flex flex-wrap gap-x-2 text-xs text-t-muted">
              <span>
                <span class="mr-1 inline-block h-2 w-2 rounded-sm bg-t-primary" />
                用户
                <span class="font-mono text-t">{{ server.cpu?.used ?? '-' }}%</span>
              </span>
              <span>
                <span class="mr-1 inline-block h-2 w-2 rounded-sm bg-purple-400" />
                系统
                <span class="font-mono text-t">{{ server.cpu?.sys ?? '-' }}%</span>
              </span>
            </div>
            <div class="text-xs text-t-muted">
              <span class="font-mono text-t">{{ server.cpu?.physicalCores ?? '-' }}</span>
              核 /
              <span class="font-mono text-t">{{ server.cpu?.cpuNum ?? '-' }}</span>
              线程
            </div>
          </div>

          <!-- 内存 -->
          <div class="min-w-0 rounded-md bg-t-surface-alt px-3 py-2">
            <div class="text-xs text-t-muted">内存</div>
            <div class="flex items-baseline gap-0.5">
              <span class="font-mono text-xl font-semibold">{{ server.mem?.usage ?? '-' }}</span>
              <span class="text-xs text-t-muted">%</span>
            </div>
            <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-[var(--t-border)]">
              <div class="h-full rounded-full" :class="meterClass(memPct)" :style="{ width: memPct + '%' }" />
            </div>
            <div class="mt-1 text-xs text-t-muted">
              已用
              <span class="font-mono text-t">{{ server.mem?.used ?? '-' }}</span>
              /
              <span class="font-mono text-t">{{ server.mem?.total ?? '-' }}</span>
              G
            </div>
            <div class="text-xs text-t-muted">
              可用
              <span class="font-mono text-t">{{ server.mem?.free ?? '-' }}</span>
              G
            </div>
          </div>

          <!-- 负载 -->
          <div class="min-w-0 rounded-md bg-t-surface-alt px-3 py-2">
            <div class="text-xs text-t-muted">Load 1 / 5 / 15</div>
            <div class="flex items-baseline gap-1.5 font-mono">
              <span class="text-xl font-semibold" :class="loadMeter.valueClass">{{ loadMeter.values[0] }}</span>
              <span class="text-sm text-t-secondary">{{ loadMeter.values[1] }}</span>
              <span class="text-sm text-t-secondary">{{ loadMeter.values[2] }}</span>
            </div>
            <div class="mt-1 text-xs text-t-muted">1 / 5 / 15 分钟平均负载</div>
          </div>

          <!-- Node V8 Heap(Go worker 无 V8 堆, 协议不适用) -->
          <div v-if="showNodeCard" class="min-w-0 rounded-md bg-t-surface-alt px-3 py-2">
            <div class="flex flex-wrap items-center justify-between gap-x-2 text-xs text-t-muted">
              <span>Heap</span>
              <span class="min-w-0 break-words">{{ nodeScopeLabel }}</span>
            </div>
            <div class="flex items-baseline gap-0.5">
              <span class="font-mono text-xl font-semibold">{{ heapPct }}</span>
              <span class="text-xs text-t-muted">%</span>
            </div>
            <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-[var(--t-border)]">
              <div class="h-full rounded-full" :class="meterClass(heapPct)" :style="{ width: heapPct + '%' }" />
            </div>
            <div class="mt-1 text-xs text-t-muted">
              <span class="font-mono text-t">{{ formatBytes(pm.memory?.heapUsed) }}</span>
              / {{ formatBytes(pm.memory?.heapSizeLimit) }}
              <span class="ml-1.5">RSS</span>
              <span class="ml-1 font-mono text-t">{{ formatBytes(pm.memory?.rss) }}</span>
            </div>
            <div class="flex flex-wrap gap-x-2 text-xs text-t-muted">
              <span>
                External
                <span class="font-mono text-t">{{ formatBytes(pm.memory?.external) }}</span>
              </span>
              <span>
                ArrayBuffers
                <span class="font-mono text-t">{{ formatBytes(pm.memory?.arrayBuffers) }}</span>
              </span>
            </div>
          </div>

          <!-- Node 事件循环延迟 -->
          <div v-if="showNodeCard" class="min-w-0 rounded-md bg-t-surface-alt px-3 py-2">
            <div class="flex flex-wrap items-center justify-between gap-x-2 text-xs text-t-muted">
              <span>EL P99</span>
              <span class="min-w-0 break-words">{{ nodeScopeLabel }}</span>
            </div>
            <div class="flex items-baseline gap-0.5">
              <span class="font-mono text-xl font-semibold" :class="elP99 > 50 ? 'text-red-500' : ''">
                {{ elP99 }}
              </span>
              <span class="text-xs text-t-muted">ms</span>
            </div>
            <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-[var(--t-border)]">
              <div class="h-full rounded-full" :class="meterClass(elPct)" :style="{ width: elPct + '%' }" />
            </div>
            <div class="mt-1 flex flex-wrap gap-x-2 text-xs text-t-muted">
              <span>
                mean
                <span class="font-mono text-t">{{ pm.eventLoop?.mean ?? 0 }}</span>
              </span>
              <span>
                p50
                <span class="font-mono text-t">{{ pm.eventLoop?.p50 ?? 0 }}</span>
              </span>
              <span>
                max
                <span class="font-mono" :class="pm.eventLoop?.max > 200 ? 'text-red-500' : 'text-t'">
                  {{ pm.eventLoop?.max ?? 0 }}
                </span>
              </span>
              <span>ms</span>
            </div>
            <div class="text-xs text-t-muted">刻度上限 200ms</div>
          </div>
        </div>

        <!-- 磁盘: 每盘一块 -->
        <div class="grid grid-cols-[repeat(auto-fill,minmax(min(260px,100%),1fr))] gap-2">
          <div v-for="row in server.sysFiles ?? []" :key="row.dirName" class="rounded-md bg-t-surface-alt px-3 py-2">
            <div class="flex flex-wrap items-baseline gap-x-2 text-xs text-t-muted">
              <span class="i-lucide-hard-drive self-center" />
              <span class="min-w-0 break-all font-mono text-t">{{ row.dirName }}</span>
              <span>{{ row.sysTypeName }}</span>
              <span class="ml-auto min-w-0 break-all font-mono">{{ row.typeName }}</span>
            </div>
            <div class="mt-1 flex items-center gap-2">
              <div class="h-1.5 flex-1 overflow-hidden rounded-full bg-[var(--t-border)]">
                <div
                  class="h-full rounded-full"
                  :class="Number(row.usage) > 80 ? 'bg-t-danger' : 'bg-t-primary'"
                  :style="{ width: clampPct(Number(row.usage)) + '%' }"
                />
              </div>
              <span class="font-mono text-sm font-semibold" :class="Number(row.usage) > 80 ? 'text-red-500' : ''">
                {{ row.usage }}%
              </span>
            </div>
            <div class="mt-1 flex flex-wrap gap-x-3 text-xs text-t-muted">
              <span>
                已用
                <span class="font-mono text-blue-500">{{ row.used }}</span>
                GB
              </span>
              <span>
                可用
                <span class="font-mono text-green-500">{{ row.free }}</span>
                GB
              </span>
              <span>
                总
                <span class="font-mono text-t">{{ row.total }}</span>
                GB
              </span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <div class="grid grid-cols-1 gap-2 lg:grid-cols-2 xl:grid-cols-3">
      <!-- 运行状态 -->
      <section :class="panelClass" class="lg:col-span-2 xl:col-span-1">
        <header :class="panelHeaderClass">
          <span class="flex items-center gap-1.5 font-medium">
            <span class="i-lucide-activity" />
            运行状态
          </span>
          <span v-if="server.node?.version" class="text-xs text-t-muted">运行时 <span class="font-mono text-t">{{ server.node.version }}</span></span>
        </header>

        <div class="grid grid-cols-[repeat(auto-fit,minmax(min(260px,100%),1fr))] gap-2 p-2">
          <article v-for="worker in runtimeCards" :key="worker.id" class="runtime-instance min-w-0 rounded-md bg-t-surface-alt p-2">
            <div class="mb-2 flex flex-wrap items-center gap-1.5 text-sm font-medium">
              <span class="inline-block h-2 w-2 rounded-full" :class="worker.hasMetrics ? 'bg-t-success' : 'bg-t-warning'" />
              <span class="font-mono">{{ workerTabLabel(worker) }}</span>
              <span v-if="!worker.hasMetrics" class="text-xs font-normal text-t-muted">暂无指标</span>
            </div>
            <div v-if="worker.hasMetrics" class="grid grid-cols-[repeat(auto-fit,minmax(min(104px,100%),1fr))] gap-x-2 gap-y-1.5">
              <div v-for="item in worker.items" :key="item.label" class="min-w-0">
                <div :class="tileLabelClass">{{ item.label }}</div>
                <div :class="[tileValueClass, item.valueClass]">
                  {{ item.value }}
                  <span v-if="item.unit" class="text-xs font-normal text-t-muted">{{ item.unit }}</span>
                </div>
              </div>
            </div>
          </article>
          <div v-if="!runtimeCards.length" class="text-xs text-t-muted">暂无实例运行指标</div>
        </div>
      </section>

      <!-- MySQL -->
      <section :class="panelClass">
        <header :class="panelHeaderClass">
          <span class="flex items-center gap-1.5 font-medium">
            <span class="i-lucide-database" />
            MySQL
          </span>
          <span class="text-xs text-t-muted">
            版本
            <span class="ml-1 font-mono text-t">{{ mysql.version ?? '-' }}</span>
          </span>
          <span class="text-xs text-t-muted">
            运行
            <span class="ml-1 text-green-500">{{ mysql.uptime ?? '-' }}</span>
          </span>
        </header>
        <div :class="tileGridClass">
          <div v-for="item in mysqlItems" :key="item.label" :class="tileClass">
            <div :class="tileLabelClass">{{ item.label }}</div>
            <div :class="[tileValueClass, item.valueClass]">
              {{ item.value }}
              <span v-if="item.unit" class="text-xs font-normal text-t-muted">{{ item.unit }}</span>
            </div>
          </div>
        </div>
        <div class="px-2 text-xs text-t-muted">连接池</div>
        <div v-if="!mysqlPoolNames.length" class="px-2 pb-2 text-xs text-t-muted">当前实例无连接池指标</div>
        <div v-else :class="tileGridClass">
          <div v-for="name in mysqlPoolNames" :key="name" :class="tileClass">
            <div :class="tileLabelClass">{{ name }}池</div>
            <div :class="[tileValueClass, poolTextClass(pm.mysqlPools[name])]">
              {{ pm.mysqlPools[name].total - pm.mysqlPools[name].free }}
              <span class="text-xs font-normal text-t-muted">/ {{ pm.mysqlPools[name].limit }}</span>
            </div>
            <div class="mt-1 h-1 overflow-hidden rounded-full bg-[var(--t-border)]">
              <div
                class="h-full rounded-full"
                :class="pm.mysqlPools[name].free === 0 ? 'bg-t-danger' : 'bg-t-primary'"
                :style="{ width: poolPct(pm.mysqlPools[name]) + '%' }"
              />
            </div>
            <div class="mt-0.5 text-xs" :class="pm.mysqlPools[name].queued > 0 ? 'text-red-500' : 'text-t-muted'">
              当前等待 {{ formatRuntimeMetric(pm.mysqlPools[name].queued) }}
            </div>
            <div v-if="pm.mysqlPools[name].waitCount >= 0" class="mt-0.5 text-xs text-t-muted">
              累计等待 {{ formatNumber(pm.mysqlPools[name].waitCount) }} 次,
              {{ formatNumber(pm.mysqlPools[name].waitDurationMs) }} ms
            </div>
          </div>
        </div>
      </section>

      <!-- Redis -->
      <section :class="panelClass">
        <header :class="panelHeaderClass">
          <span class="flex items-center gap-1.5 font-medium">
            <span class="i-lucide-layers" />
            Redis
          </span>
          <span class="text-xs text-t-muted">
            版本
            <span class="ml-1 font-mono text-t">{{ redis.info?.redis_version ?? '-' }}</span>
          </span>
          <span class="text-xs text-t-muted">
            模式
            <span class="ml-1 text-t">{{ redis.info?.redis_mode === 'standalone' ? '单机' : '集群' }}</span>
          </span>
          <span class="text-xs text-t-muted">
            运行
            <span class="ml-1 font-mono text-green-500">{{ redis.info?.uptime_in_days ?? '-' }}</span>
            天
          </span>
        </header>
        <div :class="tileGridClass">
          <div v-for="item in redisItems" :key="item.label" :class="tileClass">
            <div :class="tileLabelClass">{{ item.label }}</div>
            <div :class="[tileValueClass, item.valueClass]">
              {{ item.value }}
              <span v-if="item.unit" class="text-xs font-normal text-t-muted">{{ item.unit }}</span>
            </div>
          </div>
        </div>
      </section>

      <!-- ClickHouse -->
      <section :class="panelClass" class="lg:col-span-2 xl:col-span-3">
        <header :class="panelHeaderClass">
          <span class="flex items-center gap-1.5 font-medium">
            <span class="i-lucide-chart-line" />
            ClickHouse
          </span>
          <span class="rounded px-1.5 text-xs" :class="clickhouseBadgeClass">
            {{ clickhouseStatus }}
          </span>
          <span class="text-xs text-t-muted">本项目业务库和语料库, 同地址合并统计</span>
        </header>
        <div :class="tileGridClass">
          <div v-for="item in clickhouseItems" :key="item.label" :class="tileClass">
            <div :class="tileLabelClass">{{ item.label }}</div>
            <div :class="[tileValueClass, item.valueClass]">{{ item.value }}</div>
          </div>
        </div>
        <div class="px-2 text-xs text-t-muted">占用最大的表 (前 5 名, 条长 = 占已统计总量比例)</div>
        <div v-if="!clickhouse.topTables?.length" class="px-2 pb-2 text-xs text-t-muted">暂无可用容量统计</div>
        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(min(240px,100%),1fr))] gap-2 p-2">
          <div
            v-for="t in clickhouse.topTables"
            :key="JSON.stringify([t.source, t.database, t.tableName])"
            :class="tileClass"
          >
            <div class="text-xs text-t-muted">{{ t.label }}</div>
            <div class="break-all font-mono text-xs text-t-secondary">{{ t.database }}.{{ t.tableName }}</div>
            <div class="flex items-baseline gap-2">
              <span class="font-mono text-base font-semibold text-purple-400">{{ formatBytes(t.bytes) }}</span>
              <span class="text-xs text-t-muted">
                <span class="font-mono text-t">{{ formatClickhouseRows(t.rows) }}</span>
                行
              </span>
            </div>
            <div class="text-xs text-t-muted">其中待清理 {{ formatBytes(t.inactiveBytes) }}</div>
            <div class="mt-1 h-1 overflow-hidden rounded-full bg-[var(--t-border)]">
              <div class="h-full rounded-full bg-purple-400" :style="{ width: tableBytesPct(t.bytes) + '%' }" />
            </div>
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-2 px-2 py-1.5">
          <span class="text-sm font-medium">业务数据库</span>
          <el-input v-model="clickhouseSearch" clearable placeholder="搜索数据库 / 表" class="field-w-64 max-w-full" />
          <el-button
            :disabled="!visibleClickhouseDatabaseKeys.length"
            :aria-expanded="allClickhouseExpanded"
            @click="toggleAllClickhouseDatabases"
          >
            {{ allClickhouseExpanded ? '收起全部数据库' : '展开全部数据库' }}
          </el-button>
        </div>
        <div v-if="clickhouse.connected && clickhouseStatus === '部分不可用'" class="px-2 pb-2 text-xs text-orange-500">
          当前总量仅包含可用实例。
        </div>
        <div v-if="!clickhouseSources.length" class="px-2 pb-2 text-xs text-t-muted">未配置 ClickHouse 实例</div>
        <div v-for="source in visibleClickhouseSources" :key="source.target" class="px-2 pb-2 max-w-[1024px]">
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded bg-t-surface-alt px-2 py-1.5 text-xs">
            <span class="font-medium">{{ source.label }}</span>
            <span :class="source.connected ? 'text-green-500' : 'text-red-500'">
              {{ source.connected ? '正常' : '不可用' }}
            </span>
            <span class="text-t-muted">
              版本
              <span class="font-mono text-t">{{ source.version || '-' }}</span>
            </span>
            <span class="text-t-muted">
              运行
              <span class="text-t">{{ source.uptime || '-' }}</span>
            </span>
            <span class="text-t-muted">{{ source.databaseCount }} 个数据库 / {{ source.tableCount }} 张表</span>
            <span class="ml-auto font-mono text-purple-400">
              {{ source.connected ? formatBytes(source.totalBytes) : '-' }}
            </span>
          </div>
          <div v-if="!source.connected" class="px-2 py-2 text-xs text-t-muted">
            此实例暂不可用, 无法读取数据库和表清单。
          </div>
          <div v-else-if="!source.databases.length" class="px-2 py-2 text-xs text-t-muted">
            {{ clickhouseSearch ? '没有匹配的数据库或表' : '暂无数据库' }}
          </div>
          <el-collapse v-model="expandedClickhouseDatabases" class="clickhouse-databases">
            <el-collapse-item
              v-for="database in source.databases"
              :key="database.database"
              :name="clickhouseDatabaseKey(source.target, database.database)"
            >
              <template #title>
                <div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1 px-2 py-1.5 text-xs">
                  <span class="break-all font-mono font-semibold">{{ database.database }}</span>
                  <span class="text-t-muted">{{ database.engine }}</span>
                  <span class="text-t-muted">
                    {{ clickhouseSearch ? `${database.tables.length} / ${database.tableCount}` : database.tableCount }}
                    张表,
                    {{
                      expandedClickhouseDatabases.includes(clickhouseDatabaseKey(source.target, database.database))
                        ? '点击收起'
                        : '点击展开'
                    }}
                  </span>
                  <span class="text-t-muted">已统计 {{ formatNumber(database.totalRows) }} 行</span>
                  <span class="ml-auto font-mono text-purple-400">{{ formatBytes(database.totalBytes) }}</span>
                </div>
              </template>
              <VirtualTable
                :data="database.tables"
                row-key="tableName"
                :max-height="360"
                class="w-full max-w-[1024px]"
                empty-text="此数据库暂无表"
              >
                <VirtualTableColumn prop="tableName" label="表名" min-width="240" show-overflow-tooltip />
                <VirtualTableColumn prop="engine" label="引擎" min-width="180" show-overflow-tooltip />
                <VirtualTableColumn label="活跃行数" min-width="110" align="right">
                  <template #default="{ row }">{{ formatClickhouseRows(row.rows) }}</template>
                </VirtualTableColumn>
                <VirtualTableColumn label="落盘占用" min-width="120" align="right">
                  <template #default="{ row }">
                    <span class="font-mono text-purple-400">{{ formatBytes(row.bytes) }}</span>
                  </template>
                </VirtualTableColumn>
                <VirtualTableColumn label="活跃占用" min-width="120" align="right">
                  <template #default="{ row }">{{ formatBytes(row.activeBytes) }}</template>
                </VirtualTableColumn>
                <VirtualTableColumn label="待清理占用" min-width="120" align="right">
                  <template #default="{ row }">{{ formatBytes(row.inactiveBytes) }}</template>
                </VirtualTableColumn>
                <VirtualTableColumn semantic="rate" label="占该库比例" min-width="110" align="right">
                  <template #default="{ row }">
                    {{ row.bytes === null ? '-' : tableBytesPct(row.bytes, database.totalBytes).toFixed(1) + '%' }}
                  </template>
                </VirtualTableColumn>
              </VirtualTable>
            </el-collapse-item>
          </el-collapse>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup name="Dashboard">
import { ref, computed } from 'vue'

import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useDashboardStream } from '@/admin/libs/use_dashboard_stream.js'
import { useUserStore } from '@/admin/store/index.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { formatBytes as fmtBytes, formatNumber, formatUptime } from '@/shared/libs/number_format.js'
import { formatRuntimeMetric, sumRuntimeMetric } from '@/admin/libs/runtime_metrics.js'
import { Decimal } from '@/shared/libs/lib.js'

const server = ref({})
const mysql = ref({})
const redis = ref({})
const clickhouse = ref({})
const rawPm = ref({}) // 当前 worker 实时 processMetrics(fallback)

// ========== 面板与指标块样式 ==========

const panelClass = 'min-w-0 rounded-lg border border-solid border-[var(--t-border)] bg-t-surface'
const panelHeaderClass =
  'flex flex-wrap items-center gap-x-3 gap-y-1 border-0 border-b border-solid border-[var(--t-border)] px-3 py-1.5 text-sm'
// 指标格不截断: 窄格或大字号档下标签/数值换行, 保证信息完整可见
const tileGridClass = 'grid grid-cols-[repeat(auto-fill,minmax(min(104px,100%),1fr))] gap-1.5 p-2'
const tileClass = 'min-w-0 rounded bg-t-surface-alt px-2 py-1.5'
const tileLabelClass = 'break-words text-xs leading-tight text-t-muted'
const tileValueClass = 'break-words font-mono text-base font-semibold leading-snug'

// ========== 实例指标 ==========

const clusterData = ref({ workers: [], metrics: {}, slots: {} })

const onlineWorkers = computed(() => (clusterData.value.workers ?? []).filter((w) => w.hasMetrics))

const workerTabLabel = (w) => {
  const pidStr = w.pid ? `:${w.pid}` : ''
  return `${w.lang}${pidStr}`
}

const jsWorkerCount = computed(() => onlineWorkers.value.filter((w) => w.lang === 'node').length)

const showNodeCard = computed(() => jsWorkerCount.value > 0)

// Heap/EL 指标块的统计范围说明
const nodeScopeLabel = computed(() => `Node ${jsWorkerCount.value} workers`)

// 聚合多 worker 指标
const aggregateMetrics = (workers, allMetrics) => {
  const mList = workers.map((w) => allMetrics[w.id]).filter(Boolean)
  if (mList.length === 0) return {}
  const count = mList.length
  const sum = (fn) => mList.reduce((s, m) => s + (fn(m) ?? 0), 0)
  const max = (fn) => Math.max(...mList.map(fn))
  const min = (fn) => Math.min(...mList.map(fn))

  const poolNames = new Set(mList.flatMap((m) => Object.keys(m.mysqlPools ?? {})))
  const pools = {}
  for (const name of poolNames) {
    pools[name] = { total: 0, free: 0, queued: 0, limit: 0, waitCount: 0, waitDurationMs: 0 }
    for (const m of mList) {
      const p = m.mysqlPools?.[name]
      if (!p) continue
      pools[name].total += p.total
      pools[name].free += p.free
      for (const field of ['queued', 'waitCount', 'waitDurationMs']) pools[name][field] = sumRuntimeMetric(pools[name][field], p[field])
      pools[name].limit += p.limit
    }
  }

  return {
    memory: {
      rss: sum((m) => m.memory.rss),
      heapUsed: sum((m) => m.memory.heapUsed),
      heapTotal: sum((m) => m.memory.heapTotal),
      external: sum((m) => m.memory.external),
      arrayBuffers: sum((m) => m.memory.arrayBuffers),
      heapSizeLimit: sum((m) => m.memory.heapSizeLimit),
    },
    cpu: { percent: Math.round(sum((m) => m.cpu.percent) * 100) / 100 },
    uptime: min((m) => m.uptime),
    handles: sum((m) => m.handles),
    eventLoop: {
      mean: Math.round(sum((m) => m.eventLoop.mean) / count),
      p50: Math.round(sum((m) => m.eventLoop.p50) / count),
      p99: max((m) => m.eventLoop.p99),
      max: max((m) => m.eventLoop.max),
    },
    mysqlPools: pools,
    mysqlServer: mList.find((m) => m.mysqlServer)?.mysqlServer ?? null,
    redis: mList.find((m) => m.redis)?.redis ?? null,
    gc: {
      majorCount: sum((m) => m.gc.majorCount),
      minorCount: sum((m) => m.gc.minorCount),
      lastPauseMs: max((m) => m.gc.lastPauseMs),
      maxPauseMs: max((m) => m.gc.maxPauseMs),
      totalPauseMs: sum((m) => m.gc.totalPauseMs),
    },
  }
}

// 公共数据库和主机指标继续使用已有聚合口径。
const pm = computed(() => {
  const cd = clusterData.value
  const workers = onlineWorkers.value

  if (workers.length === 0) return rawPm.value

  const nodeOnly = workers.filter((w) => w.lang === 'node')
  return aggregateMetrics(nodeOnly.length > 0 ? nodeOnly : workers, cd.metrics ?? {})
})

// ========== 工具函数 ==========

// DEC_20260810_064118 数值走 shared 收口; null -> '-' 留本地
const formatBytes = (bytes) => (bytes == null ? '-' : fmtBytes(bytes))

const clampPct = (value) => Math.max(0, Math.min(100, Number.isFinite(value) ? value : 0))

const meterClass = (pct) => (pct >= 80 ? 'bg-t-danger' : pct >= 60 ? 'bg-t-warning' : 'bg-t-primary')

const okBadgeClass = 'bg-green-500/15 text-green-600'
const scopeBadgeClass = computed(() =>
  server.value.mem?.scope === 'container' ? okBadgeClass : 'bg-t-surface-alt text-t-secondary',
)
const clickhouseBadgeClass = computed(() => {
  if (!clickhouse.value.connected) return 'bg-red-500/15 text-red-500'
  return clickhouseStatus.value === '部分不可用' ? 'bg-orange-500/15 text-orange-500' : okBadgeClass
})

// ========== 主机指标块 ==========

// 总占用 = 用户 + 系统, 与后端 free = 100 - used - sys 同口径
const cpuMeter = computed(() => {
  const user = Number(server.value.cpu?.used) || 0
  const sys = Number(server.value.cpu?.sys) || 0
  return { user, sys, total: (user + sys).toFixed(2) }
})

const memPct = computed(() => clampPct(Number(server.value.mem?.usage)))

const loadMeter = computed(() => {
  const la = server.value.node?.loadAvg ?? []
  return {
    values: la.length ? la.map((v) => v.toFixed(2)) : ['-', '-', '-'],
    valueClass: la[0] > 4 ? 'text-red-500' : la[0] > 2 ? 'text-orange-500' : 'text-t',
  }
})

const heapPct = computed(() => {
  const mem = pm.value.memory
  return mem?.heapSizeLimit ? clampPct(Math.round((mem.heapUsed / mem.heapSizeLimit) * 100)) : 0
})

const elP99 = computed(() => pm.value.eventLoop?.p99 ?? 0)
const elPct = computed(() => clampPct((elP99.value / 200) * 100))

// ========== Computed ==========

// Redis 命中率
const hitRate = computed(() => {
  const hits = redis.value.commandStats?.find((i) => i.name === '命中成功')?.value ?? 0
  const misses = redis.value.commandStats?.find((i) => i.name === '命中失败')?.value ?? 0
  const total = hits + misses
  return total === 0 ? '0.00' : ((hits / total) * 100).toFixed(2)
})

// 单实例运行状态
const runtimeItems = (worker, p) => {
  const common = [
    { label: '进程CPU', value: p.cpu?.percent ?? '-', unit: '%', valueClass: 'text-blue-500' },
    { label: 'RSS', value: formatBytes(p.memory?.rss), valueClass: 'text-t' },
    { label: '运行时长', value: p.uptime ? formatUptime(p.uptime) : '-', valueClass: 'text-cyan-500' },
  ]
  if (worker.lang !== 'node') return common
  return [
    ...common,
    { label: 'Heap', value: formatBytes(p.memory?.heapUsed), valueClass: 'text-t' },
    { label: 'EL P99', value: p.eventLoop?.p99 ?? 0, unit: 'ms', valueClass: p.eventLoop?.p99 > 50 ? 'text-red-500' : 'text-cyan-500' },
    { label: 'GC Major', value: p.gc?.majorCount ?? 0, valueClass: 'text-t' },
    { label: 'GC Minor', value: p.gc?.minorCount ?? 0, valueClass: 'text-t' },
    {
      label: 'GC最大暂停',
      value: p.gc?.maxPauseMs ?? 0,
      unit: 'ms',
      valueClass: p.gc?.maxPauseMs > 100 ? 'text-red-500' : 'text-t',
    },
    { label: 'GC总暂停', value: p.gc?.totalPauseMs ?? 0, unit: 'ms', valueClass: 'text-t' },
    {
      label: 'EL Max',
      value: p.eventLoop?.max ?? 0,
      unit: 'ms',
      valueClass: p.eventLoop?.max > 200 ? 'text-red-500' : p.eventLoop?.max > 50 ? 'text-orange-500' : 'text-t',
    },
    { label: 'Handles', value: p.handles ?? '-', valueClass: 'text-t' },
  ]
}
const runtimeCards = computed(() => (clusterData.value.workers ?? []).map(worker => ({
  ...worker,
  items: worker.hasMetrics ? runtimeItems(worker, clusterData.value.metrics[worker.id]) : [],
})))

// MySQL 指标(版本/运行时间在面板头)
const mysqlItems = computed(() => {
  const m = mysql.value
  const s = pm.value.mysqlServer
  return [
    {
      label: '连接数',
      value: `${m.connections ?? 0}`,
      unit: `/ ${m.maxConnections ?? 0}`,
      valueClass: getConnectClass(m.connections, m.maxConnections),
    },
    { label: '运行线程', value: m.threadsRunning ?? 0, valueClass: 'text-t' },
    { label: '累计查询', value: formatNumber(m.queries), valueClass: 'text-blue-500' },
    {
      label: '累计慢查询',
      value: m.slowQueries ?? 0,
      valueClass: 'text-blue-500',
    },
    { label: '表数量', value: m.tableCount ?? 0, valueClass: 'text-t' },
    {
      label: '累计异常连接',
      value: s?.abortedConnects ?? 0,
      valueClass: s?.abortedConnects > 0 ? 'text-red-500' : 'text-green-500',
    },
    {
      label: '累计异常断开',
      value: s?.abortedClients ?? 0,
      valueClass: s?.abortedClients > 0 ? 'text-red-500' : 'text-green-500',
    },
    {
      label: 'InnoDB行锁',
      value: s?.innodbRowLockWaits ?? 0,
      valueClass: s?.innodbRowLockWaits > 0 ? 'text-orange-500' : 'text-green-500',
    },
    { label: '行锁等待', value: s?.innodbRowLockTimeAvg ?? 0, unit: 'ms', valueClass: 'text-t' },
    {
      label: '缓冲池命中率',
      value: s?.bufferPoolHitRate ?? 0,
      unit: '%',
      valueClass:
        s?.bufferPoolHitRate < 90 ? 'text-red-500' : s?.bufferPoolHitRate < 95 ? 'text-orange-500' : 'text-green-500',
    },
    {
      label: '磁盘临时表',
      value: s?.tmpDiskTableRate ?? 0,
      unit: '%',
      valueClass:
        s?.tmpDiskTableRate > 25 ? 'text-red-500' : s?.tmpDiskTableRate > 10 ? 'text-orange-500' : 'text-green-500',
    },
  ]
})

const mysqlPoolNames = computed(() => Object.keys(pm.value.mysqlPools ?? {}))

const poolPct = (pool) => (pool.limit ? clampPct(Math.round(((pool.total - pool.free) / pool.limit) * 100)) : 0)

const poolTextClass = (pool) =>
  pool.queued > 0 ? 'text-red-500' : pool.free === 0 ? 'text-orange-500' : 'text-green-500'

// Redis 指标(版本/模式/运行时间在面板头)
const redisItems = computed(() => {
  const r = redis.value
  const rp = pm.value.redis
  const frag = rp?.fragmentationRatio ?? 0
  return [
    { label: '客户端数', value: r.info?.connected_clients, valueClass: 'text-t' },
    { label: '内存使用', value: r.info?.used_memory_human, valueClass: 'text-blue-500' },
    { label: 'Key数量', value: r.dbSize, valueClass: 'text-t' },
    { label: '命中率', value: hitRate.value, unit: '%', valueClass: getHitRateClass(hitRate.value) },
    { label: 'OPS/sec', value: formatNumber(rp?.opsPerSec), valueClass: 'text-blue-500' },
    { label: '峰值内存', value: formatBytes(rp?.usedMemoryPeak), valueClass: 'text-t' },
    {
      label: '碎片率',
      value: frag.toFixed(2),
      valueClass: frag > 2 ? 'text-red-500' : frag > 1.5 ? 'text-orange-500' : 'text-green-500',
    },
    {
      label: '阻塞客户端',
      value: rp?.blockedClients ?? 0,
      valueClass: rp?.blockedClients > 0 ? 'text-orange-500' : 'text-green-500',
    },
    { label: '网络入', value: r.info?.instantaneous_input_kbps ?? 0, unit: 'KB/s', valueClass: 'text-t' },
    { label: '网络出', value: r.info?.instantaneous_output_kbps ?? 0, unit: 'KB/s', valueClass: 'text-t' },
    {
      label: '最大内存',
      value: r.info?.maxmemory_human === '0B' ? '无限制' : r.info?.maxmemory_human,
      valueClass: 'text-t',
    },
    { label: 'AOF', value: r.info?.aof_enabled === '1' ? '开' : '关', valueClass: 'text-t' },
    { label: 'RDB 上次保存', value: r.info?.rdb_last_bgsave_status ?? '-', valueClass: 'text-t' },
    {
      label: '拒绝连接',
      value: rp?.rejectedConnections ?? 0,
      valueClass: rp?.rejectedConnections > 0 ? 'text-red-500' : 'text-green-500',
    },
  ]
})

// ClickHouse 数据库和表清单,展开状态不随轮询重置.
const clickhouseSearch = ref('')
const expandedClickhouseDatabases = ref([])
const clickhouseSources = computed(() => clickhouse.value.sources ?? [])
const clickhouseStatus = computed(() => {
  if (!clickhouse.value.connected) return '不可用'
  return clickhouseSources.value.some((source) => !source.connected) ? '部分不可用' : '正常'
})
const visibleClickhouseSources = computed(() => {
  const search = clickhouseSearch.value.trim().toLowerCase()
  if (!search) return clickhouseSources.value
  return clickhouseSources.value.map((source) => ({
    ...source,
    databases: source.databases
      .map((database) => ({
        ...database,
        tables: database.database.toLowerCase().includes(search)
          ? database.tables
          : database.tables.filter((table) => table.tableName.toLowerCase().includes(search)),
      }))
      .filter((database) => database.database.toLowerCase().includes(search) || database.tables.length),
  }))
})
const clickhouseDatabaseKey = (target, database) => JSON.stringify([target, database])
const visibleClickhouseDatabaseKeys = computed(() =>
  visibleClickhouseSources.value.flatMap((source) =>
    source.databases.map((database) => clickhouseDatabaseKey(source.target, database.database)),
  ),
)
const allClickhouseExpanded = computed(
  () =>
    visibleClickhouseDatabaseKeys.value.length > 0 &&
    visibleClickhouseDatabaseKeys.value.every((key) => expandedClickhouseDatabases.value.includes(key)),
)
const toggleAllClickhouseDatabases = () => {
  expandedClickhouseDatabases.value = allClickhouseExpanded.value ? [] : [...visibleClickhouseDatabaseKeys.value]
}
const formatClickhouseRows = (rows) => (rows === null ? '-' : formatNumber(rows))

const clickhouseItems = computed(() => {
  const c = clickhouse.value
  return [
    { label: '实例数量', value: clickhouseSources.value.length, valueClass: 'text-t' },
    { label: '数据库数量', value: c.databaseCount ?? 0, valueClass: 'text-t' },
    { label: '表数量', value: c.tableCount ?? 0, valueClass: 'text-t' },
    { label: '已统计行数', value: formatNumber(c.totalRows), valueClass: 'text-blue-500' },
    { label: '已统计落盘占用', value: formatBytes(c.totalBytes), valueClass: 'text-purple-400' },
  ]
})

const tableBytesPct = (bytes, total = clickhouse.value.totalBytes) => {
  const denominator = new Decimal(total ?? 0)
  return bytes === null || denominator.isZero()
    ? 0
    : clampPct(new Decimal(bytes).div(denominator).times(100).toNumber())
}

// ========== 样式辅助 ==========

const getConnectClass = (current, max) => {
  if (!current || !max) return 'text-t'
  const ratio = current / max
  if (ratio >= 0.8) return 'text-red-500'
  if (ratio >= 0.6) return 'text-orange-500'
  return 'text-green-500'
}

const getHitRateClass = (rate) => {
  const num = parseFloat(rate)
  if (num >= 90) return 'text-green-500'
  if (num >= 70) return 'text-orange-500'
  return 'text-red-500'
}

// ========== 数据加载 ==========

const user = useUserStore()
const applyDashboard = (data) => {
  if ('server' in data) server.value = data.server
  if ('mysql' in data) mysql.value = data.mysql
  if ('redis' in data) redis.value = data.redis
  if ('clickhouse' in data) clickhouse.value = data.clickhouse
  if ('process' in data) rawPm.value = data.process
  if ('cluster' in data) clusterData.value = data.cluster
}
const { state: streamState, label: streamLabel } = useDashboardStream(applyDashboard, { token: () => user.token, source: getBaseApi })
</script>

<style scoped>
:deep(.clickhouse-databases .el-collapse-item__header) {
  height: auto;
  min-height: 40px;
  line-height: normal;
}
</style>
