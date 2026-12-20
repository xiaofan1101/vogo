# 代码生成器：表单控件与生成选项一次补齐

8 个阶段已完成。第 8 阶段的复验方法和验收记录见[第 9 节](#9-测试)。

2026-12-20 用户定了「一次性补齐」，并确认[第 3 节](#3-取舍与数字)的 D1–D13 全部按推荐执行。第 3 节的数字和其余步骤是我（Claude）拟的，用户没有单独表态，codex 按文中取值执行，用户改了以用户为准。执行前先核对代码现状，文中行号以 2026-12-20 的工作区为准。

## 1. 背景

### 1.1 生成器是什么

代码生成器在「开发工具 → 代码生成」，有两个配置入口：

| 入口 | 页面 | 做什么 |
| --- | --- | --- |
| 普通配置页 | [config.vue](../../../apps/web-antd-vogo/src/views/dev/gen/config.vue) | 逐列选表单类型（`formMode`）、查询方式、字典、引用表等 |
| 可视化页 | [visual.vue](../../../apps/web-antd-vogo/src/views/dev/gen/visual.vue) | 拖字段、选控件（`formMode`）、配控件属性；也能先可视化建表 |

两边保存的都是 `gen_codes` 的一条配置（`masterColumns` 加 `options`）。执行生成时，后端读真实表结构对齐配置（[`buildGenerationData`](../../../apps/server/internal/service/devtool/gen_generate.go)），用 7 个模板产出一个模块：

| 模板 | 产物 |
| --- | --- |
| [api.tpl](../../../apps/server/internal/service/devtool/tpl/go/api.tpl) | 接口请求、响应结构 |
| [model.tpl](../../../apps/server/internal/service/devtool/tpl/go/model.tpl) | service 输入输出 |
| [service.tpl](../../../apps/server/internal/service/devtool/tpl/go/service.tpl) | 列表、详情、保存、删除、状态 |
| [controller.tpl](../../../apps/server/internal/service/devtool/tpl/go/controller.tpl) | 控制器 |
| [api.ts.tpl](../../../apps/server/internal/service/devtool/tpl/frontend/api.ts.tpl) | 前端接口与类型 |
| [index.vue.tpl](../../../apps/server/internal/service/devtool/tpl/frontend/index.vue.tpl) | 列表页 |
| [edit.vue.tpl](../../../apps/server/internal/service/devtool/tpl/frontend/edit.vue.tpl) | 编辑表单 |

### 1.2 现状缺口

实施前，后端定义了 21 种表单类型，可视化页有 20 种设计类型，两套不一一对应。编辑表单模板里完整可用的只有输入框、数字（非 bigint）、多行文本、开关、评分 5 种，富文本实际是多行文本。

| 类别 | 现状 |
| --- | --- |
| 下拉、多选下拉、单选、多选框 | 编辑表单不渲染选项，字典只接到了列表搜索栏 |
| 树选择、父级树选择、级联 | 没有数据源；树形表（`GenTypeTree`）的列表和接口也没有实现，`options.tree` 没被任何模板读取 |
| 4 种上传 | 用 `file-list` 绑字符串字段，没有上传地址；`image`、`avatar`、`logo`、`file`、`attach` 列默认就是上传控件 |
| 日期、日期时间 | 没设 `value-format`，回填字符串时报 `date.locale is not a function` |
| 日期区间、时间区间 | 一列存不下区间，作为编辑控件没有意义 |
| bigint 数字 | 没加 `string-mode`；本项目 ID 是雪花 ID，约 1.8×10¹⁸，超过 JS 能精确表示的 2⁵³ ≈ 9×10¹⁵，提交时被改写 |
| numeric | 映射成 `float64` / `number`，金额会有浮点误差 |
| JSON 列 | TS 类型是 `Record<string, any>`，可视化页默认当多选下拉 |
| 可视化属性 | 约 20 项属性只有列宽、栅格跨度生效 |
| 其他生成选项 | `unique`、`formRole`、`isExport`、`options.tree`、`presetStep.formGridCols`、`headOps`、`columnOps` 都没被模板使用 |
| 列表显示 | 除 `status` 外不做格式化：时间、字典、布尔、图片列显示原始值 |
| 命名冲突 | 只查列与列之间，不查 `Page`、`PageSize`、区间展开的 `xxxFrom/xxxTo`、内嵌的 `g.Meta`、`AuditInfo` |
| 建表与生成 | 建表允许大写列名、任选主键，生成要求小写列名、主键是 bigint 的 `id` |

### 1.3 为什么一直查不完

生成器支持哪些控件、每种控件在 7 个模板里分别要产出什么，从来没有写下来，也没有测试逐个控件「生成 → 编译 → 挂载 → 提交」走一遍。每轮检查沿调用链往深处走一层，就翻出一批原有缺口；修复时加进的新逻辑又带出新的边界情况。本方案用第 4 节的控件目录定下范围，用第 9 节的矩阵测试兜底，并在第 12 节约定检查怎么收口。

## 2. 目标与完成标准

1. 普通配置页和可视化页使用同一份控件目录（第 4 节），两边能选的控件、每个控件能用在哪些列类型上完全一致。
2. 目录里每个控件都满足：两个配置页能选、能保存；生成的 Go 代码能编译；生成的前端代码通过类型检查；编辑页能回填详情、提交后数据和回填前一致；列表按约定显示；能查询的按查询方式工作。每一项都有自动化测试（第 9 节）。
3. 配置里的每个选项和可视化属性，要么改变生成结果（有测试证明），要么删除。不保留只存不用的配置。
4. 可视化建表和生成使用同一套列名、主键、类型规则，建得出来的表一定能生成。
5. 生成代码里不会出现重名字段，不会因为列名编译失败。

## 3. 取舍与数字

下表由我拟定，用户 2026-12-20 确认全部按「推荐」执行，codex 不再按「替代方案」实现。

| 编号 | 要定的事 | 推荐 | 替代方案和后果 |
| --- | --- | --- | --- |
| D1 | 日期区间、时间区间作为编辑控件 | 删除这两种表单类型。区间只在查询里用，查询方式已有 `BETWEEN` | 用 jsonb 存 `[起, 止]`：多一种存储格式，查询要另写 |
| D2 | 可视化页的「选项」属性（`dict-options`，手填「标签:值」） | 删除。下拉、单选、多选一律绑字典；没有合适的字典先去字典管理建 | 生成内联选项：选项文字要按「后端文字按编码翻译」生成多语言条目，且和字典重复维护 |
| D3 | 多值字段（多选下拉、多选框、多图、多文件、多选引用）的存储 | `jsonb`，存字符串数组；引用类（附件、引用表）存 ID 字符串数组 | PostgreSQL 数组（`text[]`、`bigint[]`）：解析器和建表都要加类型；中间表：每个字段一张表，生成量大 |
| D4 | 多值引用的完整性（附件删除保护、回收站恢复检查） | 在关系登记里新增「数组引用」：`relations.RegisterGeneratedArrayReference`，探测用 `column @> jsonb_build_array(id::text)`；生成前要求该列有 GIN 索引，可视化建表自动建 | 不登记：附件被删后记录里留下失效 ID，回收站恢复不检查 |
| D5 | 富文本 | 用已有的 `VbenTiptap`（`@vben/plugins/tiptap`），不带图片上传；后端引入 `github.com/microcosm-cc/bluemonday` 按白名单清洗 HTML；列表显示去标签后的纯文本摘要 | 带图片上传：附件是限时签名地址，写进 HTML 会过期，要另做稳定地址和引用登记；不清洗：存储型 XSS |
| D6 | 引用选项数据从哪来 | 新增一个通用接口：只接受回收站资源目录里的租户业务表（与[引用父表候选](../../../apps/server/internal/service/devtool/gen_references.go)的 `genReferenceParents` 同一范围），只返回 id 和该资源登记的识别字段（`Fields`），权限要求调用人有父表页面的查看权限，并按父表的数据范围过滤 | 每个生成模块各自带 `/options` 接口：引用系统内置表（部门、用户）时没有接口可用 |
| D7 | numeric 列 | Go、TS 都用 `string`，输入框 `string-mode`，后端按列的精度和小数位校验 | 保持 `float64`：金额有浮点误差 |
| D8 | `formRole`（校验规则） | 保留 `phone`、`email`、`ip`、`idCard`、`num`、`amount`，前后端都生成校验；删除 `password` | 保留 `password`：生成模块会明文存密码；要存凭据的业务应手写 |
| D9 | `unique` | 生成前要求该列在真实表上有唯一索引（含 `tenant_id` 的部分唯一索引也算），没有就拒绝生成；保存时撞唯一约束返回带字段名的业务错误 | 只在保存前查重不建索引：并发下仍会重复 |
| D10 | `isExport` | 接入已有的导出任务（[export_task.go](../../../apps/server/internal/service/system/exporttask/export_task.go) 一族）和列表页的导出范围组件（[table-export-scope.vue](../../../apps/web-antd-vogo/src/components/table-export-scope.vue)），导出列就是勾选了 `isExport` 的列 | 删除 `isExport`：生成的列表没有导出 |
| D11 | 树形表的两种样式（`options.tree.styleType`） | 只实现 1「标准树表格」：按父级逐层懒加载。删除 2「选项式树表」（现在没有任何定义） | 两种都做：要先定义 2 是什么样 |
| D12 | `headOps`、`columnOps` | 删除。两个页面都没有编辑入口，模板也不读 | — |
| D13 | `presetStep.formGridCols` | 实现：编辑表单按 1–4 列栅格排，字段的 `formGridSpan` 占几格 | 删除 |

数字（我拟的，用户没有单独表态；codex 按下表取值，用户改了以用户为准）：

| 数字 | 量的是什么 | 取值和来历 | 改大、改小的后果 |
| --- | --- | --- | --- |
| 引用选项每次最多返回 | 引用下拉一次搜索返回的条数 | 50。沿用身份源绑定账号时搜用户的 `pageSize: 50`（[account-bind-dialog.vue](../../../apps/web-antd-vogo/src/views/system/identity-source/components/account-bind-dialog.vue)） | 大了下拉卡顿、接口变慢；小了要多输关键字 |
| 引用选项按 id 回显一次最多 | 编辑页回填时一次查多少个已选 id 的名称 | 100。与查询条件 IN 的上限 `maxQueryListValues` 和批量操作上限一致 | — |
| 多值字段最多条数 | 一个多值字段里最多几个值 | 100，同上 | — |
| 多图、多文件最多个数 | 一个上传字段最多几个附件 | 硬上限 20；属性 `limit` 默认值沿用现在的 1（单图）、5（多图、多文件） | 列表只给每行第一个附件签名，所以上限只影响编辑页 |
| 富文本最大长度 | 清洗后 HTML 的字节数 | 100 KB | 大了单条记录过大；小了长文写不下 |
| 树的最大深度 | 设置父级时向上检查的层数 | 64；超过按数据异常拒绝保存 | 只用于防环，正常业务远不到 |
| 树每层每页 | 懒加载一层子节点每页条数 | 100，与生成列表的 `pageSize` 上限一致 | — |
| 评分最大值 | `Rate` 的星数 | 属性 `count`，默认 5（antd 默认值） | — |

## 4. 控件目录

[后端控件目录](../../../apps/server/internal/service/devtool/generator/controls.go) 与[前端控件目录](../../../apps/web-antd-vogo/src/views/dev/gen/modules/controls.ts) 由同一组样本比对（第 9 节）。普通配置页的「表单类型」和可视化页的「设计类型」共用 `formMode`。[field-mapping.ts](../../../apps/web-antd-vogo/src/views/dev/gen/modules/field-mapping.ts) 按列名合并配置。

| 控件 | 适用列（PostgreSQL） | Go / TS | 编辑控件 | 列表显示 | 搜索 |
| --- | --- | --- | --- | --- | --- |
| `Input` 单行文本 | varchar、text | string / string | `a-input`，`maxlength` 取列长度 | 原文，超宽省略 | 文字查询方式 |
| `InputNumber` 整数 | smallint、integer | int / number | `a-input-number`，属性 min、max | 右对齐 | 数字查询方式 |
| `InputNumber` 大整数 | bigint（非引用列） | int64 / string | `a-input-number string-mode` | 右对齐 | 数字查询方式 |
| `InputDecimal` 小数 | numeric(p,s) | string / string（D7） | `a-input-number string-mode`，`precision` 取 s | 右对齐，按 s 位显示 | 数字查询方式 |
| `InputTextarea` 多行文本 | varchar、text | string / string | `a-textarea`，属性 rows | 省略显示 | 文字查询方式 |
| `InputEditor` 富文本 | text | string / string | `VbenTiptap`（D5） | 纯文本摘要 | 不可查询 |
| `Icon` 图标 | varchar | string / string | `IconPicker`（适配层已注册） | 图标 | `=` |
| `Color` 颜色 | varchar(7) 以上 | string / string | 新组件 `color-input.vue`：原生取色加十六进制输入，校验 `^#[0-9a-fA-F]{6}$` | 色块加色值 | `=` |
| `Switch` 开关 | boolean、smallint、integer | bool 或 int | `a-switch`，属性 checked-value、unchecked-value（整数列必填） | 开关（`status` 列沿用现有批量状态） | `=` |
| `Rate` 评分 | smallint、integer | int / number | `a-rate`，属性 count | 只读评分 | 数字查询方式 |
| `Date` 日期 | date | *gtime.Time / string | `a-date-picker value-format="YYYY-MM-DD"` | 日期 | `BETWEEN` |
| `DateTime` 日期时间 | timestamp、timestamptz | *gtime.Time / string | `a-date-picker show-time value-format="YYYY-MM-DDTHH:mm:ssZ"`，加 `createDatePickerPresets()`（与[锁定弹窗](../../../apps/web-antd-vogo/src/views/system/user/components/lock-dialog.vue)一致） | `renderDateTimeCell` | `BETWEEN` |
| `Select` 字典下拉 | varchar、smallint、integer | 按列 | `DictSelect`，必须绑字典 | `DictTag` | `=`、`IN` |
| `Radio` 字典单选 | 同上 | 按列 | 新组件 `dict-radio.vue` | `DictTag` | `=`、`IN` |
| `SelectMultiple` 字典多选 | jsonb（D3） | []string / string[] | `DictSelect` 增加 `mode="multiple"` | 多个 `DictTag` | 包含任一（`?|`） |
| `Checkbox` 字典多选框 | jsonb | []string / string[] | 新组件 `dict-checkbox.vue` | 多个 `DictTag` | 包含任一 |
| `Reference` 引用 | bigint 引用列（`refTable` 已定） | int64 / string | 新组件 `reference-select.vue`（D6），按关键字远程搜索，按 id 回显 | 父记录的识别字段 | `=`、`IN` |
| `ReferenceMultiple` 多选引用 | jsonb | []string / string[] | `reference-select.vue mode="multiple"` | 多个名称 | 包含任一 |
| `TreeSelect` 树选择 | bigint，`refTable` 是树形表 | int64 / string | `reference-select.vue tree`，逐层懒加载 | 父记录名称 | `=` |
| `Cascader` 级联 | 同上 | int64 / string（存末级 id） | `a-cascader` 懒加载，数据同上 | 完整路径 | `=` |
| `PidTreeSelect` 父级 | 本表的 `pid`、`parent_id`（树形表） | int64 / string | 同 `TreeSelect`，数据源是本模块，排除自己和后代 | 父级名称 | `=` |
| `UploadImage` 单图 | bigint（存附件 id） | int64 / string | 新组件 `attachment-upload.vue` 单图模式，属性 accept | 缩略图（`ListThumbnail`） | 不可查询 |
| `UploadImages` 多图 | jsonb | []string / string[] | `attachment-upload.vue` 多图模式，属性 limit、accept | 第一张缩略图加数量 | 不可查询 |
| `UploadFile` 单文件 | bigint | int64 / string | `attachment-upload.vue` 文件模式 | 文件名链接 | 不可查询 |
| `UploadFiles` 多文件 | jsonb | []string / string[] | `attachment-upload.vue` 多文件模式 | 第一个文件名加数量 | 不可查询 |
| `Json` JSON 文本 | jsonb（不属于以上多值控件） | *gjson.Json / `unknown` | `a-textarea`，提交前校验语法、100 KiB 限制和数字精度 | 不进列表 | 不可查询 |

删除的表单类型：`DateRange`、`TimeRange`（D1）、`Time`（由 `Date`、`DateTime` 按列类型取代）、`remoteSelect`、`remoteSelects`（并入 `Reference`、`ReferenceMultiple`）。可视化页的 `pk` 设计类型删除（主键不进表单，见第 6.3 节）。

公共属性，目录里每个控件按需声明：

| 属性 | 生成到哪里 | 文字怎么处理 |
| --- | --- | --- |
| placeholder | 编辑控件的 placeholder | 和字段标签一样写进 `generated.<表>.placeholders.<字段>`，生成 zh-CN、en-US 两条（[web_texts.go](../../../apps/server/internal/service/devtool/generator/web_texts.go)） |
| disabled | 编辑控件只读 | — |
| span | `formGridSpan` | — |
| width、align | 列表列 | — |
| fixed | 列表列固定在左或右 | 第一列固定在左的默认规则保留，用户设了以用户为准 |
| render | 删除。列表显示由控件决定（上表「列表显示」一列） | — |
| min、max、precision、rows、count、accept、limit、checked-value、unchecked-value | 见上表各控件 | — |

`visualFields` 只保留可视化页自己的排版信息（设计区顺序）；所有影响生成的属性都存进 `masterColumns` 的列配置（新增 `props` 对象），两个配置页读写同一处，生成器只读 `masterColumns`。

## 5. 生成选项逐项处理

| 选项 | 处理 |
| --- | --- |
| `isEdit`、`isList`、`isQuery`、`queryWhere`、`required`、`dictType`、`refTable`、`width`、`align`、`formGridSpan`、`isSort` | 保留，已在用 |
| `unique` | 按 D9 实现 |
| `formRole` | 按 D8：生成后端 `v` 规则和前端表单规则 |
| `isExport` | 按 D10 实现 |
| `options.tree` | 按 D11：`pidColumn`、`titleColumn` 用于树形表；删除 `styleType` |
| `options.presetStep.formGridCols` | 按 D13 实现 |
| `options.headOps`、`options.columnOps` | 按 D12 删除 |
| `options.autoOps` | 保留（`runDao`、`forcedCover`） |
| `options.visualFields` | 只留设计区顺序，见第 4 节末尾 |

## 6. 后端改动

### 6.1 控件目录与推断

- 新建 `generator/controls.go`：第 4 节的目录，含每个控件的适用列类型、Go/TS 类型、可声明的属性和取值范围。
- [gen_column.go](../../../apps/server/internal/service/devtool/gen_column.go) 的 `inferColumn` 和可视化页的 `tableColumnToField`（[field-mapping.ts](../../../apps/web-antd-vogo/src/views/dev/gen/modules/field-mapping.ts)）改成同一套推断规则，结果必须是目录里该列类型可用的控件；两边由测试比对同一组列得出同样的控件。
- 保存配置（`Edit`）和生成前（`buildGenerationData`）都按目录校验：控件和真实列类型不匹配、必填属性缺失（如 `Select` 没绑字典、整数开关没填开关值、引用控件没有 `refTable`）时拒绝，报错带列名。
- [parser/table_parser.go](../../../apps/server/internal/service/devtool/parser/table_parser.go)：numeric 映射成 `string`（D7）；解析出每列的唯一索引和 GIN 索引，供 D4、D9 校验。jsonb 列的 Go/TS 类型改由控件决定，不再统一是 `*gjson.Json` / `Record<string, any>`。

### 6.2 模板

- `edit.vue.tpl`：按第 4 节逐个控件改写；字典、引用、上传都用第 7.1 节的公共组件，模板里不再出现空的 `<a-select>`；表单栅格按 D13。
- `index.vue.tpl`：`#bodyCell` 按控件的「列表显示」输出；导出按 D10。
- `api.tpl`、`model.tpl`、`service.tpl`：
  - 多值字段按 `[]string` 收发，保存前去重、去空并检查条数上限；
  - 附件字段保存前校验附件属于当前租户；列表、详情返回时用 `systemattachment.Attachment().SignURLsForTenant` 批量签名（与[会员列表签头像](../../../apps/server/internal/service/member/member_list.go)相同），列表只签每行第一个附件；
  - 富文本保存前按 D5 清洗；
  - `formRole`、numeric 精度按 D7、D8 生成校验；
  - 唯一约束按 D9。
- `api.ts.tpl`：类型按目录生成，不出现 `any`。

### 6.3 编辑字段

主键、租户、审计、软删除列由 `generator.IsManagedColumn` 排除，已实现，保留；这些列在两个配置页上不显示「可编辑」开关。

### 6.4 树形表（D11）

`GenTypeTree` 生成：
- 列表接口增加 `pid` 参数（不传表示根节点），每层分页；有子节点的行带 `hasChildren`；
- `index.vue` 用树表格按父级懒加载，搜索时退回平铺列表并显示路径；
- 保存时检查新父级：不能是自己，祖先链不能遇到自己，父级必须在同租户且未删除。新父级深度加移动子树高度不能超过 64 层（根和叶都计入）；
- 删除有子节点的记录时拒绝，报错带子节点数量（与引用阻止删除同一套检查，[relations](../../../apps/server/internal/library/relations)）；
- `PidTreeSelect` 的数据来自本模块的列表接口。

### 6.5 引用选项接口（D6）

新增 `GET /admin/reference/options`，参数 `table`、`keyword`（最长 64）、`ids`（最多 100）、`pid`（树形父表逐层取）、`afterId`（同级按 ID 升序续取，每次最多 50 项）：
- `table` 只能是 `genReferenceParents()` 里的表，其余一律拒绝；
- 权限：调用人要有该资源在回收站目录里登记的页面权限（`seedCode`），后端校验，不能只靠前端隐藏；
- 按该资源的 `Query`、`UserColumn`、`DeptColumn` 套用当前用户的数据范围；
- 只返回 `id` 和资源登记的 `Fields`；`TextParams` 里的编码列按请求语言渲染；
- 登记路由权限（[permission.go](../../../apps/server/internal/middleware/permission.go) 的 `permissionRules`）、限流分类（[ratelimit/routes.go](../../../apps/server/internal/library/ratelimit/routes.go)）、字段策略目录（`fieldpolicy/catalog.json`）、租户中间件测试和接口巡检用例。

### 6.6 数组引用（D4）

- `library/relations` 新增数组引用登记、删除阻止和回收站恢复检查，探测语句走 GIN 索引；
- 附件引用列表（[attachment_references.go](../../../apps/server/internal/service/system/attachment/attachment_references.go)）把数组引用列计入；
- 生成前要求数组引用列有 GIN 索引；可视化建表对多值控件的列自动建 GIN 索引；
- `sqlperf` 登记新增的查询调用点，在[性能常驻库](../development/database.md#sql-性能库复用)上跑附件引用探测的计划，确认走索引。

### 6.7 生成代码命名冲突（第 1.2 节「命名冲突」）

在 [gen_safety.go](../../../apps/server/internal/service/devtool/gen_safety.go) 增加一次按「生成后的标识符」检查：把每个结构体最终会有的字段全部列出来，一处重名就拒绝，报错写出冲突的两个来源。要覆盖：
- 列表请求：`Page`、`PageSize`、`SortBy`、`SortDirection`、`Filters`、`CreatedFrom`、`CreatedTo`，查询列的参数，区间展开的 `<列>From`、`<列>To`，IN 的切片参数；
- 列表项：内嵌的 `AuditInfo` 及其字段、`Id`，附件签名新增的 `<列>Url`；
- 编辑请求、详情响应：`Id`、内嵌的 `g.Meta`（列名 `meta` 会撞）；
- 前端：TS 类型的同名属性，`searchForm` 的参数名。

### 6.8 建表与生成统一（第 1.2 节「建表与生成」）

- [gen_create_table.go](../../../apps/server/internal/service/devtool/gen_create_table.go) 和 [devtool.sql](../../../apps/server/manifest/sql/devtool.sql) 的建表函数改用生成同一套规则：表名、列名用 `genColumnPattern`（小写开头，只含小写字母、数字、下划线）；主键固定为 bigint 的 `id`，和 `tenant_id` 组成 `(tenant_id, id)`；必须带标准列（`genStandardColumns`）；列类型只允许控件目录里出现的类型。
- 规则写成一个函数，建表、保存配置、生成三处共用；测试用同一组表定义证明「建表通过 ⇔ 生成通过」。
- 建表设计器（[create-table-designer.vue](../../../apps/web-antd-vogo/src/views/dev/gen/modules/create-table-designer.vue)）只提供这些规则允许的输入：主键不可选，`id` 和标准列自动带上、不可删改。

## 7. 前端改动

### 7.1 新的公共组件（`apps/web-antd-vogo/src/components/`）

| 组件 | 说明 |
| --- | --- |
| `attachment-upload.vue` | 绑附件 id（单个是字符串，多个是字符串数组）；用 `uploadAttachmentApi` 上传，用 `signAttachmentUrlApi` 预览；属性 `kind`（image、file）、`multiple`、`limit`、`accept`；上传中、失败、超出个数都有提示 |
| `attachment-cell.vue` | 列表单元格：图片用 `ListThumbnail`，文件显示文件名链接 |
| `dict-radio.vue`、`dict-checkbox.vue` | 与 `DictSelect` 同样从 `useDictOptions` 取选项 |
| `DictSelect`（改） | 增加 `mode="multiple"` |
| `reference-select.vue` | 调第 6.5 节的接口；按关键字搜索、按 id 回显、树形逐层加载；单选、多选 |
| `color-input.vue` | 第 4 节 `Color` |

组件放进 `components/`，按[前端开发规范](../development/frontend.md)写挂载测试，新增文字补齐 16 种语言。

### 7.2 生成器页面

- 普通配置页、可视化页的控件选择、属性面板都从 `controls.ts` 取；按列类型过滤可选控件；整数开关、字典、引用等必填属性在面板上标为必填，保存前提示。
- 可视化页删除不生效的属性（`render`、`dict-options`），其余属性写进列配置的 `props`（第 4 节末尾）。
- `field-mapping.ts` 删除两套类型互转，`syncTableFields` 按新结构合并。
- 树形表配置：`pidColumn`、`titleColumn` 只能选本表里符合条件的列。

## 8. 不属于控件的遗留问题

一并修，与控件补齐分开提交：

| 问题 | 位置 | 修法 |
| --- | --- | --- |
| 退款请求失败后关掉重开会换新请求号，若上次其实已受理，可能重复退一笔 | [refund-dialog.vue](../../../apps/web-antd-vogo/src/views/tenant/commerce/components/refund-dialog.vue) | 请求号跟着「这一笔退款」走，不跟着弹窗：提交失败（包括超时、网络错误）后保留请求号、金额和原因，直到收到明确结果或用户主动放弃；在同一标签页内按操作人、租户和订单隔离，页面重新挂载时恢复，并提示「上次提交结果未知，将按原请求重试」 |
| 身份源同步记录翻页时两个请求一起失败，页码和表格不一致 | [identity-source/index.vue](../../../apps/web-antd-vogo/src/views/system/identity-source/index.vue) 的 `readSub` | 两个请求分开处理：页数据失败时恢复原页码；「最新任务」查询失败只保留已知的进行中状态，不影响表格 |
| 可视化页历史记录只取前 100 条 | [history-list.vue](../../../apps/web-antd-vogo/src/views/dev/gen/modules/history-list.vue) | 改成分页列表，带关键字搜索 |
| 生成后历史状态不刷新 | `visual.vue` | 保存、生成成功后通知历史列表重新加载 |
| 建表期间切换来源，候选表列表不刷新 | `visual.vue`、`create-table-designer.vue` | 建表进行中禁止切换来源；建表成功后由页面统一刷新候选表 |

## 9. 测试

### 9.1 控件矩阵（这次的核心）

- **夹具**：在 `devtool` 测试里定义一张「全控件表」，第 4 节每个控件、每种适用列类型至少一列，另含树形表、引用父表、附件。可视化建表的测试也用这张表的定义。
- **后端**：
  - 扩展 `TestGeneratedGoCodeCompiles`（[gen_edit_detail_test.go](../../../apps/server/internal/service/devtool/gen_edit_detail_test.go)）：全控件表生成的 Go 代码能编译；
  - [普通列表查询](../../../apps/server/internal/service/devtool/gen_module_pg_test.go)、[全控件往返](../../../apps/server/internal/service/devtool/gen_controls_pg_test.go)和[树形与导出](../../../apps/server/internal/service/devtool/gen_tree_pg_test.go)在一次性库上执行生成的 service，每个控件保存、详情、列表、查询往返一致；bigint 用大于 2⁵³ 的雪花 ID，numeric 用带小数的金额，富文本含 `<script>`，多值字段含重复值和空值；
  - 附件、引用、树形表的删除阻止和回收站恢复检查；
  - 引用选项接口：无权限拒绝、跨租户拒绝、表不在白名单拒绝、数据范围生效；
  - 命名冲突：第 6.7 节列出的每一种各一例；
  - 建表与生成一致：同一组合法、非法表定义，建表和生成结论相同。
- **前端**：
  - 新增 golden：全控件表生成的 `index.vue`、`edit.vue`、`api.ts` 放进 `views/dev/gen/__tests__/generated-controls/`，由 `TestGeneratedListPageGoldenIsCurrent`（[gen_frontend_golden_test.go](../../../apps/server/internal/service/devtool/gen_frontend_golden_test.go)）的同一机制保证是最新生成结果；
  - 挂载测试：用详情数据打开 `edit.vue`，每个控件都回填正确、能操作，提交的请求体与详情一致（bigint、日期、多值、附件 id 不变形）；列表页每个控件按约定显示；
  - `vue-tsc` 覆盖 golden 文件；
  - `controls.ts` 与 `controls.go` 比对的测试（后端导出一份 JSON 给前端测试读，或前端测试解析 Go 源码中的表，二选一）。
- **配置页**：每个控件、每个属性在普通配置页和可视化页都能选、能保存，且改动反映到生成结果（属性改了，golden 对应位置跟着变）。

### 9.2 回归

- 生成器、身份源、商务、用户页面的现有测试；
- 全量连库测试和接口巡检在交付前跑一次（[连库测试环境](../development/database.md)）；
- 浏览器实测：用一次性库按全控件表生成一个模块，在独立验证栈上逐个控件新建、编辑、查询、删除一遍。

### 9.3 第 8 阶段的复验方法

服务端的[全控件配置](../../../apps/server/internal/service/devtool/gen_controls_sample_test.go)和[树形配置](../../../apps/server/internal/service/devtool/gen_tree_test.go)分别覆盖 24 种普通控件和自引用的 `PidTreeSelect`。生成的列表和编辑页在[挂载测试](../../../apps/web-antd-vogo/src/views/dev/gen/__tests__/generated-controls-page.test.ts)中与用户操作、接口参数一起检查。

1. 按[连库测试环境](../development/database.md)准备独立 PostgreSQL 和 Redis。全量连库脚本先初始化、再跑各包、最后跑接口巡检。另建一套用于浏览器，避免巡检修改平台配置或清理样例。
2. 在独立工作区用建表服务创建全控件表及父级指向本表的树表。为名称配置租户内未删除记录的唯一索引，建立测试租户分区。用 `gf gen dao` 生成两表的数据访问代码，保存、预览和执行生成配置。按[后端开发规范](../development/backend.md#代码生成的模块)更新契约和字段权限目录，启动使用实测库的前后端。
3. 按[全控件往返测试](../../../apps/server/internal/service/devtool/testdata/controls/roundtrip_test.go)选取数据。新建和编辑时核对大于 2⁵³ 的整数、高精度小数、日期和两类时间戳。用非零时区输入，核对回填的本地时间和 UTC 查询边界。再检查富文本分段、图标、字典、级联路径、附件替换、JSON 和格式校验。
4. 将 36 个可查询字段同时提交，确认命中目标行。把大整数末位改动一位应查不到，改回应恢复。选中导出并下载 CSV，核对行数、字段顺序和精度。富文本、附件和 JSON 没有独立筛选项，按名称找到记录后核对列表或详情。
5. 创建根和子节点，展开后把子节点换到另一上级，按新上级查询并核对路径。删除子节点再删除根节点。检查普通表删除、回收站显示和恢复。结束后只清理本次建立的验证环境。

### 9.4 第 8 阶段验收记录

2026-12-20 在独立工作区生成全控件表和树形表，连接一次性 PostgreSQL 和 Redis，用 Playwright 操作实际页面。

- 25 种控件完成新建、编辑、回填和删除。28 个查询字段一起筛选时命中 1 行，大整数末位改动后命中 0 行，改回后命中 1 行。两类时间戳都按输入时区回显。
- 选中导出的 CSV 按配置输出 `name,bigValue,price`，整数 `9007199254740997` 和小数 `9007199254740995.6789` 精度不变。导出任务显示生成模块的名称。
- 子节点更换上级后，按新上级查到完整路径。回收站只显示富文本摘要，恢复后保留正文格式、附件和引用。
- 前端 401 个测试文件、2,392 个用例通过。管理端和门户的类型检查、静态检查、生产构建和服务端嵌入验证通过。实际生成的两个模块另行通过类型、接口和字段权限契约检查。
- 服务端普通测试和连库回归覆盖同一份 188 个包的清单，首次中断后补跑了备份包和受影响的包。数据库调用点严格检查通过，1,930 个调用点全部执行。Agent 的竞态检测、静态检查和构建通过。
- [接口巡检](../../../apps/server/internal/test/apisweep/sweep_pg_test.go)共调用 1,531 次。556 个接口中 527 个调通，27 个符合已登记的失败预期，2 个按规则不调用，没有 HTTP 5xx。装载和清理脚本通过[其他租户同号数据的隔离测试](../../../apps/server/internal/test/apisweep/fixtures_pg_test.go)，并在保留默认锁限额的 36 租户库完成清理。
- 定时任务和备份进程恢复通过。身份源容量测试在 Linux 同网络环境下四个场景均通过。macOS 跨虚拟机并行运行时大目录场景曾超时，单独复测通过，16 个源中有 8 个超过实验设定的 30 秒新鲜度预算。测试数据量和生产时限均未调整。

### 9.5 八阶段复核后的补测

- [全控件样例](../../../apps/server/internal/service/devtool/gen_controls_sample_test.go)按控件目录核对 25 种控件和 37 个适用的列类型组合。补齐 8 个组合，覆盖生成、编译、写入回读和前端挂载。
- 在隔离环境中生成全控件、树形和普通导入三个模块。浏览器实测 36 个条件组合筛选，命中行数依次为 1、0、1。核对可空值清除、JSON 精度、导出、附件替换、回收站恢复、树形移动，以及根级 52 项和下级 53 项引用的翻页回填。退款在浏览器中模拟接口超时，整页刷新后重试使用相同的请求号和请求体，未调用真实渠道。
- 前端 401 个文件、2,402 个用例通过。后端普通测试及连库分批回归覆盖同一份 188 个包的清单。数据库调用点严格检查为 1,930/1,930。
- [接口巡检](../../../apps/server/internal/test/apisweep/sweep_pg_test.go)共 1,528 次请求。556 个接口中 527 个调通，27 个符合登记的失败预期，2 个写源码的操作按规则不调用，无 HTTP 5xx。巡检先同步真实表字段再预览。样例装卸在默认锁限额下通过[分区隔离检查](../../../apps/server/internal/test/apisweep/fixtures_pg_test.go)。
- 一次性库的 6 万行样本中，多值引用检查直接绑定数组后命中 GIN 索引。常驻千万档数据版本不匹配，本轮没有在该库测量。身份源容量测试四组断言通过，积压场景 259/768、大目录场景 6/16 超过 30 秒实验预算。

### 9.6 Claude 复核后的修正

- 富文本：默认编辑器的文字颜色、高亮颜色、对齐、电话链接和图片外链原先在保存时被清洗掉。服务端白名单改为保留这些格式，图片只接受 http、https 外链和 base64 图片，仍不提供上传（D5）。[编辑器测试](../../../packages/effects/plugins/src/tiptap/__tests__/server-sanitizer.test.ts)生成每种工具的输出，[清洗测试](../../../apps/server/internal/library/genfield/fields_test.go)要求原样保留。
- 引用名称：没有父表页面权限时，按 ID 回显名称不再弹出无权限提示，显示原始 ID；搜索和逐层浏览仍提示。

## 10. 执行顺序

每个阶段单独提交，完成后停下汇报，不推送。

| 阶段 | 内容 | 完成标准 |
| --- | --- | --- |
| 1 | 控件目录（前后端两份）、推断统一、配置校验；删除第 3、5 节定为删除的选项和控件 | 两个配置页只能选目录里的控件；目录比对测试通过 |
| 2 | 建表与生成统一（6.8）、命名冲突检查（6.7） | 9.1 对应测试通过 |
| 3 | 公共组件（7.1）和引用选项接口（6.5） | 组件挂载测试、接口权限测试通过 |
| 4 | 数组引用（6.6）和附件字段 | 删除阻止、恢复检查、性能库计划通过 |
| 5 | 模板改写（6.2）、树形表（6.4）、`unique`、`formRole`、`isExport`、`formGridCols` | 控件矩阵全部通过 |
| 6 | 生成器页面（7.2） | 配置页测试通过 |
| 7 | 第 8 节遗留问题 | 各自的复现测试通过 |
| 8 | 文档、全量回归、浏览器实测 | 9.2 全部通过 |

## 11. 风险与依赖

- **新依赖**：`bluemonday`（D5）。引入前确认许可证和维护状态。
- **引用选项接口是通用数据出口**：范围、权限、数据范围三道检查缺一道就会越权，按[跨模块安全边界](../../../AGENTS.md)要有测试。
- **数组引用影响全局**：附件引用、回收站恢复、删除阻止都会多走一类检查，大表上必须走 GIN 索引，要在性能库上看计划。
- **目录要两份**：前后端各一份，靠测试保持一致；只改一边测试会失败。
- **工作量**：涉及后端生成器、关系登记、附件、权限登记，前端 6 个新组件和两个配置页，估计改动上百个文件，按第 10 节分 8 次提交。
- **依赖未定的事**：D1–D13 已确认；第 3 节的数字用户没有单独表态，改了其中任何一个，相关阶段的测试取值跟着变。

## 12. 检查怎么收口

这次之前，每轮检查都沿调用链往外扩，问题永远查不完。执行本方案期间约定：
1. 每个阶段的检查只看该阶段完成标准和第 9 节测试覆盖的范围；
2. 范围外发现的问题记到本文末尾「待办」一节，写明位置和复现方法，不在当前阶段顺手修；
3. 第 8 阶段结束后，再对「待办」统一排优先级。

## 待办

当前没有待处理的同类问题。
