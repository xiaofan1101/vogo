# Vogo SaaS 实现文档与开发需求

> 本文承接 `docs/saas-architecture-design.md`，用于把 SaaS 化审查结论拆成可开发、可验收的需求清单。

## 1. 优先级定义

| 优先级 | 含义                   | 处理原则                         |
| ------ | ---------------------- | -------------------------------- |
| P0     | 安全边界和水平提权风险 | 必须优先开发，未完成不建议上线   |
| P1     | SaaS 生产闭环          | 影响正式商用和运维效率           |
| P2     | 商业化和运营能力       | 支撑套餐、续费、计费、通知、审计 |
| P3     | 体验和扩展能力         | 提升易用性、可维护性和开发效率   |

## 2. P0 开发需求

### P0-1 后端权限矩阵覆盖所有管理接口

**问题**：当前权限中间件主要校验部分 POST 写接口，GET 列表、详情、统计接口没有完整权限码校验。

**目标**：建立统一的 `method + path -> permission code` 注册表，读写接口都要明确授权。

**开发范围**：

- 后端新增权限规则注册结构，覆盖 `/admin/user`、`/admin/role`、`/admin/menu`、`/admin/dept`、`/admin/post`、`/admin/dict-*`、`/admin/config`、`/admin/attachment`、`/admin/cron`、`/admin/notice`、`/admin/monitor`、`/admin/dashboard`、`/admin/tenant`、`/admin/gen`。
- 数据种子补齐 `*:list`、`*:query`、`*:detail`、`*:export` 等读权限码。
- 前端按钮权限和后端权限码保持一致。
- 未配置权限规则的受保护接口默认拒绝，避免漏配变成放行。

**验收标准**：

- 普通角色没有 `system:user:list` 时不能访问用户列表。
- 普通角色没有 `monitor:server:view` 时不能访问服务监控。
- 普通租户即使有同名权限码，也不能访问平台 `/admin/tenant/*` 和 `/admin/gen/*`。
- 单元测试覆盖 route -> permission code 映射。

### P0-2 Token 增加 sessionId/jti 并与 Redis 会话一致

**问题**：当前在线会话 key 是 `online:{tenantId}:{userId}`，认证时只判断 key 是否存在。同一用户重新登录后，旧 access token 仍可能因为在线 key 存在而继续通过。

**目标**：AccessToken 和 RefreshToken 都绑定 sessionId，认证中间件必须校验 token sessionId 与 Redis 当前 sessionId 一致。

**开发范围**：

- JWT claims 新增 `SessionId` 或标准 `jti`。
- 登录时生成 sessionId，保存到 Redis 会话。
- AccessToken 和 RefreshToken 都写入同一个 sessionId。
- `AdminAuth` 解析 token 后调用 `Online().MatchSession(tenantId, userId, sessionId)`。
- 踢出、退出登录、修改密码、禁用用户、删除用户时删除或轮换 session。
- RefreshToken 刷新 access token 时也要校验 sessionId。

**验收标准**：

- 用户 A 登录两次后，第一次登录拿到的 access token 立即失效。
- 踢出在线用户后，access token 和 refresh token 都失效。
- 修改密码后，旧 token 全部失效。

**当前实现补充**：

- 新增 `admin_user.must_change_password`，租户初始管理员、新建用户和后台重置密码都会标记为必须改密。
- 登录和用户信息返回 `mustChangePassword`，前端强制进入个人中心改密页。
- 后端新增 `ForcePasswordChange` 中间件，未改初始密码前仅允许用户信息、权限码、菜单、退出和改密接口。
- 自助改密成功后清除当前在线会话，前端回到登录页，避免旧 token 继续使用。

### P0-3 平台 Dashboard 与租户 Dashboard 分离

**问题**：当前 Dashboard 会查询 `public.tenant` 的总租户数，普通租户也可能看到平台级统计。

**目标**：根据 `tenantId` 返回不同 Dashboard 数据。

**开发范围**：

- `tenantId == default` 返回平台 Dashboard：租户总数、活跃租户、到期租户、全平台用户概览。
- 普通租户返回租户 Dashboard：本租户用户、在线人数、今日登录、通知/任务概览，不返回租户总数。
- 前端 `apps/web-antd-vogo/src/views/dashboard/analytics` 根据返回字段展示，不把平台字段硬编码到租户视图。

**验收标准**：

- 普通租户响应中不包含 `tenantTotal` 或该字段恒为空。
- 平台账号能看到平台统计。
- 有测试覆盖 default 与普通租户两种响应。

### P0-4 前端权限模式改为 backend 或 mixed

**问题**：当前 `accessMode: 'frontend'`，无 `meta.authority` 的动态路由默认可见，租户可能看到平台页面入口。

**目标**：菜单和路由以服务端菜单为准，前端静态路由只作为组件映射。

**开发范围**：

- 将 `packages/@core/preferences/src/config.ts` 的 `accessMode` 调整为 `backend` 或 `mixed`。
- 确保 `/admin/menu/all` 返回的菜单只来自当前租户角色。
- 平台菜单只出现在 `default` 租户。
- 前端保留静态 component import map，但菜单展示由后端控制。

**验收标准**：

- 普通租户登录后不显示“租户管理”和“开发工具”入口。
- 直接输入 `/tenant/list` 时，前端进入 403 或后端返回无权限。
- 平台账号正常显示平台菜单。

### P0-5 数据范围 DataScope 落地

**问题**：`admin_role.data_scope` 已定义，但列表查询没有按本部门、部门及下级、本人过滤。

**目标**：租户内除了菜单权限，还要有行级业务数据权限。

**开发范围**：

- 新增 `DataScope` 服务，根据当前用户角色计算最大数据范围。
- 支持 `all`、`dept`、`deptAndChildren`、`self`。
- 用户列表、操作日志、登录日志、通知、未来业务表统一接入。
- 给 Service 层提供可组合 SQL 条件，不在 controller 拼接。

**验收标准**：

- `self` 角色只能看到自己创建或归属自己的数据。
- `dept` 角色只能看到本部门数据。
- `deptAndChildren` 能包含下级部门。
- 超级管理员或 `all` 范围不受限制，但仍不能跨租户。

## 3. P1 开发需求

### P1-1 isolated schema 迁移编排

**目标**：所有 isolated 租户 schema 能跟随版本化 SQL 迁移。

**开发范围**：

- 新增 `public.tenant_schema_version`。
- 迁移执行器按租户 schema 执行 schema-scoped migration。
- shared migration 和 isolated migration 分开管理。
- 启动时或发布脚本中检查 schema 版本一致性。

**验收标准**：

- 创建 isolated 租户后记录初始版本。
- 新增租户表字段时，shared 和所有 isolated schema 都能升级。
- 迁移失败时记录失败租户和错误，不能静默跳过。

### P1-2 套餐变更传播

**目标**：平台修改套餐菜单或配额后，可以选择同步到已关联租户。

**开发范围**：

- 套餐保存时记录版本号。
- 增加“预览影响租户”接口。
- 增加“同步菜单权限到租户”任务。
- 新增菜单只增不删，删除菜单需要二次确认并处理租户角色已绑定权限。

**验收标准**：

- 修改套餐后可看到受影响租户数量。
- 同步后租户菜单范围与套餐一致。
- 平台权限菜单不会被同步给普通租户。

### P1-3 配额强制执行

**目标**：配额不只是展示，还要在关键写操作中强制拦截。

**开发范围**：

- 用户创建前校验 `max_users`。
- 附件上传前校验 `max_storage`。
- 已引入应用管理模块，创建应用前校验 `max_apps`。
- 到达 80%、90%、100% 阈值时产生通知。

**验收标准**：

- 超过用户数配额不能新增用户。
- 超过存储配额不能上传附件。
- 0 表示不限制。
- 平台覆盖配额优先于套餐默认值。

### P1-4 租户生命周期闭环

**目标**：从创建、启用、到期、宽限、停用、续费、删除到归档形成闭环。

**开发范围**：

- 续期接口和续期记录表。
- 到期前通知任务。
- 到期后进入只读。
- 宽限期后停用。
- 删除租户时支持软删除、归档、延迟清理 schema。

**验收标准**：

- 到期状态下 GET 可访问，写操作拒绝。
- 续费后恢复启用。
- default 租户不可删除、不可停用。
- isolated 租户删除时不会立即误删数据，必须有归档策略。

### P1-5 PostgreSQL 集成测试

**目标**：用真实 PostgreSQL 验证 RLS、search_path、权限和租户边界。

**开发范围**：

- 测试库迁移初始化。
- 构造 default、shared tenant、isolated tenant。
- 覆盖登录、列表、写入、平台接口拒绝、header/token 不一致拒绝。
- 覆盖 RLS 未设置上下文时的行为。

**验收标准**：

- tenant A token 读不到 tenant B 用户、菜单、附件、日志。
- tenant A token + `X-Tenant-Id: tenant_b` 被拒绝。
- 普通租户访问 `/admin/tenant/list` 被拒绝。
- isolated tenant 的查询走自己的 schema。

## 4. P2 开发需求

### P2-1 平台控制面路由重构

**目标**：把平台控制能力从普通租户后台中显式拆出来。

**开发范围**：

- 后端新增 `PlatformOnly` 中间件。
- 平台接口迁移到 `/admin/platform/tenant/*`、`/admin/platform/package/*`、`/admin/platform/gen/*`。
- 前端新增 `routes/modules/platform.ts`。
- 旧接口保留兼容期，返回 deprecation header 或内部转发。

**验收标准**：

- 平台接口全部经过 `PlatformOnly`。
- 普通租户访问平台接口无条件拒绝。
- 普通租户菜单树不会出现平台节点。

### P2-2 租户品牌与域名解析

**目标**：域名、Logo、主题不只保存，还能在登录页和应用启动时生效。

**开发范围**：

- 公共接口：根据 host 或 tenantId 查询租户公开配置。
- 登录页按域名自动填充 tenantId。
- 应用启动后应用租户主题、Logo、系统名称。
- 域名唯一性校验和绑定状态。

**验收标准**：

- 访问租户域名时登录页自动识别租户。
- 登录后主题色和 Logo 生效。
- 未绑定或停用域名返回明确错误。

### P2-3 审计日志与保留策略

**目标**：平台租户变更、套餐变更、权限变更形成可追溯审计。

**开发范围**：

- 关键表变更记录 actor、before、after、traceId。
- 操作日志增加保留周期和清理任务。
- 平台操作日志与租户操作日志视图分离。

**验收标准**：

- 谁改了租户状态、套餐、配额、菜单可以追溯。
- 日志清理不会跨租户误删。
- 支持按 traceId 查询完整链路。

### P2-4 定时任务分布式执行

**目标**：多实例部署时定时任务不会重复执行。

**开发范围**：

- Redis 或数据库分布式锁。
- 执行记录表：开始时间、结束时间、状态、错误、耗时。
- misfire 策略真正生效。
- 并发开关按任务维度控制。

**验收标准**：

- 两个 server 实例启动时，同一任务同一时刻只执行一次。
- 失败任务有记录，可手动重试。
- 租户到期任务不会重复发通知。

### P2-5 文件存储生产化

**目标**：从本地文件上传升级为可配置存储服务。

**开发范围**：

- 存储 driver 接口：local、S3/MinIO、OSS。
- 附件 ACL 和租户归属校验。
- 文件类型、大小、后缀白名单。
- 可选病毒扫描或内容安全扫描。
- 删除策略：软删除记录 + 对象延迟清理。

**验收标准**：

- 不同租户不能删除或引用对方附件。
- 上传计入租户存储配额。
- driver 切换不影响业务接口。

**当前实现**：

- 已实现 `local`、`s3`、`minio`、`oss` 存储 driver 配置与上传。
- 已实现后缀白名单、大小限制、存储配额校验。
- 已实现附件软删除和 `sys_attachment_delete_queue` 延迟删除队列。
- 已实现 `attachment_delete_queue` 定时任务，支持 local/S3/MinIO/OSS 对象删除和失败重试记录。
- 已实现附件临时访问地址接口，S3/MinIO 使用 V4 GET 预签名 URL，OSS 使用带过期时间的签名 URL，前端文件管理和发票文件查看已改为走签名入口。
- 已实现上传内容安全扫描基础能力，local/S3/MinIO/OSS 上传都会拒绝 EICAR 标准测试样本。
- 已实现可选 ClamAV 命令扫描适配，部署时打开 `upload.scan.clamav.enabled` 后会把上传临时文件交给 `clamscan` 校验。
- 待补：云厂商内容安全服务的深度对接。

## 5. P3 开发需求

### P3-1 API 文档与权限文档自动生成

**目标**：让接口、权限码、前端按钮、菜单种子数据可审计。

**开发范围**：

- 生成 OpenAPI 文档。
- 生成权限矩阵 Markdown。
- CI 检查新增受保护接口必须声明权限码。

**验收标准**：

- 文档列出所有 `/admin/*` 接口、方法、权限码、平台/租户范围。
- 未登记权限的受保护接口会在 CI 失败。

**当前实现**：

- 已生成 `docs/generated/admin-permission-matrix.md`。
- CI 已检查权限矩阵生成结果是否和仓库文件一致。
- 已新增 `apps/server/hack/gen_api_contract.go`，从 GoFrame API 元数据、controller 绑定、路由分组和权限规则生成 `docs/generated/admin-api-contract.md` 与 `docs/generated/admin-openapi.json`。
- 已新增接口契约测试，`go test ./...` 会检查生成文件是否和当前源码一致，并阻断 `missing` 权限进入契约。
- 已新增前端按钮权限静态测试，覆盖套餐、租户、商业化、备份和应用管理页面的关键写操作权限码。

### P3-2 租户导入导出与备份恢复

**目标**：支持租户级数据迁移、备份和恢复。

**开发范围**：

- 租户配置导出。
- 租户业务数据备份任务。
- isolated schema dump/restore。
- shared 租户按 `tenant_id` 导出。

**验收标准**：

- 可以导出单租户配置和核心管理数据。
- 可以在测试环境恢复为新租户。

**当前实现**：

- 已实现租户级 JSON 备份导出，覆盖 `public.tenant`、配额、续费、订阅订单、支付、发票、合同和租户内管理表。
- 已实现删除租户前自动生成归档备份。
- 已实现恢复到原租户 ID 的流程，恢复时覆盖 public 层租户运营数据和租户内管理数据。
- 已实现恢复为新租户的主键、`tenant_id` 和核心关联字段重写，覆盖用户角色、角色菜单、部门/菜单树、订单支付/发票/合同等关系。
- 已实现备份导出的异步任务化，导出请求先创建 `queued/running` 任务，再由后台任务生成 JSON 文件。
- 已实现备份文件对象存储同步元数据，支持 `local/s3/minio/oss` 驱动配置，平台下载走受权限保护的 `/admin/platform/backup/download` 接口。

### P3-3 商业化能力

**目标**：支持订阅、订单、发票、支付和合同管理。

**开发范围**：

- 订阅计划、订单、支付流水。
- 租户续费自动变更 `expire_at`。
- 发票信息、合同附件。
- 支付回调幂等处理。

**验收标准**：

- 支付成功后自动续期。
- 重复回调不会重复续期。
- 平台可查看租户订阅历史。

**当前实现**：

- 已实现订阅、订单、支付流水、发票、合同表和平台前端页面。
- 已实现发票 `applied -> issued/rejected -> voided` 状态流转，开具发票必须填写发票号码，非法状态流转由后端拒绝。
- 已实现合同 `draft/rejected -> reviewing -> approved/rejected -> signed/archived` 审批和归档流转，合同保存接口不能直接绕过审核状态。
- 已实现模拟支付确认和公开支付回调入口，回调使用 HMAC-SHA256 签名校验，并用 `provider:providerTradeNo` 做幂等键，避免重复支付回调重复续期。
- 已新增支付渠道 adapter 配置，后台可查询启用渠道，手工确认只允许 `manualConfirm=true` 的渠道，渠道回调统一走对应渠道密钥验签。
- 已实现电子发票文件元数据，发票开具时可写入附件 ID 和电子文件 URL，发票列表可查看电子文件入口。
- 已实现平台退款记录和退款金额校验，防止超过订单可退金额。
- 已实现支付流水本地对账，按订单金额和支付状态生成 `matched/mismatch` 对账记录。
- 已实现支付宝/微信官方通道接入：支付宝使用 OpenAPI RSA2 签名请求、支付宝公钥验签响应和异步通知；微信支付使用 API v3 `WECHATPAY2-SHA256-RSA2048` 请求签名、平台公钥验签响应/通知、APIv3 Key 解密通知资源；平台退款会触发原路退款，对账会主动查单。
- 已实现平台支付配置页面和后端专用接口，支付宝/微信/模拟支付配置写入平台租户 `sys_config`；存储值统一走 AES-GCM 加密，AES Key 暂放配置文件 `payment.configAesKey`，敏感字段保存后仅返回配置状态。
- 已把套餐补充 `monthly_price_cents`，订单可使用套餐单价或手动单价。
- 待联调：支付宝/微信真实商户参数、沙箱/生产环境、公网 `notify_url` 和回包验签材料；生产部署时需要把 `payment.configAesKey` 迁移到 KMS/Secret 管理。

## 6. 建议开发顺序

1. 完成支付宝/微信沙箱和生产商户联调，确认公网 `notify_url`、证书/公钥、退款和查单全链路。
2. 接入云厂商内容安全服务。

## 7. 上线前阻断清单

以下条目未完成前，不建议对外正式上线 SaaS：

- 已登录请求的 token `tenantId` 与请求租户一致性校验已完成，并有测试覆盖。
- 所有受保护接口都有权限码，未登记接口默认拒绝。
- 普通租户不能访问平台控制接口和平台统计。
- 跨租户读写隔离通过真实 PostgreSQL 集成测试。
- token、refresh token、在线会话支持 sessionId/jti 级失效。
- 用户、附件、应用数等核心配额有强制拦截。
- isolated schema 有迁移策略或明确标记为实验能力。
- 操作日志不记录密码、token、初始管理员密码等敏感值。
- 租户删除、停用、到期、续费行为有明确策略和回滚方案。

## 8. 当前可立即修复的小项

这些工作风险低，可以和 P0 并行推进：

- 修复前端 `refreshTokenApi` 和 `logoutApi` 的 `withCredentials` 参数位置，应该作为请求配置而不是请求体。
- 登录页去掉演示账号下拉或改为开发环境可见。
- Dashboard 前端按平台/租户两套卡片显示。
- 给应用管理补真实业务域字段和发布/授权关系。
- 给 `public.tenant.domain`、`public.tenant.package_id` 增加必要索引和唯一约束。
