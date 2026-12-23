# SaaS 架构

平台与租户的整体架构：租户模型、平台和租户怎么共用系统管理、权限链和数据隔离。早期的架构审查结论和后续实现进度见 [SaaS 架构审查](../../history/2026-05-17-saas-architecture-review.md)。

## 实现概览

### 前端

- 主应用：`web/apps/web-antd-vogo`。
- 权限路由：`web/apps/web-antd-vogo/src/preferences.ts` 把 `accessMode` 设为 `backend`，普通租户不会加载平台开发工具菜单。
- 系统管理页面：`web/apps/web-antd-vogo/src/router/routes/modules/system.ts`，包含用户、角色、菜单、部门、岗位、字典、配置、文件、定时任务、通知。
- 平台管理页面：`web/apps/web-antd-vogo/src/router/routes/modules/tenant.ts` 和 `web/apps/web-antd-vogo/src/router/routes/modules/dev.ts`。
- 登录页支持输入 `tenantId`：`web/apps/web-antd-vogo/src/views/_core/authentication/login.vue`。
- 浏览器自动携带[本站 HttpOnly 会话 Cookie](../security/browser-session.md)。写请求还携带本站来源与 CSRF 证明，前端不主动传 `X-Tenant-Id`。

「租户管理」下的六个页面按以下顺序展示。三类业务只用于排序，所有页面均为二级菜单。

| 业务分类 | 二级菜单 |
| --- | --- |
| 租户运营 | 租户列表、套餐管理、订阅订单 |
| 平台配置 | 支付配置、登录应用 |
| 数据维护 | 备份恢复 |

### 后端

- 路由入口是 `server/internal/router/routes.go`（全局中间件）；公开接口在子包 `router/api`，后台管理接口（`/admin/*`）在子包 `router/admin`，按模块分文件。
- 认证链路：`AdminAuth -> TenantResolver -> AccountGuard -> Permission -> OperLog`（租户维护中的写请求在 `TenantResolver` 里拒绝）。
- JWT claims 位于 `server/internal/library/token/jwt.go`，包含 `userId`、`tenantId`、`username`、`sessionId` 和数据库权威 `sessionVersion`。
- 租户解析位于 `server/internal/middleware/tenant.go`：
  - private 模式使用默认租户；
  - SaaS 模式下，已登录请求以 token 中 `tenantId` 为准；
  - 如果请求头 `X-Tenant-Id` 与 token 租户不一致，直接拒绝；
  - 每个请求在事务内设置 `app.tenant_id` 和 `search_path`。
- 权限拦截位于 `server/internal/middleware/permission.go`：
  - 所有后台接口按路由权限矩阵校验；
  - 平台控制接口统一使用 `/admin/platform/*` 并由 `PlatformOnly` 要求 `default` 租户。
- 平台权限保护位于 `server/internal/service/system/access/platform_permission.go`：
  - 非 `default` 租户不能绑定 `tenant:`、`dev:` 前缀权限；
  - 租户套餐不能包含平台控制菜单。

### 数据库

- `public.tenant` 记录租户元数据。
- 租户业务表的父表都在 `shared` schema，按 `tenant_id` 列表分区，每个租户一个分区：租户的分区放在它自己的 schema `tenant_<租户号>` 里，表名与父表相同。租户事务的 `search_path` 先找本租户的 schema，不写 schema 的表名直接落到本租户的分区；父表启用并强制 RLS，按 `tenant_id = current_setting('app.tenant_id', true)` 隔离；分区不启用 RLS（分区里只有本租户的行，启用后关键字搜索等用不上索引），业务代码不写租户 schema 名。分区由 `tenant_partitions.sql` 的数据库函数建删，细则见[数据库开发规范](../../development/database.md)「租户分区」。
- `public.tenant_package` 保存套餐、配额默认值和可用菜单。
- 单租户配额覆盖存在 `public.tenant` 的三列上：`quota_max_users`、`quota_max_storage`（0 表示不限，为空用套餐的值），以及后台限流倍率 `quota_rate_limit_scale`。全站请求限流（`internal/library/ratelimit`）对后台按“租户 + 账号”和“租户”两级计数，租户额度 = 每账号额度 × 倍率；倍率不来自套餐，未配置时为 10（约十个管理员同时满额操作），平台在租户编辑的“配额设置”里可改为 1–1000。倍率在每个服务进程缓存 60 秒（最多 1 万个租户），保存配额后本进程立即失效、其他实例最多晚 60 秒生效；读取失败时按默认倍率计数。
- Server 的 `database.default` 固定使用 `vogo_app` 运行角色。该角色是 `NOSUPERUSER NOBYPASSRLS NOINHERIT NOCREATEROLE NOCREATEDB NOREPLICATION`，因此 shared 表的强制 RLS 对真实请求生效。
- `database.ddl` 只给开发环境的可视化建表用（代码生成在生产模式禁用），使用 `vogo_ddl` 专用登录角色，由 `devtool.sql` 准备，线上不需要。该角色不能直接创建任何数据库对象，只能执行接收结构化字段定义的 `public.vogo_create_visual_table`；它没有数据库/public/shared schema `CREATE`、现有业务表 DML、角色继承或 `SET ROLE` 能力。
- Server 配置里没有数据库超级用户连接；初始化数据库由运维用超级用户手工执行，不经过 Server。
- `public.sql`、`tenant_partitions.sql`、`shared.sql` 由建表账号执行，`roles.sql` 由运维建完表后执行，都不经过 Server；`vogo_app` 只有 public/shared 和各租户分区的数据权限，没有数据库或 schema `CREATE`，建租户、清除租户时只能调用分区函数，由函数以建表账号的身份建删分区。生产启动只连运行账号，并校验它的角色属性、对象权限和角色成员关系，发现可继承或可 `SET ROLE` 的额外权限时拒绝启动。
- 生产启动还会拒绝空的或仓库默认的 `database.default.pass`；GoFrame `link` 配置先由框架解析为连接节点后检查 `Pass`，错误信息只标识配置键，不回显密码或原始连接串。
- `vogo_schema_owner`（`NOLOGIN NOSUPERUSER NOBYPASSRLS NOINHERIT`）只拥有可视化建表的 `SECURITY DEFINER` 函数和它新建的表：没有数据库 `CREATE`，也没有既有业务表的读写权限。函数固定安全 `search_path` 并撤销 `PUBLIC EXECUTE`。
- 可视化建表函数固定在 `shared` schema 建表，独立校验标识符、字段类型和默认值白名单，强制唯一的 `tenant_id varchar(32) NOT NULL`、`ENABLE/FORCE RLS` 及 `USING/WITH CHECK` 租户策略；新表归无登录 owner 所有，`vogo_ddl` 不能后续 `ALTER/DROP`。请求事务的 search_path 是 `shared, public`，所以可视化建表拒绝与 public、pg_catalog 中任何关系同名的表名（建表函数与服务端各检查一次），public 表的读写一律经 `pgmodel.Public/PublicTX` 写明 schema，契约测试禁止直接用 public 表的 DAO。

## 租户模型

### 租户类型

| 租户 | 作用 | 数据位置 | 权限定位 |
| --- | --- | --- | --- |
| `default` | 平台运营方 | 自己的分区（`tenant_default`）+ public 全局表 | 可管理租户、套餐、代码生成、平台统计 |
| 普通租户 | 标准 SaaS 租户 | 自己的分区（`tenant_<租户号>` schema）+ RLS | 管理自己租户内用户、角色、菜单、系统配置和业务数据 |
| private 模式 | 私有化部署 | 默认租户 | 单租户部署，忽略外部租户选择 |

### 创建租户流程

建租户在后台任务里做，不在网页请求里：建一个租户要给每张租户业务表建分区并挂到父表上，耗时约 8.5 毫秒 × 已有租户数，放在请求里租户多了会撞上请求的 30 秒语句上限。排队在 `server/internal/service/tenant/tenant_provision.go`，后台任务在 `tenant_provision_worker.go`：

1. 平台管理员提交租户名称等资料、套餐，可以同时填配额覆盖值（校验和配额接口一样，填了值要有 `tenant:quota` 权限）；租户号不能填（2026-12-16 用户定），由系统用 `crypto/rand` 生成 10 位小写字母和数字（去掉容易看错的 0、o、1、l、i，31 个字符，31¹⁰ ≈ 8.2 × 10¹⁴ 种）。请求里带的租户号只用来编辑已有租户和重新开通，带了不存在的报 `tenant.not_found`。后端照常校验，生成的租户号撞上 `public.tenant` 或创建中的租户（`public.tenant_provision`）时重新生成，最多 5 次，5 次都撞上、或两人同时新增生成到同一个号在排队时撞上主键，记 Error 日志并报 `tenant.id_generation_failed`（「系统没能生成可用的租户编号，请联系研发处理。」）；域名也不能在这两处已被占用。
2. 生成管理员初始密码，只存 bcrypt 哈希；把全部输入写进 `public.tenant_provision`（排队，租户号和域名先占住），记操作日志，立即返回租户号和只显示这一次的初始密码。
3. 后台任务（每 2 秒检查一次，新增、重试时立即检查；多台 Server 时一行只被一台领到）领到这一行，在一个事务里：先排队等别的 Server 正在建的租户提交（一次只有一个租户在挂分区，最多等 10 分钟，`tenancy.LockTenantPartitionsTx`）；写入 `public.tenant` 和新增时填的配额覆盖值；给新租户建好每张租户业务表的分区（`tenancy.EnsureTenantPartitionsTx`）；切换到新租户上下文（本租户 schema、`shared` 和 `public` 的 `search_path` + `app.tenant_id`）；创建默认运行环境、租户管理员账号和员工；按套餐菜单初始化租户菜单、角色和角色菜单关系（内置租户管理员角色对员工邮箱、手机号（字段目录里默认隐藏）可见可编辑，没有隐藏字段）；删掉排队的这一行。租户出现在租户列表里时已经全部建好。
4. 租户号、域名排队后被别的路径用掉这类确定性失败直接标为创建失败；排队超时、锁等待超时、连接断开等按 10 秒、30 秒退避重试，第 3 次仍失败标为创建失败。租户列表上方列出创建中和创建失败的租户和失败原因，失败的可以重试，排队中和失败的可以取消。
5. 重新开通：数据已清除（`archive_status = purged`）的租户可以在租户列表的「已清除的租户」里用原租户号「重新开通」，表单预填原租户号（不能改）和名称，其余照新增填写，提交后走同样的后台建租户；后台任务在同一事务里核对旧租户行仍是已清除的并删掉它，再按新增插入、从零建，不带任何旧数据。以前的备份只能下载，不能恢复到新租户上（见[租户备份任务](tenant-backup.md)）。普通新增用了已清除租户的租户号时提示改用「重新开通」。

### 平台租户与租户生命周期约束

- 平台租户 `default` 没有套餐、没有到期时间、始终启用，数据库约束 `chk_tenant_platform` 兜底。删除、改状态、续费、绑定套餐、下单付款、创建备份和恢复备份都拒绝 `default`（`tenantvalidation.RejectPlatformTenant`）。套餐同步和到期定时任务排除 `default`，配额检查对 `default` 不限（覆盖值仍生效）。
- 编辑租户只改资料、套餐和宽限天数；到期时间只能续费或付款延长，状态只能经改状态接口修改。平台续费直接选续费后的到期日（取界面时区当天最后一秒），要晚于起算时刻（未到期的从原到期时间、已过期或长期有效的从现在算），最多到起算时刻 10 年后的那天；付款按订单月数从起算时刻往后加。两者都在事务内加行锁读取到期时间后核对或计算。续费记录记来源（平台续费或续费订单付款，付款的另记订单号）、原到期、新到期和操作人，延长了多久由页面按到期时间算出；续费弹窗按时间线显示最近 3 条，其余在「查看全部」的抽屉里分页看。
- 宽限天数在 0–365 之间（接口、服务和数据库约束一致）。
- 租户状态只有 1 启用、2 停用、3 已过期。到期任务把到期的启用租户改成已过期（只读，订阅页显示宽限期结束时间），到期时间加宽限天数之后改成停用。原来的状态 4「宽限期」从没自动设置过，2026-12-21 删除。
- 租户使用的套餐必须存在且未删除：新建和更换套餐要求套餐已启用；续费和付款时套餐缺失则拒绝；套餐缺失时配额按拒绝处理，不当作“不限”。删除套餐时，只要还有租户在用（含停用、过期，删除后尚未清除、仍可恢复的归档租户，以及创建中和创建失败的租户）或有待支付订单指向它就拒绝。
- 给租户分配套餐、下单、付款都对套餐行加共享锁，删除套餐先加排他锁再检查引用，两者串行：删除检查之后不会再冒出指向它的租户或订单，付款时总能找到订单的套餐。平台租户不能有订单（约束 `chk_tenant_order_not_platform`），付款回调不会遇到无法履约的平台订单。
- 待支付订单用“关闭订单”（`tenant:commerce:order`）关闭：支付宝、微信渠道先请求渠道关单，再用验签的查单结果确认——渠道没有这笔交易或已关闭才把本地订单标为已关闭；渠道已付款就按付款确认开通（金额必须一致）；渠道仍未关闭、已退款或请求失败时拒绝，订单保持待支付。启用的渠道或停用后仍保留商户号的渠道都要关单。删除租户前必须没有待支付订单（下单对租户行加共享锁、删除先锁租户行再检查），避免租户删除后才到账的付款无法履约。
- 平台专属判断（`platformmenu`）覆盖整棵子树：菜单本身或任一上级是平台专属（`platform:`、`tenant:`、`dev:` 等前缀或平台页面路由）都不下发；套餐保存时要求每个菜单都存在。
- 发票与退款：一张订单所有有效发票（已申请、已开具）合计加上已退款和退款中的金额不超过订单金额，开票和退款两边都按这条校验，订单行锁让两者串行；已开票的部分不能直接退款，要先驳回或作废发票，作废后重新开票只开剩下的金额。已开具的发票不能再改号码和附件。订单列表返回 `canInvoice`（还有可开票金额）和 `canRefund`（还有未退款金额，不扣已开票部分），页面据此显示「申请发票」和「退款」；已全额开票的订单仍可点退款，提交时提示先驳回或作废发票。合同附件、电子发票地址只接受 http/https。

## 系统管理模块如何共用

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

## 权限链

```mermaid
flowchart TD
  A["登录请求携带 tenantId"] --> B["Auth.Login 在指定租户上下文查用户"]
  B --> C["把包含 tenantId、sessionId 和 sessionVersion 的凭据写入 HttpOnly Cookie"]
  C --> D["AdminAuth 校验 Cookie 中的凭据和 Redis 在线标记"]
  D --> E["TenantResolver 校验 token tenantId 与 X-Tenant-Id 一致"]
  E --> F["设置 app.tenant_id 和 search_path"]
  F --> G["AccountGuard 校验数据库会话版本和账号状态"]
  G --> H["Permission 校验平台路由和接口权限码"]
  H --> I["Service 层按当前租户读写数据"]
```

## 数据隔离

### Shared 模式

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

### 不支持独立 schema

系统上线前已下线独立 schema 模式，只支持共享模式：租户表、迁移、备份恢复和数据清理都只面向 `shared` schema，不再按租户创建或遍历 `tenant_xxx` schema。跨租户统计不能依赖当前 search_path，需要平台专用查询层。

## 设计原则

后续开发需要坚持以下原则：

1. 租户身份只从可信上下文读取：登录时可提交 `tenantId`，登录后只能信 token。
2. 平台控制面必须后端硬隔离：前端隐藏只是体验，不是安全边界。
3. 每张租户表都要有 `tenant_id`，shared 表必须启用 RLS。
4. 所有读写接口都要进入同一套权限矩阵。
5. 数据范围必须在 Service 查询层统一收口，不能散落在页面或 controller。
6. Dashboard、监控、统计必须区分平台视角和租户视角。
7. 会话、Token、在线用户必须能精确失效，不能只判断用户是否在线。
