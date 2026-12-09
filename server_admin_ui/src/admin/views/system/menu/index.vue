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
        v-model="queryParams.menuName"
        placeholder="菜单名称"
        aria-label="菜单名称"
        clearable
        class="!w-[190px] max-w-full"
        @clear="handleQuery"
      />
      <template #actions>
        <el-button type="primary" native-type="submit" icon="Search" :loading="loading">搜索</el-button>
        <el-button icon="Refresh" :disabled="loading" @click="resetQuery">重置</el-button>
        <el-button :loading="loading" @click="() => getList(true)">刷新</el-button>
        <span class="h-4 w-px bg-[var(--el-border-color)] mx-0.5" aria-hidden="true" />
        <el-button v-if="libs.hasPermi('system:menu:add')" type="primary" plain icon="Plus" @click="handleAdd()">新增</el-button>
        <el-button type="info" plain icon="Sort" @click="toggleExpandAll">{{ isExpandAll ? '全部折叠' : '全部展开' }}</el-button>
      </template>
    </AdminFilterBar>

    <div class="md:flex-1 md:min-h-0">
      <VirtualTable
        v-if="refreshTable"
        v-loading="loading"
        :data="menuList"
        :height="isMobile ? '80dvh' : '100%'"
        row-key="menuId"
        :default-expand-all="isExpandAll"
        :tree-props="{ children: 'children', hasChildren: 'hasChildren' }"
      >
        <VirtualTableColumn
          prop="menuName"
          label="菜单名称"
          min-width="230"
          class-name="[&>.cell]:flex [&>.cell]:items-center [&>.cell>span]:shrink-0 [&>.cell>button]:shrink-0"
        >
          <template #default="{ row }">
            <div class="flex flex-1 min-w-0 items-center gap-1.5">
              <MenuIcon :icon-class="row.icon" class="shrink-0" />
              <InlineText
                :row="row"
                field="menuName"
                label="菜单名称"
                placeholder="未命名菜单"
                required
                text-class="font-medium"
                class="flex-1 min-w-0"
                :disabled="!libs.hasPermi('system:menu:edit')"
                :save="(value) => saveMenuField(row, { menuName: value })"
              />
              <span :class="tag({ type: getMenuTypeMeta(row.menuType).tag })" class="shrink-0">{{ getMenuTypeMeta(row.menuType).label }}</span>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="orderNum" label="排序" width="108" sortable>
          <template #default="{ row }">
            <InlineNumber
              :row="row"
              field="orderNum"
              :min="0"
              :disabled="!libs.hasPermi('system:menu:edit')"
              :save="(value) => saveMenuField(row, { orderNum: value })"
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="path" label="路由地址 / 参数" min-width="135">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-0.5 py-0.5 min-w-0">
              <InlineText
                :row="row"
                field="path"
                label="路由地址"
                :placeholder="row.menuType === 'F' ? '不适用' : '未配置'"
                mono
                :disabled="row.menuType === 'F' || !libs.hasPermi('system:menu:edit')"
                :save="(value) => saveMenuField(row, { path: value })"
              />
              <div v-if="row.menuType === 'C' && row.query" class="flex items-center gap-1 text-[var(--el-text-color-secondary)] max-w-full">
                <span class="shrink-0">参数</span>
                <CopyText :value="row.query" class="font-mono min-w-0" nowrap />
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="component" label="组件路径 / 权限标识" min-width="165">
          <template #default="{ row }">
            <div v-if="row.component || row.menuType === 'C' || row.perms || row.menuType !== 'M'" class="flex flex-col items-start gap-0.5 py-0.5 min-w-0">
              <div v-if="row.component || row.menuType === 'C'" class="flex items-center gap-1 max-w-full">
                <span class="shrink-0 text-[var(--el-text-color-secondary)]">组件</span>
                <CopyText :value="row.component" placeholder="未配置" class="font-mono min-w-0" nowrap />
              </div>
              <div v-if="row.perms || row.menuType !== 'M'" class="flex items-center gap-1 max-w-full min-w-0">
                <span class="shrink-0 text-[var(--el-text-color-secondary)]">权限</span>
                <InlineText
                  :row="row"
                  field="perms"
                  label="权限标识"
                  placeholder="未配置"
                  mono
                  :maxlength="100"
                  class="min-w-0"
                  :disabled="row.menuType === 'M' || !libs.hasPermi('system:menu:edit')"
                  :save="(value) => saveMenuField(row, { perms: value })"
                />
              </div>
            </div>
            <span v-else class="text-t-muted">-</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="status" label="状态 / 属性" min-width="136">
          <template #default="{ row }">
            <div class="flex flex-col items-start gap-1 py-0.5">
              <div class="flex flex-wrap items-center gap-1">
                <AdminStatusDot
                  :type="String(row.status) === '0' ? 'success' : 'danger'"
                  :label="dictLabel(sys_normal_disable, row.status, String(row.status) === '0' ? '正常' : '停用')"
                  :pulse="String(row.status) === '0'"
                />
                <span v-if="row.menuType !== 'F'" :class="tag({ type: String(row.visible) === '0' ? 'info' : 'warning' })">
                  {{ dictLabel(sys_show_hide, row.visible, String(row.visible) === '0' ? '显示' : '隐藏') }}
                </span>
              </div>
              <div v-if="(row.menuType !== 'F' && row.isFrame == 0) || row.menuType === 'C'" class="flex flex-wrap items-center gap-1">
                <span v-if="row.menuType !== 'F' && row.isFrame == 0" :class="tag({ type: 'success' })">外链</span>
                <span v-if="row.menuType === 'C'" :class="tag({ type: row.isCache == 0 ? 'success' : 'info' })">
                  {{ row.isCache == 0 ? '缓存' : '不缓存' }}
                </span>
              </div>
            </div>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn prop="createTime" label="创建时间" align="left" :width="timeColumnWidth" class-name="audit-date-time" sortable>
          <template #default="{ row }">
            <CopyText
              :value="row.createTime ? libs.formatDateTime(row.createTime) : ''"
              :copy-value="row.createTime"
              placeholder="未记录"
              class="font-mono tabular-nums"
              nowrap
            />
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn
          label="操作"
          align="left"
          min-width="225"
          class-name="small-padding fixed-width table-action-cell"
          :fixed="isMobile ? false : 'right'"
        >
          <template #default="scope">
            <!-- DEC_20260808_125453 操作列纯 HTML button + 整格委托 机制见 admin/libs/table_popper.js -->
            <div class="table-action-row" @click="onActionClick($event, scope.row)">
              <button
                v-if="libs.hasPermi('system:menu:edit')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="edit"
              >
                <el-icon><Edit /></el-icon>
                <span>修改</span>
              </button>
              <button
                v-if="libs.hasPermi('system:menu:add')"
                type="button"
                :class="btn({ plain: true, type: 'primary' })"
                data-act="add"
              >
                <el-icon><Plus /></el-icon>
                <span>新增</span>
              </button>
              <button
                v-if="libs.hasPermi('system:menu:remove')"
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

    <!-- 添加或修改菜单对话框 -->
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
      <el-form ref="menuRef" :model="form" :rules="rules" label-position="top">
        <div class="admin-form-grid">
          <el-form-item label="上级菜单" class="admin-form-span-2">
            <el-tree-select
              v-model="form.parentId"
              class="!w-full"
              :data="menuOptions"
              :props="{ value: 'menuId', label: 'menuName', children: 'children' }"
              value-key="menuId"
              placeholder="选择上级菜单"
              check-strictly
              filterable
            />
          </el-form-item>
          <el-form-item label="菜单类型" prop="menuType" class="admin-form-span-2">
            <el-radio-group v-model="form.menuType">
              <el-radio value="M">目录</el-radio>
              <el-radio value="C">菜单</el-radio>
              <el-radio value="F">按钮</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item v-if="form.menuType != 'F'" label="菜单图标" prop="icon" class="admin-form-span-2">
            <el-input v-model="form.icon" placeholder="点击选择图标" readonly @click="openIconSelect">
              <template #prefix>
                <span v-if="form.icon" class="el-input__icon inline-flex items-center text-[16px] w-4 h-8">
                  <MenuIcon :icon-class="form.icon" />
                </span>
                <el-icon v-else class="w-4 h-8"><Search /></el-icon>
              </template>
            </el-input>
            <IconSelect ref="iconSelectRef" @selected="selected" :active-icon="form.icon" />
          </el-form-item>
          <el-form-item label="菜单名称" prop="menuName">
            <el-input v-model="form.menuName" placeholder="请输入菜单名称" />
          </el-form-item>
          <el-form-item label="显示排序" prop="orderNum">
            <el-input-number v-model="form.orderNum" controls-position="right" :min="0" class="!w-[180px]" />
          </el-form-item>
          <el-form-item v-if="form.menuType != 'F'" prop="path">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content="访问的路由地址,如:`user`,如外网地址需内链访问则以`http(s)://`开头" placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                路由地址
              </span>
            </template>
            <el-input v-model="form.path" placeholder="请输入路由地址" />
          </el-form-item>
          <el-form-item v-if="form.menuType != 'F'">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content="选择是外链则路由地址需要以`http(s)://`开头" placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                是否外链
              </span>
            </template>
            <el-switch v-model="form.isFrame" active-value="0" inactive-value="1" active-text="是" inactive-text="否" />
          </el-form-item>
          <el-form-item v-if="form.menuType == 'C'" prop="component">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content="访问的组件路径,如:`system/user/index`,默认在`views`目录下" placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                组件路径
              </span>
            </template>
            <el-input v-model="form.component" placeholder="请输入组件路径" />
          </el-form-item>
          <el-form-item v-if="form.menuType != 'M'">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content="控制器中定义的权限字符,如:@PreAuthorize(`@ss.hasPermi('system:user:list')`)" placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                权限字符
              </span>
            </template>
            <el-input v-model="form.perms" placeholder="请输入权限标识" maxlength="100" />
          </el-form-item>
          <el-form-item v-if="form.menuType == 'C'">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content='访问路由的默认传递参数,如:`{"id": 1, "name": "ry"}`' placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                路由参数
              </span>
            </template>
            <el-input v-model="form.query" placeholder="请输入路由参数" maxlength="255" />
          </el-form-item>
          <el-form-item v-if="form.menuType == 'C'">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content="选择是则会被`keep-alive`缓存,需要匹配组件的`name`和地址保持一致" placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                是否缓存
              </span>
            </template>
            <el-switch v-model="form.isCache" active-value="0" inactive-value="1" active-text="缓存" inactive-text="不缓存" />
          </el-form-item>
          <el-form-item v-if="form.menuType != 'F'">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content="选择隐藏则路由将不会出现在侧边栏,但仍然可以访问" placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                显示状态
              </span>
            </template>
            <el-switch v-model="form.visible" active-value="0" inactive-value="1" active-text="显示" inactive-text="隐藏" />
          </el-form-item>
          <el-form-item v-if="form.menuType != 'F'">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-tooltip content="选择停用则路由将不会出现在侧边栏,也不能被访问" placement="top">
                  <el-icon><QuestionFilled /></el-icon>
                </el-tooltip>
                菜单状态
              </span>
            </template>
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

<script setup name="Menu">
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import AdminStatusDot from '@/admin/components/admin_status_dot.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import DialogSaveFooter from '@/admin/components/dialog_save_footer.vue'
import IconSelect from '@/admin/components/icon_select/index.vue'
import InlineNumber from '@/admin/components/inline_number.vue'
import InlineText from '@/admin/components/inline_text.vue'
import { queueEntitySave } from '@/admin/libs/entity_save_queue.js'
import MenuIcon from '@/admin/components/menu_icon/index.vue'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useMobile } from '@/admin/libs/composables.js'
import { useDict } from '@/admin/libs/dict.js'
import * as libs from '@/admin/libs/index.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'

const { isMobile } = useMobile()
const appStore = useAppStore()
const { sys_show_hide, sys_normal_disable } = useDict('sys_show_hide', 'sys_normal_disable')

const timeColumnWidth = ref(220)
const dictLabel = (options, value, fallback) => options?.find((item) => String(item.value) === String(value))?.label ?? fallback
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
  add: (row) => handleAdd(row),
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  del: (row, el) =>
    openConfirm(el, `是否确认删除名称为"${row.menuName}"的数据项?`, () => handleDelete(row), { width: 300 }),
}

const onActionClick = (event, row) => {
  const actEl = event.target.closest('[data-act]')
  if (!actEl) return
  if (actEl.classList.contains('is-disabled')) return
  actionHandlers[actEl.dataset.act]?.(row, actEl)
}

// 菜单类型展示映射(M目录 C菜单 F按钮);脏数据/空值兜底防止渲染崩表
const menuTypeMeta = {
  M: { label: '目录', tag: 'warning' },
  C: { label: '菜单', tag: 'primary' },
  F: { label: '按钮', tag: 'info' },
}
const getMenuTypeMeta = (type) => menuTypeMeta[type] || { label: type || '未知', tag: 'info' }

const menuRef = ref(null)
const menuList = ref([])
const open = ref(false)
const loading = ref(true)
const title = ref('')
const menuOptions = ref([])
const isExpandAll = ref(false)
const refreshTable = ref(true)
const iconSelectRef = ref(null)

const data = reactive({
  form: {},
  queryParams: {
    menuName: undefined,
    status: undefined,
    visible: undefined,
  },
  rules: {
    menuName: [{ required: true, message: '菜单名称不能为空', trigger: 'blur' }],
    orderNum: [{ required: true, message: '菜单顺序不能为空', trigger: 'blur' }],
    path: [{ required: true, message: '路由地址不能为空', trigger: 'blur' }],
  },
})

const { queryParams, form, rules } = toRefs(data)
const saveMenuField = (row, patch) => queueEntitySave(`system:menu:${row.menuId}`, async (assertContext) => {
  const res = await libs.getMenu(row.menuId)
  assertContext()
  if (!res?.data) return false
  return libs.updateMenu({ ...res.data, ...patch })
})

// showLoading 默认 false:变更后刷新静默,不闪整表遮罩;只有导航类(搜索/重置/刷新/挂载)显式传 true
const getList = (showLoading = false) => {
  if (showLoading) loading.value = true
  libs.listMenu(queryParams.value).then((response) => {
    loading.value = false
    if (!response) return
    // 整表替换前清共用弹层的行内锚点(见 admin/libs/table_popper.js)
    resetTooltip()
    resetConfirm()
    menuList.value = libs.handleTree(response.data, 'menuId')
  })
}

const getTreeselect = () => {
  menuOptions.value = []
  return libs.listMenu().then((response) => {
    if (!response) return
    const menu = { menuId: 0, menuName: '主类目', children: [] }
    menu.children = libs.handleTree(response.data, 'menuId')
    menuOptions.value.push(menu)
  })
}

const cancel = () => {
  open.value = false
  reset()
}

const reset = () => {
  form.value = {
    menuId: undefined,
    parentId: 0,
    menuName: undefined,
    icon: undefined,
    menuType: 'M',
    orderNum: undefined,
    isFrame: '1',
    isCache: '0',
    visible: '0',
    status: '0',
  }
  menuRef.value?.resetFields()
}

const openIconSelect = () => {
  if (saving.value) return
  iconSelectRef.value?.open()
}

const selected = (name) => {
  if (saving.value) return
  form.value.icon = name
}

const handleQuery = () => {
  getList(true)
}

const onStatusQuickChange = (value) => {
  queryParams.value.status = value || undefined
  handleQuery()
}

const resetQuery = () => {
  queryParams.value.menuName = undefined
  queryParams.value.status = undefined
  queryParams.value.visible = undefined
  handleQuery()
}

const handleAdd = (row) => {
  reset()
  getTreeselect()
  if (row?.menuId) {
    form.value.parentId = row.menuId
  } else {
    form.value.parentId = 0
  }
  open.value = true
  title.value = '添加菜单'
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

const handleUpdate = async (row) => {
  reset()
  await getTreeselect()
  libs.getMenu(row.menuId).then((response) => {
    if (!response) return
    form.value = response.data
    open.value = true
    title.value = '修改菜单'
  })
}

const saving = ref(false)
const submitForm = (closeAfter = false) => {
  if (saving.value) return
  menuRef.value.validate((valid) => {
    if (valid) {
      saving.value = true
      if (form.value.menuId != undefined) {
        libs.updateMenu(form.value).then((response) => {
          if (!response) return
          libs.msgSuccess('修改成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      } else {
        libs.addMenu(form.value).then((response) => {
          if (!response) return
          form.value.menuId = response.data.menuId
          libs.msgSuccess('新增成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      }
    }
  })
}

const handleDelete = async (row) => {
  const res = await libs.delMenu(row.menuId)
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
