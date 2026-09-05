# AGENTS.md - Vogo 项目约束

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

- 当前任务中的用户明确指令优先于项目指南和技能；项目明确约束优先于通用框架示例。
- 先读取与本次改动直接相关的代码、配置、SQL 和测试；已读且未变化的资料无需重复读取。
- 对命名、局部实现等可按现有模式决定的事项，说明必要假设后继续；范围、业务语义、权限或数据处理存在无法从现有证据消除的关键歧义时再询问。已授权的可逆工作应完成到相关验证通过，无需逐步确认。
- 只修改与需求直接相关的文件，匹配现有风格，不顺手重构、增加功能或清理无关代码；只删除本轮修改产生的孤儿代码。
- bug 修复先写复现测试，新功能先写关键行为测试，再实现代码。纯文档、注释和技能说明调整使用对应的静态验证，不额外运行无关业务测试。
- 多步骤任务先说明简短计划和可验证的完成条件；达到条件后交付，只有相关改动、新失败或未解决的问题才扩大或重复验证。
- 不得回滚、覆盖、删除非本轮自己产生的改动。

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
pnpm dev:antd-vogo
pnpm build:antd-vogo
pnpm -F @vben/web-antd-vogo run typecheck
pnpm test:unit
```

## GoFrame 后端硬约束

### 按任务读取 GoFrame 资料

修改 `apps/server/` 的 GoFrame 代码时，使用 [goframe-v2 技能](.agents/skills/goframe-v2/SKILL.md)，按技能中的任务入口选择相关资料。其他 Go 模块只在涉及 GoFrame 时使用该技能；前端、Shell 和纯文档任务不因文件位于同一仓库而触发。

调整模块分层时查工程目录设计；设计接口时查对应 API、controller 或路由资料；涉及数据库时先读下方数据库细则。无需为每次局部修改通读接口教程或整个资料索引。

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

### 数据库约束

涉及数据库查询、写入、表结构、迁移、备份恢复或维护任务时，先阅读并遵守 [数据库开发约束](docs/database-development.md)。数据库细则在该文件维护，通用安全边界如下：

- 默认使用 PostgreSQL，只有需求明确要求时才实现 MySQL 兼容。
- 租户业务访问必须显式携带可信的 `tenant_id`，并保持租户上下文、RLS、数据范围和事务一致。
- 禁止项目数据库表新增外键；禁止在初始化 SQL 中加入 `DROP SCHEMA`、`DROP TABLE`、`TRUNCATE` 等破坏性清理，数据库清理由人工执行。
- 标准 CRUD 使用 ORM、`dao` 和 `do`；Raw SQL 仅用于数据库细则明确允许的场景。

### 按改动类型执行后端开发

- 先按上方测试先行要求确定关键行为，并查看同类模块。局部逻辑、注释和文档修改不自动触发改表或代码生成。
- 仅表结构变化时，同步初始化 SQL、约束、索引、字段注释和测试；应用到本地数据库并确认结构一致后，再执行 `gf gen dao`。生成代码约束始终适用。
- 仅接口定义变化时，更新对应的 API `Req/Res`、校验与文档，并执行 `gf gen ctrl` 或按现有模式补齐 controller。
- 复杂业务定义内部 `Input/Output` 并在 `service` 实现；简单且不可复用的操作可沿用 controller 直接调用 `dao + do` 的模式。
- 涉及路由、权限或前端接口时，同步相关路由注册、权限中间件、菜单 SQL、角色菜单、接口文档、前端 API、类型和页面调用。
- 按实际影响覆盖参数校验、租户隔离、权限、事务失败、唯一约束及关键 SQL/ORM 行为，并完成下方验证。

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

定位问题时优先运行受影响的包或测试文件；代码交付前完成对应检查。验证通过后，只有相关代码变化、新失败或未解决的问题才重跑。纯文档和技能调整检查引用、命令、规则一致性及 `git diff --check` 即可。

### 后端代码

在 `apps/server/` 下执行：

```bash
go test ./...
```

涉及数据库隔离、并发或结构变化时，按数据库细则运行真实 PostgreSQL 集成测试；缺少测试环境时明确报告未验证项，不能把跳过当作通过。

### 前端代码

按影响范围选择：

- 主要应用类型检查：`pnpm -F @vben/web-antd-vogo run typecheck`。
- 相关单元测试：`pnpm exec vitest run --dom <相关测试文件>`；影响共享包或需要全量回归时用 `pnpm test:unit`。
- 主要应用构建：`pnpm build:antd-vogo`；跨工作区类型变化时用 `pnpm check:type`。
- `pnpm build:vogo` 和 `pnpm package:vogo` 用于明确要求的整套发布构建与打包，不作为普通前端验证。
- UI 调整按前端约束用浏览器或截图验证关键页面。

完成前在仓库中运行 `git diff --check`。

### 必须说明

最终回复必须说明：

- 改了哪些关键文件。
- 跑了哪些验证命令。
- 哪些验证没有跑以及原因。
- 是否还有未完成风险。

## Git 规则

- 不得使用 `git reset --hard` 或 `git checkout --` 回滚用户改动，除非用户明确要求。
- 提交前先看 `git status --short`，区分本轮改动和历史脏文件。
- 用户要求“提交工作区”时，按已明确的授权范围提交；无法判断是否包含历史脏文件时再询问，不重复确认已明确的范围。

## 日志规范

- 使用项目现有日志组件，不使用 `println` 或 `console.log` 输出业务日志。
- 关键链路需要带 trace_id。
- 后端日志路径遵循当前项目配置和 `apps/server/logs/` 约定。
