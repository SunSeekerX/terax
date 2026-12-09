# 管理后台规则

本文件仅适用于 src/admin；共享交互与分页契约见 [前端共同规则](../../CLAUDE.md)。

本文未加 src/ 前缀的 views、libs、components、assets、store、main.js 均相对于 src/admin。业务页在 views/biz/，系统页在 views/system/；系统基础层不反向导入业务层。

## UI 规范

- CSS 优先用原子 CSS（UnoCSS）：能用原子类（flex、mb-4、text-sm、任意值类 text-[var(--xxx)] 等）就用原子类直接写在模板上，不新增 <style scoped>。仅当原子类表达不了（复杂选择器、::v-deep、关键帧动画、:deep() 穿透组件库样式）才写 scss；改现有 scss 文件时跟随现有风格
- el-input-number 不设拍脑袋的 :max，只留明确技术约束(状态码/百分比)
DEC_20260730_000000 - 组件尺寸禁止写死 Element Plus 尺寸单点收口在 main.js 的 app.use(ElementPlus, computed(() => ({ size: appStore.size })))——必须传 computed 不传普通对象，因为 ElMessage/ElMessageBox/ElNotification/ElLoading 四个函数式服务 install 时把 _context 固定到 app._context，只在组件树里套 el-config-provider 它们看不见、切挡位后弹窗尺寸不跟随。默认 small=后台紧凑设计语言。禁止在组件上写 size="small|default"、禁止 el-pagination 的 small 布尔属性、禁止封装组件给 size prop 具体兜底值(自造件要按挡位变形用 element-plus 的 useFormSize() 逐级回落)——任何一处写死都让导航栏的尺寸开关对该组件失效。唯一例外 size="large"(登录页刻意大控件)。判据是「这个属性会不会盖掉全局值」，不是「现在看着对不对」。曾有 2513 处写死致开关名存实亡
DEC_20260730_000000 - 交互控件宽度用 field-w-N 不用 w-N 换档时 EP 的横向 padding 与字号一起长(select 16→24→32px、字 12→14px)，硬上限 w-N 会截断占位符与选项文本。凡输入/选择类控件(el-input/el-select/el-input-number/el-date-picker 及其封装)的宽度写 field-w-28 或 field-w-[200px]，随 --admin-field-scale 等比缩放；纯展示容器(div/span)仍用 w-N。推导与系数见 tokens/_base.scss。普通表格列按内容分配宽度；完整日期时间列按下述实际字体和尺寸规则适配，不使用换行或 tooltip 降级。
DEC_20260730_000000 - 后台密集表格与筛选条豁免全局「文字最小 14px」 默认 small 档 = EP 原生 12px，后台是高信息密度的术业界面，一屏行数优先；用户要大字号自己切尺寸开关。此豁免只给 admin 端，client 用户端仍守 14px
- 日期时间列完整单行显示，宽度随实际字体、字号、组件尺寸和复制模式适配，预留单元格 padding、排序标识和复制按钮空间；不固定 210px，不截断、不依赖 tooltip。覆盖普通表格、嵌套表格、虚拟表格和复用入口；虚拟行高同时容纳时间、状态及复制按钮，不裁切文字。
- 表格优先完整展示；内容能放下时按内容收宽，限宽导致横滚或遮挡列时使用可用空间，窄屏确实放不下才在表内横滚，不隐藏滚动条掩盖列。
- 审计列表和详情区分操作人与变更对象，展示可读名称/账号、必要关联信息、字段和前后值；历史快照和原始值优先，当前关联资料仅辅助定位，缺少名称时保留历史编号，名称按当前分页结果批量补全。
DEC_20260722_000000 - 表格操作列布局 主次分层不硬塞。容器 class="action-btns space-y-1"，按钮多时用 div class="flex flex-wrap gap-1" 分行换行排布，不强制收进 dropdown（dropdown 只用于逻辑分组，如渠道"干预"类一组）。移动端不固定列（:fixed="isMobile ? false : 'right'"，isMobile = computed(() => appStore.device === 'mobile')）避免遮挡内容当普通列排最后，PC 端 fixed="right"。列宽靠换行收敛，不靠图标压缩
- 禁止纯图标操作按钮：所有操作按钮必须带文字标签，图标只能作辅助（图标+文字）——纯图标识别成本高、无障碍差，后台熟手也未必记得每个图标语义。要加图标用 @element-plus/icons-vue（已全局注册 svgicon.js，模板直接 <el-icon><Edit /></el-icon> 无需 import），放在文字前，但不得去掉文字
- 操作按钮分层，视觉从左到右：① 主操作（编辑/解禁等）；② 次操作（详情/趋势/监控/诊断/极值等），平铺或进 dropdown 均可；③ 破坏性操作（删除/清零）固定排最右、type="danger"、与前面按钮视觉隔开、必套 el-popconfirm 二次确认。全部带文字，删除同样保留"删除"文字 + 红色语义
- 后台 el-table 操作列：靠 action-btns space-y-1 + flex flex-wrap gap-1 分层换行收敛列宽（el-table 整表移动端横滚，:fixed=isMobile?false:'right' 解除固定当普通列排最后），不强套网格、不塞"更多"下拉。列宽靠换行收敛，不靠图标压缩
- 禁止因数据为空就隐藏控件；v-if 只用于协议/类型不适用，不用于"没值就不显示"
DEC_20260722_000000 - 表单标签移动端换顶部 带侧标签的 el-form（label 在输入控件左侧，即带 label-width 或 :inline 的查询条）必须响应式换位，否则移动端 label 挤占宽度把输入框压瘪。判定与改法逐个 <el-form> 开标签处理：① 侧标签编辑/配置/弹窗表单 → 加 :label-position="labelPosition"（label-width 保留不动，top 时 Element Plus 自动忽略宽度）；② 查询条（:inline="true"）→ 改 :inline="!isMobile" 并加 :label-position="labelPosition"（移动端不 inline、label 顶部堆叠）；③ 表单无任何 label（纯布局/纯按钮）→ 不改。接线：views/biz/、views/system/、views/monitor/ 统一用 import { useMobile } from '@/admin/libs/composables.js' 后 const { isMobile, labelPosition } = useMobile()（labelPosition 已内含 mobile→top/否则 left）。只加这两个属性，不动 form-item/style 宽度/内容排布
- 列表、历史、日志、选择和多页签弹窗复用现有共享尺寸与滚动约束，桌面通过完整 flex-1/min-h-0 布局链及表格 height="100%" 占满剩余区域；工具栏、提示和分页留在表外，关闭/提交常驻。外框在加载、空态、错误及页签/阶段切换时保持稳定；短表单保持自然紧凑，手机沿用下述 body 主滚动方式，视窗变化或用户主动展开时可重新适配。
- 移动端弹窗头尾固定、内容区域滚动(<=767px，全部 el-dialog / ElMessageBox 默认生效)：弹窗总占高(含上下边距)不得超过可视视窗；头部(标题 + 关闭按钮)和底部 #footer(保存/取消等提交按钮)始终可见、不随内容滚走，只有中间 body 区域滚动。结构=弹窗纵向 flex + max-height: calc(100% - 上下边距 * 2)(相对 .el-overlay-dialog)，header/footer flex-shrink:0，body flex:1 + min-height:0 + overflow-y:auto。判据是「内容再长，不滚动也能点到关闭和保存」，不是「弹窗能不能滚」
  - 禁止整窗滚：.el-dialog 自身或 .el-overlay-dialog 出现滚动条，就会把关闭和保存一起滚出屏幕，max-height + overflow-y:auto 挂在 .el-dialog 上同样算违规
  - 高度不用 vh：移动端 100vh 含浏览器地址栏/底部工具栏，底部保存按钮会被盖住。上限取 .el-overlay-dialog 的 100%(fixed inset:0 即可视区域，遮罩锁定时已扣掉提示条)减两倍 --admin-dialog-gap；上下边距必须算进 max-height(EP 默认 margin-top 15vh + 写死的 margin-bottom 50px，不减就超视窗，同 dialog-tall 注释里的坑)
  - 单点收口在 admin/assets/styles/utils.scss 的「el-dialog 移动端兜底」与 dialog-tall 移动端分支，不要求每个弹窗挂类；页面禁止在 scoped/body-class 里再写 max-height:Nvh / calc(100vh-Npx) / overflow 覆盖弹窗或 body。全局层已对移动端 .el-overlay-dialog/.el-overlay-message-box 强制 overflow:hidden、body 强制 overflow-y:auto(!important)兜底；PC 端确需 body 不滚(内部 flex 链自滚)的写 :body-class="isMobile ? '' : '!flex !flex-col !overflow-hidden'"，body 内的布局容器同样只在 PC 加 overflow-hidden
  - 提交类按钮(保存/确定/提交/取消)一律放 #footer，禁止放在 body 尾部(会随 body 滚走)；纯查看弹窗没有 footer 时关闭按钮由 header 承担，不为凑结构加空 footer
  - body 内只许一层主滚动：表格/日志 pre 等长列表照旧用自身内部滚动(el-table max-height 或 dialog-tall 链)，与 body 滚动不能叠成双层纵向滚动条；v-loading/v-if 单根包裹层不得写死高度把 body 撑破。侧栏 nav + 右侧内容区自滚的弹窗(渠道编辑/模型编辑/渠道分组/测试/绑定)，内容区的 overflow-y-auto 写成 md:overflow-y-auto、body 的 overflow:hidden 只在 PC 断点写，移动端交给 body 唯一滚动；移动端水平 tab 条加 dialog-mobile-tabs(utils.scss，sticky 吸附 body 顶部)，tab 项 shrink-0 whitespace-nowrap 保持单行，禁止纵排两行内容(会被横滚压窄折行把整条撑高)
  - 遮罩锁定弹窗(dialog-mask-lock / channel-dialog-modal)底部留给提示文案的 --dialog-mask-hint-h 也要从可用高度里减掉，否则 footer 被提示条压住
- 列表弹窗桌面表格在内部滚动并占满剩余高度，不只设置 max-height 留出空白；工具栏/分页留在表外，关闭/提交放 #footer。手机按上面的共享 body 滚动约束处理。
- 表单内多控件行(一行塞 select + 数字框 + 勾选组 + 删除，如可增删的端点/映射/规则行)必须移动端换行：行容器 flex flex-wrap gap-x-2 gap-y-1.5，禁止 flex-nowrap + overflow-x-auto 让人横滑找控件；主选择框移动端 !w-full 独占一行(isMobile 切 class)，数字框与它的单位/标签包一层 flex 成组换行，勾选组 flex-wrap，删除按钮写全"删除"并在移动端 ml-auto 靠右；移动端每行加 p-2 rounded-lg border border-solid border-[var(--t-border)] 分卡，避免换行后看不出哪些控件属于同一行。
DEC_20260716_000000 - 长表单配置页(内容超一屏、保存在底部)保存按钮统一用共享件 components/save_fab.vue：作为内容区顶部第一个元素进文档流占位，sticky 吸附滚动容器顶常驻右侧；禁止 fixed 挂视口(脱离文档流、与内容区无位置关系)。底部 el-button 删掉换 <SaveFab :loading :disabled @save />；多 sub-tab 页放编辑态子 tab 分支内容顶部。坑=el-tabs__content 是 overflow:hidden，pane 内 sticky 失效退化为普通行，仅 pane 内容短时可接受，长表单别包 el-tabs。新增同类配置页照此接入，别再把保存埋在表单尾部
- 大列表选择控件要能搜：选项多的 el-select 加 filterable，table 选择器带搜索框；硬件型号与标识值也要支持搜索，不只名称


## 表格组件开销

每行实例数乘以 pageSize 是开销判据。纯展示 el-button/el-tag 使用同名 class 的 HTML 与整格 data-act 事件委托；el-tooltip/el-popconfirm 收口为整表共用单实例。含交互控件的 el-popover/el-dropdown 保留组件并设置 :persistent="false"。尺寸 class 从 appStore.size 派生，不能写死。

入口为 libs/table_popper.js 与 components/table_popper_host.vue。行操作完成后局部更新结果与按钮加载态，避免刷新整表。

二次确认默认使用 el-popconfirm。其它调用与响应式约束沿用上文，不为纯查看弹窗添加空 footer。

## 操作列共用样式

- 操作、业务操作及独立查看/测试列统一使用 table-action-cell、align=left；按钮组使用 table-action-row，多组容器使用 table-action-stack。4px 基础间距随全局密度缩放，继承全局尺寸，按内容宽度换行，权限和确认流程保持原契约。
