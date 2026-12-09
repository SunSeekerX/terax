<template>
  <div class="relative flex h-full min-h-0 flex-1 flex-col gap-2 min-w-0">
    <TimeColumnProbe v-model="timeColumnWidth" />

    <AdminFilterBar
      quick-label="状态"
      :quick-options="statusQuickOptions"
      :quick-value="queryParams.status ?? ''"
      :disabled="loading"
      @quick-change="onStatusQuickChange"
      @submit="handleQuery"
    >
      <template #headerRight>
        <span class="inline-flex items-center gap-1.5 text-[var(--el-text-color-secondary)]">
          <span>字典类型</span>
          <CopyText :value="dictType" class="font-mono font-medium text-[var(--el-text-color-primary)]" />
        </span>
      </template>

      <el-input
        v-model="queryParams.dictLabel"
        placeholder="字典标签"
        aria-label="字典标签"
        clearable
        class="!w-[190px] max-w-full"
        @clear="handleQuery"
      />
      <template #actions>
        <el-button type="primary" native-type="submit" icon="Search" :loading="loading">搜索</el-button>
        <el-button icon="Refresh" :disabled="loading" @click="resetQuery">重置</el-button>
        <el-button :loading="loading" @click="() => getList(true)">刷新</el-button>
        <template v-if="libs.hasPermi('system:dict:add') || libs.hasPermi('system:dict:export')">
          <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
          <el-button v-if="libs.hasPermi('system:dict:add')" type="primary" plain icon="Plus" @click="handleAdd">新增</el-button>
          <el-button v-if="libs.hasPermi('system:dict:export')" type="warning" plain icon="Download" @click="handleExport">导出</el-button>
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
        :title="`是否确认删除字典编码为&quot;${ids}&quot;的数据项?`"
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
      storage-key="system:dict_data"
      :auto-scroll="false"
      @pagination="() => getList(true)"
    />

    <div class="flex-1 min-h-0">
      <VirtualTable
        ref="tableRef"
        v-loading="loading"
        :data="dataList"
        row-key="dictCode"
        :height="isMobile ? '80dvh' : '100%'"
        @selection-change="handleSelectionChange"
      >
        <VirtualTableColumn type="selection" width="48" align="center" />
        <VirtualTableColumn width="90" label="字典编码" align="left" prop="dictCode">
          <template #default="{ row }">
            <CopyText :value="row.dictCode" class="font-mono tabular-nums" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="135" label="字典标签" align="left" prop="dictLabel">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="dictLabel"
              label="字典标签"
              required
              :text-class="!row.listClass || row.listClass == 'default' ? 'font-medium' : tag({ type: row.listClass == 'primary' ? 'primary' : row.listClass })"
              :disabled="!libs.hasPermi('system:dict:edit')"
              :save="(value) => saveDataField(row, { dictLabel: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="140" label="字典键值" align="left" prop="dictValue">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="dictValue"
              label="字典键值"
              required
              mono
              :disabled="!libs.hasPermi('system:dict:edit')"
              :save="(value) => saveDataField(row, { dictValue: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn width="112" label="字典排序" align="center" prop="dictSort">
          <template #default="{ row }">
            <InlineNumber
              :row="row"
              field="dictSort"
              label="字典排序"
              :min="0"
              :disabled="!libs.hasPermi('system:dict:edit')"
              :save="(value) => saveDataField(row, { dictSort: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn width="96" label="状态" align="center" prop="status">
          <template #default="{ row }">
            <el-switch
              v-model="row.status"
              active-value="0"
              inactive-value="1"
              :loading="Boolean(statusSaving[row.dictCode])"
              :disabled="!libs.hasPermi('system:dict:edit')"
              @change="handleStatusChange(row)"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn min-width="135" label="备注" align="left" prop="remark">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="remark"
              label="备注"
              :disabled="!libs.hasPermi('system:dict:edit')"
              :save="(value) => saveDataField(row, { remark: value })"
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
                v-if="libs.hasPermi('system:dict:edit')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="edit"
              >
                <el-icon><Edit /></el-icon>
                <span>修改</span>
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

    <!-- 添加或修改字典数据对话框 -->
    <el-dialog
      :title="title"
      v-model="open"
      width="min(760px, calc(100vw - 24px))"
      align-center
      append-to-body
      :show-close="!saving"
      :close-on-press-escape="!saving"
      :close-on-click-modal="!saving"
    >
      <el-form ref="dataRef" :model="form" :rules="rules" label-position="top">
        <div class="admin-form-grid">
          <el-form-item label="字典类型">
            <el-input v-model="form.dictType" :disabled="true" />
          </el-form-item>
          <el-form-item label="数据标签" prop="dictLabel">
            <el-input v-model="form.dictLabel" placeholder="请输入数据标签" />
          </el-form-item>
          <el-form-item label="数据键值" prop="dictValue">
            <el-input v-model="form.dictValue" placeholder="请输入数据键值" />
          </el-form-item>
          <el-form-item label="样式属性" prop="cssClass">
            <el-input v-model="form.cssClass" placeholder="请输入样式属性" />
          </el-form-item>
          <el-form-item label="显示排序" prop="dictSort">
            <el-input-number v-model="form.dictSort" controls-position="right" :min="0" class="!w-[180px]" />
          </el-form-item>
          <el-form-item label="回显样式" prop="listClass">
            <el-select v-model="form.listClass" filterable class="!w-full">
              <el-option
                v-for="item in listClassOptions"
                :key="item.value"
                :label="item.label + '(' + item.value + ')'"
                :value="item.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="是否默认" prop="isDefault">
            <el-switch v-model="form.isDefault" active-value="Y" inactive-value="N" active-text="是" inactive-text="否" />
          </el-form-item>
          <el-form-item label="状态" prop="status">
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

<script setup name="Data">
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import DialogSaveFooter from '@/admin/components/dialog_save_footer.vue'
import InlineNumber from '@/admin/components/inline_number.vue'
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
import { useListQuery } from '@/shared/libs/use_list_query.js'

const props = defineProps({
  dictType: { type: String, required: true },
})

const saveDataField = (row, patch) => queueEntitySave(`system:dict_data:${row.dictCode}`, async (assertContext) => {
  const res = await libs.getDictData(row.dictCode)
  assertContext()
  if (!res?.data) return false
  const updated = await libs.updateDictData({ ...res.data, ...patch })
  if (updated?.code === 200) notifyDictInvalidate(queryParams.value.dictType)
  return updated
})

const statusSaving = reactive({})
const handleStatusChange = async (row) => {
  const nextStatus = row.status
  const prevStatus = String(nextStatus) === '0' ? '1' : '0'
  statusSaving[row.dictCode] = true
  try {
    const res = await saveDataField(row, { status: nextStatus })
    if (!res || (typeof res === 'object' && res.code !== undefined && res.code !== 200)) {
      row.status = prevStatus
      return
    }
    libs.msgSuccess('已保存')
  } catch {
    row.status = prevStatus
  } finally {
    delete statusSaving[row.dictCode]
  }
}

const appStore = useAppStore()
const { isMobile } = useMobile()
const { sys_normal_disable } = useDict('sys_normal_disable')

const tableRef = ref(null)
const dataRef = ref(null)
const timeColumnWidth = ref(220)

const statusQuickOptions = computed(() => [
  { label: '全部', value: '' },
  ...(sys_normal_disable.value.length
    ? sys_normal_disable.value.map((item) => ({ label: item.label, value: item.value, dot: String(item.value) === '0' ? 'success' : 'danger' }))
    : [{ label: '正常', value: '0', dot: 'success' }, { label: '停用', value: '1', dot: 'danger' }]),
])

// DEC_20260808_125453 纯 HTML 按钮/标签的 class + 整格事件委托 机制见 admin/libs/table_popper.js
// btn/tag 尺寸档位从 appStore.size 派生(与 main.js 的 app.use(ElementPlus, computed(...)) 同源),不写死
const { btn, tag, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const actionHandlers = {
  edit: (row) => handleUpdate(row),
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  del: (row, el) =>
    openConfirm(el, `是否确认删除字典编码为"${row.dictCode}"的数据项?`, () => handleDelete(row), { width: 300 }),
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

// 数据标签回显样式
const listClassOptions = ref([
  { value: 'default', label: '默认' },
  { value: 'primary', label: '主要' },
  { value: 'success', label: '成功' },
  { value: 'info', label: '信息' },
  { value: 'warning', label: '警告' },
  { value: 'danger', label: '危险' },
])

const data = reactive({
  form: {},
  rules: {
    dictLabel: [{ required: true, message: '数据标签不能为空', trigger: 'blur' }],
    dictValue: [{ required: true, message: '数据键值不能为空', trigger: 'blur' }],
    dictSort: [{ required: true, message: '数据顺序不能为空', trigger: 'blur' }],
  },
})

const { form, rules } = toRefs(data)

// 查询字典数据列表
const { loading, rows: dataList, total, page, pageSize, query: queryParams, load } = useListQuery({
  api: libs.listDictData,
  defaultQuery: () => ({ dictLabel: undefined, dictType: props.dictType, status: undefined }),
  pageSize: 100,
  storageKey: 'system:dict_data',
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
    dictCode: undefined,
    dictLabel: undefined,
    dictValue: undefined,
    cssClass: undefined,
    listClass: 'default',
    dictSort: 0,
    isDefault: 'N',
    status: '0',
    remark: undefined,
  }
  dataRef.value?.resetFields()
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
  queryParams.value.dictLabel = undefined
  queryParams.value.status = undefined
  handleQuery()
}

const handleAdd = () => {
  reset()
  open.value = true
  title.value = '添加字典数据'
  form.value.dictType = queryParams.value.dictType
}

const handleSelectionChange = (selection) => {
  ids.value = selection.map((item) => item.dictCode)
  single.value = selection.length != 1
  multiple.value = !selection.length
}

const clearSelection = () => {
  tableRef.value?.clearSelection()
}

const handleUpdate = (row) => {
  reset()
  const dictCode = row?.dictCode ?? ids.value[0]
  if (dictCode == null) return
  libs.getDictData(dictCode).then((response) => {
    if (!response) return
    form.value = response.data
    open.value = true
    title.value = '修改字典数据'
  })
}

const saving = ref(false)
const submitForm = (closeAfter = false) => {
  if (saving.value) return
  dataRef.value.validate((valid) => {
    if (valid) {
      saving.value = true
      if (form.value.dictCode != undefined) {
        libs.updateDictData(form.value).then((response) => {
          if (!response) return
          notifyDictInvalidate(queryParams.value.dictType)
          libs.msgSuccess('修改成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      } else {
        libs.addDictData(form.value).then((response) => {
          if (!response) return
          form.value.dictCode = response.data.dictCode
          notifyDictInvalidate(queryParams.value.dictType)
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
  const res = await libs.delDictData(row?.dictCode ?? ids.value)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
  notifyDictInvalidate(queryParams.value.dictType)
}

const handleExport = () => {
  download(
    'system/dict/data/export',
    {
      ...queryParams.value,
    },
    `dict_data_${new Date().getTime()}.xlsx`,
  )
}

onBeforeUnmount(() => {
  resetTooltip()
  resetConfirm()
})

getList(true)
</script>
