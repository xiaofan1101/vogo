# 四项优先整改交付说明

对应 [架构审查](architecture-review-2026-09-27.md) 的 F01–F04，基线为 `297143f73`。只实施这四项及其必要依赖；F05 之后的审计、代理信任、身份同步调度、目录分包等建议不在本轮实施范围。

## 已实现

| 项目         | 当前行为                                                                                                     | 主要入口                                                       |
| ------------ | ------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------- |
| F01 短信事务 | 发送意图先提交，网关调用位于事务外；失败、断连和客户端取消后独立记录结果；相同请求号不重复发送；拒绝外层事务 | `internal/service/sms/sms.go`、`internal/middleware/tenant.go` |
| F02 微信退款 | 明确区分待确认、处理中、成功、关闭、异常；验签后核对原交易与金额；通知和定时查询收敛，终态防回退             | [退款说明](../features/tenant/commerce-refunds.md)             |
| F03 Cron     | PostgreSQL 持久计划与执行队列、多实例唯一领取、配置版本校验、有界并发、续租；失联结果标为未知且不重放        | [定时任务说明](../features/system/cron-scheduler.md)           |
| F04 备份     | 持久队列、有界 worker、租约接管与重试上限；每次尝试独立文件；一致租户快照；删除前归档仍须同步成功            | [备份说明](../features/tenant/tenant-backup.md)                |

后端启动入口已注册退款查询和备份 worker。后台界面、API DTO、内部模型、前端类型、中英文、初始化 SQL、生成 DAO/DO/entity、OpenAPI 及字段权限目录已同步。没有新增菜单或权限码；沿用现有平台与操作权限，并核对后端校验。

## 事务声明

绑定接口的 `g.Meta` 使用 `transaction:"service"` 表示由 Service 自行控制短事务。未声明或显式 `transaction:"request"` 的接口仍使用请求事务；未知值拒绝执行。原集中路径列表的 41 个例外已全部迁移，并新增短信发送、备份导出、租户删除三个必要入口，共 44 个。业务服务必须在事务中显式设置租户/RLS 上下文；不能把跳过请求事务理解为跳过租户隔离。

短信收尾失败时保留已提交的 `sending` 意图，后续同幂等键请求不再次调用网关；现有超时恢复将其转为 `unknown` 待对账，不假定供应商未发送。

## 主动补充的逻辑与复核点

1. **显式接口事务归属。** 防止继续依靠路径清单漏配外部副作用入口。影响 44 个接口的事务选择，已用真实绑定处理器、声明清单及短信 HTTP 回归验证；属于租户与持久化边界，需重点复核。
2. **GoFrame PostgreSQL 元数据修复。** 真实退款测试发现当前 GoFrame 2.10 会把跨 schema 元数据标识裁成 `public"."tenant_refund`。在 `internal/library/pgmodel/pgsql_metadata.go` 的单一驱动边界规范化标识，不切换数据库、不改业务 SQL、不忽略错误。删除已被替代的会员认证缓存别名补丁。影响共用驱动，已验证 public/shared/租户同名表准确写入、事务回滚及会员公共应用/Apple 授权回归；这是框架缺陷修正，不是历史数据兼容。
3. **队列生命周期完整性。** Cron 仅清理终态，保留活动队列；无效备份路径提交失败状态，防止阻塞后续任务。备份文件不自动删除，避免在提交结果不确定时误删有效归档。
4. **回归入口补齐。** CI 数据库任务增加 `internal/library/pgmodel` 和 `internal/middleware`，防止新增 PG 回归被默认跳过。修正之前移除 `it` 账号后遗留的种子测试断言，未改账号初始化行为。

## 验证结果

- `go test ./...`：通过，56 个有测试的包。
- 使用本轮临时 PostgreSQL 容器、专用库执行 `VOGO_RUN_DB_TESTS=1 go test -p=1 ./internal/test/integration ./internal/library/pgmodel ./internal/middleware ./internal/service ./internal/service/agentmanager ./internal/service/jobcenter ./internal/service/configcenter ./internal/service/flowcenter -count=1`：8 个包通过；数据库重置仅作用于本轮创建的临时测试库。
- Cron、备份专项另以 `vogo_app` 执行，校验真实 RLS；多实例行为使用独立并发领取者测试。
- `go test -race -p=1`：`internal/library/pgmodel`、`internal/middleware`、`internal/service` 的本轮关键用例通过，包含真实 PostgreSQL 并发领取、租约失效、事务边界及退款状态回归。
- `pnpm -F @vben/web-antd-vogo run typecheck`：通过。
- `pnpm exec vitest run --dom apps/web-antd-vogo/src`：67 文件、297 项通过。
- 使用实际 Vue 页面和模拟 API 数据完成 1920×1080 浏览器检查：备份四种状态、退款五种状态、Cron 六种状态及未知结果提示正确；未知执行无重试入口，失败执行保留重试入口。没有浏览器运行错误；此项为界面验证，不代替真实后端联调。
- OpenAPI 重新生成；`python3 apps/server/hack/tools/field-catalog/field_catalog.py --check`：通过，当前目录为 76 资源、1,793 字段、127 表。
- 当前 public/shared 初始化 SQL 在空临时库完整执行成功；相关四表由 `gf gen dao` 生成，已移除废弃独立 Cron 锁表及其生成文件。

## 环境与验收边界

按照全新开发约束，只维护当前初始化 SQL，没有旧库升级链，没有自动修补旧数据，也没有改动已有开发数据库。启动新版需要由操作者按当前初始化脚本准备数据库，不能在已有表上重复执行初始化脚本。

验证结束后已关闭本轮独立浏览器、Vite 服务及临时 PostgreSQL 容器；未关闭用户原有浏览器或业务服务。

真实微信商户联调、真实对象存储网络故障和进程级强杀仍需部署验收；本轮验证使用签名协议夹具、本机模拟短信网关、真实隔离 PostgreSQL 和可控租约过期。微信自动查询不扩展到其他支付渠道。Cron 不能强制终止忽略 context 的函数；未知执行不重放，后续新计划继续调度。多实例本地备份需要共享备份卷，失败尝试产物按运维保留策略清理。

2026-09-29 后续验收已完成真实 worker 子进程强杀及双进程恢复，等待生产租约自然过期，管理员与受限应用角色均通过，见 [运行可靠性验收](runtime-reliability-validation-2026-09-29.md)。这补齐了上述进程级强杀测试，第三方商户及真实对象存储网络验收仍未执行。
