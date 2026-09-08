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
