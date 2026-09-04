# 单行查询空结果处理修复

## 问题与范围

2026-09-03 排查任务日志时发现，附件延迟删除任务把空队列的 `sql.ErrNoRows` 作为执行失败，每十分钟重复记录。GoFrame `Scan(&value)` 在查询结果为空、目标为已分配结构体时会返回该错误；后续 `value.Id == 0` 等业务分支因此无法执行。

本次检查项目内数据库 `Scan`、`GetScan`、`Struct`、`QueryRow` 等单行读取，覆盖附件、后台管理、租户、认证授权、会员、内容、短信、监控、配置中心、任务中心及工具代码。列表扫描、JSON/配置反序列化、Redis 扫描和生成代码不做机械替换。

## 修复原则

1. 可选记录、幂等前置查询、空队列：仅将可识别的 `sql.ErrNoRows` 转为无记录，继续原有空结果分支。
2. 必须存在的业务记录：空结果进入既有“不存在”“未授权”等业务错误分支；禁止把缺失记录当作授权或写入成功。
3. 必须返回行的聚合、UPSERT RETURNING、锁定后的不变量：保留失败语义。
4. 只用 `errors.Is` 判断错误链。禁止根据错误消息包含 `sql: no rows in result set` 就忽略错误。
5. 真正的 SQL、连接、权限、转换、事务错误继续上抛；禁止在整个事务出口统一忽略空结果错误。
6. 保留租户条件、软删除条件、行锁、幂等键、影响行数检查和已正确实现的空结果处理。
7. GoFrame 2.10 的 `Model.Scan(&struct)` 会追加 `LIMIT 1`，因此 DML `RETURNING` 使用同一事务的 `TX.GetScan`，不能使用 `Model.Raw(...).Scan(&struct)`。条件更新没有领取到记录属于正常空结果，必须返回行的版本 UPSERT 则继续校验结果。
8. ORM `Scan/GetScan` 的目标必须是结构体或结构体切片，整数、布尔值使用 `Value/GetValue`；标准库 `database/sql.Rows.Scan` 不受此限制。

## 验证计划

- 先补测试，复现附件空队列以及错误消息误判。
- 使用独立临时 PostgreSQL 16 实例测试空结果、有记录、跨租户不可见、SKIP LOCKED 无可领取记录、真实 SQL 错误及业务不存在提示。
- 对修复调用点逐项记录空结果语义，并执行后端全量测试和差异检查。
- API 请求/响应字段、前端页面和 i18n 原则上保持不变：本次恢复已有业务分支，不新增接口能力。
- 不修改表结构、初始化 SQL、生成代码，不清理现有失败日志，不自动重启用户的运行服务。

## 执行记录

### 已修复范围

全文检索与 AST 复核覆盖 `apps/` 中 319 个非生成、非测试 Go 文件的 426 处相关调用。这个数量包括安全的列表读取和非数据库转换，并非问题数量；三处标量扫描改成值读取后，相关调用剩余 423 处。

本轮修改 36 个生产 Go 文件、增加 4 个测试文件，不修改表结构和生成代码。

| 文件或模块 | 调用点及空结果语义 |
| --- | --- |
| `attachment.go`、`attachment_secure.go` | 队列领取：没有任务正常退出；删除不存在附件：幂等返回；缺少历史定位快照：继续原有兼容逻辑；附件不存在：拒绝下载。 |
| `export_task.go` | 空导出队列正常结束；详情和下载缺失返回既有业务错误；领取改用 `TX.GetScan`，避免在 `UPDATE ... RETURNING` 后追加非法 `LIMIT 1`。 |
| `cron.go`、`system_status.go` | 运行、启用不存在的定时任务，以及查询、重试不存在的日志，进入原有“不存在”分支。 |
| `database_maintenance.go` | 不符合归档清理条件或已被其他流程处理的租户，不领取、不清理，不误报执行失败。 |
| `auth.go`、`auth_lock.go`、`user.go` | 缺失账号仍拒绝认证；不存在的锁定记录允许幂等解锁；真实数据库错误不再伪装成密码错误或会话过期。 |
| `middleware/tenant.go`、`middleware/permission.go` | 不存在租户返回 403，已删除账号返回 401，不误报 500，也不放行请求。 |
| `session_version.go` | 导出账号或版本缺失仍拒绝；版本 UPSERT 使用 `TX.GetScan`，保留递增结果和合法性检查。 |
| `data_scope.go`、`dept.go` | 数据权限主体缺失拒绝访问；不存在的上级部门返回业务错误，不能继续构造层级。 |
| `menu.go`、`role.go` | 缺失对象返回原有业务错误；删除菜单时没有剩余子菜单是正常情况。 |
| `member.go`、`member_operations.go` | 等级、分组、头像、菜单、余额、通知、会员会话等缺失记录按原有语义拒绝或幂等退出；尚未签到正常返回未签到。 |
| `cms.go`、`cms_document.go` | 缺失分类、文章、页面、区块、文档返回业务错误；未配置首页时仍允许读取门户其他数据。 |
| `sms.go` | 首次请求没有幂等记录时继续创建；缺失模板、变量返回业务错误；重复删除变量保持幂等。 |
| `monitor_alert.go` | 首次告警没有历史事件时继续创建；没有宿主机健康样本时标记指标不可用，不把无样本当成故障值；缺失事件仍拒绝详情或投递。 |
| `notice.go` | 缺失公告进入原有“不存在”分支。 |
| `commerce.go` | 订单、租户、套餐、发票、合同和支付记录缺失时拒绝；首次退款不存在幂等记录时继续原有创建流程。 |
| `tenant.go`、`tenant_scope.go`、`tenant_package.go` | 缺失租户、套餐返回业务错误；公开配置保留默认域名回退；只识别标准无记录错误，套餐配额读取不吞真正的查询错误。 |
| `tenant_backup.go`、`tenant_migration.go` | 缺失备份进入原有校验；恢复至新租户时允许目标尚不存在；不存在的租户表仍被 RLS 校验拒绝。 |
| `configcenter/access.go`、`catalog.go` | 应用、环境、集群、命名空间、关联和接入令牌缺失时进入原有业务错误，不绕过权限。 |
| `configcenter/client.go` | 指定机房无集群时继续默认机房回退；没有本地或共享命名空间时继续读取另一来源；没有有效灰度发布时回退正式发布。 |
| `configcenter/items.go`、`release.go` | 首次导入没有旧配置时创建；缺失命名空间、发布范围、版本返回原有业务错误；没有基线版本时按原有空基线处理。 |
| `gen.go` | 缺失生成配置或上级菜单进入原有校验；菜单和按钮 ID 使用 `Value`，支持首次创建和重复生成。 |
| `jobcenter/admin_job.go` | 依赖环检查使用 `GetValue().Bool()`，避免将布尔值传给只支持结构体的 `GetScan`；递归 SQL 和租户过滤保持不变。 |

以下调用经复核没有机械替换：列表/切片扫描、JSON 和 Redis 扫描、已有正确空结果处理的 Agent/任务中心调用、必有一行的聚合、会话版本权威读取、已成功锁定/更新后必须存在的执行记录、必须存在的正式发布快照。

### 回归验证

按“先失败、再修复”记录到的真实失败包括：

- 附件空队列、重复删除、缺失业务对象、配置中心回退及首次导入：`sql: no rows in result set`。
- 导出领取和会话版本递增：`RETURNING ... LIMIT 1` 导致 PostgreSQL 语法错误。
- 代码生成菜单 ID：`Scan` 不支持标量目标。
- 缺失租户、账号的 HTTP 请求：原来返回 500，修复后分别返回 403、401。
- 用户信息查询遇到真实数据库错误时，被误报为会话过期；修复后保留数据库错误，由既有响应安全边界脱敏。

已在独立 PostgreSQL 16.8 测试库中分批通过：

- `empty_result_pg_test.go`：空附件队列、重复删除、20 组缺失业务记录、5 组幂等删除、跨租户/行锁跳过/重复领取、真实数据库错误、空导出与归档领取、菜单首次及重复生成、会话版本首次写入及递增。
- `configcenter/empty_result_pg_test.go`：默认机房回退、本地与共享配置分别存在、缺失命名空间、首次及重复导入、灰度回退、缺失发布范围和跨租户拒绝。
- `middleware/empty_result_pg_test.go`：真实 HTTP 请求下的缺失租户和账号拒绝访问。
- `empty_result_test.go`：仅识别 `sql.ErrNoRows` 错误链，不依赖错误文本；AST 检查已声明标量不能传给 ORM `Scan/GetScan`。

已执行：

```bash
cd apps/server
GOCACHE=/tmp/vogo-go-cache go test ./internal/service ./internal/service/configcenter ./internal/service/jobcenter
VOGO_RUN_DB_TESTS=1 VOGO_PG_INTEGRATION_DSN='<独立 PostgreSQL 测试库 DSN>' GOCACHE=/tmp/vogo-go-cache \
  go test ./internal/service ./internal/service/configcenter ./internal/middleware \
  -run '<空结果、幂等删除、队列领取、配置回退、鉴权及 RETURNING/标量读取回归>' -count=1
GOCACHE=/tmp/vogo-go-cache go test ./...
git diff --check
```

最终代码已执行 `go test ./...` 并完整通过。三组 PostgreSQL 回归已在独立 PostgreSQL 16.8 测试库中合并复跑并全部通过，覆盖上方列出的所有空结果、幂等、并发领取、配置回退、鉴权和 ORM 调用边界。

### 边界及交付注意

- 前端 UI、API 请求/响应字段、共享类型、OpenAPI 和 i18n 未变；恢复的是已有业务语义，未运行前端构建和浏览器回归。
- 没有新增表、字段、索引、外键或迁移；未触碰 DAO/DO/entity 生成文件。无需重新初始化数据库。
- 未打包、未重启业务服务，已有失败日志保留。部署新后端后，再观察后续任务日志验证线上生效情况。
- 没有额外主动逻辑；本轮增加的是修复所需的错误分类、正确 ORM 调用与回归保护。
- 本轮独立测试容器 `vogo-empty-result-dswnmy` 已停止，并因启动时设置 `--rm` 自动移除；未操作业务容器。
- 另在构造隔离夹具时观察到 `dbmodel.Public(...).Data(...).Insert()` 的表元数据查询出现 `invalid name syntax`。夹具改用参数化跨 schema 插入后正常；该现象不属于空结果/扫描契约错误，尚未确认真实业务写入路径，未扩大修改公共 schema 模型封装。
