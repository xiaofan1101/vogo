# 租户管理功能设计文档

## 概述

为 Vogo SaaS 后台管理系统新增租户管理模块，作为独立顶级菜单，支持租户全生命周期管理。

**使用者**：超级管理员（平台运营方），普通租户管理员不可见。

**核心能力**：

- 租户 CRUD + 启停 + 到期自动化
- 套餐模板 + 单租户配额覆盖
- 独立域名绑定、Logo/主题定制
- 租户数据统计与配额使用监控

---

## 一、数据模型

### 1.1 `public.tenant`（扩展现有表）

在现有字段（id, name, schema_mode, schema_name, db_host, status, remark, created_at, updated_at）基础上新增：

| 字段          | 类型                      | 说明                         |
| ------------- | ------------------------- | ---------------------------- |
| package_id    | varchar(32)               | 关联套餐                     |
| contact_name  | varchar(50)               | 联系人姓名                   |
| contact_phone | varchar(20)               | 联系人电话                   |
| contact_email | varchar(100)              | 联系人邮箱                   |
| domain        | varchar(200)              | 独立域名                     |
| logo          | varchar(500)              | 租户 Logo URL                |
| theme         | json                      | 主题定制（见 1.4 JSON 结构） |
| expire_at     | timestamptz               | 到期时间                     |
| grace_days    | int default 7             | 宽限天数                     |
| sort          | int default 0             | 排序                         |
| created_by    | bigint                    | 创建人                       |
| updated_by    | bigint                    | 更新人                       |
| deleted_by    | bigint                    | 删除人                       |
| deleted_at    | timestamptz               | 软删除时间                   |

**迁移策略**：使用 `ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS ...` 逐字段添加。现有 `status` 字段扩展含义为 1启用 2停用 3已过期 4宽限期（原有数据 status 值不受影响）。已有 `default` 租户的新字段均使用默认值（NULL 或 DEFAULT）。

### 1.2 `public.tenant_package`（新增-套餐表）

| 字段        | 类型                      | 说明                             |
| ----------- | ------------------------- | -------------------------------- |
| id          | varchar(32)               | 套餐ID（使用 gf guid 生成）     |
| name        | varchar(100)              | 套餐名称（免费版/专业版/企业版） |
| code        | varchar(50)               | 套餐编码                         |
| max_users   | int default 0             | 最大用户数，0=不限               |
| max_storage | bigint default 0          | 最大存储空间(MB)，0=不限         |
| max_apps    | int default 0             | 最大应用数，0=不限               |
| menu_ids    | json                      | 可用菜单ID列表（控制功能范围）   |
| status      | smallint default 1        | 1启用 2停用                      |
| sort        | int default 0             | 排序                             |
| remark      | text                      | 备注                             |
| created_by  | bigint                    | 创建人                           |
| updated_by  | bigint                    | 更新人                           |
| deleted_by  | bigint                    | 删除人                           |
| created_at  | timestamptz default now() | 创建时间                         |
| updated_at  | timestamptz default now() | 更新时间                         |
| deleted_at  | timestamptz               | 软删除时间                       |

### 1.3 `public.tenant_quota`（新增-配额覆盖表）

| 字段        | 类型                      | 说明                                     |
| ----------- | ------------------------- | ---------------------------------------- |
| id          | varchar(32)               | 主键（使用 gf guid 生成）               |
| tenant_id   | varchar(32)               | 租户ID                                   |
| quota_key   | varchar(50)               | 配额项（max_users/max_storage/max_apps） |
| quota_value | bigint                    | 覆盖值（0=不限制）                       |
| status      | smallint default 1        | 状态                                     |
| sort        | int default 0             | 排序                                     |
| remark      | text                      | 备注                                     |
| created_by  | bigint                    | 创建人                                   |
| updated_by  | bigint                    | 更新人                                   |
| deleted_by  | bigint                    | 删除人                                   |
| created_at  | timestamptz default now() | 创建时间                                 |
| updated_at  | timestamptz default now() | 更新时间                                 |
| deleted_at  | timestamptz               | 软删除时间                               |

**唯一约束**：`UNIQUE(tenant_id, quota_key) WHERE deleted_at IS NULL`

### 1.4 `theme` JSON 结构定义

```json
{
  "primaryColor": "#1890ff",
  "darkMode": "auto",
  "borderRadius": 6
}
```

- `primaryColor`: 主题色，CSS 颜色值
- `darkMode`: `"auto"` | `"light"` | `"dark"`
- `borderRadius`: 圆角大小，整数

### 1.5 设计要点

- 所有表放在 `public` schema，不受 RLS 限制
- ID 生成策略：`tenant.id` 支持手动输入或自动生成（gf guid），`tenant_package.id` 和 `tenant_quota.id` 使用 gf guid 自动生成
- 配额覆盖表采用 KV 结构，方便扩展新配额项
- 配额查询逻辑：存在 `tenant_quota` 记录则用覆盖值，不存在则用套餐默认值。删除覆盖记录即恢复为套餐默认值。0 统一表示"不限制"
- `menu_ids` 控制租户可用功能范围，租户内角色分配菜单时只能从此范围选择

---

## 二、API 接口设计

> **说明**：遵循项目现有约定，所有接口统一使用 POST 方法，创建和更新合并为 `/edit` 接口（通过是否传 ID 区分）。路径前缀为 `/admin`（由路由组统一添加）。删除接口支持批量（`Ids []string`）。

### 2.1 套餐管理 `/admin/tenant/package`

| 路径                          | 说明                                       |
| ----------------------------- | ------------------------------------------ |
| /admin/tenant/package/list    | 套餐列表（分页，支持按名称/编码/状态筛选） |
| /admin/tenant/package/detail  | 套餐详情                                   |
| /admin/tenant/package/edit    | 创建或更新套餐（有ID为更新，无ID为创建）   |
| /admin/tenant/package/delete  | 删除套餐（支持批量，Ids []string）         |
| /admin/tenant/package/status  | 启停套餐                                   |

### 2.2 租户管理 `/admin/tenant`

| 路径                    | 说明                                                            |
| ----------------------- | --------------------------------------------------------------- |
| /admin/tenant/list      | 租户列表（分页，支持按名称/ID/套餐/状态/Schema模式/联系人筛选） |
| /admin/tenant/detail    | 租户详情（含配额使用情况）                                      |
| /admin/tenant/edit      | 创建或更新租户（有ID为更新，无ID为创建）                        |
| /admin/tenant/delete    | 删除租户（软删除，支持批量，Ids []string）                     |
| /admin/tenant/status    | 启停租户                                                        |
| /admin/tenant/quota     | 更新租户配额覆盖                                                |
| /admin/tenant/stats     | 租户统计（用户数、存储用量等）                                  |

### 2.3 创建租户流程

1. 填写基本信息 + 选择套餐 + 选择 Schema 模式（默认 shared，可选 isolated）
2. 后端自动：创建 schema（isolated 模式）或配置 RLS（shared 模式）
3. 自动创建租户管理员账号（用联系人信息）
4. 返回租户信息和初始管理员密码

### 2.4 到期自动化（定时任务）

利用现有 `sys_cron` 定时任务机制，新增两个任务：

| 任务                 | Cron 表达式 | 说明                                         |
| -------------------- | ----------- | -------------------------------------------- |
| tenant_expire_notify | `0 9 * * *` | 每天9点检查即将到期（7天内）的租户，发送通知 |
| tenant_expire_check  | `0 0 * * *` | 每天0点检查已到期租户，执行状态流转          |

**通知机制**：
- 通知渠道：站内通知（复用现有 `admin_notice` 模块，type 设为"到期提醒"）
- 通知对象：超级管理员 + 租户联系人邮箱（如已配置）
- 通知时机：到期前 7 天开始每天通知一次

**到期状态流转**：

```
启用(1) → 到期前7天发通知 → 到期 → 已过期(3,只读) → 宽限期结束 → 停用(2)
         ↑ 续期可回到启用(1)
```

### 2.5 已过期（只读模式）实现

已过期状态（status=3）的租户进入只读模式：

- **实现层**：在现有 tenant 中间件中增加状态检查。当 `tenant.status = 3` 时，仅放行 GET 类请求（查询、列表），拦截所有写操作（创建、编辑、删除）并返回错误提示"租户已过期，请续费后操作"
- **范围**：租户内用户可正常登录查看数据，但不能新增/编辑/删除任何业务数据
- **例外**：超级管理员对该租户的管理操作（续期、编辑租户信息）不受限制

---

## 三、前端页面设计

### 3.1 菜单结构

`租户管理` 作为独立顶级菜单（icon: `lucide:building-2`），与系统管理平级，下设：

- **套餐管理** `/tenant/package`
- **租户列表** `/tenant/list`

### 3.2 套餐管理

**套餐列表页**（`/tenant/package`）：

- 搜索条件：套餐名称、套餐编码、状态
- 表格列：名称、编码、最大用户数、最大存储、最大应用数、关联租户数（可点击跳转）、状态、排序、操作
- 操作：编辑、启停

**套餐编辑弹窗**：

- 基本信息：名称、编码、三项配额（0=不限）、排序、状态
- 菜单树勾选：控制该套餐的功能范围（交互与角色分配菜单一致）
- 备注

**套餐删除规则**：有关联启用中租户的套餐禁止删除，需先将关联租户迁移到其他套餐或停用。

### 3.3 租户管理

**租户列表页**（`/tenant/list`）：

- 搜索条件：租户名称、租户ID、套餐、状态、Schema模式、联系人
- 表格列：租户名称（三行：名称+域名+ID带复制按钮）、套餐、联系人、Schema模式、到期时间（即将到期橙色警告，已过期红色）、状态、创建时间、操作
- 操作：详情、编辑、启停/续期（根据状态动态显示）
- 工具栏：新增租户、导出

**租户编辑弹窗**（多 Tab）：

- Tab 1 基本信息：租户名称、租户ID（创建后不可改）、套餐、Schema模式（radio，默认shared）、联系人（姓名/电话/邮箱）、到期时间、宽限天数、状态、备注
- Tab 2 域名与主题：独立域名（附 DNS CNAME 提示）、Logo上传、主题色（预设7色+自定义）、暗色模式（跟随系统/浅色/深色）
- Tab 3 配额设置：表格形式展示套餐默认值，勾选「自定义」后可输入覆盖值，「实际生效」列动态显示最终结果

**租户详情页**（`/tenant/detail/:id`）：

- 顶栏：返回按钮 + 租户名称/ID/状态 + 编辑/停用操作
- 信息卡片行（4列）：套餐+模式、到期时间+剩余天数、联系人+电话、域名+创建时间
- 配额使用进度条（3列）：用户数/存储空间/应用数，颜色阈值：绿<70%、橙70-90%、红>90%
- 底部双栏：左侧主题配置预览，右侧最近操作日志

### 3.4 Dashboard 集成

在现有仪表盘扩展租户统计卡片：总租户数、活跃租户数、即将到期租户数。

---

## 四、前端文件结构

```
apps/web-antd-vogo/src/
├── api/tenant/
│   ├── package.ts           # 套餐 API
│   └── tenant.ts            # 租户 API
├── views/tenant/
│   ├── package/
│   │   ├── index.vue        # 套餐列表
│   │   └── edit.vue         # 套餐编辑弹窗
│   ├── list/
│   │   ├── index.vue        # 租户列表
│   │   └── edit.vue         # 租户编辑弹窗
│   └── detail/
│       └── index.vue        # 租户详情页
└── router/routes/modules/
    └── tenant.ts            # 租户管理路由
```

## 五、后端文件结构

```
apps/server/
├── api/admin/v1/
│   ├── tenant.go            # 租户 API 定义
│   └── tenant_package.go    # 套餐 API 定义
├── internal/
│   ├── controller/admin/
│   │   ├── tenant.go        # 租户控制器
│   │   └── tenant_package.go # 套餐控制器
│   └── service/
│       ├── tenant.go        # 租户业务逻辑
│       └── tenant_package.go # 套餐业务逻辑
└── manifest/migrations/
    ├── 000008_tenant_management.up.sql    # 数据库迁移（升级）
    └── 000008_tenant_management.down.sql  # 数据库迁移（回滚）
```

---

## 六、权限设计

- 租户管理相关菜单仅对超级管理员可见
- 新增权限编码：
  - `tenant:list` / `tenant:edit` / `tenant:delete` / `tenant:status` / `tenant:quota`
  - `tenant:package:list` / `tenant:package:edit` / `tenant:package:delete` / `tenant:package:status`
- 租户管理的 API 接口需校验当前用户是否为超级管理员

---

## 七、注意事项

1. 所有表均包含公共字段：status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at
2. 套餐删除前需检查是否有关联的启用中租户，有则禁止删除
3. 套餐停用前需检查是否有关联的启用中租户，有则提示确认
4. 删除租户为软删除，数据保留但不可访问
5. Schema 模式在创建后不可修改（涉及数据迁移复杂度高）
6. 配额覆盖通过 tenant_quota 记录存在与否控制：有记录则用覆盖值，无记录则用套餐默认值，0 统一表示"不限制"
7. 现有 `public.tenant` 表通过 ALTER TABLE 扩展字段，需确保迁移兼容已有数据
