<template>
  <div
    class="app-container relative md:h-full md:min-h-0 flex flex-col gap-2"
    :style="isMobile ? undefined : { height: 'calc(100dvh - var(--admin-header-height))' }"
  >
    <TimeColumnProbe v-model="timeColumnWidth" />

    <AdminFilterBar
      quick-label="状态"
      :quick-options="statusQuickOptions"
      :quick-value="queryParams.status ?? ''"
      :disabled="loading"
      @quick-change="onStatusQuickChange"
      @submit="handleQuery"
    >
      <el-input
        v-model="queryParams.dictName"
        placeholder="字典名称"
        aria-label="字典名称"
        clearable
        class="!w-[180px] max-w-full"
        @clear="handleQuery"
      />
      <el-input
        v-model="queryParams.dictType"
        placeholder="字典类型"
        aria-label="字典类型"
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
        <template v-if="libs.hasPermi('system:dict:add') || libs.hasPermi('system:dict:export') || libs.hasPermi('system:dict:remove')">
          <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
          <el-button v-if="libs.hasPermi('system:dict:add')" type="primary" plain icon="Plus" @click="handleAdd">新增</el-button>
          <el-button v-if="libs.hasPermi('system:dict:export')" type="warning" plain icon="Download" @click="handleExport">导出</el-button>
          <el-button v-if="libs.hasPermi('system:dict:remove')" type="danger" plain icon="Refresh" @click="handleRefreshCache">刷新缓存</el-button>
        </template>
      </template>
    </AdminFilterBar>

    <div
      v-if="libs.hasPermi('system:dict:edit') || libs.hasPermi('system:dict:remove')"
      class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0"
    >
      <span class="tabular-nums text-[var(--el-text-color-secondary)]">已选 {{ ids.length }} 项</span>
      <el-button v-if="libs.hasPermi('system:dict:edit')" type="success" plain icon="Edit" :disabled="single" @click="handleUpdate()">修改</el-button>
      <el-popconfirm
        v-if="libs.hasPermi('system:dict:remove')"
        :title="`是否确认删除字典编号为&quot;${ids}&quot;的数据项?`"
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
      storage-key="system:dict"
      :auto-scroll="false"
      @pagination="() => getList(true)"
    />

    <div class="md:flex-1 md:min-h-0">
      <VirtualTable
        ref="tableRef"
        v-loading="loading"
        :data="typeList"
        row-key="dictId"
        :height="isMobile ? '80dvh' : '100%'"
        @selection-change="handleSelectionChange"
      >
        <VirtualTableColumn type="selection" width="48" align="center" />
        <VirtualTableColumn width="90" label="字典编号" align="left" prop="dictId">
          <template #default="{ row }">
            <CopyText :value="row.dictId" class="font-mono tabular-nums" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="145" label="字典名称" align="left" prop="dictName">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="dictName"
              label="字典名称"
              required
              text-class="font-medium"
              :disabled="!libs.hasPermi('system:dict:edit')"
              :save="(value) => saveDictField(row, { dictName: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="175" label="字典类型" align="left" prop="dictType">
          <template #default="scope">
            <button
              v-if="libs.hasPermi('system:dict:query')"
              type="button"
              :class="btn({ type: 'primary', link: true })"
              class="border-0 bg-transparent p-0 text-[var(--el-color-primary)] cursor-pointer hover:underline text-left font-mono break-all"
              @click="handleData(scope.row)"
            >
              {{ scope.row.dictType }}
            </button>
            <CopyText v-else :value="scope.row.dictType" class="font-mono" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn width="96" label="状态" align="center" prop="status">
          <template #default="{ row }">
            <el-switch
              v-model="row.status"
              active-value="0"
              inactive-value="1"
              :loading="Boolean(statusSaving[row.dictId])"
              :disabled="!libs.hasPermi('system:dict:edit')"
              @change="handleStatusChange(row)"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="150" label="备注" align="left" prop="remark">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="remark"
              label="备注"
              :disabled="!libs.hasPermi('system:dict:edit')"
              :save="(value) => saveDictField(row, { remark: value })"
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
          min-width="220"
          class-name="small-padding fixed-width table-action-cell"
          :fixed="isMobile ? false : 'right'"
        >
          <template #default="scope">
            <!-- DEC_20260808_125453 操作列纯 HTML button + 整格委托 机制见 admin/libs/table_popper.js -->
            <div class="table-action-row" @click="onActionClick($event, scope.row)">
              <button
                v-if="libs.hasPermi('system:dict:edit')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="edit"
              >
                <el-icon><Edit /></el-icon>
                <span>修改</span>
              </button>
              <button
                v-if="libs.hasPermi('system:dict:query')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="data"
              >
                <span>数据</span>
              </button>
              <button
                v-if="libs.hasPermi('system:dict:remove')"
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

    <!-- 字典数据含表格弹窗 -->
    <el-dialog
      v-model="dataOpen"
      :title="'字典数据 - ' + (selectedDict?.dictName ?? '')"
      width="min(1360px, calc(100vw - 48px))"
      class="admin-dialog-table !flex !flex-col !overflow-hidden"
      align-center
      append-to-body
      destroy-on-close
    >
      <DictData v-if="dataOpen && selectedDict" :key="selectedDict.dictId" :dict-type="selectedDict.dictType" />
      <template #footer>
        <el-button @click="dataOpen = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 添加或修改字典类型对话框 -->
    <el-dialog
      :title="title"
      v-model="open"
      width="min(720px, calc(100vw - 24px))"
      align-center
      append-to-body
      :show-close="!saving"
      :close-on-press-escape="!saving"
      :close-on-click-modal="!saving"
    >
      <el-form ref="dictRef" :model="form" :rules="rules" label-position="top">
        <div class="admin-form-grid">
          <el-form-item label="字典名称" prop="dictName">
            <el-input v-model="form.dictName" placeholder="请输入字典名称" />
          </el-form-item>
          <el-form-item label="字典类型" prop="dictType">
            <el-input v-model="form.dictType" placeholder="请输入字典类型" />
          </el-form-item>
          <el-form-item label="状态" prop="status" class="admin-form-span-2">
            <el-switch v-model="form.status" active-value="0" inactive-value="1" active-text="正常" inactive-text="停用" />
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

<script setup name="Dict">
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import DialogSaveFooter from '@/admin/components/dialog_save_footer.vue'
import InlineText from '@/admin/components/inline_text.vue'
import { queueEntitySave } from '@/admin/libs/entity_save_queue.js'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { notifyDictInvalidate, useDict } from '@/admin/libs/dict.js'
import * as libs from '@/admin/libs/index.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { download } from '@/admin/libs/request.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import DictData from '@/admin/views/system/dict/data.vue'
import { useListQuery } from '@/shared/libs/use_list_query.js'

const appStore = useAppStore()
const { isMobile } = useMobile()
const { sys_normal_disable } = useDict('sys_normal_disable')

const tableRef = ref(null)
const dictRef = ref(null)
const timeColumnWidth = ref(220)

const saveDictField = (row, patch) => queueEntitySave(`system:dict:${row.dictId}`, async (assertContext) => {
  const res = await libs.getDictType(row.dictId)
  assertContext()
  if (!res?.data) return false
  const updated = await libs.updateDictType({ ...res.data, ...patch })
  if (updated?.code === 200) notifyDictInvalidate(res.data.dictType ?? row.dictType)
  return updated
})

const statusSaving = reactive({})
const handleStatusChange = async (row) => {
  const nextStatus = row.status
  const prevStatus = String(nextStatus) === '0' ? '1' : '0'
  statusSaving[row.dictId] = true
  try {
    const res = await saveDictField(row, { status: nextStatus })
    if (!res || (typeof res === 'object' && res.code !== undefined && res.code !== 200)) {
      row.status = prevStatus
      return
    }
    libs.msgSuccess('已保存')
  } catch {
    row.status = prevStatus
  } finally {
    delete statusSaving[row.dictId]
  }
}

const statusQuickOptions = computed(() => [
  { label: '全部', value: '' },
  ...(sys_normal_disable.value.length
    ? sys_normal_disable.value.map((item) => ({ label: item.label, value: item.value, dot: String(item.value) === '0' ? 'success' : 'danger' }))
    : [{ label: '正常', value: '0', dot: 'success' }, { label: '停用', value: '1', dot: 'danger' }]),
])

// DEC_20260808_125453 纯 HTML 按钮的 class + 整格事件委托 机制见 admin/libs/table_popper.js
// btn 尺寸档位从 appStore.size 派生(与 main.js 的 app.use(ElementPlus, computed(...)) 同源),不写死
const { btn, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const actionHandlers = {
  edit: (row) => handleUpdate(row),
  data: (row) => handleData(row),
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  del: (row, el) =>
    openConfirm(el, `是否确认删除字典编号为"${row.dictId}"的数据项?`, () => handleDelete(row), { width: 300 }),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl) return
  if (actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

const open = ref(false)
const dataOpen = ref(false)
const selectedDict = ref(null)
const ids = ref([])
const single = ref(true)
const multiple = ref(true)
const title = ref('')
const dateRange = ref([])
const editingOldDictType = ref('')

const data = reactive({
  form: {},
  rules: {
    dictName: [{ required: true, message: '字典名称不能为空', trigger: 'blur' }],
    dictType: [{ required: true, message: '字典类型不能为空', trigger: 'blur' }],
  },
})

const { form, rules } = toRefs(data)

const handleData = (row) => {
  selectedDict.value = row
  dataOpen.value = true
}

// 查询字典类型列表
const { loading, rows: typeList, total, page, pageSize, query: queryParams, load } = useListQuery({
  api: (params) => libs.listDictType(libs.addDateRange(params, dateRange.value)),
  defaultQuery: () => ({ dictName: undefined, dictType: undefined, status: undefined }),
  pageSize: 100,
  storageKey: 'system:dict',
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
    dictId: undefined,
    dictName: undefined,
    dictType: undefined,
    status: '0',
    remark: undefined,
  }
  dictRef.value?.resetFields()
}

const handleQuery = () => {
  page.value = 1
  getList(true)
}

const onStatusQuickChange = (value) => {
  queryParams.value.status = value || undefined
  handleQuery()
}

const resetQuery = () => {
  dateRange.value = []
  queryParams.value.dictName = undefined
  queryParams.value.dictType = undefined
  queryParams.value.status = undefined
  handleQuery()
}

const handleAdd = () => {
  reset()
  open.value = true
  title.value = '添加字典类型'
}

const handleSelectionChange = (selection) => {
  ids.value = selection.map((item) => item.dictId)
  single.value = selection.length != 1
  multiple.value = !selection.length
}

const clearSelection = () => {
  tableRef.value?.clearSelection()
}

const handleUpdate = (row) => {
  reset()
  const dictId = row?.dictId ?? ids.value[0]
  if (dictId == null) return
  libs.getDictType(dictId).then((response) => {
    if (!response) return
    form.value = response.data
    editingOldDictType.value = response.data.dictType
    open.value = true
    title.value = '修改字典类型'
  })
}

const saving = ref(false)
const submitForm = (closeAfter = false) => {
  if (saving.value) return
  dictRef.value.validate((valid) => {
    if (valid) {
      saving.value = true
      if (form.value.dictId != undefined) {
        libs.updateDictType(form.value).then((response) => {
          if (!response) return
          // 类型重命名时旧 type 也需要广播失效
          if (editingOldDictType.value && editingOldDictType.value !== form.value.dictType) {
            notifyDictInvalidate(editingOldDictType.value)
          }
          notifyDictInvalidate(form.value.dictType)
          libs.msgSuccess('修改成功')
          editingOldDictType.value = form.value.dictType
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      } else {
        libs.addDictType(form.value).then((response) => {
          if (!response) return
          form.value.dictId = response.data.dictId
          editingOldDictType.value = form.value.dictType
          notifyDictInvalidate(form.value.dictType)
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
  const res = await libs.delDictType(row?.dictId ?? ids.value)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
  notifyDictInvalidate('*')
}

const handleExport = () => {
  download(
    'system/dict/type/export',
    libs.addDateRange({ ...queryParams.value }, dateRange.value),
    `dict_${new Date().getTime()}.xlsx`,
  )
}

const handleRefreshCache = () => {
  libs.refreshDictCache().then((res) => {
    if (!res) return
    libs.msgSuccess('刷新成功')
    notifyDictInvalidate('*')
  })
}

onBeforeUnmount(() => {
  resetTooltip()
  resetConfirm()
})

getList(true)
</script>
