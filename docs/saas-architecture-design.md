# Vogo SaaS 架构设计与审查

> 审查基准：当前工作区 `8b80a4671 fix: 加固租户权限边界`。

## 1. 结论

当前 Vogo 已经具备 SaaS 后台管理系统的基础骨架：租户注册表、共享 schema + 独立 schema 混合隔离、JWT 携带租户标识、租户中间件设置 PostgreSQL RLS 上下文、租户套餐与配额、租户初始化账号与菜单、平台专属菜单权限保护。这条主线是合理的，可以继续作为 SaaS 化基础。

但当前还不是生产级 SaaS 设计闭环，主要问题集中在四类：

- 平台控制面和租户后台仍共用 `/admin` 路由组和部分前端静态路由，依赖硬编码保护规则兜底，长期维护容易漏。
- 权限模型只覆盖部分写接口，GET 查询、数据范围、平台级统计等还没有完整授权矩阵。
- 数据隔离实现方向正确，但 isolated schema 的迁移、RLS 回归测试、跨租户统计边界还缺生产保障。
- 商业化与运维闭环不足，包括套餐变更传播、配额执行、续费、计费、审计、备份恢复和分布式定时任务。

## 2. 当前实现概览

### 2.1 前端

- 主应用：`apps/web-antd-vogo`。
- 权限路由：`packages/@core/preferences/src/config.ts` 当前 `accessMode` 为 `backend`，普通租户不会加载平台开发工具菜单。
- 系统管理页面：`apps/web-antd-vogo/src/router/routes/modules/system.ts`，包含用户、角色、菜单、部门、岗位、字典、配置、文件、定时任务、通知。
- 平台管理页面：`apps/web-antd-vogo/src/router/routes/modules/tenant.ts` 和 `apps/web-antd-vogo/src/router/routes/modules/dev.ts`。
- 登录页支持输入 `tenantId`：`apps/web-antd-vogo/src/views/_core/authentication/login.vue`。
- 请求头只发送 `Authorization` 和语言，不再由前端主动传 `X-Tenant-Id`，符合“已登录请求以 token 租户为准”的安全方向。

### 2.2 后端

- 路由统一在 `apps/server/internal/cmd/cmd.go` 注册，后台管理入口为 `/admin/*`。
- 认证链路：`AdminAuth -> TenantResolver -> MaintenanceGuard -> AccountGuard -> Permission -> OperLog`。
- JWT claims 位于 `apps/server/utility/jwt.go`，包含 `userId`、`tenantId`、`username`、`roleIds`、`sessionId` 和数据库权威 `sessionVersion`。
- 租户解析位于 `apps/server/internal/middleware/tenant.go`：
  - private 模式使用默认租户；
  - SaaS 模式下，已登录请求以 token 中 `tenantId` 为准；
  - 如果请求头 `X-Tenant-Id` 与 token 租户不一致，直接拒绝；
  - 每个请求在事务内设置 `app.tenant_id` 和 `search_path`。
- 权限拦截位于 `apps/server/internal/middleware/permission.go`：
  - 所有后台接口按路由权限矩阵校验；
  - 平台控制接口统一使用 `/admin/platform/*` 并由 `PlatformOnly` 要求 `default` 租户。
- 平台权限保护位于 `apps/server/internal/service/system/platform_permission.go`：
  - 非 `default` 租户不能绑定 `tenant:`、`dev:` 前缀权限；
  - 租户套餐不能包含平台控制菜单。

### 2.3 数据库

- `public.tenant` 记录租户元数据和 schema 模式。
- `shared` schema 存放共享模式租户表，表级 RLS 通过 `tenant_id = current_setting('app.tenant_id', true)` 隔离。
- `tenant_xxx` schema 用于独立租户，创建租户时复制 shared 表结构。
- `public.tenant_package` 保存套餐、配额默认值和可用菜单。
- `public.tenant_quota` 保存单租户配额覆盖：`max_users`、`max_storage`（0 表示不限），以及后台限流倍率 `rate_limit_scale`。全站请求限流（`internal/security/ratelimit`）对后台按“租户 + 账号”和“租户”两级计数，租户额度 = 每账号额度 × 倍率；倍率不来自套餐，未配置时为 10（约十个管理员同时满额操作），平台在租户编辑的“配额设置”里可改为 1–1000。倍率在每个服务进程缓存 60 秒（最多 1 万个租户），保存配额后本进程立即失效、其他实例最多晚 60 秒生效；读取失败时按默认倍率计数。
- Server 的 `database.default` 固定使用 `vogo_app` 运行角色。该角色是 `NOSUPERUSER NOBYPASSRLS NOINHERIT NOCREATEROLE NOCREATEDB NOREPLICATION`，因此 shared 表的强制 RLS 对真实请求生效。
- `database.ddl` 使用 `vogo_ddl` 专用登录角色。该角色不能直接创建任何数据库对象，只能执行接收结构化字段定义的 `public.vogo_create_visual_table`；它没有数据库/public/shared/isolated schema `CREATE`、现有业务表 DML、角色继承或 `SET ROLE` 能力。
- `database.admin` 保留独立的 PostgreSQL 管理账号，只用于离线初始化和迁移，不能作为请求默认连接或在线 DDL 连接。
- `public.sql`、`shared.sql` 必须由管理账号执行；`vogo_app` 只有 public/shared 数据权限，不再具有数据库或 schema `CREATE`。生产启动会同时校验 `vogo_app`、`vogo_ddl` 的角色属性、对象权限和角色成员关系，发现可继承或可 `SET ROLE` 的额外权限时拒绝启动。
- 生产启动还会拒绝空的或仓库默认的 `database.default.pass`、`database.ddl.pass`；GoFrame `link` 配置先由框架解析为连接节点后检查 `Pass`，错误信息只标识配置键，不回显密码或原始连接串。
- isolated schema 通过 `vogo_schema_owner`（`NOLOGIN NOSUPERUSER NOBYPASSRLS NOINHERIT`）拥有的 `SECURITY DEFINER` 函数，在原租户事务内初始化。函数固定安全 `search_path`、校验已登记租户，并撤销 `PUBLIC EXECUTE`，因此元数据和 schema DDL 仍保持原子性。
- 可视化建表函数独立校验 schema、标识符、字段类型和默认值白名单，强制唯一的 `tenant_id varchar(32) NOT NULL`、`ENABLE/FORCE RLS` 及 `USING/WITH CHECK` 租户策略；新表归无登录 owner 所有，`vogo_ddl` 不能后续 `ALTER/DROP`。shared 新表会被之后创建的 isolated 租户复制；已经存在的 isolated 租户需显式选择其 schema 建表。请求事务的 search_path 是“租户 schema, public”，所以可视化建表拒绝与 public、pg_catalog 中任何关系同名的表名（建表函数与服务端各检查一次），public 表的读写一律经 `dbmodel.Public/PublicTX` 写明 schema，契约测试禁止直接用 public 表的 DAO。

## 3. 租户模型

### 3.1 租户类型

| 租户              | 作用             | 数据位置                                               | 权限定位                                           |
| ----------------- | ---------------- | ------------------------------------------------------ | -------------------------------------------------- |
| `default`         | 平台运营方       | shared schema 中 `tenant_id='default'` + public 全局表 | 可管理租户、套餐、代码生成、平台统计               |
| 普通租户 shared   | 标准 SaaS 租户   | shared schema + RLS                                    | 管理自己租户内用户、角色、菜单、系统配置和业务数据 |
| 普通租户 isolated | 高隔离 SaaS 租户 | `tenant_xxx` schema                                    | 同普通租户，物理 schema 隔离                       |
| private 模式      | 私有化部署       | 默认租户                                               | 单租户部署，忽略外部租户选择                       |

### 3.2 创建租户流程

当前创建租户的实现位于 `apps/server/internal/service/tenant/tenant.go`：

1. 平台管理员提交租户信息、套餐、schema 模式。
2. 后端写入 `public.tenant`。
3. isolated 模式下在同一事务调用受限 `SECURITY DEFINER` 函数，创建 `tenant_xxx` schema、复制 shared 表结构并启用强制 RLS。
4. 切换到新租户上下文。
5. 创建租户管理员账号。
6. 按套餐菜单初始化租户菜单、角色和角色菜单关系。
7. 返回初始管理员密码。

这个流程合理，但需要补齐后续闭环：初始密码强制修改、套餐变更同步、schema 版本迁移、删除归档、备份恢复。

### 3.3 平台租户与租户生命周期约束

- 平台租户 `default` 没有套餐、没有到期时间、始终启用，数据库约束 `chk_tenant_platform` 兜底。删除、改状态、续费、绑定套餐、下单付款、备份导出和恢复都拒绝 `default`（`tenantvalidation.RejectPlatformTenant`）；套餐同步和到期定时任务排除 `default`，配额检查对 `default` 不限（覆盖值仍生效）。
- 编辑租户只改资料、套餐和宽限天数；到期时间只能续费或付款延长，状态只能经改状态接口修改。续费和付款都在事务内加行锁读取到期时间后计算。
- 宽限天数在 0–365 之间（接口、服务和数据库约束一致）。
- 租户使用的套餐必须存在且未删除：新建和更换套餐要求套餐已启用；续费和付款时套餐缺失则拒绝；套餐缺失时配额按拒绝处理，不当作“不限”。删除套餐时，只要还有租户在用（含停用、过期，以及删除后尚未清除、仍可恢复的归档租户）或有待支付订单指向它就拒绝。
- 给租户分配套餐、下单、付款都对套餐行加共享锁，删除套餐先加排他锁再检查引用，两者串行：删除检查之后不会再冒出指向它的租户或订单，付款时总能找到订单的套餐。平台租户不能有订单（约束 `chk_tenant_order_not_platform`），付款回调不会遇到无法履约的平台订单。
- 待支付订单用“关闭订单”（`tenant:commerce:order`）关闭：支付宝、微信渠道先请求渠道关单，再用验签的查单结果确认——渠道没有这笔交易或已关闭才把本地订单标为已关闭；渠道已付款就按付款确认开通（金额必须一致）；渠道仍未关闭、已退款或请求失败时拒绝，订单保持待支付。启用的渠道或停用后仍保留商户号的渠道都要关单。删除租户前必须没有待支付订单（下单对租户行加共享锁、删除先锁租户行再检查），避免租户删除后才到账的付款无法履约。
- 平台专属判断（`platformmenu`）覆盖整棵子树：菜单本身或任一上级是平台专属（`platform:`、`tenant:`、`dev:` 等前缀或平台页面路由）都不下发；套餐保存时要求每个菜单都存在。
- 发票：一张订单所有有效发票（已申请、已开具）合计加上已退款和退款中的金额不超过订单金额；已开具的发票不能再改号码和附件。合同附件、电子发票地址只接受 http/https。

## 4. 系统管理模块如何共用

当前平台的系统管理模块和租户的系统管理模块是“共用功能模块，不共用数据视图”。

- 前端共用同一套 `/system/*` 页面。
- 后端共用同一套 `/admin/user`、`/admin/role`、`/admin/menu`、`/admin/dept`、`/admin/config` 等接口。
- 数据隔离靠 JWT 中的 `tenantId` 和 `TenantResolver` 设置的事务级租户上下文完成。
- 权限分配靠租户自己的 `admin_role`、`admin_menu`、`admin_role_menu` 完成。
- 平台控制功能不是系统管理的一部分，前端通过 `/tenant/*`、`/dev/*` 菜单呈现，后端统一通过 `/admin/platform/*` 接口硬隔离。可视化建表只绑定 `/admin/platform/gen/create-table`。代码生成（`/admin/platform/gen/*`）会改写服务器上的源码、执行 `gf gen dao` 并建表，只在开发环境可用：生产模式（`GF_GMODE` 为 `product` 或 `production`）下接口一律拒绝，`/dev/*` 菜单也不下发，代码在开发环境生成后随版本发布。

也就是说：

- `default` 登录后看到的是平台租户自己的系统管理数据，并额外可以访问租户管理、代码生成等平台控制功能。
- 普通租户登录后看到的是自己租户内的用户、角色、菜单、配置、日志等数据。
- 普通租户即使伪造 `X-Tenant-Id`，中间件也会要求它与 token 中 `tenantId` 一致，否则拒绝。
- 普通租户不会从后端菜单获得 `/tenant/*`、`/dev/*` 页面；即使手工构造平台 API，也会被 `PlatformOnly` 拒绝。

这个边界已经能防住主要水平提权风险，但设计上还不够干净。长期建议把平台控制面与租户后台从路由层、菜单层、权限码层显式拆开。

## 5. 权限模型

### 5.1 当前权限链

```mermaid
flowchart TD
  A["登录请求携带 tenantId"] --> B["Auth.Login 在指定租户上下文查用户"]
  B --> C["生成包含 tenantId、roleIds、sessionId 和 sessionVersion 的 AccessToken"]
  C --> D["AdminAuth 解析 token 并校验 Redis 在线标记"]
  D --> E["TenantResolver 校验 token tenantId 与 X-Tenant-Id 一致"]
  E --> F["设置 app.tenant_id 和 search_path"]
  F --> G["AccountGuard 校验数据库会话版本和账号状态"]
  G --> H["Permission 校验平台路由和接口权限码"]
  H --> I["Service 层按当前租户读写数据"]
```

### 5.2 合理点

- 租户身份以 token 为准，避免前端随意切换 tenantId。
- 菜单、角色、权限码都带 `tenant_id`，不会跨租户混用。
- 平台专属权限码前缀 `tenant:`、`dev:` 对普通租户禁用。
- 平台控制路径统一为 `/admin/platform/*`，并对普通租户硬拒绝。
- RLS + `SET LOCAL app.tenant_id` 可以在数据库层兜底 shared schema 的查询隔离。

### 5.3 不合理点和风险

| 风险                       | 当前表现                                                                                          | 建议                                                                               |
| -------------------------- | ------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| 查询接口授权不足           | `Permission` 主要覆盖 POST 写接口，GET 列表和详情大多只要登录即可访问                             | 建立方法 + 路径 + 权限码矩阵，读写都统一校验                                       |
| 前端为 frontend accessMode | 无 `meta.authority` 的静态路由默认可见，租户可能看到平台页面入口                                  | 改为 backend 或 mixed，由后端菜单驱动路由；平台路由加角色/权限兜底                 |
| 数据范围未落地             | `admin_role.data_scope` 已有字段，但用户、日志、业务列表未按部门/本人收口                         | 增加 DataScope 服务，统一生成可组合的查询条件                                      |
| 平台统计泄露               | Dashboard 查询 `public.tenant` 的总租户数，普通租户也可能看到平台级租户数量                       | Dashboard 按 `tenantId` 分平台视图和租户视图                                       |

## 6. 数据隔离设计

### 6.1 Shared 模式

shared 模式使用统一 schema，所有租户表有 `tenant_id` 字段，并启用 PostgreSQL RLS：

```sql
ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation_admin_user ON shared.admin_user
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
```

请求进入后，中间件在同一个数据库事务里执行：

```sql
SELECT set_config('app.tenant_id', $1, true);
SET LOCAL search_path TO shared, public;
```

这是合理的安全边界，关键是业务查询必须在该事务上下文内执行，并且测试要覆盖“没有设置租户上下文时读不到其他租户数据”。

### 6.2 Isolated 模式

isolated 模式创建 `tenant_xxx` schema，并设置：

```sql
SET LOCAL search_path TO tenant_xxx, public;
```

当前创建 schema 时通过：

```sql
CREATE TABLE IF NOT EXISTS tenant_xxx.table (LIKE shared.table INCLUDING ALL)
```

这个实现能快速复制表结构，但仍有几个生产问题：

- 新迁移需要同步应用到所有 isolated schema。
- 表注释、策略、触发器、扩展对象、未来外键关系需要明确复制策略。
- schema 删除、归档、备份和恢复没有流程。
- 跨租户统计不能依赖当前 search_path，需要平台专用查询层。

建议把 isolated schema 看成“每租户一套可迁移数据库对象”，引入 `tenant_schema_version` 表和迁移执行器。

## 7. 平台控制面设计建议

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

## 8. 功能完成度

| 模块            | 当前状态 | 说明                                                   |
| --------------- | -------- | ------------------------------------------------------ |
| 租户识别        | 基本完成 | token 租户和 header 租户一致性已加固                   |
| Shared RLS 隔离 | 基本完成 | PostgreSQL 集成测试覆盖强制 RLS 与受限数据库角色       |
| Isolated schema | 部分完成 | 创建可用，迁移和生命周期未闭环                         |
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

### 8.1 2026-05-17 实现更新

本轮已把上表中若干“部分完成/缺失”项推进到可运行闭环：

- 商业化：新增 `tenant_subscription`、`tenant_order`、`tenant_payment`、`tenant_invoice`、`tenant_contract`，订单支付支持签名回调和幂等回调键，支付成功后自动续期租户并写入续费记录。
- 商业化支付：新增支付渠道 adapter 配置，支持 `offline/alipay/wechat_pay/generic_hmac` 渠道启用、回调签名密钥和后台手工确认策略（`offline` 为线下收款确认，后台登记收款凭证后开通，不接受回调）；支付宝/微信已接入官方 RSA2/API v3 请求签名、响应验签、异步通知验签、主动查单和原路退款，前端支付确认改为读取启用渠道。
- 支付配置：平台控制面新增支付配置页，配置写入平台租户 `sys_config`，所有支付配置值使用 AES-GCM 加密存储，AES Key 暂由配置文件 `payment.configAesKey` 明文提供，生产模式拒绝仓库默认密钥，密文绑定所属配置项；敏感字段只显示是否已配置，不向前端回显明文。
- 商业化工作流：发票新增开具/驳回/作废状态流转，合同新增提交审核、通过、驳回、签署和归档状态流转，后端状态机拒绝非法跨状态操作。
- 电子发票：发票开具支持关联电子文件 URL 和附件 ID，平台前端可查看已开具发票的电子文件入口。
- 商业化风控：新增退款记录和可退金额校验，新增支付本地对账记录，平台可触发对账并查看异常数量。
- 备份恢复：新增 `tenant_backup_record`，支持平台按租户导出 shared/isolated 核心管理数据到 JSON；恢复可覆盖原租户，也可恢复为新租户并重写 `tenant_id`、主键和核心关联字段。
- 备份文件：备份导出改为 `queued/running/success/failed` 异步任务，备份文件可同步到 `local/s3/minio/oss`，下载统一走平台权限保护接口。
- 附件下载：新增附件临时访问地址接口，local 返回受租户权限保护的访问地址，S3/MinIO/OSS 返回带过期时间的预签名下载 URL。
- 删除归档：删除租户前会先生成自动归档备份，避免软删除后缺少可恢复快照。
- 文件存储：附件存储 driver 扩展为 `local`、`s3`、`minio`、`oss`，远端删除改为软删除记录 + `sys_attachment_delete_queue` 延迟处理。
- 前端运营台：新增订阅订单、备份恢复入口；租户列表补续费弹窗和续费记录；套餐页补同步预览和同步操作；平台审计补 before/after 详情查看。
- CI：新增当前项目可执行的前端 typecheck、后端 Go 测试、PostgreSQL RLS 集成测试、权限矩阵一致性检查和接口契约生成文件一致性检查。
- API 文档：新增 `docs/generated/admin-api-contract.md` 和 `docs/generated/admin-openapi.json`，由 `apps/server/hack/gen_api_contract.go` 从 GoFrame 元数据、controller 绑定、路由分组和权限规则生成。
- 初始密码：新增 `must_change_password` 标记和强制改密中间件，租户初始管理员、新建用户、后台重置密码后必须先改密；自助改密后清理在线会话并重新登录。
- 附件清理：新增 `attachment_delete_queue` 定时任务，按租户扫描延迟删除队列并处理 local/S3/MinIO/OSS 远端对象删除。
- 前端按钮权限：关键 SaaS 页面已为套餐、租户、商业化和备份写操作按钮补齐 `v-access:code`，并新增静态单测防止权限码回退。

剩余生产级增强主要是：支付宝/微信真实商户参数、公网回调和沙箱/生产环境联调，生产级密钥管理/KMS，以及云厂商内容安全服务对接。

### 8.2 2026-08-30 GoFrame 分层与安全闭环

- 分层：后台接口保持 `api -> controller -> service -> dao`；API DTO 与 Service 内部模型解耦，不再由 Service 依赖 `api` 或 `ghttp`，`dao/do/entity` 继续只由 GoFrame CLI 生成。
- 租户事务：普通数据库请求仍由租户中间件包裹；流式响应、文件/网络/进程/Redis/WebSocket 等长 I/O 路由改为精确豁免，由 Service 在独立短事务内完成租户上下文和数据库快照，提交后再执行外部副作用。
- 运行配置：启用 RLS 后，租户运行配置也必须在独立短事务内读取；影响维护模式、附件驱动、大小、后缀、签名和云凭据的安全配置读取失败时不再静默使用默认值。
- 附件：数据库只保存不可变对象定位信息；下载统一经过权限、数据范围和短时签名，local 文件不再暴露静态目录，S3/MinIO/OSS 请求在事务提交后执行；远端删除继续通过 outbox 重试。
- 审计与日志：请求日志异步有界入队，并递归脱敏密码、Token、密钥、支付配置、任务参数和 Agent 配置；平台证书轮换只记录指纹、有效期等非敏感摘要。
- 大数据导出：用户和会员 CSV 分页写入私有有界临时文件，数据库读取全部成功后才发布 HTTP 响应；每页读取前后及发布前都会复核操作者账号状态和数据库会话版本，单文件和并发数均有限制，失败路径会清理临时文件。分页导出不是数据库时间点快照，并发增删数据时仍可能出现行集变化；需要严格快照语义的报表应改走异步快照任务。
- 会话撤销：后台用户和会员 JWT 绑定数据库权威 `sessionVersion`；禁用、删除、改密和关键身份变化与版本递增在同一事务提交，Redis 只承担在线缓存和尽力清理。Redis 清理失败只会短暂保留失效的在线标记，不会恢复旧令牌权限；主动登出读取 Redis 失败时返回错误且不清 Cookie，避免产生“看似已退出”的假成功。
- 契约文档：OpenAPI、接口契约和 Server 内嵌 `/api.json` 由同一个 AST 生成器生成，避免运行时文档与仓库生成物漂移。`/api.json` 和 `/swagger` 只在非生产模式提供，生产模式（`gf.gmode=product`；未设置时，部署环境中找不到源码文件的二进制按生产模式运行）不绑定这两个地址；`/swagger` 加载的 Redoc 脚本固定版本并带 SRI 校验。

## 9. 目标原则

后续开发需要坚持以下原则：

1. 租户身份只从可信上下文读取：登录时可提交 `tenantId`，登录后只能信 token。
2. 平台控制面必须后端硬隔离：前端隐藏只是体验，不是安全边界。
3. 每张租户表都要有 `tenant_id`，shared 表必须启用 RLS。
4. 所有读写接口都要进入同一套权限矩阵。
5. 数据范围必须在 Service 查询层统一收口，不能散落在页面或 controller。
6. isolated schema 不是复制一次就结束，必须纳入迁移、备份、删除和版本检查。
7. Dashboard、监控、统计必须区分平台视角和租户视角。
8. 会话、Token、在线用户必须能精确失效，不能只判断用户是否在线。
