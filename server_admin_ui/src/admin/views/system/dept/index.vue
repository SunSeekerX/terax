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
        v-model="queryParams.deptName"
        placeholder="部门名称"
        aria-label="部门名称"
        clearable
        class="!w-[200px] max-w-full"
        @clear="handleQuery"
      />

      <template #actions>
        <el-button type="primary" icon="Search" native-type="submit" :loading="loading">搜索</el-button>
        <el-button icon="Refresh" :disabled="loading" @click="resetQuery">重置</el-button>
        <el-button :loading="loading" @click="() => getList(true)">刷新</el-button>
        <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
        <el-button v-if="libs.hasPermi('system:dept:add')" type="primary" plain icon="Plus" @click="handleAdd()">新增</el-button>
        <el-button type="info" plain icon="Sort" @click="toggleExpandAll">{{ isExpandAll ? '全部折叠' : '全部展开' }}</el-button>
      </template>
    </AdminFilterBar>

    <div class="md:flex-1 md:min-h-0">
      <VirtualTable
        v-if="refreshTable"
        v-loading="loading"
        :data="deptList"
        :height="isMobile ? '80dvh' : '100%'"
        row-key="deptId"
        :default-expand-all="isExpandAll"
        :tree-props="{ children: 'children', hasChildren: 'hasChildren' }"
      >
        <VirtualTableColumn prop="deptName" label="部门名称" min-width="240">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="deptName"
              label="部门名称"
              required
              text-class="font-medium text-[var(--el-text-color-primary)]"
              :disabled="!libs.hasPermi('system:dept:edit')"
              :save="(value) => saveDeptField(row, { deptName: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="orderNum" label="排序" width="124" sortable>
          <template #default="{ row }">
            <InlineNumber
              :row="row"
              field="orderNum"
              :min="0"
              :disabled="!libs.hasPermi('system:dept:edit')"
              :save="(value) => saveDeptField(row, { orderNum: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="status" label="状态" align="center" width="100">
          <template #default="{ row }">
            <el-switch
              v-model="row.status"
              active-value="0"
              inactive-value="1"
              :loading="Boolean(statusSaving[row.deptId])"
              :disabled="Number(row.parentId) === 0 || !libs.hasPermi('system:dept:edit')"
              @change="handleStatusChange(row)"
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
          min-width="240"
          class-name="small-padding fixed-width table-action-cell"
          :fixed="isMobile ? false : 'right'"
        >
          <template #default="scope">
            <!-- DEC_20260808_125453 操作列纯 HTML button + 整格委托 机制见 admin/libs/table_popper.js -->
            <div class="table-action-row" @click="onActionClick($event, scope.row)">
              <button
                v-if="libs.hasPermi('system:dept:edit')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="edit"
              >
                <el-icon><Edit /></el-icon>
                <span>修改</span>
              </button>
              <button
                v-if="libs.hasPermi('system:dept:add')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="add"
              >
                <el-icon><Plus /></el-icon>
                <span>新增</span>
              </button>
              <button
                v-if="scope.row.parentId != 0 && libs.hasPermi('system:dept:remove')"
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

    <!-- 添加或修改部门对话框 -->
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
      <el-form ref="deptRef" :model="form" :rules="rules" label-position="top">
        <div class="admin-form-grid">
          <el-form-item v-if="form.parentId !== 0" label="上级部门" prop="parentId" class="admin-form-span-2">
            <el-tree-select
              v-model="form.parentId"
              class="!w-full"
              :data="deptOptions"
              :props="{ value: 'deptId', label: 'deptName', children: 'children' }"
              value-key="deptId"
              placeholder="选择上级部门"
              check-strictly
              filterable
            />
          </el-form-item>
          <el-form-item label="部门名称" prop="deptName">
            <el-input v-model="form.deptName" placeholder="请输入部门名称" />
          </el-form-item>
          <el-form-item label="显示排序" prop="orderNum">
            <el-input-number v-model="form.orderNum" controls-position="right" :min="0" class="!w-[180px]" />
          </el-form-item>
          <el-form-item label="负责人" prop="leader">
            <el-input v-model="form.leader" placeholder="请输入负责人" maxlength="20" />
          </el-form-item>
          <el-form-item label="联系电话" prop="phone">
            <el-input v-model="form.phone" placeholder="请输入联系电话" maxlength="11" />
          </el-form-item>
          <el-form-item label="邮箱" prop="email">
            <el-input v-model="form.email" placeholder="请输入邮箱" maxlength="50" />
          </el-form-item>
          <el-form-item label="部门状态">
            <el-switch v-model="form.status" active-value="0" inactive-value="1" active-text="正常" inactive-text="停用" />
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

<script setup name="Dept">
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
import { useDict } from '@/admin/libs/dict.js'
import * as libs from '@/admin/libs/index.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'

const appStore = useAppStore()
const { isMobile } = useMobile()
const { sys_normal_disable } = useDict('sys_normal_disable')

const timeColumnWidth = ref(220)
const statusQuickOptions = computed(() => [
  { label: '全部', value: '' },
  ...(sys_normal_disable.value.length
    ? sys_normal_disable.value.map((item) => ({ label: item.label, value: item.value, dot: String(item.value) === '0' ? 'success' : 'warning' }))
    : [{ label: '正常', value: '0', dot: 'success' }, { label: '停用', value: '1', dot: 'warning' }]),
])

const saveDeptField = (row, patch) => queueEntitySave(`system:dept:${row.deptId}`, async (assertContext) => {
  const res = await libs.getDept(row.deptId)
  assertContext()
  if (!res?.data) return false
  return libs.updateDept({ ...res.data, ...patch })
})

const statusSaving = reactive({})
const handleStatusChange = async (row) => {
  const nextStatus = row.status
  const prevStatus = String(nextStatus) === '0' ? '1' : '0'
  statusSaving[row.deptId] = true
  try {
    const res = await saveDeptField(row, { status: nextStatus })
    if (!res || (typeof res === 'object' && res.code !== undefined && res.code !== 200)) {
      row.status = prevStatus
      return
    }
    libs.msgSuccess('已保存')
  } catch {
    row.status = prevStatus
  } finally {
    delete statusSaving[row.deptId]
  }
}

// DEC_20260808_125453 纯 HTML 按钮的 class + 整格事件委托 机制见 admin/libs/table_popper.js
// btn 尺寸档位从 appStore.size 派生(与 main.js 的 app.use(ElementPlus, computed(...)) 同源),不写死
const { btn, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const actionHandlers = {
  edit: (row) => handleUpdate(row),
  add: (row) => handleAdd(row),
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  del: (row, el) =>
    openConfirm(el, `是否确认删除名称为"${row.deptName}"的数据项?`, () => handleDelete(row), { width: 300 }),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl) return
  if (actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

const deptRef = ref(null)
const deptList = ref([])
const open = ref(false)
const loading = ref(true)
const title = ref('')
const deptOptions = ref([])
const isExpandAll = ref(true)
const refreshTable = ref(true)

const data = reactive({
  form: {},
  queryParams: {
    deptName: undefined,
    status: undefined,
  },
  rules: {
    parentId: [{ required: true, message: '上级部门不能为空', trigger: 'blur' }],
    deptName: [{ required: true, message: '部门名称不能为空', trigger: 'blur' }],
    orderNum: [{ required: true, message: '显示排序不能为空', trigger: 'blur' }],
    email: [{ type: 'email', message: '请输入正确的邮箱地址', trigger: ['blur', 'change'] }],
    phone: [{ pattern: /^1[3|4|5|6|7|8|9][0-9]\d{8}$/, message: '请输入正确的手机号码', trigger: 'blur' }],
  },
})

const { queryParams, form, rules } = toRefs(data)

// showLoading 默认 false:变更后刷新静默,不闪整表遮罩;只有导航类(搜索/重置/挂载)显式传 true
const getList = (showLoading = false) => {
  if (showLoading) loading.value = true
  libs.listDept(queryParams.value).then((response) => {
    loading.value = false
    if (!response) return
    // 整表替换前清共用弹层的行内锚点(见 admin/libs/table_popper.js)
    resetTooltip()
    resetConfirm()
    deptList.value = libs.handleTree(response.data, 'deptId')
  })
}

const cancel = () => {
  open.value = false
  reset()
}

const reset = () => {
  form.value = {
    deptId: undefined,
    parentId: undefined,
    deptName: undefined,
    orderNum: 0,
    leader: undefined,
    phone: undefined,
    email: undefined,
    status: '0',
  }
  deptRef.value?.resetFields()
}

const handleQuery = () => {
  getList(true)
}

const onStatusQuickChange = (value) => {
  queryParams.value.status = value || undefined
  handleQuery()
}

const resetQuery = () => {
  queryParams.value.deptName = undefined
  queryParams.value.status = undefined
  handleQuery()
}

const handleAdd = (row) => {
  reset()
  libs.listDept().then((response) => {
    if (!response) return
    deptOptions.value = libs.handleTree(response.data, 'deptId')
  })
  if (row?.deptId != undefined) {
    form.value.parentId = row.deptId
  }
  open.value = true
  title.value = '添加部门'
}

const toggleExpandAll = () => {
  resetTooltip()
  resetConfirm()
  refreshTable.value = false
  isExpandAll.value = !isExpandAll.value
  nextTick(() => {
    refreshTable.value = true
  })
}

const handleUpdate = (row) => {
  reset()
  libs.listDeptExcludeChild(row.deptId).then((response) => {
    if (!response) return
    deptOptions.value = libs.handleTree(response.data, 'deptId')
  })
  libs.getDept(row.deptId).then((response) => {
    if (!response) return
    form.value = response.data
    open.value = true
    title.value = '修改部门'
  })
}

const saving = ref(false)
const submitForm = (closeAfter = false) => {
  if (saving.value) return
  deptRef.value.validate((valid) => {
    if (valid) {
      saving.value = true
      if (form.value.deptId != undefined) {
        libs.updateDept(form.value).then((response) => {
          if (!response) return
          libs.msgSuccess('修改成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      } else {
        libs.addDept(form.value).then((response) => {
          if (!response) return
          form.value.deptId = response.data.deptId
          libs.msgSuccess('新增成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      }
    }
  })
}

const handleDelete = async (row) => {
  const res = await libs.delDept(row.deptId)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
}

onBeforeUnmount(() => {
  resetTooltip()
  resetConfirm()
})

getList(true)
</script>
