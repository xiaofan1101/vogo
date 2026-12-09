# Server 开发规则

本文件补充仓库根规则，适用于 `apps/server/`；下文目录均相对本目录。GoFrame 用法按根规则的仓库技能入口查阅。

## 分层与生成代码

- 分层为 `api -> controller -> service -> dao`，禁止新增或恢复 `internal/logic`。`internal/cmd` 放命令定义和启动编排（启动检查、节点号租约、按顺序启动后台任务）；路由和全局中间件注册放 `internal/router`：`routes.go` 只放全局中间件和入口，`/api/v1` 下的公开接口放子包 `internal/router/api`，后台接口放子包 `internal/router/admin`：认证与中间件链在 `admin.go`，各模块的路由放与 `controller/admin/<模块>` 同名的文件，新模块新建文件并在 `Bind` 里调用。路由直接引用 `controller/<admin|api>/<模块>` 包里的控制器，不经过别名聚合；`controller/admin` 根包只保留代码生成的路由登记。单向依赖 `cmd → router → router/api、router/admin`，其他包不引用它们，结构测试检查。
- `api` 只定义对外 `Req/Res`、`g.Meta`、参数校验和接口说明。后台管理接口放 `api/admin/<module>`，不用 `v1/v2`；开放接口放 `api/api/<module>/v1`、`v2` 等版本目录。
- `controller/admin/<module>`、`service/<module>` 与 `api/admin/<module>` 一一对应；开放 API 也按其模块及版本对应拆分。
- `service/system` 按子域分成子包（清单见 [服务包边界](../../docs/server-service-boundaries.md)），子包间只能按层单向依赖；根目录只放跨子包的契约测试和集成测试。新功能放进对应子包，找不到合适的子包时先提出新建子包，不放根目录。
- `controller` 接收 `Req`、入口校验、调用 `service` 或 `dao`、组装 `Res`。简单且不可复用的逻辑可直接用 `dao + do`。
- 复杂逻辑、事务、多表写入、状态流转、权限风控、跨模块复用放在 `service`。`service` 不直接以 `api/admin` 或 `api/api` 的 `Req/Res` 为入参或返回值；`model` 只放内部公共 `Input/Output`、业务模型和复用结构。
- 分层以外的包不在 `internal` 下平铺新的顶层目录，按用途放：只有一个使用方的代码放进使用方的包；多个使用方共用的项目组件平铺放 `internal/library/<名称>`，不再分组；对接云厂商的按能力分包、包内一家一个文件（如 `kms`、`objectstore`、`sms`），不按厂商分包：对接外部系统、只管“怎么连、怎么发、怎么写”的包，进程启动时就确定的运行环境（版本、运行模式、数据目录、环境变量里的配置），安全能力，以及 middleware、controller 和多个 service 共用的项目约定（请求上下文、租户、报错编码与翻译、操作日志、字段权限、列表筛选、数据引用关系、PostgreSQL 查询辅助，以及回收站资源目录这类多个模块共用的元数据）。只有常量的（例如内容类型、Agent 敏感配置的保留键、实际生效角色的固定 SQL）放 `internal/consts`。业务编排一律在 `service`，`library` 不依赖 `service`，结构测试检查这一点。不在 `internal` 根目录新建目录。
- 通用工具放 `utility/<名称>`（与 `internal` 同级）：不含业务规则，不读配置，不连数据库和 Redis；除标准库和第三方库外只依赖 `internal/library/inputerror`、`internal/consts`（用于返回按编码翻译的报错）。`utility` 根目录不放代码，只放子包。需要读配置、连数据库或带业务规则的代码不算工具，按上一条放置；测试辅助（测试库入口、业务夹具等）和会重建数据库的集成测试放 `internal/test/<名称>`；不属于某一个包的仓库规则检查（初始化 SQL、配置文件、全仓源码约束、需要链接全部 service 的注册表核对）放 `internal/test/repocheck`，各包只测自己的代码。
- `dao/do/entity` 的 Go 文件只能由 `gf gen dao` 生成，禁止用编辑器、补丁、脚本或复制粘贴手工新增、修改；即使顶层 DAO 文件头允许修改也不例外。扩展行为在 `service` 或独立非生成目录封装。
- 生成目录可保留 `.gitkeep`，不放业务代码、手写 Go 文件或临时脚本。发现非 CLI 生成的 Go 文件时，先核对归属和本轮修改范围；在授权范围内删除手写文件后重新生成，不能直接修补生成文件或删除他人改动。

## 给人看的文字

后端产生、给人看的文字一律用编码加参数，按请求语言（Accept-Language，zh-CN / en-US）翻译；设计与已知局限见 [后端文字按编码翻译](../../docs/superpowers/specs/2026-12-05-server-text-i18n-design.md)。数据（用户填写的内容、初始化数据、第三方原文）不翻译。

- 文案登记在 `internal/library/i18n/locales/<语言>/<领域>.json`，中英文都写；编码形如 `<领域>.<名称>`。不要建 `manifest/i18n`、`manifest/config/i18n` 或 `i18n` 目录：GoFrame 自带的 i18n 会自动加载它们，参数校验器会把报错编码换成固定语言的文字（`internal/test/repocheck` 有测试检查）。
- 报错用 `inputerror.New/Invalid`；校验标签每条规则都写编码（`v:"required#user.username_required"`）。不要把 `err.Error()` 当编码，底层包直接返回按编码创建的报错。
- 写进表、之后再显示的系统文字存编码，参数存同一行的 `text_params`，读出用 `i18n.Stored`；报错写库用 `safelog.PublicMessage`，会写进表的内部报错用 `inputerror.Internal/Wrap`；系统站内信用 `inbox.SystemText`。存编码的列按页面文字搜索用 `i18n.SearchCondition`。
- 初始化 SQL 写入的内置菜单标题，内置角色、部门、岗位、定时任务、字典的名称和备注写内置数据编码 `<领域>.seed.<名称>`（菜单为 `menu.seed.<菜单名>`），统一响应、报错参数和 CSV 导出按语言换成译文，按名称搜索用 `fieldpolicy.TranslatedKeywordSQL`；编辑时提交的文字没改就用 `i18n.KeepSeedKey` 保留编码。新增内置数据要同步登记中英文。
- 系统替用户填进数据列的默认内容按写入人的请求语言生成；发到系统外的文字收件人是请求人时用请求语言，否则用默认语言。服务器日志照旧写中文。
- `internal/library/i18n` 的覆盖测试检查编码都已登记、都被用到，以及上面几条写法。

## 按改动选择步骤

- 先查看同类模块和关键行为测试；局部逻辑、注释、文档修改不自动触发改表或代码生成。
- 表结构变化：遵守根规则中的数据库细则，同步 `manifest/sql/` 初始化 SQL、约束、索引、字段注释和测试；应用到本地数据库并确认结构一致后再运行 `gf gen dao`。
- 接口定义变化：更新 API `Req/Res`、校验和文档，按现有模式在 `controller/<admin|api>/<模块>` 补齐 controller 并在 `internal/router` 绑定。不要运行 `gf gen ctrl`：它按 GoFrame 默认目录生成，和本项目按模块分包的控制器结构不符，会生成几百个无用文件。
- 路由、权限或前端接口变化：同步路由注册、权限中间件、菜单 SQL、角色菜单、接口文档、前端 API、类型和页面调用。
- 根据影响覆盖参数校验、租户隔离、权限、事务失败、唯一约束及关键 SQL/ORM 行为。

## 运行与验证

命令在 `apps/server/` 下执行。开发启动用 `gf run main.go`；`gf gen dao` 仅在上面的对应场景运行；升级 GoFrame 用 `make up`（`gf up -a`，同时升级命令行工具并自动修复代码），Agent 的 task 模块在 `apps/agent/task` 下运行 `gf up -f`。

- 局部代码改动先运行受影响包的 `go test`；根据回归范围选择包路径或 `-run`，不要把示例占位符当作命令执行。
- 跨模块、公共基础设施、认证授权、租户隔离、依赖或构建配置改动，运行 `go test ./...`；无法确定影响范围时也运行全量测试。CI 保留后端全量检查。
- 数据库隔离、并发或结构变化还需按数据库细则运行真实 PostgreSQL 集成测试；环境缺失时说明未验证项。CI 的重置测试库配置仅用于专用测试库，不能套用到开发或生产数据。
- 连库的测试只能连 `VOGO_PG_INTEGRATION_DSN` 指定的测试库：不经 `bizfixture` 或 `pgtest.NewTenant`、直接连库的测试开头先调用 `pgtest.RequireDB(t)`；能连 PostgreSQL 的测试包在 `TestMain` 里调用 `pgtest.Main`（契约测试会检查），没开 `VOGO_RUN_DB_TESTS` 时它把配置文件里的数据库换成连不上的地址。
