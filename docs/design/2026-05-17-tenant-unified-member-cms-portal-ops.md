# 统一租户会员、CMS、官网与系统监控运维能力设计

## 背景

本期参考 `xygo-admin` 的会员门户、内容中心和系统监控运维能力方向，在现有 Vogo SaaS 后台上补齐四类能力：

- 会员管理
- 内容管理
- 前端官网
- 系统监控运维能力

当前系统已经具备租户、套餐、支付、附件、定时任务、审计、备份恢复、平台权限隔离等 SaaS 基础能力。本设计不重新发明账号体系，而是在现有租户模型上扩展业务会员、CMS、官网和系统监控运维能力。

## 设计结论

平台本身也是一个租户。平台租户和普通租户都可以拥有官网、CMS 内容和业务会员。

系统保留两类身份：

- `admin_user`：后台操作员账号，用于平台管理员、租户管理员、租户员工进入管理后台。
- `tenant_member`：前台业务会员账号，用于平台官网或租户官网的注册、登录、会员中心和业务互动。

不再单独设计 `portal_member`。平台官网会员也是 `tenant_member`，区别仅在 `tenant_id` 属于平台租户。

## 租户模型

租户分为两种业务类型：

- 平台租户：系统内置租户，例如 `default`。拥有平台管理能力。
- 普通租户：客户租户。可以被授权使用 CMS、官网、会员、应用等通用 SaaS 能力。

权限边界：

- 平台管理能力只允许平台租户访问，包括租户管理、套餐管理、支付配置、平台审计、全局备份等。
- 通用业务能力可以授权给普通租户，包括会员管理、内容管理、官网管理等。
- `tenant_member` 只能访问前台会员接口，不能访问后台管理接口。

## 会员管理

### 数据范围

会员统一存储在租户范围内，核心表建议为：

- `tenant_member`：会员主表
- `tenant_member_profile`：会员资料扩展
- `tenant_member_level`：会员等级
- `tenant_member_points_log`：积分流水
- `tenant_member_login_log`：会员登录日志

一期核心字段：

- `id`
- `tenant_id`
- `username`
- `phone`
- `email`
- `password`
- `nickname`
- `avatar`
- `gender`
- `level_id`
- `points`
- `status`
- `last_login_at`
- `created_at`
- `updated_at`
- `deleted_at`

唯一约束按租户维度生效：

- `(tenant_id, username)`
- `(tenant_id, phone)`
- `(tenant_id, email)`

### 后台能力

后台会员管理提供：

- 会员列表
- 会员详情
- 新增/编辑会员
- 启用/禁用会员
- 重置会员密码
- 会员等级管理
- 积分调整和积分流水
- 登录日志查询

租户管理员只能管理本租户会员。平台管理员在平台租户下管理平台官网会员；如需要跨租户查看会员，应走平台专属统计或审计接口，不复用租户侧普通列表。

### 前台能力

官网会员提供：

- 注册
- 登录
- 退出登录
- 刷新 Token
- 会员资料
- 修改资料
- 修改密码

会员 Token 与后台 Token 隔离，避免前台会员凭证访问后台接口。

## 内容管理

CMS 全部按 `tenant_id` 隔离。平台租户维护平台官网内容，普通租户维护自己的官网内容。

一期表建议：

- `cms_category`：内容分类
- `cms_article`：文章、新闻、帮助文档、案例
- `cms_page`：页面配置，例如首页、价格页、关于我们
- `cms_block`：页面区块，例如首屏、功能亮点、行业方案、价格卡片、客户案例

### 内容类型

一期支持：

- 官网首页区块
- 产品能力
- 行业方案
- 价格页展示内容
- 客户案例
- 文章/新闻
- 帮助文档
- 公告

### 发布模型

内容状态：

- 草稿
- 已发布
- 已下线

发布字段：

- `status`
- `published_at`
- `sort`
- `cover`
- `seo_title`
- `seo_keywords`
- `seo_description`

公共官网接口只返回已发布内容。

## 前端官网

新增前端应用：

- `web/apps/portal`

官网采用标准 SaaS 官网方向：

- 首页
- 产品能力
- 行业方案
- 价格
- 客户案例
- 文章/新闻
- 帮助文档
- 登录/注册
- 会员中心

官网内容来自 CMS 公共接口。请求中需要解析当前租户，支持以下策略：

- 域名绑定优先
- 请求头 `X-Tenant-Id` 用于开发和内网调试
- 未匹配时回退到平台租户官网

## 系统管理状态能力

运维管理不再作为独立后台顶级模块展示。“运维总览”删除，迁移状态、存储状态作为“系统管理”的子菜单展示。定时任务日志不再占用独立菜单，在“定时任务”列表中通过每行“日志”按钮打开当前任务的日志抽屉。系统监控仍只承担在线用户、服务监控、操作日志、登录日志等监控入口。

一期页面：

- 定时任务（行内日志抽屉）
- 租户迁移状态
- 存储状态

一期接口：

- 定时任务执行结果
- 租户 schema 迁移版本与失败记录
- 附件存储状态

平台租户可以查看全局状态信息。普通租户只查看与本租户有关的任务、存储、迁移和用量信息。

## 后台菜单

新增菜单建议：

- 会员管理
  - 会员列表
  - 会员等级
  - 积分流水
  - 会员日志
- 内容管理
  - 内容分类
  - 文章管理
  - 页面管理
  - 页面区块
- 系统管理
  - 定时任务（行内查看日志）
  - 迁移状态
  - 存储状态
- 系统监控
  - 在线用户
  - 服务监控
  - 操作日志
  - 登录日志

权限码按现有规则继续细化到按钮级，例如：

- `member:tenant-member:list`
- `member:tenant-member:add`
- `member:tenant-member:edit`
- `member:tenant-member:delete`
- `cms:article:list`
- `cms:article:add`
- `cms:article:edit`
- `cms:article:delete`
- `system:cron:log-list`
- `system:cron:log-retry`
- `system:cron:log-clear`
- `system:migration:list`
- `system:storage:list`

## API 边界

后台管理接口挂载在 `/api/v1/admin` 下，受后台登录、租户解析、强制改密、权限码和操作日志保护。

建议新增：

- `/api/v1/admin/member/...`
- `/api/v1/admin/cms/...`
- `/api/v1/admin/cron/log/list`
- `/api/v1/admin/system/migration/list`
- `/api/v1/admin/system/storage`

官网公开接口直接挂载在 `/api/v1` 下，不再使用 `portal` 路径命名空间。

建议新增：

- `/api/v1/site/config`
- `/api/v1/cms/home`
- `/api/v1/cms/articles`
- `/api/v1/cms/article/detail`
- `/api/v1/member/register`
- `/api/v1/member/login`
- `/api/v1/member/refresh`
- `/api/v1/member/logout`
- `/api/v1/member/profile`

上传资源统一使用 `/api/v1/upload/...` 公开访问路径；后台上传管理接口使用 `/api/v1/admin/attachment/...`。

前台会员接口使用独立会员认证中间件，不复用后台 `AdminAuth`。

## 安全要求

- `tenant_id` 必须来自可信租户解析流程，不能只信任请求体。
- 后台接口继续校验 token 内租户与请求租户一致。
- 官网公共内容只返回已发布内容。
- 会员密码使用与后台账号一致强度的哈希方式存储。
- 登录、注册、重置密码不能在日志中记录密码、Token、验证码。
- 会员 Token 和后台 Token 使用不同用途声明，避免凭证混用。
- 普通租户不能访问平台运维、平台支付配置、平台审计和租户管理接口。

## 实现顺序

1. 后端建表和服务测试：`tenant_member`、CMS 表、运维查询模型。
2. 后端接口：会员管理、CMS 管理、官网公开接口、会员认证接口、系统监控运维接口。
3. 后台前端：会员管理、内容管理、系统监控运维页面。
4. 官网前端：`web/apps/portal` 标准 SaaS 官网和会员中心。
5. 权限、菜单、集成测试：补齐权限码、跨租户测试、前后端类型检查。

## 验收标准

- 平台租户和普通租户都可以拥有自己的官网内容。
- 平台官网会员和普通租户官网会员都存储在 `tenant_member`，并按 `tenant_id` 隔离。
- 后台操作员仍使用 `admin_user`，不能通过会员 Token 访问后台接口。
- CMS 修改首页区块后，官网公共接口能读取到已发布内容。
- 普通租户不能访问平台管理接口。
- 定时任务列表可以按任务精确查看执行日志，任务日志不再显示为独立菜单。
- 系统状态能力可以展示健康状态、迁移状态和存储状态。
- 后端 `go test ./...` 通过。
- 前端 `pnpm check:type` 或目标应用 typecheck 通过。
