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

## 主要命令

```sh
pnpm -F @vben/web-antd-vogo run typecheck
pnpm exec vitest run apps/web-antd-vogo/src
pnpm -F @vben/web-antd-vogo run build
python3 apps/server/hack/field_catalog.py --check
cd apps/server
go test ./...
go run ./hack/permission-regression test ./internal/service -run '^TestNotification' -count=1 -v
go run ./hack/notification-migrate -schema shared -check
# 确认目标并应用本通知迁移；独立 schema 需逐一按实际名称执行
go run ./hack/notification-migrate -schema shared
VOGO_VERIFY_PACKED_FRONTEND=1 go test ./internal/packed -run TestEmbeddedAdminFrontend
```

## 尚未验收

- 浏览器后台会话已过期，需要用户重新登录后验收 API 管理与通知中心真实页面、日夜主题和窄屏布局。组件交互测试不能替代这些视觉及端到端检查。
- 尚未登记真实 SMTP / 短信网关，也未做真实供应商投递联调；接入协议见 [通知中心方案](notification-center.md)。现阶段邮件与短信用于公告发布，任务告警支持新增站内渠道及已有邮件/Webhook。
- 未运行会重置专用测试库的完整 CI PostgreSQL 流程；需由 CI 执行。Node 22.16.0 低于 engines 要求，构建仍有大分块提示。

## 主动补充的逻辑

发送结果不确定时禁止自动重发；备份恢复时停用渠道并取消待发送记录；终态投递保留 90 天后分批清理；新增租户 SMTP 使用 DNS/IP 出站限制。这些逻辑影响重试、恢复和保留期，需要上线前复核渠道对账流程及历史保留要求。未改动已有告警邮件/Webhook 的接收方式，没有自动为旧公告或告警追加外部接收人。
