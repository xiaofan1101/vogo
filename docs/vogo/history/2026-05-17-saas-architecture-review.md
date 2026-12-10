# SaaS 架构审查

> 审查基准：当时工作区 `8b80a4671 fix: 加固租户权限边界`。本文保留审查结论和之后两次实现更新，不再随代码更新；现行架构见 [SaaS 架构](../features/tenant/saas-architecture.md)。

## 结论

当前 Vogo 已经具备 SaaS 后台管理系统的基础骨架：租户注册表、共享 schema + `tenant_id` + RLS 隔离、JWT 携带租户标识、租户中间件设置 PostgreSQL RLS 上下文、租户套餐与配额、租户初始化账号与菜单、平台专属菜单权限保护。这条主线是合理的，可以继续作为 SaaS 化基础。

但当前还不是生产级 SaaS 设计闭环，主要问题集中在四类：

- 平台控制面和租户后台仍共用 `/admin` 路由组和部分前端静态路由，依赖硬编码保护规则兜底，长期维护容易漏。
- 权限模型只覆盖部分写接口，GET 查询、数据范围、平台级统计等还没有完整授权矩阵。
- 数据隔离实现方向正确，但 RLS 回归测试、跨租户统计边界还缺生产保障。
- 商业化与运维闭环不足，包括套餐变更传播、配额执行、续费、计费、审计、备份恢复和分布式定时任务。

## 权限模型评价

### 合理点

- 租户身份以 token 为准，避免前端随意切换 tenantId。
- 菜单、角色、权限码都带 `tenant_id`，不会跨租户混用。
- 平台专属权限码前缀 `tenant:`、`dev:` 对普通租户禁用。
- 平台控制路径统一为 `/admin/platform/*`，并对普通租户硬拒绝。
- RLS + `SET LOCAL app.tenant_id` 可以在数据库层兜底 shared schema 的查询隔离。

### 不合理点和风险

| 风险 | 当前表现 | 建议 |
| --- | --- | --- |
| 查询接口授权不足 | `Permission` 主要覆盖 POST 写接口，GET 列表和详情大多只要登录即可访问 | 建立方法 + 路径 + 权限码矩阵，读写都统一校验 |
| 前端为 frontend accessMode | 无 `meta.authority` 的静态路由默认可见，租户可能看到平台页面入口 | 改为 backend 或 mixed，由后端菜单驱动路由；平台路由加角色/权限兜底 |
| 数据范围未落地 | `admin_role.data_scope` 已有字段，但用户、日志、业务列表未按部门/本人收口 | 增加 DataScope 服务，统一生成可组合的查询条件 |
| 平台统计泄露 | Dashboard 查询 `public.tenant` 的总租户数，普通租户也可能看到平台级租户数量 | Dashboard 按 `tenantId` 分平台视图和租户视图 |

## 其他审查意见

- 创建租户流程：这个流程合理，但需要补齐后续闭环：初始密码强制修改、套餐变更同步、删除归档、备份恢复。
- 平台与租户边界：这个边界已经能防住主要水平提权风险，但设计上还不够干净。长期建议把平台控制面与租户后台从路由层、菜单层、权限码层显式拆开。

## 平台控制面设计建议

目标设计应把平台和租户后台显式分层：

```mermaid
flowchart LR
  A["Browser"] --> B["/admin/auth/login"]
  B --> C{"tenantId"}
  C -->|default| D["Platform Console"]
  C -->|tenant_x| E["Tenant Console"]
  D --> F["/admin/platform/tenant/*"]
  D --> G["/admin/platform/gen/*"]
  E --> H["/admin/system/*"]
  E --> I["/admin/business/*"]
  H --> J["TenantResolver + RBAC + DataScope"]
  I --> J
  F --> K["PlatformOnly middleware"]
  G --> K
```

推荐规则：

- 平台控制接口统一进入 `PlatformOnly` 中间件，不再通过散落的路径判断。
- 平台菜单使用 `platform:*` 权限码，租户菜单使用 `system:*`、`monitor:*`、`business:*`。
- 普通租户套餐只能选择租户菜单，不允许引用平台菜单。
- 前端平台控制页面放到 `routes/modules/platform.ts`，租户后台页面继续保留在 `system.ts` 和业务模块中。
- Dashboard 分成平台 Dashboard 和租户 Dashboard。

## 功能完成度

| 模块            | 当前状态 | 说明                                                   |
| --------------- | -------- | ------------------------------------------------------ |
| 租户识别        | 基本完成 | token 租户和 header 租户一致性已加固                   |
| Shared RLS 隔离 | 基本完成 | PostgreSQL 集成测试覆盖强制 RLS 与受限数据库角色       |
| 租户套餐        | 部分完成 | 创建租户时生效，后续套餐变更未传播                     |
| 租户配额        | 基本完成 | 用户数和存储空间可统计，并在关键写操作中强制执行       |
| 租户状态        | 部分完成 | 到期/宽限只读已有中间件思路，需要续费、通知、测试      |
| RBAC            | 部分完成 | 写操作部分覆盖，读权限和数据范围缺失                   |
| 平台权限保护    | 基本完成 | 后端有硬防线，关键写操作按钮已按权限码收口             |
| 会话管理        | 基本完成 | JWT 绑定数据库会话版本；Redis 清理失败不再放行旧会话   |
| 文件管理        | 部分完成 | 本地上传可用，缺对象存储、ACL、扫描、配额强校验        |
| 定时任务        | 部分完成 | 单实例可用，缺分布式锁、执行记录、失败重试             |
| 审计日志        | 部分完成 | 操作/登录日志可用，缺平台租户变更审计和保留策略        |
| API 文档        | 基本完成 | 已生成 OpenAPI/接口契约/权限矩阵，并补前端按钮权限测试 |
| 测试            | 不足     | 需要跨租户、RLS、权限、生命周期集成测试                |

### 2026-05-17 实现更新

本轮已把上表中若干“部分完成/缺失”项推进到可运行闭环：

- 商业化：新增 `tenant_order`、`tenant_payment`、`tenant_invoice`、`tenant_contract`，订单支付支持签名回调和幂等回调键，支付成功后自动续期租户并写入续费记录；租户当前套餐和到期时间只记在 `tenant` 表。
- 商业化支付：新增支付渠道 adapter 配置，支持 `offline/alipay/wechat_pay/generic_hmac` 渠道启用、回调签名密钥和后台手工确认策略（`offline` 为线下收款确认，后台登记收款凭证后开通，不接受回调）；支付宝/微信已接入官方 RSA2/API v3 请求签名、响应验签、异步通知验签、主动查单和原路退款，前端支付确认改为读取启用渠道。
- 租户自助续费：普通租户在「系统管理 / 我的套餐」（`/system/subscription`，权限码 `system:subscription:view/renew/cancel`，所有套餐固定包含、平台租户不显示）查看套餐、到期、配额和本租户订单，按套餐单月价格选择 1/3/6/12 个月申请续费；服务端计算金额，生成线下收款的待支付订单（`tenant_order.order_type = 'renewal'`，同一租户最多一笔，唯一索引 `uk_tenant_order_pending_renewal` 兜底），并给平台管理员发站内信。租户可取消自己待支付的续费申请；平台在商业化页登记收款凭证后按现有付款流程延长到期。已过期、宽限期的只读租户仍可申请和取消续费。线下收款说明是平台级系统配置 `commerce.offlinePaymentInstruction`。
- 支付配置：平台控制面新增支付配置页，配置写入平台租户 `sys_config`，所有支付配置值用信封加密存储（加密主密钥在后台「系统管理 → 系统配置 → 加密主密钥」配置，见 [信封加密设计](../design/2026-12-06-envelope-encryption.md)「主密钥配置」），密文绑定所属配置项；敏感字段只显示是否已配置，不向前端回显明文。
- 商业化工作流：发票新增开具/驳回/作废状态流转，合同新增提交审核、通过、驳回、签署和归档状态流转，后端状态机拒绝非法跨状态操作。
- 电子发票：发票开具支持关联电子文件 URL 和附件 ID，平台前端可查看已开具发票的电子文件入口。
- 商业化风控：新增退款记录和可退金额校验。支付对账暂不提供，以后单独开发。
- 备份恢复：新增 `tenant_backup_record`，支持平台按租户导出 shared schema 中的核心管理数据到 JSON；恢复可覆盖原租户，也可恢复为新租户并重写 `tenant_id`、主键和核心关联字段。
- 备份文件：备份导出改为 `queued/running/success/failed` 异步任务，备份文件可同步到 `local/s3/minio/oss`，下载统一走平台权限保护接口。
- 附件下载：新增附件临时访问地址接口，local 返回受租户权限保护的访问地址，S3/MinIO/OSS 返回带过期时间的预签名下载 URL。
- 删除归档：删除租户前会先生成自动归档备份，避免软删除后缺少可恢复快照。
- 文件存储：附件存储 driver 扩展为 `local`、`s3`、`minio`、`oss`、`cos`（腾讯云 COS）、`us3`（UCloud US3）；对象存储一律经各厂商官方 SDK 访问（`internal/library/objectstore`）：AWS S3 用 aws-sdk-go-v2，MinIO 用 minio-go，阿里云 OSS 用 alibabacloud-oss-go-sdk-v2，腾讯云 COS 用 cos-go-sdk-v5，UCloud US3 用它的 S3 兼容网关加 aws-sdk-go-v2（UCloud 自己的 ufile-gosdk 的分片上传不能跨请求继续）；业务只调用读写、删除、签名下载和分片上传，所有请求走受出站地址策略保护的客户端；OSS、COS 必须填地域，US3 一次上传最大 1 GB；远端删除改为软删除记录 + `sys_attachment_delete_queue` 延迟处理。
- 前端运营台：新增订阅订单、备份恢复入口；租户列表补续费弹窗和续费记录；套餐页补同步预览和同步操作；操作日志补变更前后详情查看（平台审计已并入操作日志）。
- CI：新增当前项目可执行的前端 typecheck、后端 Go 测试、PostgreSQL RLS 集成测试、权限矩阵一致性检查和接口契约生成文件一致性检查。
- API 文档：新增 `docs/vogo/generated/admin-api-contract.md` 和 `docs/vogo/generated/admin-openapi.json`，由 `apps/server/hack/tools/gen-api-contract/main.go` 从 GoFrame 元数据、controller 绑定、路由分组和权限规则生成。
- 初始密码：新增 `must_change_password` 标记和强制改密中间件，租户初始管理员、新建用户、后台重置密码后必须先改密；自助改密后清理在线会话并重新登录。
- 附件清理：新增 `attachment_delete_queue` 定时任务，按租户扫描延迟删除队列并处理 local/S3/MinIO/OSS 远端对象删除。
- 前端按钮权限：关键 SaaS 页面已为套餐、租户、商业化和备份写操作按钮补齐 `v-access:code`，并新增静态单测防止权限码回退。

剩余生产级增强主要是：支付宝/微信真实商户参数、公网回调和沙箱/生产环境联调，生产级密钥管理/KMS，以及云厂商内容安全服务对接。

### 2026-08-30 GoFrame 分层与安全闭环

- 分层：后台接口保持 `api -> controller -> service -> dao`；API DTO 与 Service 内部模型解耦，不再由 Service 依赖 `api` 或 `ghttp`，`dao/do/entity` 继续只由 GoFrame CLI 生成。
- 租户事务：普通数据库请求仍由租户中间件包裹；流式响应、文件/网络/进程/Redis/WebSocket 等长 I/O 路由改为精确豁免，由 Service 在独立短事务内完成租户上下文和数据库快照，提交后再执行外部副作用。
- 运行配置：启用 RLS 后，租户运行配置也必须在独立短事务内读取；影响维护模式、附件驱动、大小、后缀、签名和云凭据的安全配置读取失败时不再静默使用默认值。
- 附件：数据库只保存不可变对象定位信息；下载统一经过权限、数据范围和短时签名，local 文件不再暴露静态目录，S3/MinIO/OSS 请求在事务提交后执行；远端删除继续通过 outbox 重试。
- 审计与日志：请求日志异步有界入队，并递归脱敏密码、Token、密钥、支付配置、任务参数和 Agent 配置；平台证书轮换只记录指纹、有效期等非敏感摘要。
- 大数据导出：用户和会员 CSV 分页写入私有有界临时文件，数据库读取全部成功后才发布 HTTP 响应；每页读取前后及发布前都会复核操作者账号状态和数据库会话版本，单文件和并发数均有限制，失败路径会清理临时文件。分页导出不是数据库时间点快照，并发增删数据时仍可能出现行集变化；需要严格快照语义的报表应改走异步快照任务。
- 会话撤销：后台用户和会员 JWT 绑定数据库权威 `sessionVersion`；禁用、删除、改密和关键身份变化与版本递增在同一事务提交，Redis 只承担在线缓存和尽力清理。Redis 清理失败只会短暂保留失效的在线标记，不会恢复旧令牌权限；主动登出读取 Redis 失败时返回错误且不清 Cookie，避免产生“看似已退出”的假成功。
- 契约文档：OpenAPI、接口契约和 Server 内嵌 `/api.json` 由同一个 AST 生成器生成，避免运行时文档与仓库生成物漂移。`/api.json` 和 `/swagger` 只在非生产模式提供，生产模式（`gf.gmode=product`；未设置时，部署环境中找不到源码文件的二进制按生产模式运行）不绑定这两个地址；`/swagger` 加载的 Redoc 脚本固定版本并带 SRI 校验。
