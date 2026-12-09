<template>
  <div
    class="app-container relative md:h-full md:min-h-0 flex flex-col gap-2"
    :style="isMobile ? undefined : { height: 'calc(100dvh - var(--admin-header-height))' }"
  >
    <TimeColumnProbe v-model="timeColumnWidth" />

    <AdminFilterBar
      quick-label="系统内置"
      :quick-options="configTypeQuickOptions"
      :quick-value="queryParams.configType ?? ''"
      :disabled="loading"
      @quick-change="onConfigTypeQuickChange"
      @submit="handleQuery"
    >
      <el-input
        v-model="queryParams.configName"
        placeholder="参数名称"
        aria-label="参数名称"
        clearable
        class="!w-[180px] max-w-full"
        @clear="handleQuery"
      />
      <el-input
        v-model="queryParams.configKey"
        placeholder="参数键名"
        aria-label="参数键名"
        clearable
        class="!w-[190px] max-w-full"
        @clear="handleQuery"
      />
      <el-date-picker
        v-model="dateRange"
        value-format="YYYY-MM-DD"
        type="daterange"
        range-separator="-"
        start-placeholder="开始日期"
        end-placeholder="结束日期"
        class="!grow-0 max-w-full"
        @change="handleQuery"
      />
      <template #actions>
        <el-button type="primary" native-type="submit" icon="Search" :loading="loading">搜索</el-button>
        <el-button icon="Refresh" :disabled="loading" @click="resetQuery">重置</el-button>
        <el-button :loading="loading" @click="() => getList(true)">刷新</el-button>
        <template v-if="libs.hasPermi('system:config:add') || libs.hasPermi('system:config:export') || libs.hasPermi('system:config:remove')">
          <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
          <el-button v-if="libs.hasPermi('system:config:add')" type="primary" plain icon="Plus" @click="handleAdd">新增</el-button>
          <el-button v-if="libs.hasPermi('system:config:export')" type="warning" plain icon="Download" @click="handleExport">导出</el-button>
          <el-button v-if="libs.hasPermi('system:config:remove')" type="danger" plain icon="Refresh" @click="handleRefreshCache">刷新缓存</el-button>
        </template>
      </template>
    </AdminFilterBar>

    <div
      v-if="libs.hasPermi('system:config:edit') || libs.hasPermi('system:config:remove')"
      class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0"
    >
      <span class="tabular-nums text-[var(--el-text-color-secondary)]">已选 {{ ids.length }} 项</span>
      <el-button v-if="libs.hasPermi('system:config:edit')" type="success" plain icon="Edit" :disabled="single" @click="handleUpdate()">修改</el-button>
      <el-popconfirm
        v-if="libs.hasPermi('system:config:remove')"
        :title="`是否确认删除参数编号为&quot;${ids}&quot;的数据项?`"
        width="300"
        @confirm="handleDelete()"
      >
        <template #reference>
          <el-button type="danger" plain icon="Delete" :disabled="multiple">删除</el-button>
        </template>
      </el-popconfirm>
      <el-button v-if="ids.length" link type="primary" @click="clearSelection">清空选择</el-button>
    </div>

    <pagination
      v-show="total > 0"
      class="shrink-0"
      :total="total"
      v-model:page="page"
      v-model:limit="pageSize"
      storage-key="system:config"
      :auto-scroll="false"
      @pagination="() => getList(true)"
    />

    <div class="md:flex-1 md:min-h-0">
      <VirtualTable
        ref="tableRef"
        v-loading="loading"
        :data="configList"
        row-key="configId"
        :height="isMobile ? '80dvh' : '100%'"
        @selection-change="handleSelectionChange"
      >
        <VirtualTableColumn type="selection" width="48" align="center" />
        <VirtualTableColumn width="96" label="参数主键" align="left" prop="configId">
          <template #default="{ row }">
            <CopyText :value="row.configId" class="font-mono tabular-nums" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="140" label="参数名称" align="left" prop="configName">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="configName"
              label="参数名称"
              required
              text-class="font-medium"
              :disabled="!libs.hasPermi('system:config:edit')"
              :save="(value) => saveConfigField(row, { configName: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="150" label="参数键名" align="left" prop="configKey">
          <template #default="{ row }">
            <CopyText :value="row.configKey" class="font-mono" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="140" label="参数键值" align="left" prop="configValue">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="configValue"
              label="参数键值"
              required
              mono
              :disabled="!libs.hasPermi('system:config:edit')"
              :save="(value) => saveConfigField(row, { configValue: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn width="96" label="系统内置" align="center" prop="configType">
          <template #default="{ row }">
            <AdminStatusDot
              :type="row.configType === 'Y' ? 'primary' : 'info'"
              :label="dictLabel(sys_yes_no, row.configType, row.configType === 'Y' ? '是' : '否')"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="130" label="备注" align="left" prop="remark">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="remark"
              label="备注"
              :disabled="!libs.hasPermi('system:config:edit')"
              :save="(value) => saveConfigField(row, { remark: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="创建时间" align="left" prop="createTime" :width="timeColumnWidth" class-name="audit-date-time">
          <template #default="{ row }">
            <CopyText :value="row.createTime ? libs.formatDateTime(row.createTime) : ''" class="font-mono tabular-nums" nowrap />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn
          label="操作"
          align="left"
          min-width="165"
          class-name="small-padding fixed-width table-action-cell"
          :fixed="isMobile ? false : 'right'"
        >
          <template #default="scope">
            <!-- DEC_20260808_125453 操作列纯 HTML button + 整格委托 机制见 admin/libs/table_popper.js -->
            <div class="table-action-row" @click="onActionClick($event, scope.row)">
              <button
                v-if="libs.hasPermi('system:config:edit')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="edit"
              >
                <el-icon><Edit /></el-icon>
                <span>修改</span>
              </button>
              <button
                v-if="libs.hasPermi('system:config:remove')"
                type="button"
                :class="btn({ plain: true, type: 'danger' })"
                data-act="del"
              >
                <el-icon><Delete /></el-icon>
                <span>删除</span>
              </button>
            </div>
          </template>
        </VirtualTableColumn>
      </VirtualTable>
    </div>

    <!-- 添加或修改参数配置对话框 -->
    <el-dialog
      :title="title"
      v-model="open"
      width="min(740px, calc(100vw - 24px))"
      align-center
      append-to-body
      :show-close="!saving"
      :close-on-press-escape="!saving"
      :close-on-click-modal="!saving"
    >
      <el-form ref="configRef" :model="form" :rules="rules" label-position="top">
        <div class="admin-form-grid">
          <el-form-item label="参数名称" prop="configName">
            <el-input v-model="form.configName" placeholder="请输入参数名称" />
          </el-form-item>
          <el-form-item label="参数键名" prop="configKey">
            <el-input v-model="form.configKey" placeholder="请输入参数键名" />
          </el-form-item>
          <el-form-item label="参数键值" prop="configValue" class="admin-form-span-2">
            <el-input v-model="form.configValue" placeholder="请输入参数键值" />
          </el-form-item>
          <el-form-item label="系统内置" prop="configType" class="admin-form-span-2">
            <el-switch v-model="form.configType" active-value="Y" inactive-value="N" active-text="是" inactive-text="否" />
          </el-form-item>
          <el-form-item label="备注" prop="remark" class="admin-form-span-2">
            <el-input v-model="form.remark" type="textarea" :rows="3" placeholder="请输入内容" />
          </el-form-item>
        </div>
      </el-form>
      <template #footer>
        <DialogSaveFooter :saving close-text="取 消" @close="cancel" @save="submitForm" />
      </template>
    </el-dialog>

    <!-- 整表共用的 1 个 tooltip + 1 个 popconfirm.必须在 v-for 之外只挂一份 -->
    <TablePopperHost />
  </div>
</template>

<script setup name="Config">
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import DialogSaveFooter from '@/admin/components/dialog_save_footer.vue'
import InlineText from '@/admin/components/inline_text.vue'
import { queueEntitySave } from '@/admin/libs/entity_save_queue.js'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { useDict } from '@/admin/libs/dict.js'
import * as libs from '@/admin/libs/index.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { download } from '@/admin/libs/request.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import { useListQuery } from '@/shared/libs/use_list_query.js'

const saveConfigField = (row, patch) => queueEntitySave(`system:config:${row.configId}`, async (assertContext) => {
  const res = await libs.getConfig(row.configId)
  assertContext()
  if (!res?.data) return false
  return libs.updateConfig({ ...res.data, ...patch })
})

const appStore = useAppStore()
const { isMobile } = useMobile()
const { sys_yes_no } = useDict('sys_yes_no')

const tableRef = ref(null)
const configRef = ref(null)
const timeColumnWidth = ref(220)

const dictLabel = (options, value, fallback) => options?.find((item) => String(item.value) === String(value))?.label ?? fallback
const configTypeQuickOptions = computed(() => [
  { label: '全部', value: '' },
  ...(sys_yes_no.value.length
    ? sys_yes_no.value.map((item) => ({ label: item.label, value: item.value, dot: item.value === 'Y' ? 'primary' : 'info' }))
    : [{ label: '是', value: 'Y', dot: 'primary' }, { label: '否', value: 'N', dot: 'info' }]),
])

// DEC_20260808_125453 纯 HTML 按钮的 class + 整格事件委托 机制见 admin/libs/table_popper.js
// btn 尺寸档位从 appStore.size 派生(与 main.js 的 app.use(ElementPlus, computed(...)) 同源),不写死
const { btn, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const actionHandlers = {
  edit: (row) => handleUpdate(row),
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  del: (row, el) =>
    openConfirm(el, `是否确认删除参数编号为"${row.configId}"的数据项?`, () => handleDelete(row), { width: 300 }),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl) return
  if (actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

const open = ref(false)
const ids = ref([])
const single = ref(true)
const multiple = ref(true)
const title = ref('')
const dateRange = ref([])

const data = reactive({
  form: {},
  rules: {
    configName: [{ required: true, message: '参数名称不能为空', trigger: 'blur' }],
    configKey: [{ required: true, message: '参数键名不能为空', trigger: 'blur' }],
    configValue: [{ required: true, message: '参数键值不能为空', trigger: 'blur' }],
  },
})

const { form, rules } = toRefs(data)

// 查询参数列表
const { loading, rows: configList, total, page, pageSize, query: queryParams, load } = useListQuery({
  api: (params) => libs.listConfig(libs.addDateRange(params, dateRange.value)),
  defaultQuery: () => ({ configName: undefined, configKey: undefined, configType: undefined }),
  pageSize: 100,
  storageKey: 'system:config',
  pagePref,
  // 整表替换后清共用弹层的行内锚点(见 admin/libs/table_popper.js)
  onLoaded: () => {
    resetTooltip()
    resetConfirm()
  },
})
// showLoading 默认 false:变更后刷新静默,不闪整表遮罩;只有导航类(搜索/重置/翻页/刷新)显式传 true
const getList = (showLoading = false) => load(undefined, { silent: !showLoading })

const cancel = () => {
  open.value = false
  reset()
}

const reset = () => {
  form.value = {
    configId: undefined,
    configName: undefined,
    configKey: undefined,
    configValue: undefined,
    configType: 'Y',
    remark: undefined,
  }
  configRef.value?.resetFields()
}

const handleQuery = () => {
  page.value = 1
  getList(true)
}

const onConfigTypeQuickChange = (value) => {
  queryParams.value.configType = value || undefined
  handleQuery()
}

const resetQuery = () => {
  dateRange.value = []
  queryParams.value.configName = undefined
  queryParams.value.configKey = undefined
  queryParams.value.configType = undefined
  handleQuery()
}

const handleSelectionChange = (selection) => {
  ids.value = selection.map((item) => item.configId)
  single.value = selection.length != 1
  multiple.value = !selection.length
}

const clearSelection = () => {
  tableRef.value?.clearSelection()
}

const handleAdd = () => {
  reset()
  open.value = true
  title.value = '添加参数'
}

const handleUpdate = (row) => {
  reset()
  const configId = row?.configId ?? ids.value[0]
  if (configId == null) return
  libs.getConfig(configId).then((response) => {
    if (!response) return
    form.value = response.data
    open.value = true
    title.value = '修改参数'
  })
}

const saving = ref(false)
const submitForm = (closeAfter = false) => {
  if (saving.value) return
  configRef.value.validate((valid) => {
    if (valid) {
      saving.value = true
      if (form.value.configId != undefined) {
        libs.updateConfig(form.value).then((response) => {
          if (!response) return
          libs.msgSuccess('修改成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      } else {
        libs.addConfig(form.value).then((response) => {
          if (!response) return
          form.value.configId = response.data.configId
          libs.msgSuccess('新增成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      }
    }
  })
}

// 行级传 row,批量不传参(取选中的 ids);二次确认在模板 popconfirm 上
const handleDelete = async (row) => {
  const configIds = row?.configId ?? ids.value
  const res = await libs.delConfig(configIds)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
}

const handleExport = () => {
  download(
    'system/config/export',
    libs.addDateRange({ ...queryParams.value }, dateRange.value),
    `config_${new Date().getTime()}.xlsx`,
  )
}

const handleRefreshCache = () => {
  libs.refreshConfigCache().then((res) => {
    if (!res) return
    libs.msgSuccess('刷新缓存成功')
  })
}

onBeforeUnmount(() => {
  resetTooltip()
  resetConfirm()
})

getList(true)
</script>
