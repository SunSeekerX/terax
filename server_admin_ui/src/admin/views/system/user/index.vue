<template>
  <div
    class="app-container relative flex flex-col md:flex-row gap-3 md:h-full md:min-h-0"
    :style="isMobile ? undefined : { height: 'calc(100dvh - var(--admin-header-height))' }"
  >
    <TimeColumnProbe v-model="timeColumnWidth" />

    <!-- 左侧部门树 -->
    <section
      v-if="libs.hasPermi('system:dept:query')"
      class="w-full md:w-[216px] shrink-0 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] p-2.5 flex flex-col gap-2 md:h-full md:min-h-0"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="font-medium text-[var(--el-text-color-primary)]">部门筛选</span>
        <el-button v-if="queryParams.deptId != null" link type="primary" @click="clearDeptFilter">全部部门</el-button>
      </div>
      <el-input
        v-model="deptName"
        placeholder="搜索部门名称"
        aria-label="搜索部门名称"
        clearable
        prefix-icon="Search"
      />
      <div class="min-h-0 flex-1 overflow-auto max-h-[220px] md:max-h-none">
        <el-tree
          ref="deptTreeRef"
          :data="deptOptions"
          :props="{ label: 'label', children: 'children' }"
          :expand-on-click-node="false"
          :filter-node-method="filterNode"
          node-key="id"
          highlight-current
          default-expand-all
          @node-click="handleNodeClick"
        />
      </div>
    </section>

    <!-- 右侧用户列表 -->
    <div class="flex-1 min-w-0 md:min-h-0 flex flex-col gap-2">
      <AdminFilterBar
        quick-label="状态"
        :quick-options="statusQuickOptions"
        :quick-value="queryParams.status ?? ''"
        :disabled="loading"
        @quick-change="onStatusQuickChange"
        @submit="handleQuery"
      >
        <template #headerRight>
          <el-button v-if="libs.hasPermi('system:user:add')" type="primary" plain icon="Plus" @click="handleAdd">新增</el-button>
          <el-button v-if="libs.hasPermi('system:user:import')" type="info" plain icon="Upload" @click="handleImport">导入</el-button>
          <el-button v-if="libs.hasPermi('system:user:export')" type="warning" plain icon="Download" @click="handleExport">导出</el-button>
          <right-toolbar :columns="columns" @queryTable="() => getList(true)" />
        </template>

        <el-input
          v-model="queryParams.userName"
          placeholder="用户名称"
          aria-label="用户名称"
          clearable
          class="!w-[170px] max-w-full"
          @clear="handleQuery"
        />
        <el-input
          v-model="queryParams.phonenumber"
          placeholder="手机号码"
          aria-label="手机号码"
          clearable
          class="!w-[170px] max-w-full"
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
          <el-button type="primary" icon="Search" native-type="submit" :loading="loading">搜索</el-button>
          <el-button icon="Refresh" :disabled="loading" @click="resetQuery">重置</el-button>
        </template>
      </AdminFilterBar>

      <div
        v-if="libs.hasPermi('system:user:edit') || libs.hasPermi('system:user:remove')"
        class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-1.5 [&_.el-button+_.el-button]:!ml-0"
      >
        <span class="tabular-nums text-[var(--el-text-color-secondary)]">已选 {{ ids.length }} 项</span>
        <el-button v-if="libs.hasPermi('system:user:edit')" type="success" plain icon="Edit" :disabled="single" @click="handleUpdate()">修改</el-button>
        <el-popconfirm
          v-if="libs.hasPermi('system:user:remove')"
          :title="`是否确认删除用户编号为&quot;${ids}&quot;的数据项?`"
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
        storage-key="system:user"
        :auto-scroll="false"
        @pagination="() => getList(true)"
      />

      <div class="md:flex-1 md:min-h-0">
        <VirtualTable
          ref="tableRef"
          v-loading="loading"
          :data="userList"
          row-key="userId"
          :height="isMobile ? '80dvh' : '100%'"
          @selection-change="handleSelectionChange"
        >
          <VirtualTableColumn type="selection" width="48" align="center" />
          <VirtualTableColumn v-if="columns[0].visible" key="account" label="用户账号 / 昵称" prop="userName" min-width="180">
            <template #default="{ row }">
              <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5">
                <div class="flex flex-wrap items-center gap-1.5 min-w-0">
                  <CopyText :value="row.userName" class="font-mono font-medium text-[var(--el-text-color-primary)]" />
                  <CopyText
                    :value="row.userId != null ? `#${row.userId}` : ''"
                    :copy-value="row.userId"
                    class="font-mono tabular-nums text-[var(--el-text-color-secondary)]"
                  />
                </div>
                <InlineText
                  :row="row"
                  field="nickName"
                  label="用户昵称"
                  placeholder="未设置昵称"
                  required
                  :maxlength="30"
                  text-class="text-[var(--el-text-color-secondary)]"
                  :disabled="Number(row.userId) === 1 || !libs.hasPermi('system:user:edit')"
                  :save="(value) => saveUserField(row, { nickName: value })"
                />
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn v-if="columns[1].visible" key="contact" label="部门 / 手机号" prop="dept.deptName" min-width="180">
            <template #default="{ row }">
              <div class="flex flex-col items-start gap-0.5 min-w-0 py-0.5 w-full">
                <InlineSelect
                  :model-value="Object.hasOwn(deptDrafts, row.userId) ? deptDrafts[row.userId] : (row.deptId ?? '')"
                  :options="flatDeptOptions"
                  :loading="Boolean(deptSaving[row.userId])"
                  filterable
                  placeholder="未分配部门"
                  aria-label="归属部门"
                  class="w-full max-w-full"
                  :disabled="Number(row.userId) === 1 || !libs.hasPermi('system:user:edit') || !flatDeptOptions.length"
                  @change="(value) => saveUserDept(row, value)"
                >
                  <template #label="{ label }">
                    <span>{{ Object.hasOwn(deptDrafts, row.userId) ? label : row.dept?.deptName || label || '未分配部门' }}</span>
                  </template>
                </InlineSelect>
                <div v-if="deptErrors[row.userId]" class="flex flex-col gap-1 text-[var(--el-color-danger)]" role="status">
                  <span>未保存：{{ deptErrors[row.userId] }}</span>
                  <div class="flex flex-wrap gap-1 [&_.el-button+_.el-button]:!ml-0">
                    <el-button plain type="primary" :disabled="Boolean(deptSaving[row.userId])" @click="saveUserDept(row, deptDrafts[row.userId])">重试</el-button>
                    <el-button plain :disabled="Boolean(deptSaving[row.userId])" @click="discardUserDept(row)">取消</el-button>
                  </div>
                </div>
                <InlineText
                  :row="row"
                  field="phonenumber"
                  label="手机号码"
                  placeholder="未填写手机号"
                  mono
                  :maxlength="11"
                  :pattern="phonePattern"
                  pattern-message="请输入正确的11位手机号"
                  text-class="text-[var(--el-text-color-secondary)]"
                  :disabled="Number(row.userId) === 1 || !libs.hasPermi('system:user:edit')"
                  :save="(value) => saveUserField(row, { phonenumber: value })"
                />
              </div>
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn v-if="columns[2].visible" key="status" label="状态" align="center" width="84">
            <template #default="scope">
              <el-switch
                v-model="scope.row.status"
                active-value="0"
                inactive-value="1"
                :disabled="Number(scope.row.userId) === 1 || !libs.hasPermi('system:user:edit')"
                @change="handleStatusChange(scope.row)"
              />
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn
            v-if="columns[3].visible"
            key="createTime"
            label="创建时间"
            align="left"
            prop="createTime"
            :width="timeColumnWidth"
            class-name="audit-date-time"
          >
            <template #default="{ row }">
              <CopyText :value="row.createTime ? libs.formatDateTime(row.createTime) : ''" class="font-mono tabular-nums" nowrap />
            </template>
          </VirtualTableColumn>
          <VirtualTableColumn
            label="操作"
            align="left"
            min-width="245"
            class-name="small-padding fixed-width table-action-cell"
            :fixed="isMobile ? false : 'right'"
          >
            <template #default="scope">
              <div v-if="Number(scope.row.userId) !== 1" class="table-action-stack" @click="onActionClick($event, scope.row)">
                <div v-for="(group, index) in userActionGroups" :key="index" class="table-action-row">
                  <button
                    v-for="action in group"
                    :key="action.act"
                    type="button"
                    :class="btn({ plain: true, type: action.type })"
                    :data-act="action.act"
                  >
                    <el-icon><component :is="action.icon" /></el-icon>
                    <span>{{ action.label }}</span>
                  </button>
                </div>
              </div>
            </template>
          </VirtualTableColumn>
        </VirtualTable>
      </div>
    </div>

    <!-- 添加或修改用户配置对话框 -->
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
      <el-form ref="userRef" :model="form" :rules="rules" label-position="top">
        <div class="admin-form-grid">
          <el-form-item label="用户昵称" prop="nickName">
            <el-input v-model="form.nickName" placeholder="请输入用户昵称" maxlength="30" />
          </el-form-item>
          <el-form-item label="归属部门" prop="deptId">
            <el-tree-select
              v-model="form.deptId"
              class="!w-full"
              :data="deptOptions"
              :props="{ value: 'id', label: 'label', children: 'children' }"
              value-key="id"
              placeholder="请选择归属部门"
              check-strictly
              filterable
            />
          </el-form-item>
          <el-form-item label="手机号码" prop="phonenumber">
            <el-input v-model="form.phonenumber" placeholder="请输入手机号码" maxlength="11" />
          </el-form-item>
          <el-form-item label="邮箱" prop="email">
            <el-input v-model="form.email" placeholder="请输入邮箱" maxlength="50" />
          </el-form-item>
          <el-form-item v-if="form.userId == undefined" label="用户名称" prop="userName">
            <el-input v-model="form.userName" placeholder="请输入用户名称" maxlength="30" />
          </el-form-item>
          <el-form-item v-if="form.userId == undefined" label="用户密码" prop="password">
            <el-input
              v-model="form.password"
              placeholder="请输入用户密码"
              type="password"
              maxlength="20"
              show-password
            />
          </el-form-item>
          <el-form-item label="用户性别">
            <el-select v-model="form.sex" placeholder="请选择" class="!w-full">
              <el-option
                v-for="dict in sys_user_sex"
                :key="dict.value"
                :label="dict.label"
                :value="dict.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="状态">
            <el-switch v-model="form.status" active-value="0" inactive-value="1" active-text="正常" inactive-text="停用" />
          </el-form-item>
          <el-form-item label="岗位">
            <el-select v-model="form.postIds" multiple filterable placeholder="搜索并选择岗位" class="!w-full">
              <el-option
                v-for="item in postOptions"
                :key="item.postId"
                :label="item.postName"
                :value="item.postId"
                :disabled="item.status == 1"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="角色">
            <el-select v-model="form.roleIds" multiple filterable placeholder="搜索并选择角色" class="!w-full">
              <el-option
                v-for="item in roleOptions"
                :key="item.roleId"
                :label="item.roleName"
                :value="item.roleId"
                :disabled="item.status == 1"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="多会话" class="admin-form-span-2">
            <el-switch v-model="form.allowMultiSession" :active-value="1" :inactive-value="0" active-text="允许" inactive-text="禁止" />
          </el-form-item>
          <el-form-item label="备注" class="admin-form-span-2">
            <el-input v-model="form.remark" type="textarea" :rows="2" placeholder="请输入内容" />
          </el-form-item>
        </div>
      </el-form>
      <template #footer>
        <DialogSaveFooter :saving close-text="取 消" @close="cancel" @save="submitForm" />
      </template>
    </el-dialog>

    <!-- 用户导入对话框 -->
    <el-dialog
      :title="upload.title"
      v-model="upload.open"
      width="min(480px, calc(100vw - 24px))"
      align-center
      append-to-body
    >
      <el-upload
        ref="uploadRef"
        :limit="1"
        accept=".xlsx, .xls"
        with-credentials
        :headers="uploadHeaders"
        :action="getBaseApi() + '/system/user/importData?updateSupport=' + upload.updateSupport"
        :disabled="upload.isUploading"
        :on-progress="handleFileUploadProgress"
        :on-success="handleFileSuccess"
        :on-error="handleFileError"
        :auto-upload="false"
        drag
      >
        <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
        <div class="el-upload__text">
          将文件拖到此处，或<em>点击上传</em>
        </div>
        <template #tip>
          <div class="mt-3 flex flex-col items-center gap-2 text-center">
            <el-checkbox v-model="upload.updateSupport" :true-value="1" :false-value="0">是否更新已经存在的用户数据</el-checkbox>
            <div class="flex flex-wrap items-center justify-center gap-2 text-[var(--el-text-color-secondary)]">
              <span>仅允许导入 xls、xlsx 格式文件</span>
              <el-button type="primary" plain icon="Download" @click="importTemplate">下载模板</el-button>
            </div>
          </div>
        </template>
      </el-upload>
      <template #footer>
        <div class="dialog-footer flex items-center justify-end gap-2 [&_.el-button+_.el-button]:!ml-0">
          <el-button :disabled="upload.isUploading" @click="upload.open = false">取 消</el-button>
          <el-button type="primary" icon="Upload" :loading="upload.isUploading" @click="submitFileForm">导入</el-button>
        </div>
      </template>
    </el-dialog>

    <!-- 分配角色含表格弹窗 -->
    <el-dialog
      v-model="assignmentOpen"
      title="分配角色"
      width="min(1360px, calc(100vw - 48px))"
      class="admin-dialog-table !flex !flex-col !overflow-hidden"
      align-center
      append-to-body
      destroy-on-close
      :show-close="!assignmentState.saving"
      :close-on-click-modal="!assignmentState.saving"
      :close-on-press-escape="!assignmentState.saving"
    >
      <UserRolesPanel
        v-if="assignmentOpen && assignmentUserId != null"
        ref="assignmentRef"
        :user-id="assignmentUserId"
        :show-actions="false"
        @state-change="assignmentState = $event"
        @saved="assignmentSaved"
      />
      <template #footer>
        <div class="flex flex-wrap items-center justify-end gap-2 [&_.el-button+_.el-button]:!ml-0">
          <el-button :disabled="assignmentState.saving" @click="assignmentOpen = false">取消</el-button>
          <el-button v-if="assignmentState.error" @click="assignmentRef?.reload()">重新加载</el-button>
          <el-button
            type="primary"
            :loading="assignmentState.saving"
            :disabled="assignmentState.loading || !!assignmentState.error"
            @click="assignmentRef?.submit()"
          >保存角色</el-button>
        </div>
      </template>
    </el-dialog>

    <!-- 整表共用的 1 个 tooltip + 1 个 popconfirm.必须在 v-for 之外只挂一份 -->
    <TablePopperHost />
  </div>
</template>

<script setup name="User">
import AdminFilterBar from '@/admin/components/admin_filter_bar.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import DialogSaveFooter from '@/admin/components/dialog_save_footer.vue'
import InlineSelect from '@/admin/components/inline_select.vue'
import InlineText from '@/admin/components/inline_text.vue'
import { queueEntitySave } from '@/admin/libs/entity_save_queue.js'
import TablePopperHost from '@/admin/components/table_popper_host.vue'
import TimeColumnProbe from '@/admin/components/time_column_probe.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { getCsrfToken } from '@/admin/libs/auth.js'
import { useMobile } from '@/admin/libs/composables.js'
import { useDict } from '@/admin/libs/dict.js'
import * as libs from '@/admin/libs/index.js'
import * as pagePref from '@/admin/libs/page_pref.js'
import { download, triggerRelogin } from '@/admin/libs/request.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import { useAppStore } from '@/admin/store/index.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { checkBackendUnavailable } from '@/shared/libs/backend_state.js'
import { useListQuery } from '@/shared/libs/use_list_query.js'
import UserRolesPanel from './user_roles_panel.vue'

const appStore = useAppStore()
const { isMobile } = useMobile()
const { sys_normal_disable, sys_user_sex } = useDict('sys_normal_disable', 'sys_user_sex')

const tableRef = ref(null)
const userRef = ref(null)
const deptTreeRef = ref(null)
const uploadRef = ref(null)
const timeColumnWidth = ref(220)

const assignmentOpen = ref(false)
const assignmentRef = ref(null)
const assignmentState = ref({ count: 0, loading: true, saving: false, error: '' })
const assignmentUserId = ref(null)

const statusQuickOptions = computed(() => [
  { label: '全部', value: '' },
  ...(sys_normal_disable.value.length
    ? sys_normal_disable.value.map((item) => ({ label: item.label, value: item.value, dot: String(item.value) === '0' ? 'success' : 'warning' }))
    : [{ label: '正常', value: '0', dot: 'success' }, { label: '停用', value: '1', dot: 'warning' }]),
])

// DEC_20260808_125453 纯 HTML 按钮的 class + 整格事件委托 机制见 admin/libs/table_popper.js
// btn 尺寸档位从 appStore.size 派生(与 main.js 的 app.use(ElementPlus, computed(...)) 同源),不写死
const { btn, openConfirm, resetTooltip, resetConfirm } = useTablePopper(computed(() => appStore.size))

const userActionGroups = computed(() => {
  const actions = [
    { act: 'edit', label: '修改', icon: 'Edit', type: 'primary', allowed: libs.hasPermi('system:user:edit') },
    { act: 'del', label: '删除', icon: 'Delete', type: 'danger', allowed: libs.hasPermi('system:user:remove') },
    { act: 'resetPwd', label: '重置密码', icon: 'Key', type: 'info', allowed: libs.hasPermi('system:user:resetPwd') },
    { act: 'authRole', label: '分配角色', icon: 'CircleCheck', type: 'info', allowed: libs.hasPermi('system:user:edit') },
  ].filter((action) => action.allowed)
  return [actions.slice(0, 3), actions.slice(3)].filter((group) => group.length)
})

const actionHandlers = {
  edit: (row) => handleUpdate(row),
  resetPwd: (row) => handleResetPwd(row),
  authRole: (row) => handleAuthRole(row),
  // 破坏性操作二次确认,文案与原 el-popconfirm 逐字一致
  del: (row, el) =>
    openConfirm(el, `是否确认删除用户编号为"${row.userId}"的数据项?`, () => handleDelete(row), { width: 300 }),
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
const deptName = ref('')
const deptOptions = ref([])
const initPassword = ref(undefined)
const postOptions = ref([])
const roleOptions = ref([])

// 用户导入参数（凭据通过同源 HttpOnly Cookie 发送，仅动态附加 X-CSRF-Token 头）
const upload = reactive({
  open: false,
  title: '',
  isUploading: false,
  updateSupport: 0,
})
const uploadHeaders = ref({})
const refreshUploadHeaders = () => {
  const csrf = getCsrfToken()
  uploadHeaders.value = csrf ? { 'X-CSRF-Token': csrf } : {}
}

// 列显隐信息
const columns = ref([
  { key: 0, label: '用户账号 / 昵称', visible: true },
  { key: 1, label: '部门 / 手机号', visible: true },
  { key: 2, label: '状态', visible: true },
  { key: 3, label: '创建时间', visible: true },
])

const data = reactive({
  form: {},
  rules: {
    userName: [
      { required: true, message: '用户名称不能为空', trigger: 'blur' },
      { min: 2, max: 20, message: '用户名称长度必须介于 2 和 20 之间', trigger: 'blur' },
    ],
    nickName: [{ required: true, message: '用户昵称不能为空', trigger: 'blur' }],
    password: [
      { required: true, message: '用户密码不能为空', trigger: 'blur' },
      { min: 5, max: 20, message: '用户密码长度必须介于 5 和 20 之间', trigger: 'blur' },
    ],
    email: [{ type: 'email', message: '请输入正确的邮箱地址', trigger: ['blur', 'change'] }],
    phonenumber: [{ pattern: /^1[3|4|5|6|7|8|9][0-9]\d{8}$/, message: '请输入正确的手机号码', trigger: 'blur' }],
  },
})

const { form, rules } = toRefs(data)

const filterNode = (value, nodeData) => {
  if (!value) return true
  return nodeData.label.indexOf(value) !== -1
}

watch(deptName, (val) => {
  deptTreeRef.value?.filter(val)
})

const getDeptTree = () => {
  libs.userDeptTreeSelect().then((response) => {
    if (!response) return
    deptOptions.value = response.data ?? []
  })
}

const phonePattern = /^$|^1[3-9]\d{9}$/

const deptTreeData = computed(() => {
  const options = []
  const labelMap = new Map()
  const walk = (nodes, depth = 0) => {
    if (!Array.isArray(nodes)) return
    const prefix = depth ? `${'　'.repeat(depth)}└ ` : ''
    for (const node of nodes) {
      options.push({ value: node.id, label: `${prefix}${node.label}`, rawLabel: node.label })
      labelMap.set(node.id, node.label)
      if (node.children?.length) walk(node.children, depth + 1)
    }
  }
  walk(deptOptions.value)
  return { options, labelMap }
})
const flatDeptOptions = computed(() => deptTreeData.value.options)
const deptLabelMap = computed(() => deptTreeData.value.labelMap)
const deptSaving = reactive({})

const saveUserField = (row, patch) => queueEntitySave(`system:user:${row.userId}`, async (assertContext) => {
  const res = await libs.getUser(row.userId, { returnErrorBody: true, silent: true })
  assertContext()
  const detail = res?.data?.data
  if (!detail) return res?.code && res.code !== 200 ? res : false
  return libs.updateUser({
    ...detail,
    postIds: res.data.postIds ?? [],
    roleIds: res.data.roleIds ?? [],
    password: '',
    ...patch,
  }, { returnErrorBody: true, silent: true })
})

const deptDrafts = ref({})
const deptErrors = ref({})
const discardUserDept = (row) => {
  delete deptDrafts.value[row.userId]
  delete deptErrors.value[row.userId]
}
const saveUserDept = async (row, value) => {
  if (Number(row.userId) === 1 || !libs.hasPermi('system:user:edit') || deptSaving[row.userId]) return
  const nextDeptId = value === '' || value == null ? null : Number(value)
  const currentDeptId = row.deptId ?? row.dept?.deptId ?? null
  if ((currentDeptId == null ? null : Number(currentDeptId)) === nextDeptId) {
    discardUserDept(row)
    return
  }
  deptDrafts.value[row.userId] = nextDeptId
  delete deptErrors.value[row.userId]
  deptSaving[row.userId] = true
  try {
    const res = await saveUserField(row, { deptId: nextDeptId })
    if (!res || (typeof res === 'object' && res.code !== undefined && res.code !== 200)) {
      deptErrors.value[row.userId] = res?.msg || '归属部门保存失败，请重试'
      return
    }
    const option = flatDeptOptions.value.find((item) => Number(item.value) === nextDeptId)
    row.deptId = nextDeptId
    row.dept = nextDeptId == null ? null : { ...(row.dept || {}), deptId: nextDeptId, deptName: option?.rawLabel || '' }
    discardUserDept(row)
    libs.msgSuccess('已保存')
  } catch (cause) {
    console.error('[User] 归属部门保存失败', cause)
    deptErrors.value[row.userId] = cause?.message || '归属部门保存失败，请重试'
  } finally {
    delete deptSaving[row.userId]
  }
}

// 查询用户列表
const { loading, rows: userList, total, page, pageSize, query: queryParams, load } = useListQuery({
  api: (params) => libs.listUser(libs.addDateRange(params, dateRange.value)),
  defaultQuery: () => ({ userName: undefined, phonenumber: undefined, status: undefined, deptId: undefined }),
  pageSize: 100,
  storageKey: 'system:user',
  pagePref,
  // 整表替换后清共用弹层的行内锚点(见 admin/libs/table_popper.js)
  onLoaded: () => {
    resetTooltip()
    resetConfirm()
  },
})
// showLoading 默认 false:变更后刷新静默,不闪整表遮罩;只有导航类(搜索/重置/翻页/刷新)显式传 true
const getList = (showLoading = false) => load(undefined, { silent: !showLoading })

const handleNodeClick = (nodeData) => {
  queryParams.value.deptId = nodeData.id
  handleQuery()
}

const clearDeptFilter = () => {
  queryParams.value.deptId = undefined
  deptTreeRef.value?.setCurrentKey(null)
  handleQuery()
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
  queryParams.value.userName = undefined
  queryParams.value.phonenumber = undefined
  queryParams.value.status = undefined
  queryParams.value.deptId = undefined
  deptTreeRef.value?.setCurrentKey(null)
  handleQuery()
}

// 行级传 row,批量不传参(取选中的 ids);二次确认在模板 popconfirm 上
const handleDelete = async (row) => {
  const res = await libs.delUser(row?.userId ?? ids.value)
  if (!res) return
  getList()
  libs.msgSuccess('删除成功')
}

const handleExport = () => {
  download(
    'system/user/export',
    libs.addDateRange({ ...queryParams.value }, dateRange.value),
    `user_${new Date().getTime()}.xlsx`,
  )
}

const handleStatusChange = (row) => {
  const nextStatus = row.status
  const text = nextStatus === '0' ? '启用' : '停用'
  libs
    .confirm('确认要"' + text + '""' + row.userName + '"用户吗?')
    .then(() => queueEntitySave(`system:user:${row.userId}`, () => libs.changeUserStatus(row.userId, nextStatus)))
    .then((res) => {
      if (!res) {
        row.status = row.status === '0' ? '1' : '0'
        return
      }
      libs.msgSuccess(text + '成功')
    })
    .catch(() => {
      row.status = row.status === '0' ? '1' : '0'
    })
}

const handleAuthRole = (row) => {
  assignmentUserId.value = row.userId
  assignmentOpen.value = true
}

const assignmentSaved = async () => {
  assignmentOpen.value = false
  await getList()
}

const handleResetPwd = (row) => {
  // 密码不 trim,不走 promptText
  libs.prompt('请输入"' + row.userName + '"的新密码', {
    title: '提示',
    type: '',
    closeOnClickModal: false,
    inputPattern: /^.{5,20}$/,
    inputErrorMessage: '用户密码长度必须介于 5 和 20 之间',
  })
    .then(({ value }) => {
      libs.resetUserPwd(row.userId, value).then((response) => {
        if (!response) return
        libs.msgSuccess('修改成功,新密码是:' + value)
      })
    })
    .catch(() => {})
}

const handleSelectionChange = (selection) => {
  ids.value = selection.map((item) => item.userId)
  single.value = selection.length != 1
  multiple.value = !selection.length
}

const clearSelection = () => {
  tableRef.value?.clearSelection()
}

const handleImport = () => {
  refreshUploadHeaders()
  upload.title = '用户导入'
  upload.open = true
}

const importTemplate = () => {
  download('system/user/importTemplate', {}, `user_template_${new Date().getTime()}.xlsx`)
}

const handleFileUploadProgress = () => {
  upload.isUploading = true
}

const handleFileError = (err) => {
  upload.isUploading = false
  if (checkBackendUnavailable(err)) return
  if (err?.status === 401) return triggerRelogin()
  libs.alert(err?.message || '上传文件失败,请重试')
}

const handleFileSuccess = (response, file) => {
  upload.open = false
  upload.isUploading = false
  uploadRef.value?.handleRemove(file)
  const msgText = String(response?.msg ?? '导入完成')
  libs.alert(
    h(
      'div',
      {
        style:
          'overflow: auto; overflow-x: hidden; max-height: 70vh; padding: 10px 20px 0; white-space: pre-wrap; word-break: break-word;',
      },
      msgText,
    ),
    { title: '导入结果' },
  )
  getList()
}

const submitFileForm = async () => {
  refreshUploadHeaders()
  await nextTick()
  uploadRef.value?.submit()
}

const reset = () => {
  form.value = {
    userId: undefined,
    deptId: undefined,
    userName: undefined,
    nickName: undefined,
    password: undefined,
    phonenumber: undefined,
    email: undefined,
    sex: undefined,
    status: '0',
    remark: undefined,
    postIds: [],
    roleIds: [],
    allowMultiSession: 0,
  }
  userRef.value?.resetFields()
}

const cancel = () => {
  open.value = false
  reset()
}

const handleAdd = () => {
  reset()
  if (libs.hasPermi('system:dept:query') && !deptOptions.value.length) getDeptTree()
  libs.getUserOptionsApi().then((response) => {
    if (!response) return
    postOptions.value = response.data.posts ?? []
    roleOptions.value = response.data.roles ?? []
    open.value = true
    title.value = '添加用户'
    form.value.password = initPassword.value
  })
}

const handleUpdate = (row) => {
  reset()
  if (libs.hasPermi('system:dept:query') && !deptOptions.value.length) getDeptTree()
  const userId = row?.userId ?? ids.value[0]
  if (userId == null) return
  libs.getUser(userId).then((response) => {
    if (!response) return
    form.value = response.data.data
    postOptions.value = response.data.posts ?? []
    roleOptions.value = response.data.roles ?? []
    form.value.postIds = response.data.postIds
    form.value.roleIds = response.data.roleIds
    open.value = true
    title.value = '修改用户'
    form.value.password = ''
  })
}

const saving = ref(false)
const submitForm = (closeAfter = false) => {
  if (saving.value) return
  userRef.value.validate((valid) => {
    if (valid) {
      saving.value = true
      if (form.value.userId != undefined) {
        libs.updateUser(form.value).then((response) => {
          if (!response) return
          libs.msgSuccess('修改成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      } else {
        libs.addUser(form.value).then((response) => {
          if (!response) return
          form.value.userId = response.data.userId
          form.value.password = undefined
          libs.msgSuccess('新增成功')
          if (closeAfter) open.value = false
          getList()
        }).finally(() => { saving.value = false })
      }
    }
  })
}

onBeforeUnmount(() => {
  resetTooltip()
  resetConfirm()
})

if (libs.hasPermi('system:dept:query')) getDeptTree()
getList(true)
</script>
