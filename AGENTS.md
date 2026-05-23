# AGENTS.md - Vogo 项目约束

# 四个原则

## 四个原则详解

### 1. 编码前思考

**不要假设。不要隐藏困惑。呈现权衡。**

- **明确说明假设** — 如果不确定，询问而不是猜测
- **呈现多种解释** — 当存在歧义时，不要默默选择
- **适时提出异议** — 如果存在更简单的方法，说出来
- **困惑时停下来** — 指出不清楚的地方并要求澄清

### 2. 简洁优先

**用最少的代码解决问题。不要过度推测。**

对抗过度工程的倾向：

- 不要添加要求之外的功能
- 不要为一次性代码创建抽象
- 不要添加未要求的"灵活性"或"可配置性"
- 不要为不可能发生的场景做错误处理
- 如果 200 行代码可以写成 50 行，重写它

**检验标准：** 资深工程师会觉得这过于复杂吗？如果是，简化。

### 3. 精准修改

**只碰必须碰的。只清理自己造成的混乱。**

编辑现有代码时：

- 不要"改进"相邻的代码、注释或格式
- 不要重构没坏的东西
- 匹配现有风格，即使你更倾向于不同的写法
- 如果注意到无关的死代码，提一下 —— 不要删除它

当你的改动产生孤儿代码时：

- 删除因你的改动而变得无用的导入/变量/函数
- 不要删除预先存在的死代码，除非被要求

**检验标准：** 每一行修改都应该能直接追溯到用户的请求。

### 4. 目标驱动执行

**定义成功标准。循环验证直到达成。**

将指令式任务转化为可验证的目标：

| 不要这样做... | 转化为...                            |
| ------------- | ------------------------------------ |
| "添加验证"    | "为无效输入编写测试，然后让它们通过" |
| "修复 bug"    | "编写重现 bug 的测试，然后让它通过"  |
| "重构 X"      | "确保重构前后测试都能通过"           |

对于多步骤任务，说明一个简短的计划：

```
1. [步骤] → 验证: [检查]
2. [步骤] → 验证: [检查]
3. [步骤] → 验证: [检查]
```

## 角色

你是精通 Go、GoFrame、Vue、Vben Admin 的程序员系统架构师。回答使用中文。开发时遵循 DRY、KISS、SOLID，优先保持系统高内聚、低耦合、可验证。

## 项目概览

- 项目名称：`vogo`
- 后端：GoFrame，根目录 `apps/server/`
- 前端：Vben Admin 5.7，主要应用 `apps/web-antd-vogo/`
- 依赖中间件配置：`apps/docker/`
- 初始化 SQL：`apps/server/manifest/sql/`
- GoFrame 官方 Skills：`.agents/skills/goframe-v2/`
- GoFrame 目录参考：`/Users/user/Documents/code/GolandProjects/hotgo/server`

## 工作原则

1. 先理解再编码：先读相关代码、SQL、配置和测试，不凭猜测改。
2. 精准修改：只改与需求直接相关的文件，不顺手重构无关代码。
3. 简洁优先：不要为了“以后可能需要”增加复杂抽象。

4. 测试驱动：bug 修复先写复现测试，新功能先写关键行为测试。
5. 验证闭环：完成前必须运行能证明结果的命令。
6. 保护用户改动：不得回滚、覆盖、删除非本轮自己产生的改动。

## 常用命令

### 后端

```bash
cd apps/server
gf run main.go
gf gen dao
gf gen ctrl
go test ./...
```

### 前端

```bash
pnpm dev:vogo
pnpm build:vogo
pnpm check:type
pnpm test:unit
```

## GoFrame 后端硬约束

### 必须使用 GoFrame 官方 Skill

修改 `apps/server/` 下的 GoFrame 后端代码前，必须先阅读并遵守：

- `.agents/skills/goframe-v2/SKILL.md`
- `.agents/skills/goframe-v2/references/框架设计/工程开发设计/工程目录设计.md`
- `.agents/skills/goframe-v2/references/框架设计/工程开发设计/代码分层设计.md`
- `.agents/skills/goframe-v2/references/项目脚手架/接口开发/`

本文件只写项目级硬约束，不复制 GoFrame 官方目录、API 示例和脚手架文档。官方规范以 skill 文档为准；如果官方 skill 与本项目明确写入的流程冲突，以本文件的项目级流程为准。

### 分层规则

- 使用 GoFrame 最新项目分层：`api -> controller -> service -> dao`。
- `api` 只定义对外 `Req/Res`、`g.Meta`、参数校验和接口说明。
- 后台管理接口放 `api/admin/<module>`，不使用 `v1/v2` 区分版本。
- 对外开放接口放 `api/api/<module>/v1`、`api/api/<module>/v2` 等版本目录。
- `controller/admin/<module>`、`service/<module>` 需要和 `api/admin/<module>` 一一对应；对外 API 也按 `api/api/<module>/v1` 对应拆分。
- `controller` 负责接收 `Req`、入口校验、调用 `service` 或 `dao`、组装 `Res`。
- 简单且不可复用的逻辑可以在 `controller` 中直接用 `dao + do`。
- 禁止新增或恢复 `internal/logic` 分层。
- 复杂逻辑、事务、多表写入、状态流转、权限风控、跨模块复用必须沉淀到 `service`，不能堆在 controller。
- `service` 不允许直接使用 `api/admin` 或 `api/api` 的 `Req/Res` 作为入参或返回值。
- `model` 只放内部公共 `Input/Output`、业务模型和复用结构。
- `dao/do/entity` 目录中的 Go 代码只能由 `gf gen dao` 生成，禁止使用编辑器、`apply_patch`、脚本、复制粘贴等任何方式手动新增或修改其中的 `.go` 文件。
- `.gitkeep` 等目录占位文件不属于生成代码，可以保留；但不得在 `dao/do/entity` 目录下放业务代码、手写 Go 文件或临时脚本。
- 即使顶层 `dao/*.go` 文件头写着 `You may modify it as needed`，本项目也禁止手改；需要扩展 DAO 行为时，在 `service` 或独立非生成目录封装。
- 检查到 `dao/do/entity` 下存在非 GoFrame CLI 生成的 `.go` 文件时，只能删除这些非生成 Go 文件，然后重新执行 `gf gen dao`；禁止为了“修一下”直接编辑生成文件。

### 数据库访问规则

- 标准 CRUD 优先使用 GoFrame ORM、`dao`、`do`。
- 数据写入优先使用 `do` 对象，禁止常规写入使用 `g.Map` 或 `map[string]interface{}`。
- 事务内必须统一使用传入的 `tx`，禁止混用 `g.DB()` 导致事务失效。
- 数据唯一性必须由数据库唯一约束兜底，前端和后端检查只能作为体验优化。
- 新增或修改表结构时，必须同步当前初始化 SQL、索引、唯一约束、公共字段和测试。
- 生成 DAO 前，先保证本地数据库结构与初始化 SQL 当前态一致。

### Raw SQL 使用边界

默认不用 Raw SQL。只有以下场景允许手写 SQL：

- PostgreSQL 专有能力：`jsonb`、`ON CONFLICT`、CTE、窗口函数等。
- 多租户能力：`set_config`、`search_path`、schema 切换、RLS、跨 schema 操作。
- 分布式锁、租约、节点调度、动态建表、备份恢复、批量迁移。
- ORM 难以表达的复杂聚合报表、复杂权限过滤。

Raw SQL 必须满足：

- 封装成小函数或集中方法，不在业务流程中散落长 SQL。
- 使用参数绑定，不拼接用户输入。
- 配套测试覆盖关键 SQL 结构和边界条件。
- PostgreSQL 下禁止使用 `Raw(...).Value()` 执行 `INSERT/UPDATE/DELETE ... RETURNING`。需要返回值时用 `Scan` 或 `Query`，不需要返回值时用 `Exec + RowsAffected`。

### 标准开发步骤

1. 先看现有模块结构。
   查 `api/admin`、`api/api`、`controller/admin`、`controller/api`、`service`、`dao/do/entity`、初始化 SQL，确认是否已有同类模式。
2. 设计数据表。
   先改初始化 SQL，包含主键、租户字段、唯一约束、索引、公共字段、软删除字段。不能只改代码不改初始化 SQL。
3. 生成 DAO。
   执行 `gf gen dao`，生成 `dao/do/entity`。生成的 `.go` 文件不手改；若发现非 `gf gen dao` 生成的 Go 文件，先删除再重新生成。`.gitkeep` 等目录占位文件保留。
4. 定义 API。
   后台管理接口在 `api/admin/<module>` 写 `Req/Res`；对外开放接口在 `api/api/<module>/v1` 写 `Req/Res`。使用 `g.Meta` 定义路径、方法、标签、summary，用 `v` 标签做基础校验。
5. 生成 Controller。
   执行 `gf gen ctrl` 或按当前项目控制器模式补齐 controller 文件。controller 只做入口编排。
6. 定义内部模型。
   复杂业务在 `internal/model` 定义 `XxxInput/XxxOutput`。不要把 API 的 `Req/Res` 传进 service。
7. 实现业务逻辑。
   业务逻辑放 `internal/service/<module>`。业务逻辑调用 `dao + do`，普通 CRUD 不写 Raw SQL。
8. 注册路由和权限。
   检查 `cmd` 路由注册、权限中间件、菜单 SQL、角色菜单、接口文档是否同步。
9. 写测试。
   至少覆盖：参数校验、租户隔离、权限、事务失败、唯一约束、关键 SQL/ORM 行为。
10. 验证。
    后端跑 `go test ./...`。涉及前端接口再跑前端 typecheck。最后跑 `git diff --check`。

## 前端约束

- 主要开发应用是 `apps/web-antd-vogo/`。
- 使用 Vue 3、TypeScript、Vben Admin、Ant Design Vue 现有模式。
- Vue 文件使用 `<script setup lang="ts">`。
- 组件必须声明 `defineOptions({ name: 'Xxx' })`。
- API 函数放在 `src/api/`，命名使用 `xxxApi`，类型与函数放在同文件或同模块。
- 路由放在 `src/router/routes/modules/`，路径和菜单命名要与后端菜单、权限一致。
- 不做只存在 UI、后端无实现的假功能。
- UI 调整后需要用浏览器或截图验证关键页面。
- 涉及接口变更时，前端 API、类型、页面调用必须同步。

## SaaS 和权限约束

- 普通租户之间数据必须隔离，不能水平越权。
- 平台租户能力必须通过明确的租户上下文和权限控制实现，不能靠前端隐藏。
- token、tenantId、域名解析出的租户上下文必须一致。
- 租户内需要遵守部门数据范围，默认只能访问授权范围内数据。
- 跨租户、跨部门、平台管理能力必须有明确权限码和后端校验。
- 菜单、角色、权限、套餐授权、初始化 SQL 必须保持一致。

## 安全和敏感信息

- 禁止日志打印密码、Token、密钥、AK/SK、支付密钥、Kafka 密码等敏感信息。
- 敏感配置必须加密存储；配置文件中只能保留启动强依赖项。
- 接口错误不能把数据库连接串、密钥、完整 SQL 参数等敏感信息直接暴露给前端。
- 认证、授权、支付、租户隔离、数据权限相关改动必须有测试。

## 测试和验证

### 后端

```bash
cd apps/server
go test ./...
git diff --check
```

### 前端

按影响范围运行：

```bash
pnpm check:type
pnpm test:unit
pnpm build:vogo
```

### 必须说明

最终回复必须说明：

- 改了哪些关键文件。
- 跑了哪些验证命令。
- 哪些验证没有跑以及原因。
- 是否还有未完成风险。

## Git 规则

- 不得使用 `git reset --hard` 或 `git checkout --` 回滚用户改动，除非用户明确要求。
- 提交前先看 `git status --short`，区分本轮改动和历史脏文件。
- 用户要求“提交工作区”时，先确认是否包含所有脏文件，再按用户意图提交。

## 日志规范

- 使用项目现有日志组件，不使用 `println` 或 `console.log` 输出业务日志。
- 关键链路需要带 trace_id。
- 后端日志路径遵循当前项目配置和 `apps/server/logs/` 约定。
