# Vogo 后台管理系统开发计划

## 1. 系统定位

**SaaS 化通用后台管理框架**，基于 Vben Admin 5.7（前端）+ GoFrame（后端）+ PostgreSQL（数据库）。

核心目标：

- 开箱即用的后台管理功能（用户、角色、菜单、部门等）
- 多租户 SaaS 架构，支持混合隔离策略
- 内置代码生成器，加速业务模块开发
- 支持私有化部署（单租户模式）

---

## 2. 技术架构

### 2.1 技术栈

| 层次       | 技术选型                                                     |
| ---------- | ------------------------------------------------------------ |
| 前端框架   | Vue 3.5 + TypeScript 5.9 + Vite 8                            |
| UI 库      | Ant Design Vue / Element Plus / Naive UI / TDesign（4 变体） |
| 状态管理   | Pinia 3                                                      |
| 后端框架   | GoFrame（Go）                                                |
| 数据库     | PostgreSQL                                                   |
| 权限控制   | Casbin（RBAC）                                               |
| 认证       | JWT（accessToken + refreshToken）                            |
| 缓存       | Redis（Token 黑名单、Casbin 策略缓存、在线用户、分布式锁）   |
| 数据库迁移 | golang-migrate（版本化 SQL 迁移）                            |
| 包管理     | pnpm 10（monorepo）                                          |

### 2.2 后端分层架构

采用 GoFrame 最新标准 4 层架构：

```
api → controller → service → dao
```

| 层            | 职责                                             |
| ------------- | ------------------------------------------------ |
| `api/`        | 接口定义（Req/Res 结构体 + `g.Meta` 路由元数据） |
| `controller/` | 参数接收、调用 service                           |
| `service/`    | 业务逻辑实现                                     |
| `dao/`        | 数据访问（`gf gen dao` 自动生成，禁止手动修改）  |

### 2.3 后端目录结构

```
apps/server/
├── api/
│   ├── admin/v1/              # 后台管理接口（需登录 + RBAC）
│   │   ├── system/            # 系统管理模块
│   │   ├── gen/               # 代码生成模块
│   │   └── ...
│   ├── api/v1/                # 纯 API 接口（API Key / OAuth2 认证）
│   │   └── ...
│   └── common/                # 公共接口（无需认证）
│       └── health.go
├── internal/
│   ├── cmd/                   # 启动命令 + 路由注册
│   ├── controller/            # 控制器
│   ├── service/               # 业务逻辑
│   ├── dao/                   # 数据访问（自动生成）
│   ├── model/
│   │   ├── do/                # Domain Object（自动生成）
│   │   └── entity/            # 数据实体（自动生成）
│   ├── middleware/            # 中间件
│   └── consts/                # 常量
├── manifest/config/           # 配置文件
├── hack/
│   ├── config.yaml            # gf 工具配置
│   ├── tpl/                   # gf gen 自定义模板
│   └── cli/                   # vogo-gen CLI 工具
└── resource/                  # 静态资源
```

### 2.4 API 入口分组

| 入口   | 路径        | 认证方式         | 用途               |
| ------ | ----------- | ---------------- | ------------------ |
| admin  | `/admin/*`  | JWT + RBAC       | 后台管理界面       |
| api    | `/api/*`    | API Key / OAuth2 | 对外开放接口       |
| common | `/common/*` | 无               | 健康检查、公开资源 |

路由注册与中间件按入口分组：

```go
// internal/cmd/cmd.go
group.Group("/admin", func(group *ghttp.RouterGroup) {
    group.Middleware(middleware.AdminAuth, middleware.RBAC)
    // 后台管理路由
})

group.Group("/api", func(group *ghttp.RouterGroup) {
    group.Middleware(middleware.ApiAuth)
    // 纯 API 路由
})

group.Group("/common", func(group *ghttp.RouterGroup) {
    // 公开路由
})
```

---

## 3. 多租户架构

### 3.1 隔离策略：混合方案

同时支持两种隔离模式，业务代码无感知：

| 模式     | 适用场景            | 隔离方式                                       |
| -------- | ------------------- | ---------------------------------------------- |
| shared   | 中小租户（默认）    | 共享 `shared` schema，通过 PostgreSQL RLS 隔离 |
| isolated | 大客户 / 高安全要求 | 独立 `tenant_xxx` schema，物理隔离             |

### 3.2 数据库 Schema 组织

```
PostgreSQL
├── public                     # 全局数据（不分租户）
│   ├── tenant                 # 租户注册表
│   └── tenant_config          # 租户配置
├── shared                     # 共享模式租户的所有业务数据（RLS 隔离）
│   ├── admin_user             # 用户
│   ├── admin_role             # 角色
│   ├── admin_menu             # 菜单
│   ├── admin_dept             # 部门
│   ├── sys_dict_type          # 字典类型
│   ├── sys_config             # 系统配置
│   ├── sys_oper_log           # 操作日志
│   ├── gen_codes              # 代码生成配置
│   └── ...
├── tenant_001                 # 独立租户（表结构完全复制 shared）
└── tenant_002                 # 另一个独立租户
```

表名前缀按模块区分：

- `admin_` — 管理模块（用户、角色、菜单、部门、岗位、通知）
- `sys_` — 系统模块（字典、配置、日志、附件、定时任务）
- `gen_` — 代码生成模块

### 3.3 租户注册表

```sql
CREATE TABLE public.tenant (
    id          VARCHAR(32) PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    schema_mode VARCHAR(20) DEFAULT 'shared',   -- shared | isolated
    schema_name VARCHAR(64) DEFAULT 'shared',   -- isolated 时为 tenant_xxx
    db_host     VARCHAR(255),                    -- 预留：未来支持独立数据库
    status      SMALLINT DEFAULT 1,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);
```

### 3.4 多租户中间件流程

```
请求进入
  → TenantResolver 中间件
      → 从 Header / 域名 / Token 解析 tenant_id
      → 查询租户注册表获取 schema_mode
      → shared 模式：SET app.tenant_id = 'xxx'（RLS 生效）
      → isolated 模式：SET search_path = 'tenant_xxx'
  → 后续中间件和业务代码无感知
```

### 3.5 RLS 策略模板

```sql
-- 每张 shared schema 的业务表都需要
ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON shared.admin_user
    USING (tenant_id = current_setting('app.tenant_id')::VARCHAR);
```

**连接池安全：** 必须使用 `SET LOCAL app.tenant_id = 'xxx'`（而非 `SET`），将设置限定在当前事务内。中间件需在事务中执行业务逻辑，事务结束后设置自动失效，避免连接池复用时发生租户数据泄漏。

**Schema 名称校验：** isolated 模式切换 `search_path` 时，schema 名称必须校验格式（正则 `^tenant_[a-z0-9_]+$`），防止 SQL 注入。

### 3.6 平台超级管理员

平台超管需要跨租户操作（管理所有租户），通过独立的数据库用户实现：

- 业务连接使用普通用户（受 RLS 约束）
- 超管操作使用 `BYPASSRLS` 权限的数据库用户
- 超管接口单独路由分组，独立认证

### 3.7 租户初始化流程

新租户创建时自动执行：

1. 在 `public.tenant` 中插入租户记录
2. 初始化种子数据（默认管理员账号、默认角色、默认菜单、默认字典）
3. 种子数据模板可配置，不同租户套餐可使用不同的初始化模板

### 3.8 私有化部署支持

通过配置切换，业务代码和表结构无需任何改动：

```yaml
# manifest/config/config.yaml
tenant:
  mode: "saas" # saas | private
  defaultSchema: "shared"
```

| 方面           | SaaS 模式                   | 私有化模式               |
| -------------- | --------------------------- | ------------------------ |
| TenantResolver | 解析 tenant_id，切换 schema | 跳过，使用固定 tenant_id |
| RLS 策略       | 生效                        | 可选关闭（提升性能）     |
| tenant 注册表  | 多条记录                    | 仅一条默认记录           |
| 业务代码       | 完全不变                    | 完全不变                 |

### 3.9 租户升级流程（shared → isolated）

```
1. 创建 tenant_xxx schema + 复制 shared 的表结构
2. 标记租户为"迁移中"状态，新写入双写到 shared 和 tenant_xxx
3. 批量迁移历史数据到 tenant_xxx
4. 更新租户注册表：schema_mode = 'isolated', schema_name = 'tenant_xxx'
5. 停止双写，清理 shared 中该租户的旧数据
6. 业务代码无需改动
```

> 注：步骤 2 的双写机制确保迁移期间不丢失数据，通过中间件层实现。

---

## 4. 数据库设计规范

### 4.1 通用字段约定

每张业务表包含以下标准字段：

| 字段         | 类型                        | 说明                                                         |
| ------------ | --------------------------- | ------------------------------------------------------------ |
| `id`         | `BIGINT PRIMARY KEY`        | 主键，Snowflake 算法生成（避免多租户环境下自增 ID 泄漏信息） |
| `tenant_id`  | `VARCHAR(32)`               | 租户 ID（shared schema 必须，isolated schema 可选）          |
| `status`     | `SMALLINT DEFAULT 1`        | 状态：1=启用, 2=禁用                                         |
| `sort`       | `INT DEFAULT 0`             | 排序值                                                       |
| `remark`     | `TEXT`                      | 备注                                                         |
| `created_by` | `BIGINT`                    | 创建人 ID                                                    |
| `updated_by` | `BIGINT`                    | 更新人 ID                                                    |
| `deleted_by` | `BIGINT`                    | 删除人 ID                                                    |
| `created_at` | `TIMESTAMPTZ DEFAULT NOW()` | 创建时间                                                     |
| `updated_at` | `TIMESTAMPTZ DEFAULT NOW()` | 更新时间                                                     |
| `deleted_at` | `TIMESTAMPTZ`               | 软删除时间（NULL = 未删除）                                  |

### 4.2 树形结构字段（部门、菜单等）

| 字段        | 类型                 | 说明                                      |
| ----------- | -------------------- | ----------------------------------------- |
| `pid`       | `BIGINT DEFAULT 0`   | 父级 ID                                   |
| `level`     | `SMALLINT DEFAULT 1` | 层级深度                                  |
| `tree_path` | `VARCHAR(255)`       | 关系路径，如 `0/1/5/`，用于 LIKE 查询子级 |

### 4.3 软删除

采用 `deleted_at` 时间戳方式（GoFrame `SoftDeletes` 原生支持）：

- 查询时自动过滤 `deleted_at IS NOT NULL` 的记录
- `status` 字段保持纯粹的业务含义（启用/禁用）
- `deleted_by` 记录执行删除的用户 ID

### 4.4 常用索引

代码生成器建表时自动创建：

- `tenant_id` — 租户隔离查询
- `status` — 状态过滤
- `created_at` — 时间排序
- `deleted_at` — 软删除过滤
- 树形结构表额外索引 `pid`、`tree_path`

### 4.5 表命名规范

| 类型     | 规范                  | 示例                       |
| -------- | --------------------- | -------------------------- |
| 表名     | `模块前缀_snake_case` | `admin_user`, `sys_config` |
| 字段名   | `snake_case`          | `user_id`, `created_at`    |
| 索引名   | `idx_表名_字段名`     | `idx_admin_user_tenant_id` |
| 唯一索引 | `uk_表名_字段名`      | `uk_admin_user_username`   |

---

## 5. 中间件与认证鉴权

### 5.1 中间件链（按执行顺序）

```
请求进入
  → CORS                    # 跨域处理
  → TenantResolver          # 租户解析
  → ResponseHandler         # 统一响应包装
  → 路由分组：
      /common/*  → 无认证中间件
      /admin/*   → AdminAuth → RBAC → OperLog
      /api/*     → ApiAuth
```

| 中间件            | 职责                                      |
| ----------------- | ----------------------------------------- |
| `CORS`            | 跨域资源共享                              |
| `TenantResolver`  | 解析租户、设置 RLS 变量或切换 search_path |
| `ResponseHandler` | 统一包装 `{ code, data, message, error }` |
| `AdminAuth`       | JWT 验证，提取用户信息注入 context        |
| `ApiAuth`         | API Key / OAuth2 认证（对外接口）         |
| `RBAC`            | 基于 Casbin 的角色权限校验                |
| `OperLog`         | 操作日志记录（异步写入，不阻塞请求）      |
| `DemoLimit`       | 演示环境保护（可选开启）                  |

### 5.2 JWT 认证

```
登录：POST /admin/auth/login
  → 验证用户名密码
  → 签发 accessToken（有效期 2h）+ refreshToken（有效期 7d）
  → refreshToken 存入 HttpOnly Cookie

请求：Authorization: Bearer <accessToken>

刷新：POST /admin/auth/refresh
  → 从 Cookie 读取 refreshToken
  → 验证有效性 → 签发新 accessToken
```

Token Payload：

```json
{
  "userId": "int64",
  "tenantId": "string",
  "username": "string",
  "roleIds": ["int64"],
  "exp": "timestamp"
}
```

### 5.3 RBAC 权限模型（Casbin）

```
角色 → 菜单（页面级权限）
角色 → API（接口级权限）
角色 → 按钮权限码（前端按钮级控制）
角色 → 数据范围（全部 / 本部门 / 部门及下级 / 仅本人）
```

Casbin Model 定义：

```ini
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && (r.act == p.act || p.act == "*")
```

Casbin Policy 示例：

```
# 角色 admin 可访问 GET /admin/user/list
p, role:admin, /admin/user/list, GET

# 角色 admin 拥有权限码 AC_100100
p, role:admin, AC_100100, *

# 用户 user1 属于角色 admin
g, user1, role:admin
```

**策略存储：** 使用 PostgreSQL Adapter（`casbin-pg-adapter`），策略表位于 `shared` schema 并受 RLS 隔离。策略变更时通过 Redis Pub/Sub 通知所有实例刷新缓存。

### 5.4 统一响应格式

```json
// 成功
{ "code": 0, "data": {}, "message": "ok", "error": null }

// 分页
{ "code": 0, "data": { "items": [], "total": 100 }, "message": "ok", "error": null }

// 错误
{ "code": -1, "data": null, "message": "错误类型", "error": "错误描述" }
```

### 5.5 错误码规范

| 范围    | 模块             | 示例                                               |
| ------- | ---------------- | -------------------------------------------------- |
| `0`     | 成功             | —                                                  |
| `-1`    | 通用错误（兜底） | —                                                  |
| `10xxx` | 认证/授权        | `10001` 未登录, `10002` Token 过期, `10003` 无权限 |
| `20xxx` | 参数校验         | `20001` 参数缺失, `20002` 参数格式错误             |
| `30xxx` | 业务错误         | `30001` 用户已存在, `30002` 角色被引用不可删除     |
| `40xxx` | 外部服务         | `40001` 文件上传失败, `40002` 邮件发送失败         |
| `50xxx` | 系统内部         | `50001` 数据库异常, `50002` Redis 异常             |

---

## 6. 代码生成器设计

### 6.1 生成策略

采用混合方案：`gf gen`（自定义模板）+ `vogo-gen` CLI 工具，与 GoFrame 保持一致的升级路径。

```
数据库表
  → gf gen dao           # 生成 dao/do/entity（GoFrame 原生）
  → gf gen ctrl          # 生成 controller（自定义模板）
  → vogo-gen CLI         # 生成其余代码
      ├── api 定义（Req/Res 结构体）
      ├── service 业务层骨架
      ├── 前端 API 请求函数（4 个 UI 变体）
      ├── 前端列表页（4 个 UI 变体）
      ├── 前端编辑表单（4 个 UI 变体）
      ├── 前端详情页（4 个 UI 变体）
      ├── SQL 迁移文件（建表 + RLS 策略 + 菜单数据）
      └── 路由注册代码片段
```

### 6.2 工具目录结构

```
hack/
├── config.yaml                # gf 工具配置（自定义模板路径）
├── tpl/                       # gf gen 自定义模板
│   ├── dao/
│   └── ctrl/
└── cli/                       # vogo-gen CLI 工具
    ├── main.go
    ├── cmd/
    │   ├── gen_api.go         # 生成 api 定义
    │   ├── gen_service.go     # 生成 service 骨架
    │   ├── gen_frontend.go    # 生成前端代码（4 变体）
    │   ├── gen_sql.go         # 生成 SQL 迁移
    │   └── gen_all.go         # 一键全部生成
    ├── parser/
    │   └── table_parser.go    # 解析数据库表结构
    └── tpl/
        ├── go/
        │   ├── api.tpl
        │   └── service.tpl
        ├── frontend/
        │   ├── antd/
        │   │   ├── api.ts.tpl
        │   │   ├── index.vue.tpl
        │   │   ├── edit.vue.tpl
        │   │   └── view.vue.tpl
        │   ├── ele/
        │   ├── naive/
        │   └── tdesign/
        └── sql/
            ├── create_table.sql.tpl
            └── menu_data.sql.tpl
```

### 6.3 使用方式

```bash
cd apps/server

# 第一步：gf 原生生成 dao 层
gf gen dao

# 第二步：vogo-gen 一键生成其余代码
go run hack/cli/main.go gen all \
  --table=admin_user \
  --module=admin \
  --comment="用户管理" \
  --schema=shared

# 也可以分步生成
go run hack/cli/main.go gen api --table=admin_user --module=admin
go run hack/cli/main.go gen service --table=admin_user --module=admin
go run hack/cli/main.go gen frontend --table=admin_user --module=admin
go run hack/cli/main.go gen sql --table=admin_user --schema=shared
```

### 6.4 字段类型 → 组件映射规则

| 数据库类型           | 表单组件             | 表格显示   |
| -------------------- | -------------------- | ---------- |
| `VARCHAR` / `TEXT`   | 输入框               | 文本       |
| `INT` / `BIGINT`     | 数字输入框           | 数字       |
| `SMALLINT`（status） | 下拉选择             | 状态标签   |
| `BOOLEAN`            | 开关                 | 状态标签   |
| `TIMESTAMPTZ`        | 日期时间选择器       | 格式化时间 |
| `DATE`               | 日期选择器           | 格式化日期 |
| `JSONB`              | JSON 编辑器          | —          |
| 外键引用             | 下拉选择（关联查询） | 关联名称   |

### 6.5 前端生成规范

4 个 UI 变体同时生成，目录结构一致：

```
apps/web-{antd,ele,naive,tdesign}/src/
├── api/{module}/
│   └── {table}.ts             # API 请求函数 + 类型定义
└── views/{module}/{table}/
    ├── index.vue              # 列表页（搜索 + 表格 + 分页）
    ├── edit.vue               # 新增/编辑弹窗表单
    └── view.vue               # 详情页
```

4 个变体差异点：

| 差异项   | antd                    | ele                      | naive          | tdesign         |
| -------- | ----------------------- | ------------------------ | -------------- | --------------- |
| 表格组件 | `a-table` / `vxe-table` | `el-table` / `vxe-table` | `n-data-table` | `t-table`       |
| 表单组件 | `a-form`                | `el-form`                | `n-form`       | `t-form`        |
| 弹窗组件 | `a-modal`               | `el-dialog`              | `n-modal`      | `t-dialog`      |
| 消息提示 | `message`               | `ElMessage`              | `$message`     | `MessagePlugin` |

列表页生成标准功能：

- 搜索栏（根据字段类型自动选择输入组件）
- 数据表格（分页、排序）
- 操作按钮（新增、编辑、删除、查看）
- 权限码控制（按钮级别）
- 状态切换（启用/禁用）

### 6.6 演进路线

```
第一期（当前）：CLI 工具
  → 命令行驱动，开发者使用

第五期（后续）：Web 可视化界面
  → 后台管理中增加"代码生成"菜单
  → 选表 → 配置字段（显示/隐藏、表单类型、校验规则）→ 预览 → 生成
  → 生成配置存入 gen_codes 表，可复用
```

---

## 7. 功能模块规划

### 7.1 全部模块清单

| 模块     | Schema | 主要表                                             | 功能说明                          |
| -------- | ------ | -------------------------------------------------- | --------------------------------- |
| 用户管理 | shared | `admin_user`                                       | 用户 CRUD、密码管理、状态管理     |
| 角色管理 | shared | `admin_role`, `admin_role_menu`, `admin_user_role` | RBAC 角色、菜单权限分配、数据范围 |
| 菜单管理 | shared | `admin_menu`                                       | 树形菜单、按钮权限、权限码        |
| 部门管理 | shared | `admin_dept`, `admin_user_dept`                    | 树形部门、用户归属                |
| 岗位管理 | shared | `admin_post`, `admin_user_post`                    | 岗位定义、用户关联                |
| 字典管理 | shared | `sys_dict_type`, `sys_dict_data`                   | 字典类型和数据维护                |
| 系统配置 | shared | `sys_config`                                       | 分组式 key-value 配置             |
| 操作日志 | shared | `sys_oper_log`                                     | 请求/响应记录、操作审计           |
| 登录日志 | shared | `sys_login_log`                                    | 登录记录、IP、设备信息            |
| 文件管理 | shared | `sys_attachment`                                   | 文件上传/下载，支持本地和云存储   |
| 定时任务 | shared | `sys_cron`, `sys_cron_group`                       | 任务管理、执行记录                |
| 通知公告 | shared | `admin_notice`, `admin_notice_read`                | 通知发布和已读管理                |
| 在线用户 | —      | 基于 Redis/内存                                    | 实时在线用户监控                  |
| 服务监控 | —      | 运行时采集                                         | CPU、内存、磁盘等系统信息         |
| 代码生成 | shared | `gen_codes`                                        | 从数据库表生成前后端代码          |

> 注：所有 `shared` schema 中的表都包含 `tenant_id` 字段和 RLS 策略，每个模块的功能设计都需考虑 SaaS 多租户场景。

### 7.2 开发阶段

#### 第一期：基础设施 + 代码生成器

| 序号 | 任务               | 说明                                                         |
| ---- | ------------------ | ------------------------------------------------------------ |
| 1.1  | GoFrame 项目初始化 | 搭建 `apps/server` 骨架、配置 PostgreSQL、基础中间件         |
| 1.2  | 多租户基础设施     | tenant 表、TenantResolver 中间件、RLS 策略、schema 管理工具  |
| 1.3  | 认证鉴权基础       | JWT 签发/刷新、AdminAuth 中间件，对接前端已有的登录流程      |
| 1.4  | 统一响应中间件     | `{ code, data, message, error }` 格式包装                    |
| 1.5  | gf gen 自定义模板  | 定制 dao/controller 模板，适配项目 4 层规范                  |
| 1.6  | vogo-gen CLI 工具  | 实现表解析、代码生成（后端 api/service + 前端 4 变体 + SQL） |
| 1.7  | 代码生成器验证     | 用一张测试表跑通完整生成流程                                 |

#### 第二期：核心管理模块（用代码生成器加速）

| 序号 | 模块            | 数据库表                                           |
| ---- | --------------- | -------------------------------------------------- |
| 2.1  | 用户管理        | `admin_user`                                       |
| 2.2  | 角色管理 + RBAC | `admin_role`, `admin_role_menu`, `admin_user_role` |
| 2.3  | 菜单管理        | `admin_menu`                                       |
| 2.4  | 部门管理        | `admin_dept`, `admin_user_dept`                    |
| 2.5  | 岗位管理        | `admin_post`, `admin_user_post`                    |

#### 第三期：系统管理模块

| 序号 | 模块     | 数据库表                         |
| ---- | -------- | -------------------------------- |
| 3.1  | 字典管理 | `sys_dict_type`, `sys_dict_data` |
| 3.2  | 系统配置 | `sys_config`                     |
| 3.3  | 操作日志 | `sys_oper_log`                   |
| 3.4  | 登录日志 | `sys_login_log`                  |

#### 第四期：扩展功能模块

| 序号 | 模块          | 数据库表                            |
| ---- | ------------- | ----------------------------------- |
| 4.1  | 文件管理/上传 | `sys_attachment`                    |
| 4.2  | 定时任务      | `sys_cron`, `sys_cron_group`        |
| 4.3  | 通知公告      | `admin_notice`, `admin_notice_read` |
| 4.4  | 在线用户监控  | 基于 Redis/内存                     |
| 4.5  | 服务监控      | 运行时数据采集                      |

#### 第五期：代码生成器 Web 化

| 序号 | 任务           | 说明                                 |
| ---- | -------------- | ------------------------------------ |
| 5.1  | 生成器后端 API | 表列表、字段配置、生成执行、历史记录 |
| 5.2  | 生成器前端界面 | 选表 → 配置字段 → 预览 → 下载/写入   |
| 5.3  | 生成配置持久化 | `gen_codes` 表存储配置，支持复用     |

---

## 8. 关键设计决策汇总

| 决策项      | 结论                                               | 理由                                           |
| ----------- | -------------------------------------------------- | ---------------------------------------------- |
| 数据库      | PostgreSQL                                         | RLS 原生支持多租户，JSONB 适合 SaaS 自定义字段 |
| 多租户隔离  | 混合方案（shared RLS + isolated schema）           | 灵活平衡成本和隔离性                           |
| Schema 组织 | `public` + `shared` + `tenant_xxx`，表名前缀分模块 | 简化 isolated 模式的 schema 复制               |
| 后端分层    | `api → controller → service → dao`                 | GoFrame 最新标准，便于升级                     |
| 代码生成    | `gf gen` 自定义模板 + vogo-gen CLI                 | 与 GoFrame 保持一致，后续可加 Web 界面         |
| 前端生成    | 4 个 UI 变体同时生成                               | 支持所有已有的 UI 变体                         |
| 软删除      | `deleted_at` 时间戳                                | GoFrame 原生支持，查询自动过滤                 |
| 认证        | JWT（accessToken 2h + refreshToken 7d）            | 对接前端已有的认证流程                         |
| 权限        | Casbin RBAC                                        | 页面级 + 接口级 + 按钮级 + 数据范围            |
| 私有化部署  | 配置切换 `tenant.mode: private`                    | 代码和表结构无需改动                           |
| 主键策略    | Snowflake ID                                       | 避免多租户自增 ID 泄漏信息                     |
| 缓存        | Redis                                              | Token 黑名单、Casbin 缓存、在线用户            |
| 数据库迁移  | golang-migrate                                     | 版本化 SQL 迁移，支持回滚                      |

---

## 9. 数据库迁移策略

### 9.1 迁移工具

使用 `golang-migrate` 管理数据库版本，迁移文件位于 `apps/server/manifest/migrations/`：

```
manifest/migrations/
├── 000001_init_schema.up.sql        # 创建 shared schema + public.tenant
├── 000001_init_schema.down.sql      # 回滚
├── 000002_admin_user.up.sql         # 用户表
├── 000002_admin_user.down.sql
├── 000003_admin_role.up.sql         # 角色表
├── 000003_admin_role.down.sql
└── ...
```

### 9.2 迁移命令

```bash
cd apps/server

# 执行迁移
migrate -path manifest/migrations -database "postgres://..." up

# 回滚上一个版本
migrate -path manifest/migrations -database "postgres://..." down 1

# 查看当前版本
migrate -path manifest/migrations -database "postgres://..." version
```

### 9.3 代码生成器集成

`vogo-gen gen sql` 生成的迁移文件自动编号，放入 `manifest/migrations/` 目录，包含：

- 建表 SQL（含通用字段、索引）
- RLS 策略（shared schema）
- 菜单初始数据

---

## 10. 配置文件示例

```yaml
# manifest/config/config.yaml
server:
  address: ":8000"
  openapiPath: "/api.json"
  swaggerPath: "/swagger"

# 数据库
database:
  default:
    type: "pgsql"
    host: "127.0.0.1"
    port: "5432"
    user: "vogo"
    pass: "vogo_password"
    name: "vogo"
    timezone: "Asia/Shanghai"
    extra: "sslmode=disable"
  # 超管连接（BYPASSRLS 权限，用于跨租户操作）
  admin:
    type: "pgsql"
    host: "127.0.0.1"
    port: "5432"
    user: "vogo_admin"
    pass: "vogo_admin_password"
    name: "vogo"

# Redis
redis:
  default:
    address: "127.0.0.1:6379"
    db: 0

# 多租户
tenant:
  mode: "saas" # saas | private
  defaultSchema: "shared"
  defaultTenantId: "default" # private 模式使用的固定租户 ID

# JWT
jwt:
  accessSecret: "your-access-secret-key"
  refreshSecret: "your-refresh-secret-key"
  accessExpire: 7200 # 2 小时（秒）
  refreshExpire: 604800 # 7 天（秒）

# Casbin
casbin:
  modelPath: "manifest/config/casbin_model.conf"

# 日志
logger:
  path: "./logs"
  level: "info"
  stdout: true
  ctxKeys: ["traceId", "tenantId", "userId"]

# 文件存储（第四期使用）
storage:
  driver: "local" # local | oss | cos | minio
  local:
    path: "./resource/upload"
  oss:
    endpoint: ""
    bucket: ""
    accessKeyId: ""
    accessKeySecret: ""
```

---

## 11. 前端适配说明

### 11.1 现状

当前前端通过 `apps/backend-mock`（Nitro Mock 服务）提供数据。GoFrame 后端上线后需要：

1. 修改前端 API 请求的 base URL 前缀（从 `/api` 改为 `/admin` 等）
2. Mock 服务保留作为前端独立开发时的 fallback
3. 前端已有的认证流程（登录/刷新/权限码）与后端 JWT 设计对齐

### 11.2 前端 API 路径迁移

| Mock 路径           | GoFrame 路径          | 说明       |
| ------------------- | --------------------- | ---------- |
| `/api/auth/login`   | `/admin/auth/login`   | 登录       |
| `/api/auth/refresh` | `/admin/auth/refresh` | 刷新 Token |
| `/api/auth/logout`  | `/admin/auth/logout`  | 退出       |
| `/api/auth/codes`   | `/admin/auth/codes`   | 权限码     |
| `/api/user/info`    | `/admin/user/info`    | 用户信息   |
| `/api/menu/all`     | `/admin/menu/all`     | 菜单树     |
| `/api/system/*`     | `/admin/system/*`     | 系统管理   |

通过 Vite 代理配置实现平滑切换：

```typescript
// apps/web-antd/vite.config.ts
proxy: {
  '/admin': {
    target: 'http://127.0.0.1:8000',
    changeOrigin: true,
  },
}
```
