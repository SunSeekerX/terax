<template>
  <div
    class="app-container relative flex flex-col min-h-0 gap-2"
    :class="[
      embedded ? 'dialog-fill !p-0 !flex !flex-col' : isMobile ? 'h-auto' : 'md:h-full md:min-h-0',
    ]"
    :style="{ height: embedded ? '100%' : !isMobile ? 'calc(100dvh - var(--admin-header-height))' : undefined }"
  >
    <TimeColumnProbe v-model="timeWidth" />

    <AdminFilterBar
      :quick-options="stateQuickOptions"
      :quick-value="state"
      quick-label="状态"
      :disabled="mutating"
      :show-form="false"
      @quick-change="onStateQuickChange"
    >
      <template #headerRight>
        <el-radio-group v-model="readStatus" :disabled="mutating" aria-label="已读状态">
          <el-radio-button value="all">全部</el-radio-button>
          <el-radio-button value="unread">未读</el-radio-button>
          <el-radio-button value="read">已读</el-radio-button>
        </el-radio-group>
        <el-button icon="Refresh" :loading="loading" :disabled="mutating" @click="reload">刷新</el-button>
        <el-popconfirm title="将当前管理员的全部通知标为已读? 此操作包含其他页及筛选条件外的通知。" @confirm="readAll">
          <template #reference>
            <el-button :loading="batchAction === 'all-read'" :disabled="loading || mutating">全部标为已读</el-button>
          </template>
        </el-popconfirm>
        <el-popconfirm
          v-if="canEdit"
          title="确认清空所有管理员的全部通知? 包含其他页及筛选条件外的通知,删除后不可恢复;同一故障后续触发仍会重新通知."
          width="360"
          @confirm="remove()"
        >
          <template #reference>
            <el-button type="danger" plain icon="Delete" :loading="batchAction === 'clear'" :disabled="loading || mutating">清空全部</el-button>
          </template>
        </el-popconfirm>
      </template>
    </AdminFilterBar>

    <div class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0">
      <span class="text-t-secondary tabular-nums">
        {{ batchAction === 'read' || batchAction === 'handle' ? `已完成 ${batchDone} / ${batchTotal} 条` : `已选 ${selection.length} 条（当前页）` }}
      </span>
      <el-button :loading="batchAction === 'read'" :disabled="loading || mutating || !selectedUnread.length" @click="batchRead">批量标为已读</el-button>
      <el-popconfirm v-if="canEdit" :title="`将选中的 ${selectedOpen.length} 条待处理通知标为已处理?`" @confirm="batchHandle">
        <template #reference>
          <el-button :loading="batchAction === 'handle'" :disabled="loading || mutating || !selectedOpen.length">批量标为已处理</el-button>
        </template>
      </el-popconfirm>
    </div>

    <el-alert v-if="error" type="error" :closable="false" show-icon :title="error" class="shrink-0" />

    <div class="shrink-0" :inert="mutating">
      <Pagination
        :total="total"
        v-model:page="page"
        :limit="pageSize"
        :storage-key="paginationStorageKey"
        :auto-scroll="false"
        @update:limit="changePageSize"
        @pagination="fetchRows"
      />
    </div>

    <div
      class="min-w-0"
      :class="embedded ? 'flex-1 min-h-0 !shrink !basis-0' : 'md:flex-1 md:min-h-0'"
      role="region"
      aria-label="通知列表"
    >
      <VirtualTable
        ref="table"
        :data="rows"
        v-loading="loading"
        row-key="id"
        class="monitor-table"
        :height="embedded ? '100%' : isMobile ? '80dvh' : '100%'"
        empty-text="暂无符合条件的通知"
        @selection-change="selectionChanged"
        @sort-change="changeSort"
      >
        <VirtualTableColumn type="selection" width="48" :selectable="canSelect" />
        <VirtualTableColumn label="通知 / 来源" min-width="210">
          <template #default="{ row }">
            <div class="monitor-stack">
              <CopyText :value="row.title" class="monitor-main" nowrap />
              <div class="flex flex-wrap items-center gap-1.5 min-w-0">
                <AdminStatusDot :type="levelType(row.level)" :label="levelLabel(row.level)" class="shrink-0" />
                <CopyText :value="row.sourceLabel" class="monitor-sub min-w-0" nowrap />
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="content" label="内容" min-width="250">
          <template #default="{ row }">
            <CopyText
              :value="row.content"
              :copy-value="row.content ?? ''"
              class="monitor-summary text-t-secondary"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn semantic="count" prop="occurrences" label="状态 / 次数" width="126" sortable="custom">
          <template #default="{ row }">
            <div class="monitor-stack items-start">
              <AdminStatusDot :type="stateDotType(row.state)" :label="stateLabels[row.state] ?? row.state" />
              <div class="monitor-sub flex items-center gap-1.5 whitespace-nowrap">
                <span v-if="row.unread" class="w-2 h-2 rounded-full bg-[var(--el-color-primary)] shrink-0" aria-label="未读" />
                <span>{{ row.unread ? '未读' : '已读' }}</span>
                <span v-if="row.kind === 'issue'" class="tabular-nums">· {{ row.occurrences }}次</span>
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn
          :prop="timeSortField"
          :label="timeSortField === 'resolvedAt' ? '恢复时间' : '最近发生'"
          :width="timeWidth"
          class-name="table-single-line"
          sortable="custom"
        >
          <template #header>
            <el-dropdown trigger="click" :persistent="false" @command="changeTimeSort" @click.stop>
              <span class="inline-flex items-center gap-0.5 cursor-pointer" @click.stop>
                <span>{{ timeSortField === 'resolvedAt' ? '恢复 / 发生' : '发生 / 恢复' }}</span>
                <span class="opacity-80" aria-hidden="true">▾</span>
              </span>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="lastSeen">按最近发生排序</el-dropdown-item>
                  <el-dropdown-item command="resolvedAt">按恢复时间排序</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </template>
          <template #default="{ row }">
            <div class="monitor-stack">
              <CopyText :value="formatDateTime(row.lastSeen)" class="font-mono tabular-nums" nowrap />
              <CopyText
                v-if="row.resolvedAt"
                :value="formatDateTime(row.resolvedAt)"
                class="monitor-sub font-mono tabular-nums"
                nowrap
              />
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="操作" min-width="230" align="left" class-name="table-action-cell" :fixed="isMobile ? false : 'right'">
          <template #default="{ row }">
            <div class="table-action-row" @click="onActionClick($event, row)">
              <button
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="detail"
              >详情</button>
              <button
                v-if="row.actionPath"
                type="button"
                :class="btn({ plain: true, loading: busyId === row.id, disabled: mutating })"
                data-act="open"
              >{{ row.actionLabel || '查看配置' }}</button>
              <button
                v-if="row.unread"
                type="button"
                :class="btn({ plain: true, loading: busyId === row.id, disabled: mutating })"
                data-act="read"
              >标为已读</button>
              <button
                v-if="row.state === 'open' && canEdit"
                type="button"
                :class="btn({ plain: true, loading: busyId === row.id, disabled: mutating })"
                data-act="handle"
              >标为已处理</button>
              <button
                v-if="canEdit"
                type="button"
                :class="btn({ plain: true, type: 'danger', loading: busyId === row.id, disabled: loading || mutating })"
                data-act="delete"
              >删除</button>
            </div>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <AdminDetailDrawer
      :model-value="detailVisible"
      title="通知详情"
      :subtitle="selected ? `${selected.title} · ${selected.sourceLabel || ''}` : ''"
      :mono-subtitle="false"
      size="760px"
      :items="rows"
      :current-item="selected"
      row-key="id"
      @update:model-value="onDrawerVisibleChange"
      @navigate="onDrawerNavigate"
    >
      <template v-if="selected" #badge>
        <AdminStatusDot :type="levelType(selected.level)" :label="levelLabel(selected.level)" />
        <AdminStatusDot :type="stateDotType(selected.state)" :label="stateLabels[selected.state] ?? selected.state" />
        <el-tag :type="selected.unread ? 'primary' : 'info'" effect="light">{{ selected.unread ? '未读' : '已读' }}</el-tag>
      </template>

      <template v-if="selected">
        <AdminKvGrid title="通知信息" :items="detailKvItems" />
        <AdminCodeViewer title="通知内容" :value="selected.content" placeholder="无通知内容" max-height="420px" />
      </template>

      <template #footer-left>
        <el-button
          v-if="selected?.actionPath"
          type="primary"
          plain
          :loading="busyId === selected.id"
          :disabled="mutating"
          @click="openAction(selected)"
        >{{ selected.actionLabel || '查看配置' }}</el-button>
        <el-button
          v-if="selected?.unread"
          plain
          :loading="busyId === selected.id"
          :disabled="mutating"
          @click="read(selected)"
        >标为已读</el-button>
        <el-button
          v-if="selected?.state === 'open' && canEdit"
          plain
          :loading="busyId === selected.id"
          :disabled="mutating"
          @click="handle(selected)"
        >标为已处理</el-button>
      </template>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </AdminDetailDrawer>

    <TablePopperHost />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'

import AdminCodeViewer from '@/admin/components/admin_code_viewer.vue'
import AdminDetailDrawer from '@/admin/components/admin_detail_drawer.vue'
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminKvGrid from '@/admin/components/admin_kv_grid.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import Pagination from '@/admin/components/pagination/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import * as apis from '@/admin/libs/http_api.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore, useUserStore } from '@/admin/store/index.js'
import { adminNotifications as notifications } from '@/admin/store/notifications.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { formatDateTime } from '@/shared/libs/lib.js'

const props = defineProps({ embedded: Boolean })
const emit = defineEmits(['navigate'])
const user = useUserStore()
const appStore = useAppStore()
const router = useRouter()
const { isMobile } = useMobile()
const { btn, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const canEdit = computed(() => user.hasPermission('monitor:notification:edit'))
const rows = ref([])
const state = ref('')
const readStatus = ref('all')
const error = ref('')
const table = ref(null)
const timeWidth = ref(230)
const timeSortField = ref('lastSeen')
const paginationStorageKey = props.embedded ? 'monitor:notifications:dialog' : 'monitor:notifications'
const page = ref(1)
const pageSize = ref(pagePref.initPageSize(paginationStorageKey, 50))
const total = ref(0)
const selection = ref([])
const selectedUnread = computed(() => selection.value.filter((row) => row.unread))
const selectedOpen = computed(() => selection.value.filter((row) => row.state === 'open'))
const sort = ref({ orderByColumn: 'id', isAsc: 'desc' })
const loading = ref(false)
const busyId = ref('')
const batchAction = ref('')
const batchDone = ref(0)
const batchTotal = ref(0)
const selected = ref(null)
const detailVisible = ref(false)
const mutating = computed(() => !!busyId.value || !!batchAction.value)
const canSelect = () => !loading.value && !mutating.value
const selectionChanged = (value) => { selection.value = value }

const stateLabels = { open: '待处理', handled: '已处理', resolved: '已恢复' }
const stateQuickOptions = [
  { label: '全部状态', value: '' },
  { label: '待处理', value: 'open', dot: 'warning' },
  { label: '已处理', value: 'handled', dot: 'info' },
  { label: '已恢复', value: 'resolved', dot: 'success' },
]
const stateDotType = (value) => ({ resolved: 'success', handled: 'info', open: 'warning' })[value] ?? 'info'
const levelLabel = (level) => ({ info: '提醒', warning: '警告', error: '错误' })[level] ?? level
const levelType = (level) => ({ info: 'info', warning: 'warning', error: 'danger' })[level] ?? 'info'

const detailKvItems = computed(() => {
  const row = selected.value
  if (!row) return []
  return [
    { label: '通知标题', value: row.title, span: 2 },
    { label: '来源', value: row.sourceLabel },
    { label: '级别', value: levelLabel(row.level), dot: true, tagType: levelType(row.level) },
    { label: '处理状态', value: stateLabels[row.state] ?? row.state, dot: true, tagType: stateDotType(row.state) },
    { label: '阅读状态', value: row.unread ? '未读' : '已读' },
    { label: '最近发生（北京时间）', value: formatDateTime(row.lastSeen), nowrap: true, valueClass: 'font-mono tabular-nums' },
    { label: '恢复时间（北京时间）', value: row.resolvedAt ? formatDateTime(row.resolvedAt) : '尚未恢复', nowrap: true, valueClass: 'font-mono tabular-nums' },
    { label: '累计次数', value: row.kind === 'issue' ? `${row.occurrences} 次` : '—', valueClass: 'font-mono tabular-nums' },
    { label: '通知 ID', value: row.id, valueClass: 'font-mono' },
  ]
})

let sequence = 0
let disposed = false

const onStateQuickChange = (value) => {
  state.value = value
}

const fetchRows = async () => {
  const current = ++sequence
  loading.value = true
  table.value?.clearSelection()
  selection.value = []
  const result = await apis.getNotificationsApi({
    state: state.value,
    readStatus: readStatus.value,
    limit: pageSize.value,
    pageNum: page.value,
    ...sort.value,
  })
  if (disposed || current !== sequence) return
  loading.value = false
  if (result?.code !== 200 || !result.data) {
    error.value = result?.msg || '加载通知失败'
    return
  }
  resetTooltip()
  resetConfirm()
  error.value = ''
  total.value = result.data.total ?? 0
  const lastPage = Math.max(1, Math.ceil(total.value / pageSize.value))
  if (page.value > lastPage) {
    page.value = lastPage
    return fetchRows()
  }
  rows.value = result.data.rows ?? []
  if (selected.value) {
    const refreshed = rows.value.find((row) => row.id === selected.value.id)
    if (refreshed) selected.value = refreshed
  }
}

const reload = () => Promise.all([fetchRows(), notifications.refresh()])
const changePageSize = (value) => { pageSize.value = value; page.value = 1 }
const changeSort = ({ prop, order }) => {
  if (mutating.value) return
  sort.value = order ? { orderByColumn: prop, isAsc: order === 'ascending' ? 'asc' : 'desc' } : { orderByColumn: 'id', isAsc: 'desc' }
  page.value = 1
  void fetchRows()
}
const changeTimeSort = (field) => {
  timeSortField.value = field
  const order = sort.value.isAsc === 'asc' ? 'ascending' : 'descending'
  if (table.value) Promise.resolve().then(() => table.value?.sort(field, order))
  else changeSort({ prop: field, order })
}

const openDetail = (row) => {
  selected.value = row
  detailVisible.value = true
}
const onDrawerVisibleChange = (visible) => {
  detailVisible.value = visible
  if (!visible) selected.value = null
}
const onDrawerNavigate = (row) => {
  selected.value = row
}

const runBatch = async (action) => {
  if (mutating.value || loading.value) return
  const targets = [...(action === 'read' ? selectedUnread.value : selectedOpen.value)]
  if (!targets.length || (action === 'handle' && !canEdit.value)) return
  const token = user.token
  const backend = getBaseApi()
  const active = () => !disposed && user.token === token && getBaseApi() === backend
  batchAction.value = action
  batchDone.value = 0
  batchTotal.value = targets.length
  const failures = new Map()
  let index = 0
  const work = async () => {
    while (active() && index < targets.length) {
      const row = targets[index++]
      let result = action === 'read' ? await apis.readNotificationApi(row.id, row.revision) : await apis.handleNotificationApi(row.id, row.revision)
      if (!active()) return
      if (result?.code === 200 && action === 'handle' && row.unread) result = await apis.readNotificationApi(row.id, row.revision)
      if (!active()) return
      if (result?.code !== 200) failures.set(row.id, `${row.title}: ${result?.msg || '更新失败'}`)
      batchDone.value++
    }
  }
  await Promise.all(Array.from({ length: Math.min(4, targets.length) }, work))
  if (active()) {
    await reload()
    if (active()) {
      batchAction.value = ''
      for (const row of rows.value) if (failures.has(row.id)) table.value?.toggleRowSelection(row, true)
      if (failures.size) error.value = `${targets.length - failures.size} 条成功, ${failures.size} 条失败。${[...failures.values()].join('; ')}`
    }
  }
  if (!disposed) batchAction.value = ''
}

const batchRead = () => runBatch('read')
const batchHandle = () => runBatch('handle')

const readAll = async () => {
  if (mutating.value || loading.value) return
  const token = user.token
  const backend = getBaseApi()
  batchAction.value = 'all-read'
  const result = await apis.readAllNotificationsApi()
  if (disposed) return
  batchAction.value = ''
  if (user.token !== token || getBaseApi() !== backend) return
  if (result?.code !== 200) { error.value = result?.msg || '更新已读状态失败'; return }
  await reload()
}

const remove = async (row) => {
  if (mutating.value || loading.value || !canEdit.value) return
  const token = user.token
  const backend = getBaseApi()
  const active = () => !disposed && user.token === token && getBaseApi() === backend
  if (row) busyId.value = row.id
  else batchAction.value = 'clear'
  const result = row ? await apis.deleteNotificationApi(row.id) : await apis.clearNotificationsApi()
  if (disposed) return
  if (active()) {
    if (result?.code === 200) {
      if (!row) page.value = 1
      if (row && selected.value?.id === row.id) { detailVisible.value = false; selected.value = null }
      await reload()
      if (active()) ElMessage.success(row ? '通知已删除' : '全部通知已清空')
    } else error.value = result?.msg || (row ? '删除通知失败' : '清空通知失败')
  }
  busyId.value = ''
  batchAction.value = ''
}

const read = async (row) => {
  busyId.value = row.id
  const result = await apis.readNotificationApi(row.id, row.revision)
  if (disposed) return false
  busyId.value = ''
  if (result?.code !== 200) {
    error.value = result?.msg || '更新已读状态失败'
    return false
  }
  row.unread = false
  await notifications.refresh()
  if (readStatus.value === 'unread') await fetchRows()
  return true
}

const openAction = async (row) => {
  if ((!row.unread || (await read(row))) && row.actionPath.startsWith('/admin/')) {
    detailVisible.value = false
    await router.push(row.actionPath)
    emit('navigate')
  }
}

const handle = async (row) => {
  busyId.value = row.id
  const result = await apis.handleNotificationApi(row.id, row.revision)
  if (disposed) return
  busyId.value = ''
  if (result?.code !== 200) {
    error.value = result?.msg || '更新处理状态失败'
    return
  }
  await read(row)
  await reload()
}

const actionHandlers = {
  detail: (row) => openDetail(row),
  open: (row) => void openAction(row),
  read: (row) => void read(row),
  handle: (row) => void handle(row),
  delete: (row, el) => openConfirm(
    el,
    `确认删除通知 ${row.title}? 将对所有管理员生效,删除后不可恢复.`,
    () => void remove(row),
    { width: 340, confirmButtonText: '删除', confirmButtonType: 'danger' },
  ),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl || actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

watch([state, readStatus, () => getBaseApi(), () => user.token], () => {
  page.value = 1
  rows.value = []
  total.value = 0
  void reload()
})

onMounted(() => { void reload() })
onBeforeUnmount(() => {
  disposed = true
  sequence++
})
</script>
