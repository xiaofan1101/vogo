# 列表排序与数据库 sort 字段取舍

2026-12-18 · **已实施**。第 3 节保留实施前的核对结果，基于 `838523a4a`。第 4 至 7 节记录取舍和当前契约，第 8 节区分验收要求与实际验证。

## 1. 用语

全文每个概念只用下表的一个名字。

| 名字 | 指什么 |
| --- | --- |
| 人工顺序 | 管理员调整后存进 `sort` 字段的先后顺序，所有有权查看的人看到的都是这个顺序。字段里存的数叫 `sort` 值 |
| 表头排序 | 用户点击列表表头，临时改变当前列表的显示顺序，不写库 |
| 默认顺序 | 没有表头排序时列表的顺序，写死在各资源的后端查询里 |
| 唯一键 | 追加在默认顺序和表头排序末尾、能区分任意两行的列，通常是 `id`，保证数据不变时翻页不丢不重 |
| 大表 | [SQL 大数据量性能测试配置](../../../apps/server/hack/tools/sqlperf/profile.yaml)里 `hot`、`log`、`entity` 三类的表，共 49 张，1000 万档下每张 100 万行以上。也就是[数据库规范](../development/database.md)「大表列表」一条所指的日志、会员、文件、短信记录、任务执行、通知投递、流程实例等表。其余 78 张是 `org`（1000 万档下最多 10 万行）和 `conf`（固定 1 万行）两类 |
| 可排序列 | 开放表头排序的列 |
| 拖动、数字输入 | 调整人工顺序的两种方式。拖动是在列表里拖行，或用键盘上移、下移；数字输入是在表单里填 `sort` 值 |

## 2. 结论

**普通列表靠默认顺序和表头排序浏览，只有真正需要人工顺序的表才保留 `sort`。** 例如管理员按用户名查看用户，只影响自己当前的列表。管理员把「岗位管理」菜单移到「部门管理」前面，就要改人工顺序，其他人看到的菜单顺序也会跟着变。

| 要定的事 | 结论 | 对现有操作的影响 | 谁定的 |
| --- | --- | --- | --- |
| 哪些表保留 `sort` | 见第 4 节：保留 11 张（含角色和会员分组），移除 10 张，4 张维持专用逻辑 | 移除涉及用户、租户、定时任务、公告、告警规则、配置项等 | 原 C 组 8 张按提案建议，维护人定的 |
| 默认顺序 | 租户表用 `id DESC`，平台表用 `created_at DESC, id DESC`。已有人工顺序、发布顺序或匹配索引的列表保持原样，只补唯一键 | 订单、租户、套餐、执行记录等 19 个列表补上唯一键。用户等表移除 `sort` 后，默认顺序变成最近创建的在前 | 维护人定的 |
| 创建时间 `created_at` | 所有表都改为不允许为空：先是 9 张平台表，2026-12-19 起其余表一并改 | 每行都必须有创建时间，默认顺序里不会有空值行排在最前 | 维护人定的 |
| 为原有慢查询加的索引 | 不为表头排序新建索引；原有查询在性能测试中超标时，按实测加索引须经维护人确认。2026-12-19 确认保留会员关键词的两个索引，撤掉操作日志按模块和用户名筛选的索引 | 见 5.3、8.2、8.3 | 维护人定的 |
| 表头排序 | 一次只按一列，三态切换，服务端排完再分页。可排序列按 5.5 的规则选。大表只开放默认时间列和会员用户名 | 只改变当前列表的显示 | 维护人定的 |
| 接入范围 | 不分批：全部列表一次定清，逐页结论见 5.5，127 张表的去向见附录 | 当前清单覆盖 43 个排序资源、44 个服务端接口 | 维护人定的 |
| 人工顺序怎么调整 | 能一次加载整组的 3 张表用拖动，其余保留 `sort` 的表用数字输入 | 拖动会改变所有人看到的顺序 | 维护人定的 |
| 导出 | 四种导出都跟随当前表头排序。排序参数单独保存，不算筛选 | 只点表头不会让「导出全部筛选结果」变为可用 | 维护人定的 |
| 是否记住个人选择 | 首版不记住 | 重新打开页面回到默认顺序 | 维护人定的 |

全部事项已于 2026-12-18 由维护人定下，没有待定项。

### 2.1 每个取值的来历

| 取值 | 是什么 | 来源和理由 | 换掉或改动的后果 | 谁定的 |
| --- | --- | --- | --- | --- |
| `id DESC` | 租户表的默认顺序，即创建先后 | 租户表的 `id` 是雪花 ID，按生成时间递增；主键 `(tenant_id, id)` 直接给出这个顺序（[数据库规范](../development/database.md)主键一节）。可视化建表生成的列表已经这样排（[后端规范](../development/backend.md)「可视化建表」） | 改用 `created_at` 就要给每张表另建索引。写成 `created_at DESC NULLS LAST` 还用不上现有的 `created_at DESC` 索引，因为这类索引的空值在前 | 维护人定的 |
| `created_at DESC, id DESC` | 平台表的默认顺序 | `public` 下有 11 张表的 `id` 是 `varchar(32)`，不按时间递增（第 3 节）。订单、支付、退款、发票、合同已有 `created_at DESC` 索引 | 不写 `NULLS LAST` 才用得上这些索引 | 维护人定的 |
| 10,000 条 | 大表列表最多能翻到的行数 | 现有的 `pgmodel.ListTotalCap` | 表头排序沿用，不改 | 现有规范 |
| 每页 100 条，最多 50,000 条 | 后台导出逐页读取时的页大小和总行数上限 | 现有的 [list_export.go](../../../apps/server/internal/service/system/exporttask/list_export.go) 和 [export_task.go](../../../apps/server/internal/service/system/exporttask/export_task.go) | 沿用，不改 | 现有代码 |
| 1、2、3…… | 拖动后整组重新编号 | 沿用菜单拖动的现有做法 | 另一种做法是 `sort` 值间隔 10、移动时插到中间，能少更新几行，但要多处理插到中间、间隔用完、整数溢出三种情况。用拖动的组都能一次加载，同一组只有几十行，不值得 | 维护人定的 |
| 组内最大 `sort` 值加 1 | 新增时没填 `sort` 值的取值 | 让新记录排在组末尾，步长和重新编号一致 | 不加就是现在的 0，新记录会插到组中间 | 维护人定的 |
| `hot`、`log`、`entity` 三类算大表 | 判断一张表要不要按大表规则收紧 | 沿用 SQL 大数据量性能测试的分类，每张表都已登记（仓库检查会拦未登记的表）；这三类在 1000 万档下都在 100 万行以上 | 把 `org` 也算进来，用户、订单等列表就只能按默认时间列排 | 维护人定的 |
| 大表只开放默认时间列和会员用户名 | 大表的可排序列 | 这两种列已有索引，倒过来排走同一个索引；其余列要为排序新建索引，会拖慢日志等高频写入 | 多开一列就要多建一个索引，并用性能测试验证 | 维护人定的 |
| 中文为主的名称、标题不排序 | 选列规则里的一条（5.5.1） | 初始化 SQL 和数据库容器都没有设置按语言的排序规则，中文按字符编码先后排，不是按拼音；项目支持多种语言，也没有一种规则对所有语言都合适 | 要排就得按语言指定排序规则，例如 ICU 的中文规则，每种语言各配一套 | 维护人定的 |

## 3. 实施前的行为

- **页面**：[业务列表检查](../../../apps/web-antd-vogo/src/views/__tests__/list-display-consistency.test.ts)列出 18 个页面文件、19 处 `sort` 列，文档管理同时有分类和文档两张表。这个数不含生成器测试样例、部门树详情和图库卡片。
- **用户**：[用户列表](../../../apps/web-antd-vogo/src/views/system/user/index.vue)单独声明「排序」列。[新增用户](../../../apps/web-antd-vogo/src/views/system/user/edit.vue)的初始值是 0，不填写也不会自动加 1。测试账号的 10、11、101 等值来自[测试数据](../../../apps/server/manifest/sql/test-data.sql)。
- **前端公共层**：[公共表格](../../../apps/web-antd-vogo/src/components/resizable-table/resizable-table.vue)处理列权限、列宽、分页和导出，把事件转给页面。[useListQuery](../../../apps/web-antd-vogo/src/composables/use-list-query.ts)保存已提交的筛选条件，用请求序号丢弃过期响应；搜索、重置和刷新会清空勾选；分页对象由页面传入。业务列表都没有表头排序，只有[性能分析抽屉](../../../apps/web-antd-vogo/src/components/profiling/analysis-drawer.vue)用前端比较函数，对已加载的数据排序。
- **后端筛选白名单**：[listfilter](../../../apps/server/internal/library/listfilter/catalog.go) 的 [catalog.json](../../../apps/server/internal/library/listfilter/catalog.json) 按资源登记可筛选的字段、类型和字段权限，列表达式写在 Go 里，前后端共用这份清单。`user` 资源登记了 `sort` 筛选。表头排序直接复用这份清单，不另建一套。
- **菜单拖动**：[菜单服务的 Sort](../../../apps/server/internal/service/system/menu/menu.go) 在事务里锁住同级菜单行，核对三件事：字段编辑权、提交的 ID 集合和同级菜单完全一致、平台受保护菜单；然后按提交顺序编号 1、2、3。它只比对 ID 集合，两个管理员同时拖同一组时，后提交的会覆盖先提交的。
- **导出**：[后台导出](../../../apps/server/internal/service/system/exporttask/list_export.go)每页 100 条，按页码循环调用同一个列表查询，最多导出 50,000 条。每读一页都重新数一次总数，总数变了就报 `export.data_scope_changed` 并停止。[useListExport](../../../apps/web-antd-vogo/src/composables/use-list-export.ts) 把固定范围以外的请求参数都算作筛选，[导出按钮](../../../apps/web-antd-vogo/src/components/resizable-table/table-export-button.vue)按筛选是否为空决定「导出全部筛选结果」能不能用。
- **主键**：`shared` 下的租户表 `id` 是 `bigint` 雪花 ID，主键是 `(tenant_id, id)`。`public` 下的 `tenant`、`tenant_package`、`tenant_order`、`tenant_payment`、`tenant_refund`、`tenant_invoice`、`tenant_contract`、`tenant_renewal_record`、`tenant_backup_record`、`tenant_restore`、`tenant_member_restore` 共 11 张表，`id` 是 `varchar(32)`。
- **规范**：[数据库规范](../development/database.md)的字段表写「`sort` 有排序需求时加」，并规定：禁止对大表做无索引排序；大表列表只能翻到前 10,000 条。[前端规范](../development/frontend.md)要求有 `sort` 字段的表都显示 `sort` 列。
- **列表页**：前端 `views` 下用 `useListQuery` 的分页页面共 61 个。其中 56 个有表头；另外 5 个是树、卡片或列表，没有表头（部门、图库、流程体检、发起流程、渠道配置）。不用 `useListQuery` 的表格另有 30 处，包括一次加载完整数据的列表，以及编辑器、统计、详情和弹窗里的子表。逐页结论见 5.5。
- **筛选清单的覆盖**：listfilter 目前登记了 24 个资源。5.5 里开放了表头排序、但还没登记在清单里的列表，实施时要先登记。
- **文字的排序规则**：初始化 SQL 和数据库容器配置都没有设置按语言的排序规则，只有一列显式写了 `COLLATE "C"`。

### 3.1 现有顺序清单

下表列出按 `sort` 排序的全部后端查询、几条相关的平台列表，以及缺唯一键的其他列表。

| 列表或读取方 | 当前顺序 | 位置 | 问题和处理 |
| --- | --- | --- | --- |
| 用户列表 | `u.sort ASC, u.id ASC` | [user_list.go:120](../../../apps/server/internal/service/system/user/user_list.go) | 移除 `sort` 后改为 `u.id DESC` |
| 用户列表里的角色标签 | `r.sort ASC, r.id ASC` | [user_list.go:253](../../../apps/server/internal/service/system/user/user_list.go) | 随 `admin_role` 的决定 |
| 角色列表（用户编辑页、身份源页的角色选项也取自这里） | `r.sort ASC, r.id ASC` | [role.go:163](../../../apps/server/internal/service/system/role/role.go) | 随 `admin_role` 的决定 |
| 岗位列表（用户编辑页的岗位选项也取自这里） | `sort ASC, id ASC` | [post.go:71](../../../apps/server/internal/service/system/org/post.go) | 保留 |
| 部门树、角色数据范围的部门树 | `sort, id` | [dept.go:77](../../../apps/server/internal/service/system/org/dept.go)、[role_permissions.go:264](../../../apps/server/internal/service/system/role/role_permissions.go) | 保留 |
| 菜单、角色权限的菜单树、订阅页模块 | `sort, id` | [menu.go:169](../../../apps/server/internal/service/system/menu/menu.go)、[role_permissions.go:205](../../../apps/server/internal/service/system/role/role_permissions.go)、[tenant_subscription.go:151](../../../apps/server/internal/service/tenant/tenant_subscription.go) | 保留 |
| 字典类型列表、字典导入导出 | `sort, id` | [dict_type.go:59](../../../apps/server/internal/service/system/dict/dict_type.go)、[dict_transfer.go:51](../../../apps/server/internal/service/system/dict/dict_transfer.go) | 随 `sys_dict_type` 的决定 |
| 字典数据列表、下拉选项、字典导入导出 | `sort, id` | [dict_data.go:68](../../../apps/server/internal/service/system/dict/dict_data.go)、[dict_options.go:145](../../../apps/server/internal/service/system/dict/dict_options.go)、[dict_transfer.go:63](../../../apps/server/internal/service/system/dict/dict_transfer.go) | 保留 |
| 定时任务列表 | `sort ASC, id ASC` | [cron.go:93](../../../apps/server/internal/service/monitor/cron/cron.go) | 移除 `sort` 后改为 `id DESC` |
| 图库、锁屏图片 | `sort ASC, id ASC` | [gallery.go:121、253](../../../apps/server/internal/service/system/gallery/gallery.go) | 保留。锁屏图片按这个顺序取前若干张 |
| 后台公告管理列表 | `sort ASC, id DESC` | [notice.go:80](../../../apps/server/internal/service/notification/notice.go) | 唯一键方向和其他人工顺序相反。随 `admin_notice` 的决定 |
| 后台公告收件箱 | `COALESCE(published_at, created_at) DESC, r.id DESC` | [notice.go:365](../../../apps/server/internal/service/notification/notice.go) | 不用 `sort` |
| 告警规则列表 | `sort ASC, id DESC` | [monitor_alert.go:174](../../../apps/server/internal/service/monitor/monitor_alert.go) | 和下一行评估的 `id ASC` 方向不一致 |
| 告警规则评估 | `sort ASC, id ASC` | [monitor_alert_evaluate.go:36](../../../apps/server/internal/service/monitor/monitor_alert_evaluate.go) | 逐条评估，错误汇总后返回 |
| 配置项列表、导出、同步 | `sort, key, id`（导出为 `sort, key`） | [items.go:76、417](../../../apps/server/internal/service/configcenter/items.go)、[sync.go:232](../../../apps/server/internal/service/configcenter/sync.go) | 随 `config_item` 的决定 |
| 配置发布快照 | `sort ASC, key ASC` | [release.go:444](../../../apps/server/internal/service/configcenter/release.go) | 读出后放进 map，顺序不进入发布内容 |
| 配置中心环境、集群 | `sort ASC, id ASC` | [catalog.go:271、399](../../../apps/server/internal/service/configcenter/catalog.go)、[sync.go:62](../../../apps/server/internal/service/configcenter/sync.go) | 专用逻辑 |
| 会员分组（会员列表、会员通知页的分组选项也取自这里） | `sort ASC, id ASC` | [member_operations.go:89](../../../apps/server/internal/service/member/member_operations.go) | 保留 |
| 会员等级（会员列表的等级选项也取自这里） | `sort ASC, id ASC` | [member_level.go:56](../../../apps/server/internal/service/member/member_level.go) | 随 `tenant_member_level` 的决定 |
| 会员菜单 | `sort ASC, id ASC` | [member_menu.go:30](../../../apps/server/internal/service/member/member_menu.go)、[member_portal_account.go:347](../../../apps/server/internal/service/member/member_portal_account.go) | 保留 |
| 会员通知管理列表 | `n.sort ASC, n.created_at DESC` | [member_notice.go:58](../../../apps/server/internal/service/member/member_notice.go) | 缺唯一键 |
| 会员列表 | `m.created_at DESC, m.id DESC` | [member_list.go:174](../../../apps/server/internal/service/member/member_list.go) | 保留，已有同样写法的 `idx_tenant_member_created_at` |
| 租户列表 | `t.sort ASC, t.created_at DESC` | [tenant.go:110](../../../apps/server/internal/service/tenant/tenant.go) | 缺唯一键 |
| Agent 中心的租户选项 | `sort ASC, created_at ASC` | [admin_environment.go:140](../../../apps/server/internal/service/agentmanager/admin_environment.go) | 缺唯一键。随 `public.tenant` 的决定 |
| 套餐列表（租户编辑页的套餐选项也取自这里） | `tp.sort ASC, tp.created_at DESC` | [tenant_package.go:96](../../../apps/server/internal/service/tenant/tenant_package.go) | 缺唯一键。改为 `tp.sort ASC, tp.id ASC` |
| 订阅订单、支付、退款、发票、合同 | `created_at DESC` | [commerce_order.go:46](../../../apps/server/internal/service/commerce/commerce_order.go)、[commerce_payment.go:98](../../../apps/server/internal/service/commerce/commerce_payment.go)、[commerce_refund.go:68](../../../apps/server/internal/service/commerce/commerce_refund.go)、[commerce_invoice.go:86](../../../apps/server/internal/service/commerce/commerce_invoice.go)、[commerce_contract.go:71](../../../apps/server/internal/service/commerce/commerce_contract.go) | 缺唯一键，追加 `id DESC` |
| 租户续费记录 | `created_at DESC` | [tenant.go:610](../../../apps/server/internal/service/tenant/tenant.go) | 缺唯一键，追加 `id DESC` |
| 备份记录 | `created_at DESC` | [tenant_backup.go](../../../apps/server/internal/service/tenant/backup/tenant_backup.go) | 缺唯一键，追加 `id DESC` |
| 执行记录 | `e.created_at DESC` | [admin_execution.go](../../../apps/server/internal/service/jobcenter/admin_execution.go) | 大表，缺唯一键，追加 `e.id DESC` |
| 任务管理 | `j.created_at DESC` | [admin_job.go](../../../apps/server/internal/service/jobcenter/admin_job.go) | 缺唯一键，追加 `j.id DESC` |
| Agent 节点 | `n.created_at DESC` | [admin_node.go](../../../apps/server/internal/service/agentmanager/admin_node.go) | 缺唯一键，追加 `n.id DESC` |
| Agent 证书机构 | `a.created_at DESC` | [admin_certificate.go](../../../apps/server/internal/service/agentmanager/admin_certificate.go) | 缺唯一键，追加 `a.id DESC` |
| 运行环境、节点配置 | `e.is_default DESC, e.created_at ASC`（节点配置再加 `c.agent_type ASC`） | [admin_environment.go:99、177、478](../../../apps/server/internal/service/agentmanager/admin_environment.go) | 缺唯一键，末尾追加 `id ASC` |
| Task Agent 配置 | `e.is_default DESC, e.created_at ASC` | [admin_configuration.go](../../../apps/server/internal/service/jobcenter/admin_configuration.go) | 缺唯一键，末尾追加 `id ASC` |
| 会员通知的接收人 | `r.created_at DESC` | [member_notice.go:403](../../../apps/server/internal/service/member/member_notice.go) | 大表，缺唯一键，追加 `r.id DESC` |
| 文章、文档、门户文档 | `a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC` | [cms.go:369](../../../apps/server/internal/service/content/cms.go)、[cms_document.go:389](../../../apps/server/internal/service/content/cms_document.go)、[cms_document_public.go:116](../../../apps/server/internal/service/content/cms_document_public.go) | 保留，已有同样写法的索引 |
| 文档分类、门户分类 | `cat.sort ASC, cat.id ASC` | [cms_document.go:50](../../../apps/server/internal/service/content/cms_document.go)、[cms_document_public.go:76](../../../apps/server/internal/service/content/cms_document_public.go) | 保留 |
| 任务依赖 | `sort ASC, id ASC` | [jobcenter/agent_completion.go:221](../../../apps/server/internal/service/jobcenter/agent_completion.go) | 专用逻辑 |

## 4. 逐表评审

按 [public.sql](../../../apps/server/manifest/sql/public.sql) 和 [shared.sql](../../../apps/server/manifest/sql/shared.sql) 统计，有 `sort` 列的表共 25 张。下面省略 `shared.` 前缀，平台表写明 `public.`。B 组的移除要等实施时按第 7 节的清单一起改，不能只删列。

原 C 组（需要评审定）有 8 张。2026-12-18 维护人定为按提案的建议处理：`admin_role` 保留，归入 A 组；`sys_dict_type`、`tenant_member_level`、`admin_notice`、`tenant_member_notice`、`monitor_alert_rule`、`config_item` 移除，归入 B 组。提案对 `tenant_member_group` 起初没给明确结论，后来建议保留，维护人同日定为保留，归入 A 组。C 组已清空。

### A. 保留人工顺序，11 张

| 表 | 谁读这个顺序 | 调整方式 |
| --- | --- | --- |
| `admin_menu` | 后台导航、角色权限的菜单树、订阅页模块 | 拖动，限同一租户、同一父级；保护平台受限菜单 |
| `admin_dept` | 组织树、角色数据范围的部门树；[身份源同步](../../../apps/server/internal/service/system/identity/identity_sync.go)会写入 `sort` | 拖动，只限本地部门；同级里有身份源管理的部门时不开放拖动 |
| `tenant_member_menu` | 会员端导航 | 拖动，限同一租户、同一父级 |
| `admin_post` | 岗位列表、用户编辑页的岗位选项 | 数字输入（列表分页） |
| `sys_dict_data` | 同一字典类型内的下拉选项、字典导入导出 | 数字输入（列表分页），不跨字典类型 |
| `public.tenant_package` | 套餐列表、租户编辑页的套餐选项 | 数字输入，只限平台管理 |
| `cms_category` | 文档分类、门户分类 | 数字输入（列表分页），不能借调整顺序改变上级 |
| `cms_article` | 后台和门户的文章、文档 | 数字输入（列表分页），保留发布时间和空值规则 |
| `sys_gallery_image` | 图库卡片；锁屏图片按这个顺序取前若干张 | 数字输入（卡片分页）。锁屏图片在用这个顺序，所以保留 |
| `admin_role` | 角色列表；用户列表的角色标签；用户编辑页和身份源页的角色选项 | 数字输入。角色少，标签和选项的先后看得到，保留的代价小。维护人定的 |
| `tenant_member_group` | 分组列表；会员列表筛选和会员通知页的分组选项都取自分组列表 | 数字输入。运营可以把 VIP 之类的分组排到前面；理由和角色一样。维护人定的 |

### B. 移除，10 张

前 4 张是提案一开始就建议移除的，后 6 张是 2026-12-18 维护人定的。

| 表 | 移除后的默认顺序 | 移除时要一起改的地方 |
| --- | --- | --- |
| `admin_user` | `id DESC` | 用户列表；索引 `idx_admin_user_sort` 和 `idx_admin_user_restore_renamed`，两者都按 `(tenant_id, sort, id)` 建，要改成按 `id` 建；listfilter 里的 `sort` 筛选；[用户导入](../../../apps/server/internal/service/system/user/user_import.go)、CSV 导出列、编辑表单、字段权限、账号选择器。移除后管理员不一定排在第一行 |
| `public.tenant` | `created_at DESC, id DESC` | 租户列表；Agent 中心的租户选项；创建和编辑；建租户请求；列表导出 |
| `public.tenant_provision` | 跟 `public.tenant` 一起移除 | [建租户请求](../../../apps/server/internal/service/tenant/tenant_provision.go)保存 `sort`，[后台任务](../../../apps/server/internal/service/tenant/tenant_provision_worker.go)再写给租户。它不代表执行优先级 |
| `sys_cron` | `id DESC` | 后端只有[定时任务列表](../../../apps/server/internal/service/monitor/cron/cron.go)按 `sort` 排；改种子数据和编辑表单。触发、抢占和执行逻辑不变 |
| `sys_dict_type` | `type ASC, id ASC`（按字典编码） | 字典类型列表、[字典导入导出](../../../apps/server/internal/service/system/dict/dict_transfer.go)；平台覆盖页取自类型列表 |
| `tenant_member_level` | `points_min ASC, id ASC`（按积分门槛） | 等级列表；会员列表的等级选项取自等级列表。等级本来就该按门槛排，单独的人工顺序可能和门槛对不上 |
| `admin_notice` | `id DESC` | 只有管理列表用 `sort`；收件箱按发布时间排，不受影响 |
| `tenant_member_notice` | `id DESC` | 后端只有管理列表按 `sort` 排 |
| `monitor_alert_rule` | 列表 `id DESC`；评估 `id ASC` | 规则列表、规则评估；索引 `idx_monitor_alert_rule_status`。每条规则单独评估、错误汇总后返回，没看到哪条依赖前一条的结果，所以评估顺序改了不影响是否告警 |
| `config_item` | 列表和导出 `key ASC, id ASC` | 配置项列表、导出文件的行序、同步时的处理先后。发布快照读出后放进 map，顺序本来就不进入发布内容 |

### D. 维持专用逻辑，4 张

| 表 | 原因 |
| --- | --- |
| `sys_config` | [配置定义](../../../apps/server/internal/service/system/config/settings.go)决定分组内的顺序 |
| `config_environment`、`config_cluster` | [配置中心目录](../../../apps/server/internal/service/configcenter/catalog.go)和同步按环境、集群的层级排列 |
| `job_dependency` | [任务依赖](../../../apps/server/internal/service/jobcenter/admin_job.go)按依赖项的顺序保存和读取，不接通用拖动 |

会员列表、订单、登录日志、操作日志、积分和资金流水等不为表头排序增加 `sort`。新业务如果要表达执行优先级，用含义明确的字段，例如 `priority`。本提案不批量改字段名。

## 5. 表头排序

### 5.1 交互

一次只能按一列排序。可排序的列显示方向图标，点击或用键盘操作，依次切换「升序 → 降序 → 回到默认顺序」。图标和读屏提示都说明当前方向，悬浮提示说明下一次点击的效果。使用 Ant Design Vue 表格的受控排序和语言包。韩语、越南语、印尼语缺少的三种表头提示由[应用语言适配](../../../apps/web-antd-vogo/src/locales/index.ts)补齐。

| 操作 | 排序与分页 | 勾选与查询条件 |
| --- | --- | --- |
| 点击表头、取消表头排序 | 回到第 1 页，每页条数不变 | 只用上次提交的条件，不提交输入框里的草稿；保留跨页勾选 |
| 翻页 | 沿用当前表头排序 | 保留跨页勾选，批量操作仍覆盖全部勾选项 |
| 搜索 | 沿用当前表头排序，回到第 1 页 | 提交筛选条件，清空勾选 |
| 重置 | 回到默认顺序，回到第 1 页 | 恢复默认筛选，清空勾选 |
| 刷新 | 保留页码、每页条数和表头排序 | 沿用已提交的条件，清空勾选 |
| 切换租户、父级等业务范围 | 回到第 1 页，按新范围的默认顺序 | 清空勾选和旧的导出信息，旧请求的响应不能写回 |
| 打开或退出[已删除数据](2026-09-06-deleted-data-lifecycle.md#平台统一的打开方式) | 原列表保持排序和页码，已删除数据独立分页 | 进入时清空勾选，保留原列表的草稿和导出条件，恢复成功才刷新原列表 |

例如一个可勾选的金额列表共 35 条，每页 10 条。在第 1 页勾选 A，第 3 页勾选 B，再按金额降序。列表回到第 1 页，显示 35 条里金额最高的 10 条，勾选数仍是 2。如果当前页只有 B，「导出本页已选」只导出 B。

### 5.2 公共层负责，页面只声明差异

| 位置 | 负责什么 |
| --- | --- |
| [ResizableTable](../../../apps/web-antd-vogo/src/components/resizable-table/resizable-table.vue) | 按列声明和列可见权限显示排序控件，向页面转发受控的排序变化。兼容现有的列宽拖动、表头省略和固定列，拖列宽不触发排序 |
| [useListQuery](../../../apps/web-antd-vogo/src/composables/use-list-query.ts) | 每个列表各自保存表头排序和已提交条件。一次表头变化只发一次请求，用现有的请求序号丢弃过期响应 |
| [listfilter 清单](../../../apps/server/internal/library/listfilter/catalog.json) | 资源的 `sortable` 单独登记可排序字段，前端读取同一份清单。后端使用 [WithSort 和 Order](../../../apps/server/internal/library/listfilter/sorting.go) 校验并生成顺序，未带筛选也要检查权限 |
| 后端列表查询 | 校验参数，按登记的列表达式拼 `ORDER BY`，末尾追加唯一键。原有的租户、部门、父级、状态、回收站和数据权限条件不变。列表和后台导出用同一个查询 |

选择框、操作列、预览列、多值标签和含义不明确的派生列默认不可排序。树形列表保留父子关系，首版不提供跨层级的表头排序。只有一次加载完整数据、明确在前端排序的小表才在前端比较，例如性能分析抽屉。

### 5.3 查询契约

- **参数**：例如 `page=1&pageSize=10&sortBy=createdAt&sortDirection=desc`。两项都不传就用默认顺序。只传一项、方向不是 `asc` 或 `desc`、列没有登记为可排序或当前用户看不到这一列时，拒绝请求，沿用项目现有的参数错误和权限错误处理。`sortBy` 用 listfilter 清单里的字段名，和数据库的 `sort` 字段无关。
- **拼接**：服务端按清单把字段名换成登记的列表达式，不把客户端传来的列名、方向或 SQL 片段直接拼进查询。脱敏列和派生列默认不可排序，免得通过顺序推出受限的值。
- **默认顺序**：
  - 已有人工顺序、发布顺序或匹配索引的列表保持原样，只补唯一键，见 3.1 的清单。
  - 租户表用 `id DESC`，直接走主键 `(tenant_id, id)`。
  - 平台表的 `id` 是字符串，不按时间递增，用 `created_at DESC, id DESC`。不写 `NULLS LAST`，这样能用上现有的 `created_at DESC` 索引。
  - 人工顺序统一用 `sort ASC, id ASC`。公告管理列表和告警规则列表已移除 `sort`，按 `id DESC`。
- **表头排序**：用户选的列排第一，唯一键跟它同方向，例如会员 `lower(username) ASC, id ASC`、`created_at DESC, id DESC`。方向一致时，一个 `(tenant_id, 列, id)` 索引正着扫、倒着扫都能用；方向不一致就得建两个索引。平台表的唯一键是 `id`，跨租户的列表用 `(tenant_id, id)`。唯一键只保证数据不变时翻页可重复，不能代替并发写入时的数据快照。
- **空值**：不写 `NULLS FIRST` 或 `NULLS LAST`，沿用 PostgreSQL 的默认：升序时空值在后，降序时空值在前，这样同一个索引两个方向都能用。例如按到期时间降序，到期时间为空的永久租户排在最前。
- **大表**：
  - 本方案在大表上只开放两种列：一是列表默认顺序用的时间列，只是把方向倒过来，走的还是同一个索引；二是会员用户名，走已有的唯一索引 `(tenant_id, lower(username))`。逐页结论见 5.5。
  - 所有表的 `created_at` 都不允许为空（维护人 2026-12-19 定），后台登录日志的 `login_time` 也不允许为空。仓库检查核对大表可排序列的定义与现有索引前缀。
  - 以后大表要再开放别的列，必须同时满足三个条件：有以 `(tenant_id, 列)` 开头的索引，部分条件和列表一致，例如 `WHERE deleted_at IS NULL`；写入时总有值；连库测试会发出这条排序查询，而且 [SQL 大数据量性能测试](2026-12-14-sql-performance-test.md)在 1000 万档不判红。
  - 不为开放新的表头排序列而给大表新建索引。不满足条件的列，在大表上不开放排序。原有查询在性能测试中超标时，可以按实测计划加索引或改写查询，但要先报维护人确认，写明收益和写入、存储代价，见 [8.2 节](#82-2026-12-19-超时场景优化与复核)和 8.3 节。
  - 翻页范围沿用 10,000 条的上限和 `pgmodel.CheckListPage`，加了表头排序后最深也只到前 10,000 条。
  - 不属于大表的表（如字典、角色、岗位、配置项、套餐、用户），按 5.5.1 的规则选出的列都可以排序，不要求索引。
- **请求失败**：表头状态、行数据、分页和导出信息始终对应同一次成功的请求。首次加载失败时显示加载失败。排序请求没完成前禁用导出；快速切换方向时，不显示上一次请求的结果。
- **宽表分页**。用户、操作日志、会员通知、任务、Agent 节点、运行环境、节点配置、订单、支付、退款、发票和合同使用 [OrderedPage](../../../apps/server/internal/library/pgmodel/list_total.go)。在一条 SQL 内按原查询范围选出本页 ID，再取详情并保持相同顺序。运行环境的节点统计在分页后完成，避免一对多连接影响页边界。
- **会员关键词排序**。按用户名排序且关键词只命中少量会员时，在同一事务中先查至多 1,001 个候选 ID。最多 1,000 个时叠加 ID 条件，同时保留原有权限、筛选和游标。超过时按完整条件查询。此阈值只决定查询方式。CSV 使用每批 100 条的游标查询，按页码浏览时才使用偏移量。默认排序和计数的优化见 8.3 节。

### 5.4 导出

[useListExport](../../../apps/web-antd-vogo/src/composables/use-list-export.ts) 将 `sortBy`、`sortDirection` 单独保存到 `order`。只点击表头不会启用「导出全部筛选结果」。预检和创建请求分别传入固定范围、用户筛选及排序。

| 导出项 | 范围与顺序 |
| --- | --- |
| 导出当前页 | 当前页的实际数据，顺序和表格显示一致 |
| 导出本页已选 | 当前页和跨页勾选的交集，顺序和表格显示一致，不按勾选的先后 |
| 导出全部筛选结果 | 固定业务范围、已提交的筛选和当前表头排序，不带页码 |
| 导出全部 | 固定业务范围和当前表头排序，去掉用户筛选，不扩大权限范围 |

预检、创建任务和实际执行用同一份查询条件和表头排序。同步核对[预检](../../../apps/server/internal/service/system/exporttask/preview.go)、[导出任务](../../../apps/server/internal/service/system/exporttask/export_task.go)、[列表导出](../../../apps/server/internal/service/system/exporttask/list_export.go)和[各资源字段定义](../../../apps/server/internal/service/system/exporttask/list_sources.go)。执行时重新校验权限，沿用 50,000 条上限和确认要求。没接入后台导出的页面，不增加全量导出入口。

会员导出使用与表头同向的 `(lower(username), id)` 游标，默认使用 `(created_at, id)`，累计导出行数与首批总数核对。其他分页导出核对后续页的总数和行数。发现不一致即停止。导出不提供数据库快照，数量未变时仍可能因值被修改而发生跨页移动。最近登录、最近执行等频繁变动的列不开放排序。

### 5.5 全部列表的可排序列

2026-12-18 维护人定为不分批，全部列表一次定清。下面逐页列出结论；实施时所有列表一起接入，验收按这里逐页核对。

#### 5.5.1 选列规则（维护人定的）

只开放本表自己的、下面三类列：

1. **创建时就确定、之后不再改的**：编码、编号、用户名、键名、创建时间、金额、数量。
2. **只在一次业务动作里写入一次的时间**：发布、支付、开票、退款、审核、采集的时间。
3. **管理员偶尔手工修改的设置值**：生效时间、失效时间、到期时间、套餐上限和价格、积分门槛、折扣。

以下都不开放：

- 系统自动、频繁改写的列：最近登录、最后在线、最近执行、下次触发、进度、重试次数、余额、积分、各种计数。这类列在导出期间会在页与页之间移动（5.4）。
- 连表带出的名称（部门名、套餐名、环境名、租户名、操作人）和统计列（成员数、租户数、接收人数）：要连表或子查询才能排，大表上用不上索引。
- 中文为主的名称、标题：数据库没有按语言设置排序规则（第 3 节），中文按字符编码先后排，不是按拼音，排出来看不出规律。
- 状态、类型、布尔、脱敏的值、长文本、JSON、多值标签：用筛选更合适。
- 人工顺序的 `sort` 列本身：默认顺序就是按它排的。
- 树形列表（菜单、部门、会员菜单）：保留父子关系，不做表头排序。

大表再收紧，只开放默认时间列和会员用户名（5.3）。一次加载完整数据的列表在前端排序，不走后端参数（5.2）。

#### 5.5.2 分页列表，58 个页面

56 个带表头的 `useListQuery` 页面，加上「配置中心 → 配置管理」和「系统管理 → 数据导出」两个不用 `useListQuery`、但由服务端分页的页面。「API 管理」的两个菜单共用一个页面文件，分成两行写，所以表里是 59 行。「改后的默认顺序」一列写「不变」的，代码不动；补唯一键和移除 `sort` 带来的变化都写明了。

| 页面 | 读的表（大表标★） | 改后的默认顺序 | 可排序列 | 说明 |
| --- | --- | --- | --- | --- |
| 组织架构 → 用户管理 | `admin_user` | `id DESC` | 用户名、生效时间、失效时间 | 失效时间带字段权限，看不到的人没有排序入口 |
| 组织架构 → 岗位管理 | `admin_post` | 不变 | 岗位编码 | 人工顺序，数字输入 |
| 组织架构 → 岗位管理（岗位成员） | `admin_user` | `id DESC` | 用户名 | |
| 组织架构 → 部门管理（员工） | `admin_employee` | 不变（`e.id`） | 不开放 | 显示的是姓名、来源、部门、账号等连表或中文列 |
| 系统管理 → 角色管理 | `admin_role` | 不变 | 角色编码、生效时间、失效时间 | 人工顺序，数字输入 |
| 系统管理 → 角色管理（角色成员） | `admin_user` | `id DESC` | 用户名 | |
| 系统管理 → 菜单管理 | `admin_menu` | 不变 | 不开放 | 树形，用拖动 |
| 系统管理 → 字典管理 | `sys_dict_type` | `type ASC, id ASC` | 字典编码 | |
| 系统管理 → 字典管理（字典数据） | `sys_dict_data` | 不变 | 键值 | 人工顺序，数字输入 |
| 系统管理 → 系统任务 | `sys_cron` | `id DESC` | 不开放 | 下次触发、最近执行会变；其余是名称、表达式、状态 |
| 系统管理 → 系统任务（执行日志） | `sys_cron_log`★ | 不变 | 时间 | 走 `(tenant_id, created_at)` |
| 系统管理 → 系统配置（变更记录） | `sys_config_change`★ | 不变 | 时间 | 走 `(tenant_id, created_at DESC, id DESC)` |
| 系统管理 → 文件管理 | `sys_attachment`★ | 不变 | 上传时间 | 文件名、大小没有索引 |
| 系统管理 → 导出任务 | `sys_export_task`★ | 不变 | 创建时间 | 大表只开放默认时间列，到期时间不开放 |
| 系统管理 → 业务队列 | `sys_attachment_delete_queue`★ 等几种队列 | 不变 | 不开放 | 几种队列合在一个页面，没有覆盖整个列表的时间索引 |
| 系统管理 → 我的套餐 | `public.tenant_order` | `created_at DESC, id DESC` | 订单号、金额、支付时间、创建时间 | 和「订阅订单」共用订单查询 |
| 系统管理 → 数据导出 | `public.tenant_backup_record` | 不变 | 创建时间、到期时间 | |
| 系统监控 → 操作日志 | `sys_log`★ | 不变 | 时间 | 耗时虽有索引，但大表只开放默认时间列，不开放 |
| 系统监控 → 登录日志 | `sys_login_log`★ | 不变 | 登录时间 | 走 `(tenant_id, login_time)` |
| 系统监控 → 告警规则 | `monitor_alert_rule` | `id DESC` | 不开放 | 静默截止会变；其余是名称、指标、渠道、状态 |
| 系统监控 → 告警事件 | `monitor_alert_incident`★、`monitor_alert_delivery`★ | 不变 | 不开放 | 不显示创建时间；最后出现时间会变 |
| 会员管理 → 会员列表 | `tenant_member`★ | 不变 | 用户名（不区分大小写） | 未删除会员按 `(tenant_id, lower(username), id)` 翻页。原唯一索引继续约束重名。积分、余额、最近登录会变 |
| 会员管理 → 会员分组 | `tenant_member_group` | 不变 | 分组编码 | 人工顺序，数字输入 |
| 会员管理 → 会员等级 | `tenant_member_level` | `points_min ASC, id ASC` | 等级编码、积分门槛、折扣 | |
| 会员管理 → 会员菜单 | `tenant_member_menu` | 不变 | 不开放 | 树形，用拖动 |
| 会员管理 → 会员通知 | `tenant_member_notice`；接收人 `tenant_member_notice_recipient`★ | 通知 `n.id DESC`；接收人 `r.created_at DESC, r.id DESC` | 通知：发布时间；接收人：不开放 | 接收人列表没有覆盖它的时间索引 |
| 会员管理 → 会员日志 | `tenant_member_login_log`★ | 不变 | 时间 | 走 `(tenant_id, created_at, id)` |
| 会员管理 → 积分流水 | `tenant_member_points_log`★ | 不变 | 时间 | 积分变动值没有索引 |
| 会员管理 → 资金流水 | `tenant_member_balance_log`★ | 不变 | 时间 | 金额没有索引 |
| 会员管理 → 签到记录 | `tenant_member_checkin`★ | 不变 | 签到日期 | 走 `(tenant_id, checkin_date DESC, id DESC)` |
| 内容管理 → 文章管理 | `cms_article`★ | 不变 | 不开放 | 人工顺序；发布时间没有单独的索引 |
| 内容管理 → 文档中心 | 分类 `cms_category`；文档 `cms_article`★ | 不变 | 分类：别名；文档：不开放 | |
| 通知中心 → 我的通知 | `admin_notice_recipient`★ | 不变 | 不开放 | 默认按「发布或创建时间」排，表头没有对应的单列 |
| 通知中心 → 发布通知 | `admin_notice` | `id DESC` | 不开放 | 只显示标题、类型、状态 |
| 通知中心 → 消息模板 → 通用模板 | `notification_message_template` | 不变 | 模板编码 | |
| 通知中心 → 消息模板 → 短信模板 | `sms_template` | 不变 | 模板编码 | |
| 通知中心 → 投递记录 → 通知投递 | `notification_delivery`★ | 不变 | 时间 | 走 `(tenant_id, created_at, id)` |
| 通知中心 → 投递记录 → 短信明细 | `sms_send_log`★ | 不变 | 时间 | 走 `(tenant_id, created_at DESC)` |
| 租户管理 → 租户列表 | `public.tenant` | `created_at DESC, id DESC` | 租户编号、到期时间 | |
| 租户管理 → 套餐管理 | `public.tenant_package` | `sort ASC, id ASC` | 套餐编码、用户上限、存储上限、月价 | 人工顺序，数字输入 |
| 租户管理 → 订阅订单 | 订单 `public.tenant_order`、支付 `public.tenant_payment`、退款 `public.tenant_refund`、发票 `public.tenant_invoice`、合同 `public.tenant_contract` | 都改为 `created_at DESC, id DESC` | 订单：订单号、金额、创建时间；支付：金额、支付时间；退款：金额、退款时间；发票：发票号、金额、开票时间；合同：审核时间；支付渠道：不开放 | 支付渠道只有几行配置 |
| 租户管理 → 备份恢复 | `public.tenant_backup_record` | `created_at DESC, id DESC` | 创建时间 | |
| 配置中心 → 配置管理 | 应用 `config_app`；配置项 `config_item` | 应用不变；配置项 `key ASC, id ASC` | 应用：应用编号；配置项：键 | |
| 配置中心 → 客户端实例 | `config_instance`★ | 不变 | 不开放 | 默认列「最后上报时间」一直在变 |
| 配置中心 → 发布管理 | `config_release` | 不变 | 不开放 | 默认已按发布先后排；其余是名称、状态和变更内容 |
| 任务中心 → 任务管理 | `job_definition` | `j.created_at DESC, j.id DESC` | 任务编码 | 下次触发会变 |
| 任务中心 → 执行记录 | `job_execution`★ | `e.created_at DESC, e.id DESC` | 不开放 | 不显示创建时间；开始时间可能为空 |
| 任务中心 → 告警规则（告警事件） | `job_alert_event`★ | 不变 | 不开放 | 不显示创建时间 |
| 任务中心 → Task Agent 配置 | `agent_configuration` | 末尾补 `id ASC` | 不开放 | 每个环境一行，数量少 |
| Agent中心 → 节点管理 | `agent_node` | `n.created_at DESC, n.id DESC` | Agent ID、主机名 | 版本、最后在线会变 |
| Agent中心 → 运行环境 | `agent_runtime_environment` | 末尾补 `id ASC` | 环境编码 | |
| Agent中心 → 节点配置 | 配置 `agent_configuration`；证书机构 `agent_certificate_authority` | 配置末尾补 `id ASC`；证书 `a.created_at DESC, a.id DESC` | 配置：不开放；证书：到期时间 | 配置每个环境一行 |
| Agent中心 → 性能诊断 | `agent_diagnostic_sample`★ | 不变 | 采集时间 | 走 `(tenant_id, collected_at DESC, id DESC)` |
| 流程中心 → 流程实例 | `flow_instance`★ | 不变 | 不开放 | 不显示创建时间；大表只开放默认时间列，流程编号不开放 |
| 流程中心 → 流程定义 | `flow_definition` | 不变 | 流程编码 | |
| API 管理 → 接口注册 | `open_api_registration` | 不变 | 接口编码、路径 | 整表一次加载，前端排序 |
| API 管理 → API Token | `open_api_token` | 不变 | 不开放 | 只显示令牌标识和角色 |
| 开发工具 → 代码生成 | `gen_codes`；数据库表清单 | 不变 | 表名、创建时间 | 只在开发环境可用 |
| 组织架构 → 身份源管理 | `admin_identity_source` | 不变 | 不开放 | 身份源卡片和配置表单；角色、用户列表只用来取选项 |

#### 5.5.3 一次加载完整数据的列表，8 个

这些页面一次拿回全部数据。开放的列在前端比较，不走后端参数。

| 页面或位置 | 读的数据 | 可排序列 | 说明 |
| --- | --- | --- | --- |
| 系统监控 → 在线用户 | Redis 里的在线会话 | 用户名、登录时间 | 会话数随在线人数增长 |
| Server中心 → 节点管理 | `public.server_node` | 不开放 | 节点只有几个 |
| 系统管理 → 存储配置（含迁移记录页） | `public.sys_storage_config`；迁移记录 `public.sys_storage_migration` | 不开放 | 只有几行 |
| 系统监控 → 日志外发 | `log_forward_target` | 不开放 | 只有几个外发目标 |
| 会员管理 → 登录配置、租户管理 → 登录应用 | `tenant_member_oauth_provider`、`public.platform_member_oauth_app` | 不开放 | 只有几种登录方式，两个菜单共用一个页面组件 |
| 任务中心 → 告警规则 | `job_alert_rule` | 不开放 | 规则少，用筛选 |
| 租户管理 → 租户列表（建租户请求） | `public.tenant_provision` | 不开放 | 只显示进行中的请求 |
| 租户管理 → 租户列表（已清除的租户） | `public.tenant` | 不开放 | 只有编号、名称、归档时间几列 |

#### 5.5.4 不做表头排序的其余页面，24 个

以下为当时的统计。代码生成的字段表已改用可视化字段卡片，历史记录已并入 5.5.2 中的「开发工具 → 代码生成」列表。

- **没有表头**（5 个）：组织架构 → 部门管理（树）、系统管理 → 图库管理（卡片）、流程中心 → 流程体检（列表）、流程中心 → 发起流程（卡片）、通知中心 → 渠道配置（卡片）。
- **编辑器和设计器**（5 个）：开发工具 → 代码生成中的字段配置表、可视化建表的字段表、流程设计器、身份源的字段映射、租户编辑页的套餐默认值。
- **统计和监控**（2 个）：系统监控 → 请求分析、服务监控。
- **详情、抽屉和弹窗里的子表**（12 个）：代码生成历史、流程实例详情的审批步骤、执行记录详情的尝试和分片、备份恢复的恢复记录和会员恢复记录、日志外发的积压和通知弹窗、配置管理的搜索结果和共享命名空间、加密的历史密钥、本地密钥和探测结果。这些子表的数据都属于一条记录或一次操作，行数有限。

合计 91 个文件：5.5.2 的 58 个、5.5.3 的 9 个（存储配置和迁移记录合成一行）、5.5.4 的 24 个。它们覆盖 `views` 下全部带表格或分页查询的页面和组件：56 个带表头的分页页面、5 个没有表头的分页页面、30 个其他表格。

## 6. 调整人工顺序

**只对第 4 节 A 组的表开放。** 两种方式按表区分：

| 方式 | 适用的表 | 原因 |
| --- | --- | --- |
| 拖动 | `admin_menu`、`admin_dept`（本地部门）、`tenant_member_menu` | 整组能一次加载，同一组只有几十行 |
| 数字输入 | `admin_post`、`admin_role`、`sys_dict_data`、`public.tenant_package`、`cms_category`、`cms_article`、`sys_gallery_image`、`tenant_member_group` | 列表分页，一次拿不到完整的组，拖动只能看到局部 |

### 6.1 拖动

1. **何时可以拖。** 列表按默认顺序显示、没有筛选、加载了整组数据、当前用户有 `sort` 字段编辑权时，才显示拖动手柄和键盘可用的「上移」「下移」。有表头排序或筛选时隐藏手柄，不按局部结果改整组的顺序。
2. **提交什么。** 沿用菜单拖动的接口形式：前端提交整组 ID 的目标顺序 `ids`，再加上读取时的顺序 `originalIds`。
3. **后端怎么核对。** 在事务中调用 [pgmodel.Reorder](../../../apps/server/internal/library/pgmodel/manual_order.go)。先取得租户内该树的共享锁及父级的独占锁，再按 `sort ASC, id ASC` 锁定同级行。增删、调整上级、恢复和同步等结构变更使用树的独占锁。一次提交 1 至 1,000 个同级 ID，逐项核对如下。
   - 当前用户有字段编辑权；
   - 整组 ID 集合和 `ids` 完全一致，没有重复；
   - 锁内按 `sort ASC, id ASC` 读出的当前顺序和 `originalIds` 一致；
   - 组里没有受保护的条目或身份源管理的条目。

   任何一项不符就拒绝整次写入，提示刷新。比对 `originalIds` 是新增的一步：两个管理员同时拖同一组时，两次提交会排队执行，后执行的那次读到的顺序已经和它的 `originalIds` 对不上，因此被拒绝，不会覆盖前一次。这一步不需要新增版本字段。
4. **怎么写。** 按 `ids` 重新编号 1、2、3……，只更新值变了的行，同时写 `updated_by`。整次要么全部成功，要么全部回滚。客户端在成功后重新读取服务端顺序，提交前不移动本地行，失败保留原顺序。
5. **范围。** 只在同一组内移动：菜单和会员菜单限同一租户、同一父级，部门限同一上级。部门要求全量部门数据权限，身份源托管的部门所在组不能调整。调整部门上级、换字典类型、移动分类等，仍然走各自原有的业务操作。不能跨租户、跨父级调整，也不能借助看不到的记录间接改变顺序。

### 6.2 数字输入

- 表单保留「排序」数字框，放在「更多设置」里（[前端规范](../development/frontend.md)已经规定低频选项放在那里），提示「数值越小越靠前」。
- 新增时没填，后端按组内最大 `sort` 值加 1 写入，新记录排在组末尾。为了区分「没填」和「填了 0」，新增接口的 `sort` 改为可以不传；编辑时没改就保持原值。`pgmodel.ManualOrder` 校验非负整数，默认上限 2,147,483,647，图库沿用 9,999。追加超出上限时提示先调整现有顺序。
- 并发新增可能得到相同的 `sort` 值，这时按 `id` 定先后，不报错，也不加锁。

## 7. 开发规范与生成器

- **[前端规范](../development/frontend.md)和列表一致性测试**：改成按用途判断。用拖动的表提供手柄和上移、下移按钮；用数字输入的表显示 `sort` 列，复用统一的列定义和输入组件；其余表不出现 `sort` 列、输入框和筛选项。列表末尾 `status, sort, 审计列` 的相对顺序不变。表头排序的重置和刷新规则补进 `useListQuery` 那一条。
- **[后端规范](../development/backend.md)**：「排序稳定」一条的示例 `Order("sort ASC, id ASC")` 改成指向默认顺序规则：租户表 `id DESC`，平台表 `created_at DESC, id DESC`，末尾必须有唯一键。
- **[数据库规范](../development/database.md)**：字段表的 `sort` 改为「需要人工顺序时加」，并补充大表开放表头排序的三个条件。按真实的筛选、数据范围和执行计划决定索引，不为每个可点的表头机械地建索引。
- **listfilter 清单**：资源级 `sortable` 与筛选字段分开登记。仓库检查确认大表资源上标记为可排序的列都有对应索引，而且不允许为空。
- **生成器**：[可视化建表](../../../apps/web-antd-vogo/src/views/dev/gen/modules/create-table-designer.vue)的初始字段不含 `sort`，有人工顺序需求时在建表前显式添加。配置已有表时只能选用表中已存在的 `sort` 列。[生成器](../../../apps/server/internal/service/devtool/generator/generator.go)的 `isSort` 只决定默认顺序（默认勾选的是 `id`），要和表头排序、数据库的 `sort` 列分开。[服务模板](../../../apps/server/internal/service/devtool/tpl/go/service.tpl)和[列表模板](../../../apps/server/internal/service/devtool/tpl/frontend/index.vue.tpl)统一接入公共能力。
- [菜单登记](../../../apps/server/internal/service/devtool/gen_menu.go)也走菜单树的事务锁。生成配置只指定上级、图标和名称。新页面或变更上级时追加到目标组末尾，再次生成不会重置同组页面和已有按钮的人工顺序。
- **真正移除字段时**一并更新：初始化 SQL 里的列和带 `sort` 的索引、种子和测试数据、查询和写入、导入导出（含 `list_sources` 的列）、选择器、回收站、接口和 OpenAPI、共享类型、listfilter 清单、字段权限清单、页面和表单、注释、各语言资源、测试。只维护当前契约；`dao/do/entity` 用 `gf gen dao` 生成；不写旧库升级脚本，不清理开发库。

## 8. 实施顺序与验收条件

| 阶段 | 范围 | 验收条件 |
| --- | --- | --- |
| 一、默认顺序与唯一键 | 按 3.1 的清单给 19 个列表补唯一键：租户、Agent 中心的租户选项、套餐、会员通知、订单、支付、退款、发票、合同、续费记录、备份记录、执行记录、任务、Agent 节点、证书机构、运行环境、节点配置、Task Agent 配置、会员通知接收人；9 张平台表的 `created_at` 改为不允许为空；人工顺序的唯一键统一为 `id ASC`；把默认顺序规则写进规范 | 清单里的每个列表，在排序列取值相同的行跨多页时，数据不变的情况下反复翻页不丢不重（连库测试）。菜单、发布、文章、告警评估的顺序不变 |
| 二、表头排序（全部列表） | 公共表格、`useListQuery`、listfilter 的可排序标记（未登记的资源先登记）、后端校验、导出；按 5.5 逐页接入，5.5.3 的列表在前端排序 | 三态切换、分页、草稿、刷新、重置、跨页勾选、快速点击和失败恢复都符合 5.1。金额按数值比较。四种导出的顺序正确，导出期间总数变化仍会报错。未登记的列、看不到的列和非法方向被拒绝；看不到的列没有排序入口。大表可排序列的仓库检查生效。逐页核对 5.5 的可排序列：开放的都能排，没开放的都没有排序入口 |
| 三、人工顺序与字段取舍 | 按评审结论：拖动的 3 张表加 `originalIds` 校验；数字输入的表新增时不填就排到末尾；移除已定的字段 | 覆盖这些情况：空组；移到首位、末位；两人同时拖动，后执行的被拒绝；拖动时有新增，集合对不上被拒绝；并发新增得到相同值时按 `id` 定先后；跨组被拒绝；只读权限；受保护条目；失败回滚。移除字段后，导入、导出、选择器、建租户等相关流程正常 |

开发时先写复现测试或行为测试。后端用按当前初始化 SQL 新建的一次性测试库，覆盖真实分页、权限、租户范围、并发写入和导出；大表的排序查询用 SQL 大数据量性能测试检查。前端覆盖公共组件、列表联动、生成的页面、类型检查和多语言检查。

**实际验证**

- 从连库测试实际发出的 SQL 提取 19 个默认顺序，在 PostgreSQL 中分别对 37 行除唯一键外排序值相同的样本往返查询 4 页，两轮均逐条出现一次。该项检查针对排序表达式。
- 接口巡检覆盖 44 个接口，132 个升降序请求成功。会员按用户名正反向导出 201 行，验证跨页顺序。同级并发重排验证同一原顺序只允许一次有效变更。生成器回归覆盖再次生成时保留原菜单和按钮顺序。
- 会员和操作日志各 5 万行检查首屏和前 10,000 条边界的双向执行计划，均使用已有索引。
- 千万档共装载 108,970,451 行。针对上面的 12 个列表，复测 76 种 SQL 共 168 个场景，75 个绿色、93 个黄色，无红色和执行错误。黄色包含耗时、访问页数或估算行数偏差提示。装载后仅调整生成器的菜单选项、约束和示例数据，所测列表的结构和索引一致。
- SQL 回放逐条替换关键词，可能为条件分支生成实际不会执行的组合。投递记录的常见词命中超过 10,000 条，实际走封顶分支，双向取首屏均低于 2 毫秒。会员稀疏词实际命中 464 条，直接回放大结果集查询耗时 6.4 秒，按真实分支先取候选 ID 耗时 14 毫秒，升序和降序分别耗时 177 和 6 毫秒。结果仅代表本次测试环境。初次较大范围的回放还包含其他业务查询和依赖恢复临时表的语句，未对全站性能作通过判定。
- 前端类型检查、241 个文件的 1,090 个测试通过。自动化验证不替代逐页人工验收。

### 8.1 2026-12-19 宽表分页复测

上一次的 93 个黄色只保留了汇总，无法逐条还原。本次在 PostgreSQL 18.7 的独立测试库装入 108,970,451 行，从连库测试和接口巡检中提取 5.3 节涉及的 12 个宽表分页列表的实际查询。按 SQL 形状合并得到 79 种，每轮 178 个场景，包含 79 个基础场景、79 个深页场景（`OFFSET 9980`）和 20 个关键词变体。不同筛选、方向和页码分开计数，同一列表会出现多次。

每轮使用 [SQL 性能工具原有判定](../../../apps/server/hack/tools/sqlperf/check.go)，每条执行三次，取后两次执行耗时的平均值。前台超过 50 毫秒、后台超过 1 秒提示耗时。访问超过 1 万页只在前台耗时超标时追加提示，包含缓存命中和重复访问。计划节点预计和实际行数相差超过 100 倍且较大者至少 1,000 行，也会标黄。

| 轮次 | 绿色 | 仅估算偏差 | 耗时超标（含其他提示） | 其中同时提示访问页数 | 红色、执行错误 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | 76 | 67 | 35 | 12 | 0 |
| 2 | 80 | 67 | 31 | 9 | 0 |
| 3 | 76 | 65 | 37 | 14 | 0 |

- **65 个场景只提示估算偏差**。其中 60 个偏差发生在 `LIMIT` 的直接下级，结果已经取满本页。规划器估计的是完整输出，上层取够后可以提前停止。其余 5 个涉及用户筛选的哈希连接和运行环境排序。先观察真实负载，保留原检测规则。
- **31 个场景三轮均超过 50 毫秒**。其中 26 个是深页，集中在订单、发票、退款、支付和用户等列表。另外 5 个是用户生效时间和失效时间倒序首屏，以及会员通知关键词搜索的三个变体。会员通知在本次样本里没有命中，扫描过滤 10 万行，需用真实关键词分布复核。还有 7 个场景偶尔超过 50 毫秒，75 个场景始终为绿色。

**两个索引对照实验**。在同一测试库和租户范围内对相同 SQL 各测五次，取数据库执行耗时中位数。用户失效时间倒序首屏使用现有索引时，计划中部门主键查找执行了 95,000 次。在大租户用户分区试建 `(tenant_id, valid_until, id) WHERE deleted_at IS NULL` 后，耗时从 260.498 降至 0.073 毫秒，访问页数中位数从 372,208 降到 124。支付金额升序深页试建 `(amount_cents, id)` 后，从 128.548 降至 0.886 毫秒，访问页数中位数从 4,024 降到 155。两组查询前后的 10 条 ID 和顺序均一致，试验索引已随事务回滚。数据来自合成样本，未计写入和存储成本。后续优先评估用户有效期索引，再按真实深页使用频率选择支付等业务索引。

### 8.2 2026-12-19 超时场景优化与复核

以 8.1 识别的 31 个持续超标和 7 个偶发超标场景为固定清单。另建 PostgreSQL 18.7 测试库，装入 108,970,451 行合成数据，在同一份数据上先后各跑三轮。优化前三轮分别有 35、29、29 项耗时超标。优化后每轮 178 项均符合 8.1 的耗时标准，没有红色、执行错误或跳过。表中先取每个场景三轮的中位数，再对组内场景取中位数。最高值按各轮后两次执行的平均耗时统计。

| 上轮分组 | 场景数 | 本轮优化前中位数（毫秒） | 优化后中位数（毫秒） | 优化后最高值（毫秒） |
| --- | ---: | ---: | ---: | ---: |
| 持续超标 | 31 | 96.34 | 0.79 | 15.26 |
| 偶尔超标 | 7 | 33.66 | 0.77 | 4.65 |

**查询与索引**

- [平台业务表](../../../apps/server/manifest/sql/public.sql)按实际排序组合增加金额、发票号、付款、退款、开票及合同审核时间索引，以 ID 确保同值顺序稳定。订单同时覆盖全平台与指定租户列表。
- [租户业务表](../../../apps/server/manifest/sql/shared.sql)补足用户有效期、用户名、Agent 节点标识、主机名和创建时间排序。[用户查询](../../../apps/server/internal/service/system/user/user_list.go)显式过滤已删除的用户，部门有效性放在左连接条件中。按部门名称筛选仍走关联，未使用部门字段的计数与选取分页 ID 可以省去部门查找。全量回放中发现的手机号、用户名配合创建时间筛选和运行环境编码排序也一并覆盖。用户名、环境编码的唯一性约束保持原样。
- 会员通知标题与参数使用联合 GIN 索引。[参数搜索](../../../apps/server/internal/library/i18n/search.go)先缩小候选范围，再逐值匹配，避免命中参数名。存在翻译匹配或 JSON 转义时跳过可能漏掉结果的文本预筛。原样本的 4 个通知场景都没有命中，另在 10 万条包含嵌套参数的通知中验证了有命中的查询。稀疏词首屏从 112.72 降到 0.05 毫秒，常见词深页从 44.77 降到 25.80 毫秒。
- [操作日志](../../../apps/server/internal/service/system/auditlog/oper_log.go)曾按租户、模块、历史用户名、时间和 ID 建索引。仅在具有全部数据范围、标题和用户名可见、只按模块与用户名筛选时，枚举该模块的历史用户名并归并有序结果。最多处理 128 个不同用户名且最多归并 4 个匹配项，额外探测一个用户名识别越界。超出范围时整页按原条件查询，避免截断候选。外层仍复核租户、权限和原筛选条件。日志深页中位数从 64.16 降到 11.06 毫秒，访问页次从 27,115 降到 10,287。**2026-12-19 维护人决定撤掉**：这条索引加在写入最频繁的日志表上，只服务按模块和用户名筛选这一种查询，样本里占 850.86 MiB，写入代价没有测。索引和归并查询已删除，操作日志回到按 ID 先取本页再取整行的普通分页。
- [运行环境](../../../apps/server/internal/service/agentmanager/admin_environment.go)先确定本页环境，再沿节点的租户、环境与状态索引逐个统计总数和在线数。默认首页无需将 9,382 条节点记录与环境信息一起排序，访问页次从 9,753 降到 508，耗时中位数从 18.13 降到 2.34 毫秒。

**验证和代价**

- 另用固定入参比对全部 178 个场景，含 53 个空结果。共返回 1,446 条记录，优化前后分页 ID 和顺序一致。单条 SQL 的结果不代表整页或并发请求耗时。
- 按工具规则，三轮全部场景最高值为 25.81 毫秒。单列的首次执行中，操作日志深页第一轮为 66.19 毫秒，其余均在 50 毫秒内。用固定入参交替复测日志深页和运行环境默认首页各 30 次，最慢分别为 19.54、3.40 毫秒。仍需关注首次请求和并发负载下的波动。
- 每轮 105 项绿色、73 项仅提示行数估算偏差。其中 63 项在分页取满后提前停止，4 项为日志枚举不同用户名时每次只取一个。其余 6 项涉及用户筛选，应结合真实数据分布观察。保留性能工具原有阈值和判定规则。
- 共新增 14 个索引，调整 7 个现有索引。按实际分区合计，样本索引净增 924.45 MiB，其中操作日志占 850.86 MiB。操作日志那一个撤掉后，本节新增的索引剩 13 个，样本里约净增 73.59 MiB（未重新测量）。新增索引会增加写入和维护成本，本次只测了列表读取性能及索引大小。

### 8.3 2026-12-19 会员关键词查询

复用 PostgreSQL 18.7 千万档常驻性能库，大租户含 500 万条合成会员记录。按 8.1 节的前台标准回放[会员列表](../../../apps/server/internal/service/member/member_list.go)实际生成的 SQL。每轮执行三次，取后两次的平均耗时。表中单位为毫秒，首次执行单列，未清空数据库或系统缓存。

| 场景 | 优化前三轮中位数 | 优化后三轮中位数 | 优化后三轮最高值 | 第一轮首次执行 |
| --- | ---: | ---: | ---: | ---: |
| 一般词计数，最多读 10,001 条 | 2,423.05 | 27.36 | 36.62 | 115.88 |
| 一般词按创建时间倒序，跳过 9,980 条取 10 条 | 1,163.95 | 33.59 | 43.65 | 101.02 |
| 稀疏词按创建时间倒序取首页 | 232.90 | 1.79 | 1.91 | 2.23 |
| 一般词按用户名取 100 条 | 169.06 | 40.04 | 46.15 | 70.92 |
| 高频词按用户名取 100 条 | 98.67 | 0.65 | 0.80 | 1.04 |

**查询方式**

- [关键词处理](../../../apps/server/internal/service/member/member_keyword.go)先检查字段权限。会员号、用户名、昵称、姓名、手机号和邮箱都可见，搜索词至少三个字符且不含分隔符 `chr(31)` 时，带计数的查询从当前权限和筛选范围内取最近至多 256 条做抽样。命中不足 32 条时用六列拼接的 GIN 索引。分隔符防止关键词跨字段命中。高频词逐列匹配，避免先生成数百万条候选。抽样本身三轮耗时中位数为 0.39 毫秒，不改变结果和总数。
- 字段权限受限、短词、含分隔符及 CSV 逐批读取均只对可见列逐列匹配，保留大小写不敏感和通配符转义规则。CSV 逐批读取不重复抽样。
- 默认时间倒序先从过滤范围内最新非空创建时间所在的 UTC 周及前三周获取当前页 ID。2026-12-19 起所有表的创建时间都不允许为空，原先为空时间留的分支已删除，索引里的周表达式同步去掉了 `COALESCE`，本节数据未按新表达式重测。只有这段有序结果按指定偏移取满一页时才使用。否则在同一条 SQL 中从完整范围取整页。计数独立覆盖全部时间，保留封顶和精确计数。按用户名排序走未删除会员的部分索引。

**验证与代价**

- 在同一只读快照里，新旧五组查询的计数、全部返回字段和顺序逐项一致。[连库回归](../../../apps/server/internal/service/member/member_list_queries_pg_test.go)覆盖历史周边界、末页、跨字段、数据范围、封顶、精确计数和 CSV 导出。
- 五项每轮计时均在 50 毫秒内。四项仍有行数估算偏差，相关节点在取到 1 条或 100 条时提前停止。另做 30 轮交替执行，前两项各有一次首次执行超过 50 毫秒，其余 148 次均在 50 毫秒内。以上是单条 SQL 结果，整页还包含抽样、计数、取数和其他请求开销。
- [初始化 SQL](../../../apps/server/manifest/sql/shared.sql)新增 `idx_tenant_member_keyword_week` 和 `idx_tenant_member_username_active`，13 个分区合计增加 662.34 MiB。独立小库临时表四轮对照中，每批插入 5,000 条的中位数从 148.13 增至 293.44 毫秒，更新 1,000 个昵称从 45.11 增至 77.98 毫秒。临时表不含正式表的全部写入成本，上线前仍需按实际写入负载评估。

## 9. 弱点和依赖

- **雪花 ID 的先后**：不同节点在同一毫秒生成的 `id`，先后不一定等于提交先后。列表只要求顺序确定，影响可以忽略。
- **平台表的空值**。本次在 [public.sql](../../../apps/server/manifest/sql/public.sql) 中收紧了 9 张表的 `created_at` 定义。以后按时间倒序新增平台表时，也应显式设为非空。
- **功能缩小**：系统频繁改写的列不开放表头排序，所以「先看最近登录的用户」这类需求做不到。中文名称、标题不开放，所以「按租户名称排」也做不到；要做得先按语言定排序规则。大表只开放默认时间列和会员用户名，「按操作耗时找最慢的请求」「按金额找大额流水」都做不到。
- **数字输入的局限**：用数字输入的 8 张表只能填数字。组里记录多了不好调，同值时按 `id` 定先后。
- **页面判断靠代码扫描**：5.5 的页面清单是按 `views` 下带表格或分页查询的文件扫出来的，再逐个对到后端查询。用别的写法渲染的表格（例如自己拼的 `div` 列表）可能没扫到。
- **语言包依赖**。切换语言的测试覆盖当前 16 种语言的三种表头提示。新增语言需要检查组件库是否提供完整提示。

## 10. 设计参考

- [Ant Design Vue 表格](https://www.antdv.com/components/table-cn/)：支持本地比较函数，也支持服务端排序，公共组件可以复用它的受控排序状态。
- [MUI Data Grid 分页](https://mui.com/x/react-data-grid/pagination/)：服务端分页时前端只有一页数据，要对整个结果集排序，就得在服务端排。
- [PostgreSQL SELECT](https://www.postgresql.org/docs/current/sql-select.html)：用 `LIMIT`、`OFFSET` 分页时，`ORDER BY` 必须能给出唯一的顺序。
- [PostgreSQL 索引与 ORDER BY](https://www.postgresql.org/docs/current/indexes-ordering.html)：索引能满足哪几种方向和空值顺序的组合。
- [Shopify 产品系列排序](https://help.shopify.com/zh-CN/manual/products/collections/collection-layout/)：同时提供按字段排序、手动拖动和移到指定位置的实例。本文的字段清单、编号方式和范围限制是 Vogo 自己的设计建议。

## 附录：127 张表的去向

按 [public.sql](../../../apps/server/manifest/sql/public.sql)（23 张）和 [shared.sql](../../../apps/server/manifest/sql/shared.sql)（104 张）逐张核对。每张表要么出现在 5.5 的列表里，要么归入下面没有自己列表页的一类。括号里是 SQL 大数据量性能测试的分类，★ 是大表。

### 在 5.5 的列表里显示，70 张

`admin_employee`、`admin_identity_source`、`admin_menu`、`admin_notice`、`admin_notice_recipient`★、`admin_post`、`admin_role`、`admin_user`、`agent_certificate_authority`、`agent_configuration`、`agent_diagnostic_sample`★、`agent_node`、`agent_runtime_environment`、`cms_article`★、`cms_category`、`config_app`、`config_instance`★、`config_item`、`config_release`、`flow_definition`、`flow_instance`★、`gen_codes`、`job_alert_event`★、`job_alert_rule`、`job_definition`、`job_execution`★、`log_forward_target`、`monitor_alert_delivery`★、`monitor_alert_incident`★、`monitor_alert_rule`、`notification_delivery`★、`notification_message_template`、`open_api_registration`、`open_api_token`、`public.platform_member_oauth_app`、`public.server_node`、`sms_send_log`★、`sms_template`、`sys_attachment`★、`sys_attachment_delete_queue`★、`sys_config_change`★、`sys_cron`、`sys_cron_log`★、`sys_dict_data`、`sys_dict_type`、`sys_export_task`★、`sys_log`★、`sys_login_log`★、`public.sys_storage_config`、`public.sys_storage_migration`、`public.tenant`、`public.tenant_backup_record`、`public.tenant_contract`、`public.tenant_invoice`、`tenant_member`★、`tenant_member_balance_log`★、`tenant_member_checkin`★、`tenant_member_group`、`tenant_member_level`、`tenant_member_login_log`★、`tenant_member_menu`、`tenant_member_notice`、`tenant_member_notice_recipient`★、`tenant_member_oauth_provider`、`tenant_member_points_log`★、`public.tenant_order`、`public.tenant_package`、`public.tenant_payment`、`public.tenant_provision`、`public.tenant_refund`

### 没有自己的列表页，57 张

这些表不做表头排序，也不受本方案影响；其中有 `sort` 的已在第 4 节处理。

| 类别 | 表 | 在哪里用 |
| --- | --- | --- |
| 树、卡片和表单，7 张 | `admin_dept`、`sys_gallery_image`★、`notification_channel`、`sys_config`、`config_environment`、`config_cluster`、`config_namespace` | 部门树（拖动）、图库卡片、渠道配置卡片、系统配置表单、配置管理页左侧的环境、集群和命名空间目录 |
| 详情和弹窗里的子表，9 张 | `flow_task`★、`flow_event`★、`job_execution_attempt`★、`job_execution_shard`★、`job_log_chunk`★、`public.tenant_restore`、`public.tenant_member_restore`、`public.tenant_renewal_record`、`config_namespace_link` | 流程实例详情、执行记录详情（尝试、分片、日志）、备份恢复记录、租户续费记录抽屉、共享命名空间弹窗 |
| 关联和映射，12 张 | `admin_role_menu`、`admin_role_dept`、`admin_user_role`、`admin_user_data_scope`、`admin_employee_department`、`tenant_member_group_menu`、`flow_definition_role`、`public.platform_member_oauth_app_tenant`、`admin_external_identity`、`admin_identity_mapping`、`admin_identity_org_unit`、`admin_identity_role_grant` | 只在编辑表单、权限计算和身份源同步里读写 |
| 认证、会话和接入过程，15 张 | `auth_session_version`★、`admin_identity_ticket`★、`tenant_member_identity`★、`tenant_member_phone_identity`★、`tenant_member_identity_event`★、`tenant_member_oauth_flow`★、`tenant_member_oauth_revoke_task`★、`tenant_member_qr_session`★、`tenant_member_sms_challenge`★、`tenant_member_operation_grant`★、`public.platform_member_oauth_grant`★、`agent_enrollment_ticket`、`agent_node_certificate`、`public.agent_identity_locator`、`public.open_api_access_locator` | 登录、授权、扫码、短信验证、Agent 接入和开放接口鉴权过程中的状态 |
| 后台内部数据，14 张 | `admin_identity_sync_run`★、`admin_identity_sync_item`★、`sys_attachment_chunk_part`★、`sys_attachment_chunk_upload`★、`diagnostic_capture`★、`diagnostic_capture_chunk`★、`monitor_request_bucket`★、`public.monitor_host_sample`★、`log_forward_cursor`、`public.platform_maintenance`、`public.tenant_maintenance`、`flow_version`、`flow_delegation`、`job_dependency` | 身份源同步记录、分片上传、性能诊断抓取、请求分析和服务监控的统计采样、日志外发进度、维护状态、流程版本和委托设置、任务编辑表单里的依赖 |
