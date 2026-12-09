<!-- src/views/monitor/resource/index.vue -->
<template>
  <div
    class="app-container flex flex-col gap-2 min-h-0"
    :class="['tables', 'redis', 'redis_guard'].includes(viewMode) && !isMobile ? 'md:h-full md:min-h-0 md:overflow-hidden' : ''"
    :style="['tables', 'redis', 'redis_guard'].includes(viewMode) && !isMobile ? { height: 'calc(100dvh - var(--admin-header-height))' } : undefined"
  >
    <AdminFilterBar
      :quick-options="viewQuickOptions"
      :quick-value="viewMode"
      quick-label="视图"
      :show-form="viewMode === 'tables'"
      @quick-change="switchViewMode"
    >
      <template #headerRight>
        <span v-if="viewMode === 'worker'" :class="workerStreamState === 'live' ? 'text-[var(--el-color-success)]' : 'text-[var(--el-color-warning)]'">{{ workerStreamLabel }}</span>
        <template v-if="viewMode === 'tables'">
          <span v-if="tables.length" class="text-[var(--el-text-color-secondary)] tabular-nums flex flex-wrap items-center gap-x-3 gap-y-1">
            <span>共 <TableMetric :value="tables.length" /> 张表</span>
            <span>数据 <TableMetric :value="sumBig(tables, (table) => table.dataLength)" kind="bytes" /></span>
            <span>索引 <TableMetric :value="sumBig(tables, (table) => table.indexLength)" kind="bytes" /></span>
          </span>
          <el-button icon="CopyDocument" :disabled="!tables.length" @click="copyAllTables">复制全部表信息</el-button>
          <el-button icon="Refresh" :loading="tableLoading" @click="refresh">刷新</el-button>
        </template>
        <template v-else-if="viewMode !== 'redis'">
          <el-button
            icon="Refresh"
            :loading="viewMode === 'redis_guard' ? redisGuardRef?.loading : workerLoading"
            :disabled="viewMode === 'redis_guard' && redisGuardRef?.saving"
            @click="refresh"
          >刷新</el-button>
        </template>
      </template>

      <el-input
        v-model="searchText"
        placeholder="搜索表名/注释"
        aria-label="搜索表名或注释"
        clearable
        prefix-icon="Search"
        class="!field-w-56"
      />
      <el-select v-model="tableSort" filterable data-filter-ignore class="!field-w-44" aria-label="表排序" @change="applyTableSort">
        <el-option v-for="option in tableSortOptions" :key="option.value" :value="option.value" :label="option.label" />
      </el-select>
    </AdminFilterBar>

    <!-- 数据库视图 -->
    <template v-if="viewMode === 'tables'">
      <div class="md:flex-1 md:min-h-0 min-w-0">
        <VirtualTable
          ref="tablesRef"
          :data="filteredTables"
          :default-sort="{ prop: 'tableName', order: 'ascending' }"
          v-loading="tableLoading"
          border
          highlight-current-row
          class="monitor-table cursor-pointer"
          :height="isMobile ? '80dvh' : '100%'"
          row-key="tableName"
          @sort-change="handleTableSortChange"
          @row-click="openDetail"
        >
          <VirtualTableColumn label="表名" prop="tableName" sortable="custom" :sort-orders="['ascending', 'descending']" min-width="260">
            <template #default="{ row }">
              <CopyText :value="row.tableName" class="monitor-main monitor-code" nowrap />
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="引擎 / 自增值" prop="engine" sortable="custom" :sort-orders="['ascending', 'descending']" min-width="150">
            <template #default="{ row }">
              <div class="monitor-stack">
                <CopyText :value="row.engine" class="monitor-main monitor-code" nowrap />
                <div class="monitor-sub flex gap-1 min-w-0">
                  <span class="shrink-0">自增值</span>
                  <CopyText :value="row.autoIncrement" placeholder="非自增" class="monitor-number" nowrap />
                </div>
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="行数" prop="tableRows" sortable="custom" :sort-orders="['ascending', 'descending']" width="110" align="right">
            <template #default="{ row }"><TableMetric :value="row.tableRows" class="monitor-main" /></template>
          </VirtualTableColumn>
          <VirtualTableColumn
            :label="sizeSortLabel"
            :prop="sizeSortField"
            sortable="custom"
            :sort-orders="['ascending', 'descending']"
            min-width="175"
            align="right"
          >
            <template #header>
              <el-dropdown trigger="click" :persistent="false" @command="switchSizeSort" @click.stop>
                <span class="inline-flex items-center gap-0.5 cursor-pointer" @click.stop>
                  <span>{{ sizeSortLabel }}</span>
                  <span class="opacity-80" aria-hidden="true">▾</span>
                </span>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="storageBytes">按总占用排序</el-dropdown-item>
                    <el-dropdown-item command="dataLength">按数据大小排序</el-dropdown-item>
                    <el-dropdown-item command="indexLength">按索引大小排序</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </template>
            <template #default="{ row }">
              <div class="monitor-stack items-end">
                <TableMetric :value="monitorTable.storageBytes(row)" kind="bytes" class="monitor-main" />
                <div class="monitor-sub flex flex-wrap justify-end gap-x-2">
                  <span>数据 <TableMetric :value="row.dataLength" kind="bytes" /></span>
                  <span>索引 <TableMetric :value="row.indexLength" kind="bytes" /></span>
                </div>
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn label="注释" prop="tableComment" min-width="200">
            <template #default="{ row }">
              <CopyText :value="row.tableComment" placeholder="未填写表说明" nowrap />
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn align="left" class-name="table-action-cell" label="操作" width="145" :fixed="isMobile ? false : 'right'">
            <template #default="{ row }">
              <!-- DEC_20260808_125453 操作列纯 HTML button + 整格委托 机制见 admin/libs/table_popper.js -->
              <div class="table-action-row" @click="onActionClick($event, row)">
                <button type="button" :class="btn({ plain: true, type: 'primary' })" data-act="detail">详情</button>
                <button type="button" :class="btn({ plain: true })" data-act="trend">趋势</button>
              </div>
            </template>
          </VirtualTableColumn>
        </VirtualTable>
      </div>

      <!-- 趋势弹窗 -->
      <el-dialog
        v-model="trendVisible"
        :title="`${trendTableName} 大小趋势`"
        width="min(760px, calc(100vw - 24px))"
        align-center
        append-to-body
        destroy-on-close
        @closed="disposeTrendChart"
      >
        <div class="flex gap-2 mb-3">
          <el-radio-group v-model="trendDays" @change="loadTrend">
            <el-radio-button :value="1">24h</el-radio-button>
            <el-radio-button :value="7">7天</el-radio-button>
            <el-radio-button :value="30">30天</el-radio-button>
          </el-radio-group>
        </div>
        <div v-if="trendNoData" class="text-center text-t-muted py-12">暂无趋势数据，等待下次采集（每 6 小时）</div>
        <div v-else ref="trendChartRef" class="h-80 w-full" />
        <template #footer>
          <el-button @click="trendVisible = false">关闭</el-button>
        </template>
      </el-dialog>

      <!-- 详情抽屉 -->
      <AdminDetailDrawer
        v-model="drawerVisible"
        :title="currentTable || '表详情'"
        :subtitle="currentTableSubtitle"
        size="960px"
        :items="filteredTables"
        :current-item="currentTableRow"
        row-key="tableName"
        @navigate="openDetail"
      >
        <el-tabs v-model="activeTab" class="flex flex-col min-h-0 flex-1" @tab-change="onTabChange">
          <el-tab-pane label="列信息" name="columns">
            <div class="mb-2 flex items-center justify-end">
              <el-button icon="CopyDocument" :disabled="!dbColumns.length" @click="copyColumns">复制列信息</el-button>
            </div>
            <VirtualTable v-loading="columnsLoading" :data="dbColumns" height="min(460px, 56dvh)" class="monitor-table">
              <VirtualTableColumn label="列名" prop="columnName" min-width="160">
                <template #default="{ row }"><CopyText :value="row.columnName" class="font-mono" nowrap /></template>
              </VirtualTableColumn>
              <VirtualTableColumn label="类型" prop="columnType" min-width="150" show-overflow-tooltip />
              <VirtualTableColumn label="可空" prop="isNullable" width="76" show-overflow-tooltip />
              <VirtualTableColumn label="默认值" prop="columnDefault" min-width="110" show-overflow-tooltip />
              <VirtualTableColumn label="Key" prop="columnKey" width="76" show-overflow-tooltip />
              <VirtualTableColumn label="Extra" prop="extra" min-width="140" show-overflow-tooltip />
              <VirtualTableColumn label="注释" prop="columnComment" min-width="160" show-overflow-tooltip />
            </VirtualTable>
          </el-tab-pane>

          <el-tab-pane label="索引" name="indexes">
            <div class="mb-2 flex items-center justify-end">
              <el-button icon="CopyDocument" :disabled="!indexes.length" @click="copyIndexes">复制索引信息</el-button>
            </div>
            <VirtualTable v-loading="indexesLoading" :data="indexes" height="min(460px, 56dvh)" class="monitor-table">
              <VirtualTableColumn label="索引名" prop="Key_name" min-width="170">
                <template #default="{ row }"><CopyText :value="row.Key_name" class="font-mono" nowrap /></template>
              </VirtualTableColumn>
              <VirtualTableColumn label="列名" prop="Column_name" min-width="160">
                <template #default="{ row }"><CopyText :value="row.Column_name" class="font-mono" nowrap /></template>
              </VirtualTableColumn>
              <VirtualTableColumn label="唯一" width="76">
                <template #default="{ row }">{{ row.Non_unique === 0 ? 'YES' : 'NO' }}</template>
              </VirtualTableColumn>
              <VirtualTableColumn label="类型" prop="Index_type" width="110" show-overflow-tooltip />
              <VirtualTableColumn label="序号" prop="Seq_in_index" width="76" show-overflow-tooltip />
              <VirtualTableColumn label="基数" prop="Cardinality" width="110" show-overflow-tooltip />
            </VirtualTable>
          </el-tab-pane>

          <el-tab-pane label="数据" name="data">
            <AdminFilterBar class="mb-2" @submit="handleDataQuery">
              <el-select
                v-model="dataQuery.filterColumn"
                placeholder="选择列"
                clearable
                filterable
                class="!field-w-40"
                @change="onFilterColumnChange"
              >
                <el-option v-for="col in tableData.columns" :key="col" :label="col" :value="col" />
              </el-select>
              <el-input
                v-model="dataQuery.filterValue"
                placeholder="模糊匹配"
                clearable
                class="!field-w-44"
                :disabled="!dataQuery.filterColumn"
                @keyup.enter="handleDataQuery"
              />
              <el-input
                v-model="quickId"
                placeholder="ID 跳转"
                clearable
                class="!field-w-32"
                @keyup.enter="handleQuickId"
              />
              <template #actions>
                <el-button type="primary" icon="Search" native-type="submit" :disabled="!dataQuery.filterColumn">搜索</el-button>
                <el-button icon="Refresh" @click="handleDataReset">重置</el-button>
                <span v-if="tableData.total" class="text-[var(--el-text-color-secondary)] tabular-nums">共 {{ tableData.total }} 行</span>
                <el-button icon="CopyDocument" :disabled="!tableData.rows.length" @click="copyData">复制</el-button>
                <el-dropdown @command="handleExport">
                  <el-button type="warning" plain icon="Upload" :disabled="!tableData.rows.length">
                    导出
                    <el-icon class="el-icon--right"><ArrowDown /></el-icon>
                  </el-button>
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item command="json">JSON</el-dropdown-item>
                      <el-dropdown-item command="csv">CSV</el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
              </template>
            </AdminFilterBar>

            <Pagination
              v-show="tableData.total > 0"
              :total="tableData.total"
              v-model:page="dataQuery.pageNum"
              v-model:limit="dataQuery.pageSize"
              :auto-scroll="false"
              storage-key="monitor:resource"
              @pagination="loadData"
            />
            <VirtualTable
              ref="dataTableRef"
              v-loading="dataLoading"
              :data="tableData.rows"
              height="min(460px, 52dvh)"
              highlight-current-row
              class="cursor-pointer monitor-table"
              @sort-change="handleDataSortChange"
              @row-click="openRowDetail"
            >
              <VirtualTableColumn
                type="index"
                label="#"
                width="60"
                align="center"
                :index="(i) => (dataQuery.pageNum - 1) * dataQuery.pageSize + i + 1"
              />
              <VirtualTableColumn
                v-for="col in tableData.columns"
                :key="col"
                :label="col"
                :prop="col"
                min-width="150"
                show-overflow-tooltip
                sortable="custom"
                :sort-orders="['descending', 'ascending', null]"
              >
                <template #default="{ row }">
                  <span v-if="row[col] === null" class="text-[var(--el-text-color-placeholder)] italic">NULL</span>
                  <span
                    v-else-if="isJsonOrLong(row[col])"
                    class="text-[var(--el-color-primary)] cursor-pointer hover:underline"
                    @click.stop="previewCell(col, row[col])"
                  >{{ truncateText(row[col]) }}</span>
                  <span v-else>{{ row[col] }}</span>
                </template>
              </VirtualTableColumn>
            </VirtualTable>
          </el-tab-pane>

          <el-tab-pane label="建表语句" name="createSql">
            <AdminCodeViewer title="建表语句" :value="createSql" placeholder="暂无建表语句" max-height="560px" />
          </el-tab-pane>
        </el-tabs>

        <template #footer-left>
          <el-button icon="CopyDocument" :loading="fullInfoLoading" @click="copyFullInfo">复制完整信息 (给 AI)</el-button>
        </template>
        <template #footer>
          <el-button @click="drawerVisible = false">关闭</el-button>
        </template>
      </AdminDetailDrawer>

      <!-- 单元格预览 -->
      <el-dialog
        v-model="cellPreviewVisible"
        :title="cellPreviewTitle"
        width="min(760px, calc(100vw - 24px))"
        align-center
        append-to-body
        destroy-on-close
      >
        <AdminCodeViewer :title="cellPreviewTitle" :value="cellPreviewContent" default-tree max-height="60dvh" />
        <template #footer>
          <el-button @click="cellPreviewVisible = false">关闭</el-button>
        </template>
      </el-dialog>

      <!-- 行详情 -->
      <el-dialog
        v-model="rowDetailVisible"
        title="行详情"
        class="admin-dialog-table"
        width="min(1360px, calc(100vw - 48px))"
        align-center
        append-to-body
        destroy-on-close
      >
        <VirtualTable :data="rowDetailData" height="100%" class="monitor-table">
          <VirtualTableColumn label="列名" prop="column" width="240">
            <template #default="{ row }"><CopyText :value="row.column" class="font-mono" nowrap /></template>
          </VirtualTableColumn>
          <VirtualTableColumn label="值" min-width="400">
            <template #default="{ row }">
              <span v-if="row.value === null" class="text-[var(--el-text-color-placeholder)] italic">NULL</span>
              <span
                v-else-if="isJsonOrLong(row.value)"
                class="text-[var(--el-color-primary)] cursor-pointer hover:underline"
                @click="previewCell(row.column, row.value)"
              >{{ truncateText(row.value) }}</span>
              <CopyText v-else :value="row.value" />
            </template>
          </VirtualTableColumn>
        </VirtualTable>
        <template #footer>
          <el-button @click="rowDetailVisible = false">关闭</el-button>
        </template>
      </el-dialog>
    </template>

    <RedisMemoryExplorer v-if="viewMode === 'redis'" />

    <!-- Worker 视图 -->
    <template v-if="viewMode === 'worker'">
      <GoMemoryPanel v-if="libs.hasRole('admin')" :workers="wWorkers" :metrics="wMetrics" @saved="loadWorkerMetrics" />
      <div v-loading="workerLoading" class="flex flex-col gap-4">
        <div>
          <div class="text-sm font-semibold text-t-secondary mb-2">集群总览</div>
          <div class="grid grid-cols-2 md:grid-cols-5 gap-3">
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary">Workers</div>
              <div class="text-xl font-bold tabular-nums mt-0.5">
                {{ wActiveCount }}
                <span class="text-sm font-normal text-t-secondary">/ {{ wTotalCount }} 活跃</span>
              </div>
            </div>
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary">总 CPU</div>
              <div class="text-xl font-bold tabular-nums mt-0.5">{{ wTotalCpu }}%</div>
            </div>
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary">总 RSS 内存</div>
              <div class="text-xl font-bold tabular-nums mt-0.5">{{ formatMB(wTotalRss) }} MB</div>
            </div>
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary">总并发</div>
              <div class="text-xl font-bold tabular-nums mt-0.5">{{ wTotalConcurrent }}</div>
            </div>
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary">总等待</div>
              <div class="text-xl font-bold tabular-nums mt-0.5" :class="wTotalWaiting > 0 ? 'text-orange-500' : ''">
                {{ wTotalWaiting }}
              </div>
            </div>
          </div>
        </div>

        <div>
          <div v-if="wWorkers.length === 0" class="text-sm text-t-muted py-6 text-center rounded-lg border border-solid border-[var(--el-border-color-lighter)]">
            暂无在线 Worker
          </div>
          <div v-else class="grid grid-cols-1 lg:grid-cols-3 gap-4">
            <div
              v-for="worker in wWorkers"
              :key="worker.id"
              class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3 transition-opacity"
              :class="{ 'opacity-50': !worker.hasMetrics }"
            >
              <div class="flex flex-wrap items-center gap-2 mb-2">
                <AdminStatusDot
                  :type="worker.hasMetrics && worker.hasSlots ? 'success' : worker.hasMetrics ? 'warning' : 'info'"
                  :label="`W${worker.id.split('_')[0]} (${worker.pid})`"
                />
                <span class="text-sm text-t-secondary">{{ worker.lang }}</span>
                <span class="text-sm text-t-secondary truncate">{{ worker.hostname }}</span>
                <span class="text-sm text-t-secondary tabular-nums ml-auto">
                  {{ wGetMetric(worker, (m) => formatUptime(m.uptime), '-') }}
                </span>
              </div>
              <div class="grid grid-cols-2 gap-x-4 gap-y-1.5 text-sm">
                <div class="text-t-secondary">CPU</div>
                <div class="font-mono tabular-nums text-right">{{ wGetMetric(worker, (m) => m.cpu.percent + '%', '-') }}</div>
                <div class="text-t-secondary">RSS</div>
                <div class="font-mono tabular-nums text-right">{{ wGetMetric(worker, (m) => formatMB(m.memory.rss) + ' MB', '-') }}</div>
                <div class="text-t-secondary">Heap</div>
                <div class="font-mono tabular-nums text-right">
                  {{ wGetMetric(worker, (m) => formatMB(m.memory.heapUsed) + ' / ' + formatMB(m.memory.heapTotal) + ' MB', '-') }}
                </div>
                <div class="text-t-secondary">EL P99</div>
                <div
                  class="font-mono tabular-nums text-right"
                  :class="wGetMetricVal(worker, (m) => m.eventLoop?.p99, 0) > 50 ? 'text-red-500' : ''"
                >
                  {{ wGetMetric(worker, (m) => (m.eventLoop?.p99 ?? 0) + 'ms', '-') }}
                </div>
                <div class="text-t-secondary">GC (M/m)</div>
                <div class="font-mono tabular-nums text-right">
                  {{ wGetMetric(worker, (m) => (m.gc?.majorCount ?? 0) + 'M / ' + (m.gc?.minorCount ?? 0) + 'm', '-') }}
                </div>
                <div class="text-t-secondary">并发</div>
                <div class="font-mono tabular-nums text-right">{{ worker.hasSlots ? (wSlots[worker.id]?.totalConcurrent ?? 0) : '-' }}</div>
                <div class="text-t-secondary">等待</div>
                <div
                  class="font-mono tabular-nums text-right"
                  :class="(wSlots[worker.id]?.totalWaiting ?? 0) > 0 ? 'text-orange-500' : ''"
                >
                  {{ worker.hasSlots ? (wSlots[worker.id]?.totalWaiting ?? 0) : '-' }}
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Worker 趋势图 -->
        <div v-if="wWorkers.length > 0" class="flex flex-col gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-sm font-semibold text-t-secondary">趋势 (30min)</span>
            <el-radio-group v-model="wTrendMode">
              <el-radio-button value="all">全部叠加</el-radio-button>
              <el-radio-button v-for="worker in wMetricsActive" :key="worker.id" :value="worker.id">
                W{{ worker.id.split('_')[0] }}
              </el-radio-button>
            </el-radio-group>
          </div>
          <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary mb-1">事件循环延迟 (p99)</div>
              <div ref="wElChartRef" class="h-[220px] w-full" />
            </div>
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary mb-1">内存 (RSS)</div>
              <div ref="wMemChartRef" class="h-[220px] w-full" />
            </div>
            <div class="rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-3">
              <div class="text-sm text-t-secondary mb-1">MySQL 连接池 (活跃)</div>
              <div ref="wPoolChartRef" class="h-[220px] w-full" />
            </div>
          </div>
        </div>
      </div>
    </template>

    <!-- 整表共用的 1 个 tooltip + 1 个 popconfirm.必须在 v-for 之外只挂一份 -->
    <TablePopperHost />

    <!-- Redis 护栏占满工具栏下方的可用空间 -->
    <RedisMemoryGuardPanel v-if="viewMode === 'redis_guard'" ref="redisGuardRef" />
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowDown } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'

import AdminCodeViewer from '@/admin/components/admin_code_viewer.vue'
import AdminDetailDrawer from '@/admin/components/admin_detail_drawer.vue'
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import Pagination from '@/admin/components/pagination/index.vue'
import TableMetric from '@/admin/components/table_metric/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import * as libs from '@/admin/libs/index.js'
import * as monitorTable from '@/admin/libs/monitor_table.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore, useUserStore } from '@/admin/store/index.js'
import { useDashboardStream } from '@/admin/libs/use_dashboard_stream.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { applyWorkerMetrics } from './worker_metrics.js'
import { chartDarkMode, echarts, getChartColors } from '@/shared/libs/echarts.js'
import { env } from '@/shared/libs/env.js'
import * as numbers from '@/shared/libs/number_format.js'
import { createRealtimeUpdater } from '@/shared/libs/realtime_flash.js'
import GoMemoryPanel from './go_memory_panel.vue'
import RedisMemoryExplorer from './redis_memory_explorer.vue'
import RedisMemoryGuardPanel from './redis_memory_guard_panel.vue'
import * as tabRoutes from './tab_routes.js'

const { formatThousands, formatNumber, formatBytes, formatMB: mbValue, formatUptime, sumBig } = numbers
const appStore = useAppStore()
const { isMobile } = useMobile()
const route = useRoute()
const router = useRouter()
const viewQuickOptions = tabRoutes.VIEW_MODE_ITEMS.map((item) => ({ value: item.name, label: item.label }))
const viewMode = computed(() => tabRoutes.activeResourceTab(route.path))
const switchViewMode = (name) => {
  if (!tabRoutes.allTabNames.has(name) || name === viewMode.value) return
  router.push(`${tabRoutes.RESOURCE_BASE}/${name}`)
}

const { btn, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const actionHandlers = {
  detail: (row) => openDetail(row),
  trend: (row) => showTrend(row.tableName),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl) return
  event.stopPropagation()
  if (actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

const redisGuardRef = ref(null)

// ========== 数据库: 表列表 ==========
const tables = ref([])
const tableLoading = ref(false)
const searchText = ref('')
const tablesRef = ref(null)
const tableSort = ref('tableName:asc')
const sizeSortField = ref('storageBytes')
const sizeSortLabel = computed(() => ({
  storageBytes: '数据 / 索引',
  dataLength: '数据大小',
  indexLength: '索引大小',
})[sizeSortField.value] ?? '数据 / 索引')

const tableSortOptions = [
  ['tableName', '表名'],
  ['storageBytes', '总占用'],
  ['tableRows', '行数'],
  ['dataLength', '数据大小'],
  ['indexLength', '索引大小'],
  ['engine', '引擎'],
  ['autoIncrement', '自增值'],
].flatMap(([field, label]) => [
  { value: `${field}:asc`, label: `${label}升序` },
  { value: `${field}:desc`, label: `${label}降序` },
])

const applyTableSort = (value) => {
  const [prop, direction] = value.split(':')
  if (['storageBytes', 'dataLength', 'indexLength'].includes(prop)) sizeSortField.value = prop
  tablesRef.value?.sort(prop, direction === 'asc' ? 'ascending' : 'descending')
}

const switchSizeSort = (field) => {
  sizeSortField.value = field
  tableSort.value = `${field}:desc`
  nextTick(() => tablesRef.value?.sort(field, 'descending'))
}

const handleTableSortChange = ({ prop, order }) => {
  tableSort.value = `${prop}:${order === 'ascending' ? 'asc' : 'desc'}`
}

const filteredTables = computed(() => {
  const kw = searchText.value.toLowerCase()
  const matches = tables.value.filter(
    (table) => table.tableName.toLowerCase().includes(kw) || (table.tableComment && table.tableComment.toLowerCase().includes(kw)),
  )
  return monitorTable.sortTables(matches, tableSort.value)
})

const loadTables = async () => {
  tableLoading.value = true
  const res = await libs.getDbTablesApi()
  tableLoading.value = false
  if (!res) return
  resetTooltip()
  resetConfirm()
  tables.value = res.data ?? []
}

// ========== 数据库: 趋势 ==========
const trendVisible = ref(false)
const trendTableName = ref('')
const trendDays = ref(7)
const trendNoData = ref(false)
const trendChartRef = ref(null)
let trendChart = null

const showTrend = (name) => {
  trendTableName.value = name
  trendDays.value = 7
  trendNoData.value = false
  trendVisible.value = true
  nextTick(() => loadTrend())
}

const loadTrend = async () => {
  const res = await libs.getMonTableSizeTrendApi(trendTableName.value, trendDays.value)
  if (!res) return
  const data = res.data ?? []
  nextTick(() => renderTrendChart(data))
}

const renderTrendChart = (data) => {
  if (!data.length) {
    trendNoData.value = true
    return
  }
  trendNoData.value = false
  nextTick(() => {
    if (!trendChartRef.value) return
    trendChart?.dispose()
    trendChart = echarts.init(trendChartRef.value)
    const xData = data.map((point) => libs.fromUtc(point.snapshotAt).setZone(env.bizTimezone).toFormat('MM-dd HH:mm'))
    const { textColor, gridColor } = getChartColors()
    trendChart.setOption({
      tooltip: { trigger: 'axis', axisPointer: { type: 'cross' } },
      legend: { data: ['数据', '索引', '行数'], top: 0, textStyle: { color: textColor, fontSize: 14 } },
      grid: { top: 36, right: 64, bottom: 28, left: 64 },
      xAxis: { type: 'category', data: xData, axisLabel: { color: textColor } },
      yAxis: [
        { type: 'value', name: 'MB', axisLabel: { color: textColor }, splitLine: { lineStyle: { color: gridColor } } },
        {
          type: 'value',
          name: '行数',
          axisLabel: { color: textColor, formatter: (v) => formatNumber(v) },
          splitLine: { show: false },
          axisPointer: { label: { formatter: ({ value }) => formatThousands(value) } },
        },
      ],
      series: [
        { name: '数据', type: 'line', data: data.map((point) => Number(point.dataSizeMb)), itemStyle: { color: '#3b82f6' }, smooth: true },
        { name: '索引', type: 'line', data: data.map((point) => Number(point.indexSizeMb)), itemStyle: { color: '#f59e0b' }, smooth: true },
        { name: '行数', type: 'line', yAxisIndex: 1, data: data.map((point) => Number(point.tableRows)), itemStyle: { color: '#10b981' }, smooth: true },
      ],
    })
  })
}

const disposeTrendChart = () => {
  trendChart?.dispose()
  trendChart = null
}

// ========== 数据库: 详情抽屉 ==========
const drawerVisible = ref(false)
const currentTable = ref('')
const currentTableRow = computed(() => filteredTables.value.find((table) => table.tableName === currentTable.value) ?? null)
const currentTableSubtitle = computed(() => {
  const row = currentTableRow.value
  if (!row) return ''
  return [row.engine, `${formatThousands(row.tableRows)} 行`, formatBytes(monitorTable.storageBytes(row)), row.tableComment].filter(Boolean).join(' · ')
})
const activeTab = ref('columns')
let detailVersion = 0

const dbColumns = ref([])
const columnsLoading = ref(false)
const indexes = ref([])
const indexesLoading = ref(false)
const createSql = ref('')

const tableData = ref({ columns: [], rows: [], total: 0 })
const dataTableRef = ref()
const dataLoading = ref(false)
const quickId = ref('')
let dataLoaded = false

const dataQuery = reactive({
  pageNum: 1,
  pageSize: pagePref.initPageSize('monitor:resource', 100),
  orderByColumn: '',
  isAsc: '',
  filterColumn: '',
  filterValue: '',
  filterMode: '',
})

const resetDataQuery = () => {
  dataQuery.pageNum = 1
  dataQuery.pageSize = pagePref.initPageSize('monitor:resource', 100)
  dataQuery.orderByColumn = ''
  dataQuery.isAsc = ''
  dataQuery.filterColumn = ''
  dataQuery.filterValue = ''
  dataQuery.filterMode = ''
  quickId.value = ''
  dataLoaded = false
}

const resetDetail = () => {
  dbColumns.value = []
  indexes.value = []
  tableData.value = { columns: [], rows: [], total: 0 }
  createSql.value = ''
  fullInfoLoading.value = false
  resetDataQuery()
  rowDetailVisible.value = false
  cellPreviewVisible.value = false
}

const openDetail = (row) => {
  currentTable.value = row.tableName
  activeTab.value = 'columns'
  resetDetail()
  detailVersion++
  drawerVisible.value = true
  loadColumns()
}

const onTabChange = (tab) => {
  if (tab === 'columns' && !dbColumns.value.length) loadColumns()
  if (tab === 'indexes' && !indexes.value.length) loadIndexes()
  if (tab === 'data' && !dataLoaded) loadData()
  if (tab === 'createSql' && !createSql.value) loadCreateSql()
}

const loadColumns = async () => {
  columnsLoading.value = true
  const v = detailVersion
  const res = await libs.getDbColumnsApi(currentTable.value)
  if (v !== detailVersion) return
  columnsLoading.value = false
  if (res) dbColumns.value = res.data ?? []
}

const loadIndexes = async () => {
  indexesLoading.value = true
  const v = detailVersion
  const res = await libs.getDbIndexesApi(currentTable.value)
  if (v !== detailVersion) return
  indexesLoading.value = false
  if (res) indexes.value = res.data ?? []
}

const loadData = async () => {
  dataLoading.value = true
  const v = detailVersion
  const params = { ...dataQuery }
  if (!params.filterColumn) {
    delete params.filterColumn
    delete params.filterValue
    delete params.filterMode
  }
  if (!params.filterMode) delete params.filterMode
  if (!params.orderByColumn) {
    delete params.orderByColumn
    delete params.isAsc
  }
  const res = await libs.getDbDataApi(currentTable.value, params)
  if (v !== detailVersion) return
  dataLoading.value = false
  if (res) {
    tableData.value = {
      columns: res.data?.columns ?? [],
      rows: res.data?.rows ?? [],
      total: res.data?.total ?? 0,
    }
    dataLoaded = true
  }
}

const handleDataSortChange = ({ prop, order }) => {
  dataQuery.orderByColumn = order ? prop : ''
  dataQuery.isAsc = order ?? ''
  dataQuery.pageNum = 1
  loadData()
}

const handleDataQuery = () => {
  dataQuery.filterMode = ''
  dataQuery.pageNum = 1
  loadData()
}

const handleDataReset = () => {
  resetDataQuery()
  dataTableRef.value?.clearSort()
  loadData()
}

const onFilterColumnChange = () => { dataQuery.filterValue = '' }

const handleQuickId = () => {
  if (!quickId.value) return
  const pkCols = dbColumns.value.filter((col) => col.columnKey === 'PRI')
  if (pkCols.length === 0) { ElMessage.warning('该表没有主键列,无法使用 ID 跳转'); return }
  if (pkCols.length > 1) { ElMessage.warning('该表是复合主键,不支持 ID 跳转'); return }
  dataQuery.filterColumn = pkCols[0].columnName
  dataQuery.filterValue = quickId.value
  dataQuery.filterMode = 'exact'
  dataQuery.pageNum = 1
  loadData()
}

const loadCreateSql = async () => {
  const v = detailVersion
  const res = await libs.getDbCreateSqlApi(currentTable.value)
  if (v !== detailVersion) return
  if (res) createSql.value = res.data.createSql
}

// ========== 数据库: 单元格预览 / 行详情 ==========
const cellPreviewVisible = ref(false)
const cellPreviewTitle = ref('')
const cellPreviewContent = ref('')

const isJsonOrLong = (val) => {
  if (val === null || val === undefined) return false
  const str = String(val)
  return str.length > 100 || str.startsWith('{') || str.startsWith('[')
}

const truncateText = (val) => {
  const str = String(val)
  return str.length > 80 ? str.slice(0, 80) + '...' : str
}

const previewCell = (colName, val) => {
  cellPreviewTitle.value = colName
  let content = String(val)
  try {
    const parsed = JSON.parse(content)
    content = JSON.stringify(parsed, null, 2)
  } catch { /* 保留非 JSON 原始内容 */ }
  cellPreviewContent.value = content
  cellPreviewVisible.value = true
}

const rowDetailVisible = ref(false)
const rowDetailData = ref([])

const openRowDetail = (row) => {
  rowDetailData.value = tableData.value.columns.map((col) => ({ column: col, value: row[col] }))
  rowDetailVisible.value = true
}

// ========== 数据库: 导出 ==========
const handleExport = (format) => {
  const cols = tableData.value.columns
  const rows = tableData.value.rows
  if (!rows.length) return

  let content
  let filename
  let type
  if (format === 'json') {
    content = JSON.stringify(rows, null, 2)
    filename = `${currentTable.value}.json`
    type = 'application/json'
  } else {
    const escape = (v) => {
      const str = String(v ?? '')
      return str.includes(',') || str.includes('"') || str.includes('\n') ? `"${str.replace(/"/g, '""')}"` : str
    }
    const lines = [cols.join(',')]
    for (const row of rows) lines.push(cols.map((col) => escape(row[col])).join(','))
    content = '\uFEFF' + lines.join('\n')
    filename = `${currentTable.value}.csv`
    type = 'text/csv'
  }
  const blob = new Blob([content], { type })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  URL.revokeObjectURL(url)
}

// ========== 数据库: 复制 ==========
const toTextTable = (headers, rows) => {
  const lines = [headers.join(' | '), headers.map((h) => '-'.repeat(h.length)).join(' | ')]
  for (const row of rows) lines.push(headers.map((h) => String(row[h] ?? '')).join(' | '))
  return lines.join('\n')
}

const copyAllTables = () => {
  const displayHeaders = ['表名', '引擎', '行数', '数据量', '数据字节数', '索引量', '索引字节数', '自增值', '注释']
  const rows = tables.value.map((table) => ({
    表名: table.tableName,
    引擎: table.engine,
    行数: table.tableRows,
    数据量: formatBytes(table.dataLength),
    数据字节数: table.dataLength,
    索引量: formatBytes(table.indexLength),
    索引字节数: table.indexLength,
    自增值: table.autoIncrement,
    注释: table.tableComment,
  }))
  libs.copyToClipboard(toTextTable(displayHeaders, rows), { silent: true })
}

const copyColumns = () => {
  const displayHeaders = ['列名', '类型', '可空', '默认值', 'Key', 'Extra', '注释']
  const rows = dbColumns.value.map((col) => ({
    列名: col.columnName,
    类型: col.columnType,
    可空: col.isNullable,
    默认值: col.columnDefault,
    Key: col.columnKey,
    Extra: col.extra,
    注释: col.columnComment,
  }))
  libs.copyToClipboard(`Table: ${currentTable.value}\n${toTextTable(displayHeaders, rows)}`, { silent: true })
}

const copyIndexes = () => {
  const displayHeaders = ['索引名', '列名', '唯一', '类型', '序号', '基数']
  const rows = indexes.value.map((idx) => ({
    索引名: idx.Key_name,
    列名: idx.Column_name,
    唯一: idx.Non_unique === 0 ? 'YES' : 'NO',
    类型: idx.Index_type,
    序号: idx.Seq_in_index,
    基数: idx.Cardinality,
  }))
  libs.copyToClipboard(`Table: ${currentTable.value} (Indexes)\n${toTextTable(displayHeaders, rows)}`, { silent: true })
}

const copyData = () => {
  const cols = tableData.value.columns
  const rows = tableData.value.rows
  const lines = [cols.join(' | '), cols.map((col) => '-'.repeat(col.length)).join(' | ')]
  for (const row of rows) lines.push(cols.map((col) => String(row[col] ?? '')).join(' | '))
  libs.copyToClipboard(
    `Table: ${currentTable.value} (第 ${dataQuery.pageNum} 页, ${rows.length} 行 / ${tableData.value.total} 总行)\n${lines.join('\n')}`,
    { silent: true },
  )
}

const fullInfoLoading = ref(false)
const copyFullInfo = async () => {
  fullInfoLoading.value = true
  const v = detailVersion
  const name = currentTable.value
  const results = await Promise.all([
    libs.getDbColumnsApi(name),
    libs.getDbIndexesApi(name),
    libs.getDbCreateSqlApi(name),
  ])
  if (v !== detailVersion) return
  fullInfoLoading.value = false
  const [colRes, idxRes, sqlRes] = results
  if (!colRes || !idxRes || !sqlRes) return
  const colHeaders = ['列名', '类型', '可空', '默认值', 'Key', 'Extra', '注释']
  const colRows = (colRes.data ?? []).map((col) => ({
    列名: col.columnName,
    类型: col.columnType,
    可空: col.isNullable,
    默认值: col.columnDefault,
    Key: col.columnKey,
    Extra: col.extra,
    注释: col.columnComment,
  }))
  const idxHeaders = ['索引名', '列名', '唯一', '类型']
  const idxRows = (idxRes.data ?? []).map((idx) => ({
    索引名: idx.Key_name,
    列名: idx.Column_name,
    唯一: idx.Non_unique === 0 ? 'YES' : 'NO',
    类型: idx.Index_type,
  }))
  const parts = [
    `## Table: ${name}`, '',
    '### 列信息', toTextTable(colHeaders, colRows), '',
    '### 索引', toTextTable(idxHeaders, idxRows), '',
    '### 建表语句', '```sql', sqlRes.data.createSql, '```',
  ]
  libs.copyToClipboard(parts.join('\n'), { silent: true })
}

// ========== Worker ==========
const workerData = ref({ workers: [], metrics: {}, slots: {} })
const workerLoading = ref(false)

const wWorkers = computed(() => workerData.value.workers ?? [])
const wMetrics = computed(() => workerData.value.metrics ?? {})
const wSlots = computed(() => workerData.value.slots ?? {})

const wMetricsActive = computed(() => wWorkers.value.filter((worker) => worker.hasMetrics))
const wSlotsActive = computed(() => wWorkers.value.filter((worker) => worker.hasSlots))
const wActiveCount = computed(() => wMetricsActive.value.length)
const wTotalCount = computed(() => wWorkers.value.length)

const wTotalCpu = computed(() => {
  let sum = 0
  for (const worker of wMetricsActive.value) {
    const m = wMetrics.value[worker.id]
    if (m) sum += m.cpu.percent
  }
  return Math.round(sum * 100) / 100
})
const wTotalRss = computed(() => {
  let sum = 0
  for (const worker of wMetricsActive.value) {
    const m = wMetrics.value[worker.id]
    if (m) sum += m.memory.rss
  }
  return sum
})
const wTotalConcurrent = computed(() => {
  let sum = 0
  for (const worker of wSlotsActive.value) {
    const s = wSlots.value[worker.id]
    if (s) sum += s.totalConcurrent
  }
  return sum
})
const wTotalWaiting = computed(() => {
  let sum = 0
  for (const worker of wSlotsActive.value) {
    const s = wSlots.value[worker.id]
    if (s) sum += s.totalWaiting
  }
  return sum
})

const wGetMetric = (worker, fn, fallback) => {
  const m = wMetrics.value[worker.id]
  return m ? fn(m) : fallback
}
const wGetMetricVal = (worker, fn, fallback) => {
  const m = wMetrics.value[worker.id]
  return m ? fn(m) : fallback
}

const updateWorkerMetrics = createRealtimeUpdater()
const loadWorkerMetrics = async () => {
  const epoch = workerEpoch
  const revision = ++workerMetricsRevision
  workerLoading.value = true
  const res = await libs.getMonWorkerMetricsApi()
  if (epoch !== workerEpoch || revision !== workerMetricsRevision) return
  if (res?.data) updateWorkerMetrics(() => { if (epoch === workerEpoch) applyWorkerMetrics(workerData.value, res.data) })
  workerLoading.value = false
  loadWorkerTrends()
}

const workerUser = useUserStore()
let workerEpoch = 0, workerMetricsRevision = 0
const { state: workerStreamState, label: workerStreamLabel } = useDashboardStream(data => {
  if (!data.cluster) return
  workerMetricsRevision++
  const epoch = workerEpoch
  updateWorkerMetrics(() => { if (epoch === workerEpoch) applyWorkerMetrics(workerData.value, data.cluster) })
  workerLoading.value = false
  void loadWorkerTrends()
}, {
  token: () => workerUser.token,
  source: getBaseApi,
  enabled: () => viewMode.value === 'worker',
  url: '/monitor/dashboard/worker-stream',
  reset: () => { workerEpoch++; workerData.value = { workers: [], metrics: {}, slots: {} }; wTrendsData.value = {}; workerLoading.value = false },
})

// ========== Worker 趋势图 ==========
const SERIES_COLORS = ['#3b82f6', '#f59e0b', '#10b981', '#ef4444', '#8b5cf6', '#06b6d4']
const wTrendMode = ref('all')
const wTrendsData = ref({})
const wElChartRef = ref(null)
const wMemChartRef = ref(null)
const wPoolChartRef = ref(null)
let wElChart = null
let wMemChart = null
let wPoolChart = null

let workerTrendsLoading = false
const loadWorkerTrends = async () => {
  if (workerTrendsLoading) return
  workerTrendsLoading = true
  const epoch = workerEpoch
  try {
  const res = await libs.getMonTrendsApi('all')
  if (epoch === workerEpoch && res?.data) {
    wTrendsData.value = res.data
    if (wTrendMode.value !== 'all' && !res.data[wTrendMode.value]) wTrendMode.value = 'all'
    nextTick(renderWorkerTrends)
  }
  } finally { workerTrendsLoading = false }
}

const renderWorkerTrends = () => {
  const data = wTrendsData.value
  const workers = Object.keys(data)
  if (workers.length === 0) return

  const { textColor, gridColor } = getChartColors()
  const mode = wTrendMode.value
  const selectedWorkers = mode === 'all' ? workers : [mode].filter((worker) => data[worker])
  const showLegend = mode === 'all' && workers.length > 1

  const baseOption = () => ({
    tooltip: { trigger: 'axis' },
    legend: showLegend ? { show: true, top: 0, textStyle: { color: textColor } } : { show: false },
    grid: { top: showLegend ? 32 : 12, right: 12, bottom: 24, left: 52 },
    xAxis: {
      type: 'time',
      axisLabel: { color: textColor, formatter: '{HH}:{mm}' },
      splitLine: { lineStyle: { color: gridColor } },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: textColor },
      splitLine: { lineStyle: { color: gridColor } },
    },
  })

  const wLabel = (wid) => 'W' + wid.split('_')[0]

  if (wElChartRef.value) {
    if (!wElChart) wElChart = echarts.init(wElChartRef.value, chartDarkMode.value ? 'dark' : undefined)
    wElChart.setOption(
      {
        ...baseOption(),
        yAxis: {
          type: 'value',
          axisLabel: { color: textColor, formatter: '{value}ms' },
          splitLine: { lineStyle: { color: gridColor } },
        },
        series: selectedWorkers.map((wid, i) => ({
          name: wLabel(wid),
          type: 'line',
          smooth: true,
          showSymbol: false,
          data: (data[wid]?.eventLoop ?? []).map((s) => [s.timestamp, s.p99]),
          lineStyle: { width: 1.5 },
          itemStyle: { color: SERIES_COLORS[i % SERIES_COLORS.length] },
        })),
      },
      true,
    )
  }

  if (wMemChartRef.value) {
    if (!wMemChart) wMemChart = echarts.init(wMemChartRef.value, chartDarkMode.value ? 'dark' : undefined)
    wMemChart.setOption(
      {
        ...baseOption(),
        yAxis: {
          type: 'value',
          axisLabel: { color: textColor, formatter: (v) => (v / 1048576).toFixed(0) + 'MB' },
          splitLine: { lineStyle: { color: gridColor } },
        },
        series: selectedWorkers.map((wid, i) => ({
          name: wLabel(wid),
          type: 'line',
          smooth: true,
          showSymbol: false,
          data: (data[wid]?.memory ?? []).map((s) => [s.timestamp, s.rss]),
          lineStyle: { width: 1.5 },
          itemStyle: { color: SERIES_COLORS[i % SERIES_COLORS.length] },
        })),
      },
      true,
    )
  }

  if (wPoolChartRef.value) {
    if (!wPoolChart) wPoolChart = echarts.init(wPoolChartRef.value, chartDarkMode.value ? 'dark' : undefined)
    wPoolChart.setOption(
      {
        ...baseOption(),
        series: selectedWorkers.map((wid, i) => ({
          name: wLabel(wid),
          type: 'line',
          smooth: true,
          showSymbol: false,
          data: (data[wid]?.mysqlPool ?? []).map((s) => [s.timestamp, s.total - s.free]),
          lineStyle: { width: 1.5 },
          itemStyle: { color: SERIES_COLORS[i % SERIES_COLORS.length] },
        })),
      },
      true,
    )
  }
}

const disposeWorkerTrends = () => {
  wElChart?.dispose()
  wElChart = null
  wMemChart?.dispose()
  wMemChart = null
  wPoolChart?.dispose()
  wPoolChart = null
}

watch(wTrendMode, () => nextTick(renderWorkerTrends))

// ========== 通用 ==========
const formatMB = (bytes) => mbValue(bytes)

const refresh = () => {
  if (viewMode.value === 'tables') loadTables()
  else if (viewMode.value === 'redis_guard') return redisGuardRef.value?.reload()
  else if (viewMode.value === 'worker') loadWorkerMetrics()
}

watch(viewMode, (v) => {
  if (v !== 'worker') disposeWorkerTrends()
  if (v === 'tables' && !tables.value.length) loadTables()
  if (v === 'worker') loadWorkerMetrics()
})

watch(chartDarkMode, () => {
  if (trendChart && trendVisible.value) {
    disposeTrendChart()
    loadTrend()
  }
  if (viewMode.value === 'worker') {
    disposeWorkerTrends()
    nextTick(renderWorkerTrends)
  }
})

const handleResize = () => {
  trendChart?.resize()
  wElChart?.resize()
  wMemChart?.resize()
  wPoolChart?.resize()
}

onMounted(() => {
  if (viewMode.value === 'tables') loadTables()
  else if (viewMode.value === 'worker') loadWorkerMetrics()
  window.addEventListener('resize', handleResize)
})

onUnmounted(() => {
  workerEpoch++
  window.removeEventListener('resize', handleResize)
  trendChart?.dispose()
  disposeWorkerTrends()
})
</script>
