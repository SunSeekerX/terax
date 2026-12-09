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
        v-model="queryParams.postCode"
        placeholder="岗位编码"
        aria-label="岗位编码"
        clearable
        class="!w-[180px] max-w-full"
        @clear="handleQuery"
      />
      <el-input
        v-model="queryParams.postName"
        placeholder="岗位名称"
        aria-label="岗位名称"
        clearable
        class="!w-[180px] max-w-full"
        @clear="handleQuery"
      />

      <template #actions>
        <el-button type="primary" icon="Search" native-type="submit" :loading="loading">搜索</el-button>
        <el-button icon="Refresh" :disabled="loading" @click="resetQuery">重置</el-button>
        <el-button :loading="loading" @click="() => getList(true)">刷新</el-button>
        <template v-if="libs.hasPermi('system:post:add') || libs.hasPermi('system:post:export')">
          <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
          <el-button v-if="libs.hasPermi('system:post:add')" type="primary" plain icon="Plus" @click="handleAdd">新增</el-button>
          <el-button v-if="libs.hasPermi('system:post:export')" type="warning" plain icon="Download" @click="handleExport">导出</el-button>
        </template>
      </template>
    </AdminFilterBar>

    <div
      v-if="libs.hasPermi('system:post:edit') || libs.hasPermi('system:post:remove')"
      class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0"
    >
      <span class="tabular-nums text-[var(--el-text-color-secondary)]">已选 {{ ids.length }} 项</span>
      <el-button v-if="libs.hasPermi('system:post:edit')" type="success" plain icon="Edit" :disabled="single" @click="handleUpdate()">修改</el-button>
      <el-popconfirm
        v-if="libs.hasPermi('system:post:remove')"
        :title="`是否确认删除岗位编号为&quot;${ids}&quot;的数据项?`"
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
      storage-key="system:post"
      :auto-scroll="false"
      @pagination="() => getList(true)"
    />

    <div class="md:flex-1 md:min-h-0">
      <VirtualTable
        ref="tableRef"
        v-loading="loading"
        :data="postList"
        row-key="postId"
        :height="isMobile ? '80dvh' : '100%'"
        @selection-change="handleSelectionChange"
      >
        <VirtualTableColumn type="selection" width="48" align="center" />
        <VirtualTableColumn label="岗位编号" align="center" prop="postId" width="96">
          <template #default="{ row }">
            <CopyText :value="row.postId" class="font-mono tabular-nums" />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="岗位编码" prop="postCode" min-width="150">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="postCode"
              label="岗位编码"
              required
              mono
              :disabled="!libs.hasPermi('system:post:edit')"
              :save="(value) => savePostField(row, { postCode: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="岗位名称" prop="postName" min-width="170">
          <template #default="{ row }">
            <InlineText
              :row="row"
              field="postName"
              label="岗位名称"
              required
              text-class="font-medium text-[var(--el-text-color-primary)]"
              :disabled="!libs.hasPermi('system:post:edit')"
              :save="(value) => savePostField(row, { postName: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="岗位排序" prop="postSort" width="124">
          <template #default="{ row }">
            <InlineNumber
              :row="row"
              field="postSort"
              label="岗位排序"
              :min="0"
              :disabled="!libs.hasPermi('system:post:edit')"
              :save="(value) => savePostField(row, { postSort: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="状态" align="center" prop="status" width="100">
          <template #default="{ row }">
            <el-switch
              v-model="row.status"
              active-value="0"
              inactive-value="1"
              :loading="Boolean(statusSaving[row.postId])"
              :disabled="!libs.hasPermi('system:post:edit')"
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
          min-width="170"
          align="left"
          class-name="small-padding fixed-width table-action-cell"
          :fixed="isMobile ? false : 'right'"
        >
          <template #default="scope">
            <!-- DEC_20260808_125453 操作列纯 HTML button + 整格委托 机制见 admin/libs/table_popper.js -->
            <div class="table-action-row" @click="onActionClick($event, scope.row)">
              <button
                v-if="libs.hasPermi('system:post:edit')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="edit"
              >
                <el-icon><Edit /></el-icon>
                <span>修改</span>
              </button>
              <button
                v-if="libs.hasPermi('system:post:remove')"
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

    <!-- 添加或修改岗位对话框 -->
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
      <el-form ref="postRef" :model="form" :rules="rules" label-position="top">
        <div class="admin-form-grid">
          <el-form-item label="岗位名称" prop="postName">
            <el-input v-model="form.postName" placeholder="请输入岗位名称" />
          </el-form-item>
          <el-form-item label="岗位编码" prop="postCode">
            <el-input v-model="form.postCode" placeholder="请输入编码名称" />
          </el-form-item>
          <el-form-item label="岗位顺序" prop="postSort">
            <el-input-number v-model="form.postSort" controls-position="right" :min="0" class="!w-[180px]" />
          </el-form-item>
          <el-form-item label="岗位状态" prop="status">
            <el-switch v-model="form.status" active-value="0" inactive-value="1" active-text="正常" inactive-text="停用" />
          </el-form-item>
          <el-form-item label="备注" prop="remark" class="admin-form-span-2">
            <el-input v-model="form.remark" type="textarea" :rows="2" placeholder="请输入内容" />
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

<script setup name="Post">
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
import * as pagePref from '@/admin/libs/page_pref.js'
import { download } from '@/admin/libs/request.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import { useListQuery } from '@/shared/libs/use_list_query.js'

const savePostField = (row, patch) => queueEntitySave(`system:post:${row.postId}`, async (assertContext) => {
  const res = await libs.getPost(row.postId)
  assertContext()
  if (!res?.data) return false
  return libs.updatePost({ ...res.data, ...patch })
})

const statusSaving = reactive({})
const handleStatusChange = async (row) => {
  const nextStatus = row.status
  const prevStatus = String(nextStatus) === '0' ? '1' : '0'
  statusSaving[row.postId] = true
  try {
    const res = await savePostField(row, { status: nextStatus })
    if (!res || (typeof res === 'object' && res.code !== undefined && res.code !== 200)) {
      row.status = prevStatus
      return
    }
    libs.msgSuccess('已保存')
  } catch {
    row.status = prevStatus
  } finally {
    delete statusSaving[row.postId]
  }
}

const { sys_normal_disable } = useDict('sys_normal_disable')
const { isMobile } = useMobile()
const appStore = useAppStore()

const tableRef = ref(null)
const postRef = ref(null)
const timeColumnWidth = ref(220)

const statusQuickOptions = computed(() => [
  { label: '全部', value: '' },
  ...(sys_normal_disable.value.length
    ? sys_normal_disable.value.map((item) => ({ label: item.label, value: item.value, dot: String(item.value) === '0' ? 'success' : 'warning' }))
    : [{ label: '正常', value: '0', dot: 'success' }, { label: '停用', value: '1', dot: 'warning' }]),
])

// DEC_20260808_125453 纯 HTML 按钮的 class + 整格事件委托 机制见 admin/libs/table_popper.js
// btn 尺寸档位从 appStore.size 派生(与 main.js 的 app.use(ElementPlus, computed(...)) 同源),不写死
const { btn, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const actionHandlers = {
  edit: (row) => handleUpdate(row),
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  del: (row, el) =>
    openConfirm(el, `是否确认删除岗位编号为"${row.postId}"的数据项?`, () => handleDelete(row), { width: 300 }),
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

const data = reactive({
  form: {},
  rules: {
    postName: [{ required: true, message: '岗位名称不能为空', trigger: 'blur' }],
    postCode: [{ required: true, message: '岗位编码不能为空', trigger: 'blur' }],
    postSort: [{ required: true, message: '岗位顺序不能为空', trigger: 'blur' }],
  },
})

const { form, rules } = toRefs(data)

// 查询岗位列表
const { loading, rows: postList, total, page, pageSize, query: queryParams, load } = useListQuery({
  api: libs.listPost,
  defaultQuery: () => ({ postCode: undefined, postName: undefined, status: undefined }),
  pageSize: 100,
  storageKey: 'system:post',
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
    postId: undefined,
    postCode: undefined,
    postName: undefined,
    postSort: 0,
    status: '0',
    remark: undefined,
  }
  postRef.value?.resetFields()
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
  queryParams.value.postCode = undefined
  queryParams.value.postName = undefined
  queryParams.value.status = undefined
  handleQuery()
}

const handleSelectionChange = (selection) => {
  ids.value = selection.map((item) => item.postId)
  single.value = selection.length != 1
  multiple.value = !selection.length
}

const clearSelection = () => {
  tableRef.value?.clearSelection()
}

const handleAdd = () => {
  reset()
  open.value = true
  title.value = '添加岗位'
}

const handleUpdate = (row) => {
  reset()
  const postId = row?.postId ?? ids.value[0]
  if (postId == null) return
  libs.getPost(postId).then((response) => {
    if (!response) return
    form.value = response.data
    open.value = true
    title.value = '修改岗位'
  })
}

const saving = ref(false)
const submitForm = (closeAfter = false) => {
  if (saving.value) return
  postRef.value.validate((valid) => {
    if (valid) {
      saving.value = true
      if (form.value.postId != undefined) {
        libs.updatePost(form.value).then((response) => {
          if (!response) return
          libs.msgSuccess('修改成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      } else {
        libs.addPost(form.value).then((response) => {
          if (!response) return
          form.value.postId = response.data.postId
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
  const res = await libs.delPost(row?.postId ?? ids.value)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
}

const handleExport = () => {
  download(
    'system/post/export',
    {
      ...queryParams.value,
    },
    `post_${new Date().getTime()}.xlsx`,
  )
}

onBeforeUnmount(() => {
  resetTooltip()
  resetConfirm()
})

getList(true)
</script>
