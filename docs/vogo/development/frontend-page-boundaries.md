# 后台页面职责拆分

## 会员列表

`src/views/member/list/index.vue` 负责筛选、分页、选中行、权限入口及列表刷新。独立交互位于同目录的 `components/`：

- `member-editor.vue`：新增/编辑资料、头像选择和裁剪、上传及对象 URL 释放。
- `points-dialog.vue`：积分表单、提交状态及现有请求幂等标识的持有与完成清理。
- `balance-dialog.vue`：余额调整表单与提交。
- `password-dialog.vue`：重置密码。
- `group-dialog.vue`：批量分组，成功后由页面清理选中行并刷新。

页面通过 `v-model:open` 和 `record` 属性打开组件并传入当前记录；组件通过明确的属性和刷新回调协作，不共享整页的可写状态。字段权限仍由页面提供，各组件保留原有字段标记；API、共享类型、i18n 与后端业务契约不变。

## Agent 配置

`src/views/agent-manager/configuration/index.vue` 保留列表、权限、筛选和批量操作。`components/` 中的配置编辑器负责 CA 选择和证书有效期；CA 编辑器负责证书表单；网关证书面板负责状态读取、证书替换及关闭后私钥清理；安装包弹窗负责就绪检查、目标选择和下载回执。

网关面板只在平台管理员可访问的标签页内挂载，打开标签页时加载状态。证书与私钥在表单抽屉内编辑，其他短表单使用居中弹窗，各自持有提交状态。既有结构契约检查同步覆盖新的组件文件。

## 配置中心

`src/views/config-center/config/index.vue` 保留列表、权限入口、批量选择和刷新协调；`use-config-workspace.ts` 只负责应用、环境、集群、命名空间的选中状态、路由与数据加载。原有两千余行页面拆为约七百四十行的协调页面，未将全部逻辑搬进单个 composable。

`components/` 的应用、环境、集群、命名空间编辑器，以及配置项、发布抽屉和同步、导入、共享命名空间、搜索弹窗，各自持有表单和提交状态。`use-config-dialogs.ts` 管这些编辑器和弹窗的打开状态及打开前的检查，`use-config-columns.ts` 是应用和配置项两张表的列。`use-config-save.ts` 复用保存与删除反馈；表单抽屉引用公共 `FormDrawer` 和 `FormSection`。字段权限标记、配置密文保留、发布草稿版本与审批状态、同步只修改草稿的语义均保持不变。

2026-09-27 拆分会员列表、Agent 配置和配置中心时的验证过程见 [后台页面拆分验证记录](../history/2026-09-27-admin-page-split-validation.md)。

## 订阅订单

订单、收款、退款、发票和合同弹窗在提交满 3 秒后可收起，请求完成前仍防止重复提交。成功后提示结果并刷新列表，不会关闭后来打开的弹窗。

退款按提交时的渠道提示。收起后请求失败时，在当前页面重新打开同一笔退款会恢复金额、原因和请求号。若收起后又打开了同一笔退款，请求受理后，订单入口会清空金额和原因，下一笔使用新请求号。退款记录入口只能按原金额、原因和请求号重试，金额和原因只读。受理后不能在该窗口再次提交。

`src/views/tenant/commerce/index.vue` 保留五个页签的列表、筛选、分页、批量操作和行内操作入口。`components/` 的新建订单、确认收款、申请发票、退款、发票状态和合同弹窗各自持有表单和提交状态。退款弹窗为新退款生成请求号，从退款记录重试时沿用原请求号。`commerce-options.ts` 是状态标签、金额格式和退款提示，`use-commerce-columns.ts` 是五张表的列。

## 身份源

`src/views/system/identity-source/index.vue` 保留身份源列表和编辑抽屉（基础配置、组织、员工、账号、同步记录页签）。`components/mapping-fields.vue` 是「角色映射与同步设置」页签，和组织字段一样直接编辑抽屉里的表单；同步记录的变更预览、账号绑定和连接测试各是一个弹窗。`identity-defaults.ts` 是新建和切换类型时的表单初值，`use-identity-columns.ts` 是三张表的列。

切换身份源时清空账号筛选、账号列表、同步记录和选中行，丢弃旧查询和轮询的结果。绑定、撤销或应用同步完成时，只刷新当前仍在查看的原来源对应页签。应用同步后仍刷新身份源列表。SAML 元数据文件名使用发起下载时的来源 ID。保存到回读结束期间，原表单只读，抽屉仍可关闭。期间不能重新打开同一来源、修改其状态或删除它，仍可打开其他来源或新建草稿。写入成功即提示「已保存」，即使抽屉已关闭或详情回读失败也会刷新列表。回读成功只回填原表单，失败只关闭原抽屉，避免重复新建或使用旧版本提交。

连接测试和账号绑定提交满 3 秒后可收起。连接测试仅 LDAP 携带账号和密码，关闭或切换来源时清空凭据。`components/account-bind-dialog.vue` 只允许从当前账号最近一次搜索的结果中选择绑定对象。绑定请求完成前，同一外部账号不能重复提交。

同一来源在预览请求返回前、最新任务排队或运行时不能重复提交。浏览同步记录的第二页及以后时，另取该来源最新一条任务判断状态，轮询不改变当前页。成功入队即提示，抽屉已关闭或切到其他来源时不改变当前页面。`components/run-preview-dialog.vue` 只显示当前批次、当前页的变更。轮询发现批次状态变化时重新加载第一页，旧详情不能用于确认。关闭、切换批次、翻页或调整每页条数会使旧请求和已打开的确认失效。当前页加载成功后才能应用变更，提交时再次核对预览、批次状态和权限。

## 用户、Agent 诊断与可视化建表

- `src/views/system/user/index.vue` 中锁定和重置密码在 `components/` 下各是一个弹窗，通过 `src/composables/use-modal-submit.ts` 按用户防止重复提交，满 3 秒后可收起。「更多筛选」的字段在 `user-list-filters.ts`，能否锁定、改密的判断在 `user-operations.ts`。
- `src/views/agent-manager/diagnostics/index.vue`：两张表的列在 `use-diagnostic-columns.ts`，数值格式和对比行类型在 `diagnostic-format.ts`。
- `src/views/dev/gen/visual.vue` 只使用最后一次选择的表结构或历史记录，加载成功后才能继续。新建表时沿用提交的表说明，字段行用独立标识，修改列名时保持输入焦点。添加字段和补齐公共字段时跳过已用名称，需要人工排序时在建表前添加 `sort` 列。首次保存后该表从可导入列表移除，删除历史记录后重新加载可导入列表。历史记录的 `genStatus` 为 `1` 时表示已生成。重新选表使用默认配置，强制覆盖、父菜单等选项仅在继续编辑对应历史记录时恢复。单删或批量删除选中的历史记录后，清空选择并丢弃迟到的详情。同步字段、预览和执行互斥，预览和执行前先保存配置，操作结束前不能切换步骤。
- [可视化建表设计器](../../../apps/web-antd-vogo/src/views/dev/gen/modules/create-table-designer.vue) 固定 `id`、`tenant_id` 及六个审计字段，不允许改动或移除。表格只读显示复合主键，建表请求只给业务主键 `id` 标记 `isPrimary`。表名最多 46 个字符，列名最多 63 个字符，均以小写英文字母开头且只允许小写英文字母、数字和下划线。提交前检查列名及转换后的字段名是否重复，包含标准列在内最多 128 列。
- 已有表只配置真实列。字段库可以定位、重排或恢复当前表的列。复制时只把控件和展示设置应用到未使用的同类型编号列。系统维护字段不进入编辑表单。切换控件不改动列名、主键和物理类型。`numeric(p,s)` 和 `bigint` 在前端按字符串处理，`jsonb` 的多值控件按 `string[]` 处理，JSON 文本按 `unknown` 处理。
- 普通配置和可视化配置共用 [controls.ts](../../../apps/web-antd-vogo/src/views/dev/gen/modules/controls.ts)、[column-rules.ts](../../../apps/web-antd-vogo/src/views/dev/gen/modules/column-rules.ts) 和 [control-properties.vue](../../../apps/web-antd-vogo/src/views/dev/gen/modules/control-properties.vue)。以 `masterColumns[].formMode` 选择控件，控件属性写入同列的 `props`，宽度、对齐、跨度、字典与引用表仍是列字段。`options.visualFields` 只存按设计顺序排列的列名。查询方式按控件过滤，空值按等值处理，新文本输入框默认包含查询。JSON 文本不进列表和查询，多选字典与多选引用只允许「包含任一」。
- 字典控件必须绑定字典，整数开关必须指定不同的开、关值。引用控件从 `refTables` 中选择符合条件的父表，树选择和级联按 `isTree` 过滤。树形配置的父级列只能选本表的 `bigint` 型 `pid` 或 `parent_id`，名称只能选业务文本列。树形配置可保存，树形代码生成留待[方案第 5 阶段](../design/2026-12-20-code-generator-controls.md#10-执行顺序)。
- [field-mapping.ts](../../../apps/web-antd-vogo/src/views/dev/gen/modules/field-mapping.ts) 按列名合并字段，更新物理元数据，保留适用的控件设置、查询方式和拖拽顺序。新增列按表结构顺序追加，移除已删除的列，重置时恢复数据库顺序。普通配置页的同步、重置、保存、预览和生成互斥，同步后按列名恢复本次改过的设置，重置时只保留页面级修改。回读失败后需刷新成功才能继续提交，重试成功时同样恢复草稿。
