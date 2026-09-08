# 通知中心验收记录

日期：2026-09-08。API 管理已先提交为 `6eb291310`，本记录对应其后的通知中心改动。

## 已通过

- 主应用类型检查、52 个前端测试文件 / 201 项测试；新增真实 Vue / Ant Design 组件交互覆盖常驻批量按钮、字符串 ID、详情已读联动、查询、配置权限与密钥留空保留。
- 变更文件 Oxlint、ESLint、Stylelint 检查；接口契约、字段权限目录一致性与 `git diff --check`。
- 后端 `go test ./...`；模拟 SMTP 覆盖成功、明确拒收和确认丢失，模拟短信网关覆盖请求字段/鉴权/幂等标识、2xx/4xx/5xx、响应损坏及连接结果不确定。没有向真实收件人发送消息。
- PostgreSQL 7 项真实数据库回归：发布防重、收件人隔离/批量已读边界、来源幂等、渠道权限及加密、失败重试与未知状态禁重试、并发领取/RLS、工作进程事务边界、发布原子回滚、超时租约与 90 天清理（多项场景归在同一测试）。业务夹具回滚；并发测试只提交两个不可被运行中工作进程发现的临时记录，随后按精确 ID 清理。
- `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` 验证领取、过期租约及保留期清理查询能够使用对应索引。夹具规模很小，关闭顺序扫描仅验证索引可用性，不构成生产容量或耗时结论。
- 克隆恢复单元测试验证渠道停用、未发送记录取消、密钥 AAD 重新绑定、历史缺失引用清零及短信模板 ID 重映射。
- 前端生产构建、内嵌资源测试与 Server 构建。本地 `/admin/` 返回的新 HTML 与构建文件逐字节相同，健康检查 200。使用前端实际 `/api/v1/admin/` 前缀，新管理接口和私有详情均在匿名请求下返回 HTTP 401、非成功业务码及空数据；未注册的 `/api/v2/` 路由返回 403。
- 显式迁移只对已确认的本地 `shared` 应用，随后只读核对：两张新表就绪、启用渠道 0、待发送投递 0。没有清库、批量迁移所有租户或启用真实渠道。

## 真实登录页面验收补充（2026-09-08）

- 使用用户已登录的本地 Admin 会话，在独立 Chrome 标签页验收 `/notification-center/channels`、`/notification-center/deliveries`、`/inbox` 和 `/system/notice`。不是模拟登录或 mock API。
- 渠道配置：邮件与短信均停用、未配置；空邮件配置被 SMTP 必填校验拒绝，空短信配置被 HTTPS 地址校验拒绝，随后取消。没有保存、启用渠道或发送真实邮件/短信。
- 公告发布、关键词查询、详情自动已读、仅未读筛选、所选批量已读、逐条移除均通过。两条测试公告都先选择“指定用户”，唯一接收人为当前 Admin，渠道仅 `inbox`。批量操作只选测试行，未执行全局“全部已读”或“清空”。流程验收产生的五条未读系统提醒保持不变。
- 测试公告 `qa_live_notify_20260908_detail`（ID `2097112757592657920`）与 `qa_live_notify_20260908_batch`（ID `2097112821086031872`）已软删除；已删除数据页显示两条记录及删除人、删除时间。对应收件记录已逐条移除，没有永久删除。外部投递记录仍为空。
- 已截图检查桌面浅色及 768×1024 深色布局：三个通知页面搜索和按钮换行正常，表格在容器内横向滚动，操作列固定可见。通知时间选择器有时、分、秒，快捷选择默认 `00:00:00`。临时 viewport 已恢复，显示切回浅色。
- 实测修复两个根因：短信模板查询错误使用不存在的 `sort` 列；GoFrame `max-length` 将渠道数组、批量 ID 数组按 JSON 字符串长度校验，导致合法选择被拒绝。模板改为按 `id` 稳定排序，空模板响应固定为 `[]`；数组合法性仍由服务层校验，批量上限保持项目现有的 100 项。
- 先建立失败回归再修复：新增请求校验 2 项（合法渠道、100 个长 ID），服务层 101 项必须拒绝，真实 PostgreSQL 模板查询用例覆盖启用、软删除及权限。修复后专项 `go test ./api/admin/system ./internal/controller/admin/system ./internal/service -run '^TestNotice|^TestNotification' -count=1`、新增 PostgreSQL 用例及 `git diff --check` 通过。

## 模拟网关与数据库复验

- 最新工作区运行下方通知专项命令，3 个包全部通过，16 项顶层测试及 8 项子测试合计 24 项通过、0 失败、0 跳过。执行证据保存在本地 `/tmp/vogo-notification-final-qa.jsonl`。
- `TestSMTPDeliveryOutcomes` 的 `sent`、`reject`、`lost-ack` 全部通过。服务器使用 `net.Pipe` 内存连接，覆盖成功提交、明确拒收及提交确认丢失，没有 TCP/DNS 或真实 SMTP 连接。
- `TestNotificationSMSGatewayProtocolAndOutcomes` 的 `accepted`、`rejected`、`server-failure`、`malformed-ack`、`lost-ack` 全部通过。测试注入自定义 HTTP `RoundTripper`，检查 POST、Bearer 鉴权头、幂等键及短信载荷；响应和断连均由测试函数直接返回，没有连接 `example.invalid` 或任何供应商。
- `TestNotificationMissingAddressRetryAndUnknownOutcomePostgres`、`TestNotificationChannelsAndRetryBoundaries`、`TestNotificationLeaseRetentionAndQueryPlansPostgres` 通过：明确失败可重试，结果不确定不能盲目重试，过期发送租约转为待确认，90 天终态分批清理及索引可用性保持正确。其他通知 PostgreSQL 用例覆盖并发、收件人隔离、发布原子性、事务边界和模板查询。
- 超时证据为模拟失联及发送租约到期分类，未做实际持续等待至网络超时的测试。模拟 SMTP 不进行真实 TLS 握手或账号认证；供应商级连接和凭证联调不在本轮范围。
- 完整 PostgreSQL CI 已在新建隔离 PostgreSQL 16.8 容器执行：7 个包、914 项测试及子测试通过，0 失败、0 跳过，退出码 0。未使用现有数据库或卷，临时容器已移除；证据为 `/tmp/vogo-isolated-ci-validation/final/result.json`。

## 主要命令

```sh
pnpm -F @vben/web-antd-vogo run typecheck
pnpm exec vitest run apps/web-antd-vogo/src
pnpm -F @vben/web-antd-vogo run build
python3 apps/server/hack/field_catalog.py --check
cd apps/server
go test ./...
go run ./hack/permission-regression test ./internal/service -run '^TestNotification' -count=1 -v
go run ./hack/permission-regression test -json ./internal/notification ./api/admin/system ./internal/service -run '^TestSMTPDeliveryOutcomes$|^TestNoticeDeliveryChannels|^TestNoticeReadBatch|^TestNotification' -count=1
go run ./hack/notification-migrate -schema shared -check
# 确认目标并应用本通知迁移；独立 schema 需逐一按实际名称执行
go run ./hack/notification-migrate -schema shared
VOGO_VERIFY_PACKED_FRONTEND=1 go test ./internal/packed -run TestEmbeddedAdminFrontend
```

## 验收范围说明

- 用户明确本轮不接真实供应商，验收范围为真实页面、站内通知及模拟网关。真实 SMTP / 短信供应商联调留待接入时执行；接入协议见 [通知中心方案](notification-center.md)。现阶段邮件与短信用于公告发布，任务告警支持新增站内渠道及已有邮件/Webhook。
- Node 22.16.0 低于 engines 要求，构建仍有大分块提示。

## 主动补充的逻辑

发送结果不确定时禁止自动重发；备份恢复时停用渠道并取消待发送记录；终态投递保留 90 天后分批清理；新增租户 SMTP 使用 DNS/IP 出站限制。这些逻辑影响重试、恢复和保留期，需要上线前复核渠道对账流程及历史保留要求。未改动已有告警邮件/Webhook 的接收方式，没有自动为旧公告或告警追加外部接收人。

## 八渠道与模板扩展验收（2026-09-08）

本节记录后续扩展，前文的邮件/短信范围属于此前版本。本轮参考 GVA 的通知、模板、渠道与投递分区，交付站内、Email、短信、Telegram、Lark/飞书、企业微信、钉钉、Webhook 八种渠道，以及消息模板和集中发布入口。每租户每种外部渠道一个配置；五种机器人/Webhook 渠道是共享目标投递，不是逐个后台用户的私信。没有自动给旧公告、流程提醒或告警追加外部发送。

- 对本地 `shared` 应用 `20260908_notification_channels_expand.sql` 增量迁移，保留已有表和数据。新增模板表、RLS、索引、菜单和模板权限；扩展渠道 CHECK。初始化 SQL、`gf gen dao` 生成文件、API 契约、字段目录、租户备份/克隆清单已同步。
- 在用户当前 Admin 登录会话完成八张渠道卡片及七种外部渠道配置表单检查。所有渠道的模拟成功页面通过；Webhook 的明确拒绝和响应未确认反馈通过。模拟不保存渠道、不创建投递记录、不连接供应商。
- 新建模板 `qa_notification_20260908`（ID `2097132369449324544`），包含 `${name}` 变量及站内/Lark 推荐渠道；预览和发布套用均显示正确变量值。取消模板推荐的未配置 Lark 后，只选站内渠道，指定唯一接收用户 Admin。
- 真实发布测试通知 `通知验收 Admin QA`（ID `2097133194779299840`）。我的通知未读数由 0 变为 1，按标题搜索找到消息，所选已读后回到 0，详情正文正确，勾选仅未读后列表为空。
- 验收后按上述精确 ID、租户、内容、创建时间和唯一收件人条件，清理本轮自建模板、通知和收件记录。外部投递数为 0，未修改其他用户数据，操作审计保留；临时维护程序已移除。
- 验收发现并修复权限缓存：路由首次初始化时刷新后端权限码，旧登录会话刷新页面即可获得新授权，撤销的权限码也会移除；普通页面跳转不重复请求。先建立失败回归后修复，真实浏览器不退出登录即可看到新建模板按钮。
- 目录路径 `/notification-center` 原来没有默认页，直接进入会空白。新增默认跳转：优先当前账号可访问的“我的通知”，否则选择后端菜单返回的首个可访问子页面；保留管理员明确配置的跳转。路由回归先复现失败，再验证默认跳转、仅渠道权限和自定义跳转三个场景。
- 深色及窄屏检查覆盖渠道卡片、模板列表和固定操作列；窄屏卡片调整为单列，避免渠道名称挤压。模板变量提示通过参数插值显示字面量 `${name}`，避免被 i18n 当作变量吞掉。

验证结果：

- 主应用 Vitest：60 个文件、245 项通过（`/tmp/vogo-notification-vitest-all.log`）；类型检查与生产构建通过。Node 22.16.0 低于项目 engines 要求及大分块提示仍存在，本轮未升级运行时。
- 后端 `go test ./...` 通过；另外通过专用回归入口连接真实 PostgreSQL 执行通知专项，34 项测试及子测试通过、0 失败、0 跳过（`/tmp/vogo-notification-expanded-pg.jsonl`）。覆盖模板权限/RLS/唯一性、共享目标去重及加密快照、取消、重试、租约、并发领取和事务边界。
- 五种新渠道均通过实际请求编码/回执解析器的模拟协议测试，包含成功、拒绝、4xx、5xx、异常/缺失回执和丢失确认。SMTP 使用内存连接，HTTP 渠道使用内存 RoundTripper；页面中的 Email/短信模拟为内容与结果预览，其真实协议由独立网关测试覆盖。
- 通知地址审计脱敏回归、初始化 SQL 及接口契约检查通过。字段目录检查覆盖 77 个资源、1793 个字段、298 个路由。打包时 `TestEmbeddedAdminFrontend` 通过，新的本地二进制健康检查返回 200。

主要新增命令：

```sh
cd apps/server
go run ./hack/notification-migrate -schema shared -check
go run ./hack/notification-migrate -schema shared -expand
go run ./hack/permission-regression test -json ./internal/notification ./api/admin/system ./internal/service -run '^TestBot|^TestSMTPDeliveryOutcomes$|^TestNoticeDeliveryChannels|^TestNoticeReadBatch|^TestNotification' -count=1
```

按用户要求，本轮没有接入真实 SMTP、短信或机器人供应商，也没有发送外部消息。正式接入时仍需验证真实凭证、网络、平台限流与供应商回执。主动补充的共享目标去重、加密且固定的发送目标快照、机器人 URL 审计脱敏和登录会话权限同步用于防止重复发送、目标被配置变更重定向、凭证泄露与旧权限残留；启用真实渠道前需复核目标群的可见范围。


## 通知公告、短信归并验收（2026-09-08）

- 前端 60 个测试文件、247 项测试通过；类型检查、主应用生产构建通过。已覆盖旧地址保留筛选状态、嵌套目录按当前授权落地、业务资源归组、菜单国际化、复用页面的搜索和批量操作约束。
- 后端 `go test ./...` 通过；最后调整的 service、cmd 和维护命令包再次回归通过。
- PostgreSQL 通知、角色工作区和套餐相关回归 29 项通过，无失败或跳过。验证跨租户菜单 ID、祖先授权、软删除菜单新组件、删除批次、迁移幂等、套餐版本和后续同步、短信配置优先级、已发送请求幂等；测试事务全部回滚，外部发送使用模拟发送器。
- 当前 `public.sql`、`shared.sql` 在独立临时数据库完整初始化成功，验证通知中心 8 个指定菜单记录、0 重复入口、0 孤立菜单、普通管理员继承 3 个新祖先目录。临时数据库已清理，现有业务库未重建。
- 本地只读检查确认只有 default 租户、扩展表已存在，启用外部渠道和待发送队列均为 0。新的前端静态资源已打包并通过 `TestEmbeddedAdminFrontend`，本地二进制构建成功。
- **当前运行环境尚未应用归并迁移。** 自动审批拒绝了停止本地服务、持久化迁移当前 default 租户菜单/授权及替换二进制的步骤，理由为缺少明确的当前库迁移批准及数据库备份/回滚保障。操作未执行，旧服务和数据库不变；归并后的真实浏览器菜单、旧地址跳转、页面操作仍需在批准、备份并执行迁移后验收。此前八渠道扩展的真实页面验收记录仍有效，不代表本次归并已在运行环境验收。

主动补充的兼容逻辑：旧地址重定向、仅补所需祖先授权、同批次恢复关联迁移及套餐稳定名称匹配，用于保留旧入口和权限、防止重复菜单及恢复后空白页。涉及授权与数据迁移，上线前须复核角色/套餐差异并备份；没有新增业务数据表或重复实现原短信/公告功能。

迁移补充回归：无删除批次的历史授权保持 SQL `NULL`，不会写成批次 `0`；原创建时间为空时也可迁移，防止旧数据恢复语义改变或迁移中断。

## 列表布局对齐（2026-09-08）

我的通知、通知投递、通用模板和短信明细已对齐系统管理的搜索栏、操作栏与表格间距，并修复窄屏日期框溢出；原有通知公告、短信模板及变量继续复用系统列表布局。前端测试、隔离浏览器检查和截图见 [列表布局验收](list-layout-qa.md)。本次无后端或数据库变更，不改变上文运行环境迁移的状态。
