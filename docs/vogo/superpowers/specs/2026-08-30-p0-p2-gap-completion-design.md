# Vogo 对标 XYGo P0-P2 功能补齐设计

> 日期：2026-08-30
> 状态：已实现并验证，作为 P0-P2 交付与回归基线
> 范围：此前差距清单中的 P0、P1、P2；明确排除 P3 插件安装、在线更新和迁移工具

## 1. 目标与边界

本期不是照搬 XYGo 页面，而是在 Vogo 已有的租户、权限、会员、CMS、任务中心、通知、附件和监控基础上补齐可实际运行的闭环能力。

本期交付：

1. P0：统一可观测大盘、独立请求遥测、系统告警闭环、正确的宿主机监控和历史趋势。
2. P1：会员分组、会员菜单、签到、资金流水、会员通知和完整会员中心。
3. P1：字段权限由两个硬编码选项升级为可发现、可配置、后端强制执行的矩阵。
4. P2：短信模板、变量、发送和发送日志。
5. P2：导出任务。
6. P2：统一业务队列运维视图和安全的重试/取消操作。
7. P2：基于 CMS 的 Markdown 文档中心、预览、发布和公开搜索。

明确不做：

- P3 插件市场、插件安装、在线升级、数据库版本迁移工具。
- 复制 XYGo 的静态演示数字、重复告警风暴和仅前端可见的假功能。
- 新建第二套租户、账号、通知、任务调度或 CMS 基础设施。
- 将未聚合的所有请求正文/响应正文写入遥测表；请求审计仍由 `sys_log` 负责。
- 在初始化 SQL 中加入 `DROP SCHEMA`、`DROP TABLE` 或 `TRUNCATE`。

## 2. 当前实现证据与增量定位

当前仓库已有：

- Dashboard：租户内用户、在线数、今日登录/操作和趋势。
- 服务监控：Go 进程 CPU/内存、当前文件系统、Linux 网络、数据库连接池、Redis 和基于 `sys_log` 的慢请求。
- 任务告警：任务失败/超时的 Email、Webhook、去重、冷却和重试。
- 会员：会员、等级、积分调整/流水、登录日志、注册登录和资料读取。
- CMS：分类、文章、页面、区块以及公开官网内容。
- 通知：后台用户收件箱和 SSE 实时通知。
- 字段权限：`admin_role.field_permissions` 已存在，但前端只提供邮箱、手机号两个硬编码选项，后端覆盖面有限。
- 可运维队列：任务执行、任务告警投递、附件删除队列已经持久化，但缺少统一入口；导出仍为同步下载。

因此本期采用“扩展现有模块”而非并行重建：

- 文档中心复用 `cms_category` / `cms_article` 的租户隔离和发布状态，`type='doc'` 表示文档。
- 业务队列页通过适配器汇总既有队列表，不创建不能承载真实业务的空壳通用队列。
- 字段权限继续以 `admin_role.field_permissions` 为唯一存储源，新增目录、矩阵编码和强制执行，不增加重复关系表。
- 系统告警复用现有安全出站 HTTP、邮件能力和后台通知收件箱，但使用独立规则/事件表，不把系统告警伪装成任务告警。

## 3. 总体架构

所有后台新接口遵守：

```text
api/admin/<module> -> controller/admin/<module> -> service/<module> -> dao
```

所有前台会员/文档接口遵守：

```text
api/api/<module>/v1 -> controller/api/<module> -> service/<module> -> dao
```

通用约束：

- 新业务表位于 `shared` schema，包含 `tenant_id` 并启用/强制 RLS。
- 主键继续使用项目 Snowflake ID；写入使用 `do`，事务内只使用传入 `tx`。
- 初始化 SQL 先更新，再对本地数据库应用同一结构，最后用 `gf gen dao` 生成 `dao/do/entity`；生成文件不手改。
- 后台接口继续经过租户解析、后台认证、强制改密、权限校验和操作日志。
- 会员接口继续使用独立 Member Token，不能访问后台接口。
- 平台租户和普通租户默认都只看当前租户数据；本期不增加普通接口的跨租户聚合旁路。

## 4. P0 可观测与告警

### 4.1 请求遥测模型

新增 `monitor_request_bucket`，按一分钟、租户、HTTP 方法、标准化路由和状态类别聚合：

| 字段 | 说明 |
| --- | --- |
| `tenant_id` | 当前可信租户 |
| `bucket_at` | UTC 分钟桶起点 |
| `method` / `route` | HTTP 方法和路由模板；不能使用带资源 ID 的原始 URL 造成高基数 |
| `status_class` | `2xx` / `3xx` / `4xx` / `5xx` |
| `request_count` / `error_count` / `slow_count` | 请求、错误和慢请求数 |
| `duration_sum_ms` / `duration_max_ms` | 平均值和最大值所需聚合值 |
| `duration_buckets` | 固定桶直方图 JSON，用于近似 P50/P95/P99 |
| `created_at` / `updated_at` | 公共时间字段 |

固定耗时桶：`10, 25, 50, 100, 250, 500, 1000, 2500, 5000, +Inf` 毫秒。遥测中间件只收集方法、路由、状态、耗时，不收集请求体、响应体、Token、查询参数或用户输入。

中间件采用有界内存聚合器，每 10 秒批量 UPSERT。队列满时不阻塞业务请求，丢弃数量作为 `telemetryDropped` 指标显示。以下路径排除，防止自观测噪音：健康检查、SSE、文件下载和监控接口本身。

保留期默认 30 天，由内置维护任务删除过期桶；配置项：

- `monitor.telemetryEnabled=true`
- `monitor.telemetryRetentionDays=30`
- `monitor.slowRequestThresholdMs=1000`

### 4.2 宿主机监控与历史采样

当前 Go `runtime.MemStats` 和 `RUSAGE_SELF` 只代表进程，不代表宿主机。新增宿主机采样器并明确区分：

- `host`：整机 CPU、内存、挂载点磁盘和网络累计量。
- `process`：Go 进程堆内存、Goroutine、GC、进程 CPU 和 uptime。
- `dependencies`：数据库连接池与健康、Redis 健康和延迟。

新增全局共享的 `public.monitor_host_sample`，每个 Server 实例每分钟只保存一份历史样本：`instance_id`、CPU、内存、磁盘、网络、Go 进程和依赖健康。宿主机与依赖状态属于部署实例而非租户业务数据，因此表中不保存 `tenant_id`、不启用租户 RLS；租户监控接口只读同一份全局观测结果。`instance_id` 使用配置值，未配置时回退到主机名；不包含 IP、环境变量或主机敏感路径。

采样默认每分钟执行，保留 30 天。采集失败以 `available=false + message` 表示，不能用零值伪装健康。

### 4.3 监控大盘

菜单、页面标题和后台接口说明统一使用“监控大盘”，英文为 `Monitoring Dashboard`；功能权限名称为“查看监控大盘”。页面路由 `/monitor/overview`、权限码 `monitor:overview:view` 和接口数据结构沿用现有定义。

当前菜单与权限直接维护在 `shared.sql` 初始化种子中，不保留历史菜单迁移脚本。

监控大盘使用现有接口：

- `GET /admin/monitor/overview?range=1h|24h|7d|30d`
- `GET /admin/monitor/requests/trend`
- `GET /admin/monitor/requests/modules`
- `GET /admin/monitor/hosts/trend`
- `GET /admin/monitor/alert-incidents/list` 与详情、确认接口

页面采用四张核心指标卡（请求总量、错误率、P95、慢请求）、上下对齐的请求/耗时趋势、主机与依赖状态、模块性能及最近告警；活跃会员、在线后台用户、待处理任务和丢弃采样收纳在底部。模块可按请求量、错误率或 P95 排序，默认展示五项，支持展开和详情。慢接口仍在请求分析页查看。

请求数据按选定时段加载：`1h` / `24h` / `7d` / `30d` 分别按 5 分钟 / 1 小时 / 6 小时 / 1 天聚合。时间显示为本地时间；缺失桶保持缺口，不将无数据或零请求视为 0 ms。平均耗时按请求量加权。模块接口返回流量前 20 项，页面内排序不表示全部模块的全局耗时排名。

主机展示最近一小时每个实例的最新采样，支持切换实例，超过五分钟标为过期。已知的新鲜异常优先提示；未采样、加载失败或字段不可用不显示为正常。五分钟仅是界面新鲜度标记，不新增或改变后台告警规则。告警按进行中、已确认、已恢复优先级展示最近三项，不随请求时间范围过滤；确认后重新加载真实状态，已确认事件在恢复前仍计入活跃告警。

概览及主机采样使用 `monitor:overview:view`；请求明细使用 `monitor:request:view`；告警列表/详情使用 `monitor:alert:list`；确认使用 `monitor:alert:acknowledge`。未授权区域不调用接口；服务器监控跳转要求 `monitor:server:view`。各面板独立加载和报错，快速切换范围时忽略过期响应。

时间范围必须有白名单，默认 `24h`；请求与告警数据保持现有租户边界，主机按现有全局采样契约读取。未更改 API、权限、采样与告警计算规则。

### 4.4 系统告警闭环

新增三张表：

- `monitor_alert_rule`：规则、指标、比较符、阈值、窗口、连续命中次数、冷却时间、通知渠道和接收人。
- `monitor_alert_incident`：一个去重维度上的告警生命周期。
- `monitor_alert_delivery`：站内信/Email/Webhook 每次投递状态、重试次数和安全错误摘要。

规则表同时保存 `current_hits`、`last_evaluated_at` 和 `last_notified_at`，用于在进程重启后继续连续命中与冷却判断；这些字段是内部执行状态，不由前端直接修改。

首批指标：

- `request.error_rate`
- `request.p95_ms`
- `host.cpu_percent`
- `host.memory_percent`
- `host.disk_percent`
- `database.available`
- `redis.available`
- `telemetry.dropped`

状态流转：

```text
normal -> firing -> acknowledged -> resolved
                  \-> firing（再次越过阈值）
```

规则可以设置 `silenced_until`。同一规则和维度同时只允许一个未解决事件；持续异常只更新时间和值，不重复创建事件。仅状态变化或冷却期后仍异常时触发投递，避免 XYGo 演示中同类告警按固定间隔无限堆积。

后台接口：规则 CRUD/启停、事件列表/详情、确认、解决、静默、测试渠道。所有出站 URL 使用现有安全出站 HTTP 校验；持久化错误必须脱敏。

## 5. P1 会员运营与会员中心

### 5.1 数据模型

扩展 `tenant_member`：

- `group_id bigint`
- `balance bigint not null default 0`，单位为最小货币单位，禁止浮点金额

新增：

- `tenant_member_group`：会员分组。
- `tenant_member_menu`：会员中心菜单，支持内部路由和受限外链。
- `tenant_member_group_menu`：分组与菜单关系。
- `tenant_member_balance_log`：资金增减流水，记录变更前、变更额、变更后、原因和幂等业务号。
- `tenant_member_checkin`：每日签到记录、奖励积分、签到日期。
- `tenant_member_notice`：会员通知正文、目标类型和发布状态。
- `tenant_member_notice_recipient`：会员通知收件人、已读/阅读时间。

关键约束：

- `(tenant_id, member_id, checkin_date)` 唯一，防止重复签到。
- `(tenant_id, biz_no)` 在资金流水中唯一，防止重复入账。
- 会员通知收件人使用软删除和活动记录部分唯一索引；重新圈选目标时保留旧的已读回执，新一轮投递创建新记录。
- 同租户分组编码唯一；分组删除前必须确认无会员占用。
- 积分、余额变更与流水插入在同一事务内；余额不允许小于零。
- 外部菜单仅允许 `https`，拒绝脚本协议和任意 HTML。

### 5.2 后台能力

在现有会员模块新增：

- 会员列表筛选分组、显示余额、分组批量调整。
- 会员分组 CRUD 与菜单授权。
- 资金调整和资金流水。
- 签到记录查询。
- 会员通知 CRUD、发布、收件结果。
- 会员中心菜单 CRUD/排序/启停。

权限码使用 `member:group:*`、`member:balance:*`、`member:checkin:list`、`member:notice:*`、`member:menu:*`。

### 5.3 Portal 会员中心

补齐前台接口：

- `POST /member/profile/update`
- `POST /member/password/change`
- `POST /member/checkin`
- `GET /member/checkin/status`
- `GET /member/points/logs`
- `GET /member/balance/logs`
- `GET /member/notices`
- `POST /member/notices/read`
- `GET /member/menus`

Portal 增加登录后会员中心：资料编辑、修改密码、签到、积分/余额概览与流水、通知收件箱、按分组授权的导航菜单。修改密码后递增会员会话版本，使旧 Token 立即失效。

签到奖励从 `member.checkinPoints` 读取，默认 1；服务端日期按租户时区计算，未配置时使用系统时区。

## 6. P1 字段权限矩阵

继续使用 `admin_role.field_permissions` JSONB，避免双写。新增字段目录接口：

- `GET /admin/role/field-permission/catalog`

首批注册资源：

- `system:user`：email、phone、realName、validFrom、validUntil。
- `member:tenant-member`：phone、email、realName、birthday、balance、points、remark。

矩阵编码：

- `resource.field:hidden`：列表/详情必须遮蔽，前端不渲染。
- `resource.field:readonly`：允许查看但后端拒绝变更。
- `resource.field:editable`：允许查看和变更。
- 不带模式后缀的字段码无效，保存角色时直接拒绝。

合并规则取用户所有角色中最严格权限：`hidden > readonly > editable`。平台超级管理员使用 `*` 保持全部可编辑。目录为每个字段定义正式默认值：后台用户 email、phone 未配置时隐藏，其他已登记字段和会员字段未配置时可编辑。

角色页面按资源分组生成矩阵，不再硬编码两个 checkbox。后台服务必须在读取和写入两端执行；前端隐藏/禁用仅用于体验，不能作为安全边界。

## 7. P2 短信中心

新增：

- `sms_template`：模板编码、名称、内容、状态、渠道模板 ID、签名。
- `sms_variable`：变量编码、名称、示例值、状态。
- `sms_send_log`：手机号脱敏值、手机号哈希、模板快照、变量快照、提供商消息 ID、状态、安全错误和时间。

后台能力：模板 CRUD/启停/预览、变量 CRUD、单次发送、发送日志查询。权限码使用 `sms:template:*`、`sms:variable:*`、`sms:send`、`sms:log:list`。

发送服务提供 `mock` 和 `http` 网关适配器：

- `mock` 仅用于测试，生产配置下禁止成功伪装。
- `http` 网关地址必须通过现有出站 HTTP 安全校验；Token 只从运行时密钥配置读取，不经列表接口返回、不写日志。
- 模板变量只允许已登记变量和本次显式参数，不允许执行 SQL、表达式或模板代码。
- 发送日志不保存完整手机号和密钥。

## 8. P2 导出任务

菜单、页面标题及后台 API 文档分组统一使用“导出任务”，英文为 `Export Tasks`。页面路由 `/system/export-task`、权限码 `system:export:*` 和接口数据结构保持现有定义。

新库使用 `shared.sql` 中的菜单种子。现有库按租户执行 菜单名称增量 SQL（`apps/server/manifest/sql/migrations/20260908_export_task_menu_title.sql`，已删除：上线前不维护增量迁移，见[数据库开发规范](../../standards/database-development.md)「初始化 SQL、结构变更与验证」一节）：由维护流程将 `__SCHEMA__` 替换为经过校验的实际 schema，并在同一事务内通过 `set_config('app.tenant_id', 目标租户, true)` 设置租户上下文。脚本只更新仍使用旧名称的内置菜单，可重复执行，不修改自定义名称、菜单 ID 或授权关系；无需重建数据库表。

新增 `sys_export_task`：导出类型、查询快照、状态、进度、行数、附件引用 `attachment_id`、文件名、错误、过期时间、创建人和时间。CSV 内容进入既有 `sys_attachment` 与本地/S3/MinIO/OSS 对象存储，任务表禁止保存 `bytea` 文件正文。首批导出器：

- 后台用户
- 会员
- 操作日志
- 登录日志

接口：创建、列表、详情、取消、失败重试、授权下载。导出状态：`queued/running/succeeded/failed/cancelled/expired`。

安全与资源限制：

- 查询条件在创建任务时固化，并在执行时再次带入租户和数据范围。
- 单任务最多 50,000 行，超限明确失败，不静默截断。
- CSV 公式前缀 `= + - @` 必须转义，防止表格公式注入。
- 文件只通过认证下载接口返回，不能拼接本地路径。
- 默认保留 7 天；清理任务先将任务标记为 `expired` 并保留 `attachment_id`，附件删除成功入队后才清零引用。中途失败由下一轮幂等重试，避免不可追踪的存储孤儿。
- 任务完成采用“先保存附件、再条件更新运行中任务”的状态机；任务被取消或最终状态提交失败时补偿删除刚生成的附件。
- 进程重启后可重新领取遗留 `queued`，超时 `running` 回到 `queued`；领取使用状态条件更新避免重复执行。

删除同步导出入口；后台页面和调用方统一创建异步任务并跳转导出任务。

## 9. P2 业务队列运维

新增 `/system/queue` 页面，通过只读适配器统一展示：

- `job_execution`：任务执行队列。
- `job_alert_event`：任务告警投递队列。
- `sys_attachment_delete_queue`：附件删除队列。
- `sys_export_task`：导出队列。
- `monitor_alert_delivery`：系统告警投递队列。

提供总量、待处理、处理中、失败、最老等待时间、最近失败摘要和分页明细。动作遵守各队列自身状态机：

- 失败项可重试；仅待处理/运行中的可取消。
- 已成功项、其他租户项和未知队列类型一律拒绝。

### 9.1 数据生命周期

- `config_release` 是不可变发布快照。普通命名空间删除只清理临时通知流 `config_release_message`，发布快照保留到租户归档清理，不允许随业务对象软删除而丢失。
- 孤儿巡检区分强关系与历史快照关系。强关系要求父记录存在且未软删除；历史关系允许父记录软删除，但父记录被物理删除后仍会告警。
- 会员登录日志和短信终态日志默认保留 180 天；附件删除队列与监控投递队列只清理已完成/已取消且超过 30 天的记录，禁止清理待处理、处理中和失败待人工处理记录。
- 配置客户端实例超过 7 天未上报心跳后清理；平台套餐同步历史默认保留 365 天。所有清理按白名单、有界批次、租户范围和 `FOR UPDATE SKIP LOCKED` 执行。
- 重试不直接复制任意 payload，而是调用对应业务服务恢复到其允许状态。
- 错误摘要统一脱敏，不返回远端响应体、密钥或完整 URL 查询参数。

该模块只做统一运维入口，既有任务中心仍保留其专业详情和执行控制页面。

## 10. P2 Markdown 文档中心

复用 CMS：

- `cms_category.type='doc'`
- `cms_article.type='doc'`
- `cms_article.content` 存 Markdown 原文

后台新增 `/cms/docs`，支持文档树、编辑、Markdown 即时预览、草稿/发布/下线、排序和 SEO 字段。底层调用 CMS service 的文档专用方法，强制 `type='doc'`，避免普通文章接口越权修改文档类型。

公开接口：

- `GET /docs/tree`
- `GET /docs/search?q=`
- `GET /docs/detail?slug=`

只返回已发布文档。搜索使用参数绑定，在标题、摘要和 Markdown 原文上做租户范围全文匹配；查询长度和返回条数有限制。渲染端必须禁用原始 HTML或经过白名单清洗，链接只允许安全协议，防止存储型 XSS。

Portal 增加文档列表、搜索、详情和目录导航；后台/Portal 共用同一安全 Markdown 渲染组件或相同安全策略。

权限码使用 `cms:doc:list/add/edit/delete/publish`。

## 11. 前端、路由、菜单和国际化

后台新增页面：

- 系统监控：监控大盘、请求分析、告警规则、告警事件；服务监控升级历史趋势。
- 会员管理：会员分组、资金流水、签到记录、会员通知、会员菜单。
- 系统管理：字段权限矩阵嵌入角色编辑、导出任务、业务队列。
- 短信中心：模板、变量、发送日志。
- 内容管理：文档中心。

所有页面同时补齐：

- API TypeScript 类型和请求函数。
- 静态路由；后端菜单 component 必须与实际文件一致。
- 按钮权限码和后端权限映射。
- `zh-CN`、`en-US` 导航和页面文案；业务状态不直接写魔法中文。
- 空状态、加载态、错误态、不可用指标提示；不能用 0 伪装无数据。

Portal 补齐中英文可理解文案；若 Portal 仍未接入全局 i18n，则本期不引入第二套大型国际化框架，但所有新文案集中在本地常量，保留后续替换点。

## 12. 测试驱动与验收矩阵

### 12.1 先写失败测试

后端契约测试至少覆盖：

- 初始化 SQL 包含全部新表、索引、唯一约束和 RLS，且无破坏性 SQL。
- 请求遥测不采集敏感内容、标准化高基数路径、直方图 P95 计算、队列溢出计数。
- 宿主机不可用状态不伪装为 0；进程指标与宿主机指标分离。
- 告警连续命中、去重、确认、解决、静默和冷却。
- 会员签到幂等、积分事务、余额不透支、资金业务号幂等、通知目标租户隔离。
- 字段权限旧格式拒绝、最严格合并、读取遮蔽、只读字段写入拒绝。
- 短信变量白名单、手机号脱敏、出站 URL 安全和错误脱敏。
- 导出任务领取幂等、租户/数据范围、行数限制、CSV 公式注入防护、授权下载。
- 队列动作状态机和跨租户拒绝。
- 文档只公开已发布内容、租户隔离、搜索参数绑定、Markdown XSS 防护。

前端至少覆盖类型检查，并对关键纯函数补单元测试：告警状态映射、字段矩阵编码、Markdown 安全渲染、导出/队列状态动作可用性。

### 12.2 分层验收命令

```bash
cd apps/server
go test ./api/admin/monitor ./api/admin/member ./api/admin/system ./api/admin/content
go test ./internal/middleware ./internal/service/...
go test ./...

cd ../../
pnpm --filter @vben/web-antd-vogo typecheck
pnpm --filter @vben/web-antd-vogo test:unit
pnpm --filter @vben/web-antd-vogo build
pnpm --filter @vben/portal typecheck
pnpm --filter @vben/portal build
git diff --check
```

UI 验收使用本地开发服务，截图核对桌面宽度和窄屏至少各一次，重点覆盖：监控大盘、告警事件、角色字段矩阵、会员中心、导出/队列、Markdown 编辑与 Portal 文档详情。

## 13. 实施顺序与完成定义

1. 更新本文档并冻结范围。
2. 写 SQL/接口/安全契约失败测试。
3. 更新 `shared.sql`，应用本地结构并执行 `gf gen dao`。
4. 实现 P0 遥测、采样、大盘和告警闭环。
5. 实现 P1 会员运营、Portal 会员中心和字段权限矩阵。
6. 实现 P2 短信、导出、队列和文档中心。
7. 同步控制器、路由、权限菜单、前端类型、页面、Portal 和 i18n。
8. 运行分层与全量验证，修复回归，完成 UI 截图验收。

“完成”必须同时满足：

- 数据表、RLS、索引、API、service、controller、前端/Portal、权限菜单和文档对齐。
- 核心安全/租户/事务行为有自动化测试。
- 页面读取真实接口，无静态假数据或仅 UI 占位。
- 全量后端测试、目标前端类型检查和构建通过；若存在与本轮无关的既有失败，需提供可复现证据并单独列出。

## 14. 主动补充的逻辑与评审点

以下为实现完整闭环必须由本设计主动补充、但不是对 XYGo 页面逐像素复制的逻辑：

1. 请求遥测使用有界聚合和固定直方图，不保存敏感正文。理由：降低主链路影响和存储成本。风险：P95/P99 是桶近似值；需要评审桶边界是否符合实际延迟分布。
2. 告警采用单一未解决事件、状态变化投递和冷却。理由：防止重复告警风暴。风险：冷却过长可能降低提醒频率；需要评审默认值。
3. 余额使用整数最小货币单位并禁止透支。理由：避免浮点误差和无流水负余额。风险：若未来有信用额度需扩展模型；当前需要产品确认“不允许透支”。
4. 签到按租户时区、数据库唯一约束双重幂等。理由：并发下仍只能成功一次。风险：租户修改时区会改变日界线；需要运营规则确认。
5. 字段权限多角色取最严格值，并保留超级管理员通配。理由：避免宽松角色覆盖敏感字段限制。风险：与“任一角色授权即允许”的传统 RBAC 心智不同，属于高风险权限语义，必须重点评审。
6. 短信变量禁止 SQL/表达式，手机号只存脱敏值和哈希。理由：阻断注入并减少敏感数据落库。风险：无法在模板中动态查询任意业务字段，需要调用方显式传值。
7. 异步导出设置 50,000 行和 7 天保留，文件统一进入附件对象存储且使用流式下载。理由：控制任务规模并避免大 `bytea` 放大 PostgreSQL WAL、VACUUM 和备份成本。风险：附件配额、远端对象存储可用性和保留天数需要结合客户规模评审。
8. 业务队列采用现有队列表适配器。理由：避免引入没有生产者/消费者的假通用队列。风险：新增队列类型时必须注册适配器，否则不会自动出现在页面。
9. 文档复用 CMS `type='doc'`。理由：复用发布、SEO、租户隔离和 Portal 数据链路。风险：CMS service 必须强制类型边界，避免文章/文档接口相互篡改。

## 15. 实施结果与验证记录

### 15.1 交付状态

| 范围 | 实施结果 |
| --- | --- |
| P0 请求遥测、监控大盘、主机趋势、系统告警 | 已完成后台 API、service、定时执行、通知投递、权限、菜单和页面；宿主机采样改为 `public` 全局共享单份采集 |
| P1 会员分组、菜单、资金、签到、通知、会员中心 | 已完成后台与 Portal 全链路，包含租户隔离、事务和幂等约束 |
| P1 字段权限矩阵 | 已完成字段目录、角色矩阵、读取遮蔽和写入拒绝；多角色取最严格值 |
| P2 短信中心 | 已完成模板、变量、发送、日志和 `mock/http` 提供商；生产 HTTP 密钥只从服务端配置读取 |
| P2 异步导出 | 已完成创建、领取、执行、重试、取消、附件存储、流式授权下载、补偿删除、过期清理和后台导出任务 |
| P2 业务队列 | 已完成五类真实队列汇总、分页和按源状态机执行重试/取消 |
| 数据生命周期 | 已完成会员通知回执软删除、配置发布历史保留、强关系/历史关系孤儿巡检分流，以及增长型日志和终态队列的有界保留期清理 |
| P2 Markdown 文档中心 | 已完成 CMS 文档管理、公开树/搜索/详情、后台预览和 Portal 安全渲染 |
| P3 | 按范围明确未实施 |

数据库已同步 16 张新增业务表、`tenant_member` 两个新增字段、RLS/索引/约束、57 条新增菜单及角色菜单映射、6 个运行配置项；DAO/DO/Entity 由 `gf gen dao` 生成，未手工编辑生成代码。

### 15.2 浏览器验收中修复的边界缺陷

1. 监控大盘在没有主机历史样本时，GoFrame `Scan` 返回 `sql.ErrNoRows`，页面曾错误显示系统异常；现已将“暂无最新样本”规范化为正常空态，并增加回归测试。
2. 业务队列在没有失败任务时，读取“最近失败摘要”返回 `sql.ErrNoRows`，页面曾错误显示系统异常；现已复用可选行扫描规则，并增加代码契约回归测试。
3. Portal 开发代理原指向错误端口 `8000`；已与当前后端默认端口 `8888` 对齐。

### 15.3 自动化与构建验证

已通过：

```bash
cd apps/server
go test ./...

cd ../..
pnpm check:type
pnpm exec vitest run --dom apps/web-antd-vogo/src
pnpm --filter @vben/web-antd-vogo build
pnpm --filter @vben/portal build
git diff --check
```

P0-P2 管理端目标测试共 34 个测试文件、125 个测试，全部通过。仓库级 `pnpm test:unit` 共 104 个测试文件，其中 103 个通过；既有 `packages/@core/ui-kit/form-ui/__tests__/form-integration.test.ts` 有 2 个失败，单独复跑后仍有“blur 触发必填校验”1 个失败。该文件不在本轮改动范围，未顺手修改；全量输出另有受限网络下 Iconify `ENOTFOUND` 警告。构建环境 Node.js 为 `22.16.0`，低于仓库声明的 `^22.18.0 || ^24.12.0`，类型检查和管理端/Portal 构建仍通过；管理端主包仍有大于 2 MB 的既有分包警告。

本地 PostgreSQL 已核对：`public.monitor_host_sample` 存在、旧 `shared.monitor_host_sample` 不存在、全局采样表未启用 RLS；`sys_export_task` 已不存在 `file_data` 且包含 `attachment_id`；`public/shared` 外键数量为 0；CMS 页面/区块和导出任务/附件的当前孤儿数均为 0。集成测试入口 `TestDatabaseMaintenanceOrphanScanPostgres` 因未配置隔离测试库环境变量 `VOGO_PG_INTEGRATION_DSN` 未执行，改用上述只读 SQL 对当前本地库完成等价关系核验。

### 15.4 真实页面验收

- 使用当前源码后端和本地 PostgreSQL/Redis 登录管理端，逐页检查 18 个关键路由：监控大盘、请求分析、服务监控、告警规则/事件、会员列表/分组/菜单/资金/签到/通知、角色字段矩阵、导出任务、业务队列、短信模板/变量/日志、CMS 文档中心。
- 18 个页面均未出现系统错误、登录回跳、空白根节点或浏览器控制台错误；空数据页面显示正常空态。
- 角色编辑弹窗已确认字段权限矩阵按资源展示 `隐藏/只读/可编辑`。
- Portal 已确认文档搜索、空态和会员登录/注册入口正常；390px 窄屏无横向溢出。
- 本轮新增 CMS 页面管理后再次启动开发版进行浏览器核验，但现有浏览器 Token 已过期，受保护路由停在登录页；未输入或读取密码，因此新增页面的当前态交互式截图未复验。其 API 类型、路由、国际化、目标单测、类型检查和生产构建均已通过。
