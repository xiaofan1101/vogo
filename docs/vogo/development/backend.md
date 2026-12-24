# 后端开发规范

适用于 `server/`（GoFrame v2，module 名 `vogo`）。修改后端代码、接口或配置前，读本页与任务相关的章节；下文目录均相对 `server/`。

新代码照第 3 节的参考实现写，不自创新的写法。现有代码里与本页不一致的写法不作为新代码的依据；代码生成器的模板（`internal/service/devtool/tpl`）也按本页，生成结果与本页不一致时改模板。

相关规范：

- 建表、事务、索引、Raw SQL、初始化 SQL：[数据库开发规范](database.md)
- 字典：[字典约定](dictionaries.md)
- `service` 子包清单与边界：[服务包边界](backend-service-boundaries.md)
- 后端文字翻译的设计与已知局限：[后端文字按编码翻译](../design/2026-12-05-server-text-i18n.md)
- 列表筛选：[业务列表筛选](../features/system/list-filters.md)
- GoFrame 用法：[仓库 goframe-v2 技能](../../../.agents/skills/goframe-v2/SKILL.md)

## 1. 目录结构

```text
server/
├── api/admin/<模块>/<资源>/v1/  后台请求与响应，每个接口一个文件，资源目录放生成的 Go 接口
├── api/api/<模块>/v1/           开放接口（/api/v1），按版本分目录
├── internal/
│   ├── cmd/                    命令定义和启动编排（启动检查、节点号租约、按顺序启动后台任务）
│   ├── router/                 routes.go 放全局中间件和入口；api/ 放开放接口路由；
│   │                           admin/ 放后台路由：admin.go 是认证与中间件链，<模块>.go 是各模块路由
│   ├── middleware/             trace、租户事务、认证、权限表 permission.go、字段权限、操作日志、统一响应
│   ├── controller/admin/<模块>/<资源>/ 后台控制器，按资源整体绑定
│   ├── controller/api/<模块>/   开放接口控制器
│   ├── service/<模块>/          业务逻辑；service/system 按子域分子包
│   ├── model/                  service 的 Input/Output 和内部业务模型（大模块用子包，如 model/jobcenter）
│   ├── dao/ model/do/ model/entity/   gf gen dao 生成，禁止手改
│   ├── library/<名称>/          多个使用方共用的项目组件，平铺不分组（清单见第 12 节）
│   ├── consts/                 只有常量的定义
│   └── test/                   测试辅助（pgtest、bizfixture 等）和仓库规则检查 repocheck
├── utility/<名称>/              通用工具：不含业务规则、不读配置、不连数据库和 Redis
├── manifest/sql/               public.sql、shared.sql：表结构和种子；tenant_partitions.sql：租户分区函数；roles.sql：运行账号授权；devtool.sql：开发用可视化建表
├── manifest/config/            config.yaml：本地开发的启动配置；config.example.yaml：生产配置的无密模板；README.md：生产部署说明
└── hack/                       hack.mk、gf 的配置、tools/（gen-api-contract、field-catalog）
```

## 2. 分层与放置

调用方向是 `router → controller → service → dao`，没有 `internal/logic`，也不新增或恢复它。

| 层 | 做什么 | 不做什么 |
| --- | --- | --- |
| `api` | 对外 `Req/Res`、`g.Meta`、参数校验和接口说明 | 不放业务逻辑 |
| `controller` | 接收 `Req`、入口校验、调用 `service`，把 Output 转成 `Res`；简单且不可复用的逻辑可直接用 `dao + do` | 不开事务，不包装 `service` 返回的报错，不手写响应 |
| `service` | 复杂逻辑、事务、多表写入、状态流转、权限风控、跨模块复用 | 不以 `api` 的 `Req/Res` 为入参或返回值，不引用 HTTP 请求对象 |
| `dao/do/entity` | 数据访问与表结构 | 只由 `gf gen dao` 生成 |

- 后台接口放在 `api/admin/<模块>/<资源>/v1`，开放接口放在 `api/api/<模块>/v1`。资源包内按操作命名请求和响应，如 `GetListReq`、`GetListRes`、`GetOneReq`、`CreateReq`、`UpdateReq`。同一资源共用的字段放在版本目录的独立文件，多资源共用的类型可放在模块包。模块包不声明请求。
- `internal/router/routes.go` 负责入口和全局中间件。`internal/router/admin/<模块>.go` 和 `internal/router/api/api.go` 在各自路径和中间件分组内用 `group.Bind(资源包.NewV1())` 绑定整个控制器。中间件顺序或分组不同的操作要拆到不同资源包。依赖方向保持 `cmd → router → router/api、router/admin`。
- `service/system` 按子域分成子包（清单见[服务包边界](backend-service-boundaries.md)），子包间只能按层单向依赖；根目录只放跨子包的契约测试和集成测试。新功能放进对应子包，找不到合适的子包时先提出新建子包，不放根目录。
- `model` 只放内部公共 `Input/Output`、业务模型和复用结构。
- 分层以外的代码按用途放，不在 `internal` 根目录新建目录：
  - 只有一个使用方的代码放进使用方的包。
  - 多个使用方共用的项目组件平铺放 `internal/library/<名称>`，不再分组。包括：对接外部系统、只管“怎么连、怎么发、怎么写”的包；进程启动时就确定的运行环境（版本、运行模式、数据目录、环境变量里的配置）；安全能力；middleware、controller 和多个 service 共用的项目约定（请求上下文、租户、报错编码与翻译、操作日志、字段权限、列表筛选、数据引用关系、PostgreSQL 查询辅助、回收站资源目录这类共用元数据）。
  - 对接云厂商的按能力分包、包内一家一个文件（如 `kms`、`objectstore`、`sms`），不按厂商分包。
  - 只有常量的（例如内容类型、实际生效角色的固定 SQL）放 `internal/consts`。
  - 业务编排一律在 `service`；`library` 不依赖 `service`。
- 通用工具放 `utility/<名称>`（与 `internal` 同级）：不含业务规则，不读配置，不连数据库和 Redis；除标准库和第三方库外只依赖 `internal/library/inputerror`、`internal/consts`。`utility` 根目录不放代码，只放子包。
- 测试辅助（测试库入口、业务夹具等）和会重建数据库的集成测试放 `internal/test/<名称>`；不属于某一个包的仓库规则检查（初始化 SQL、配置文件、全仓源码约束、需要链接全部 service 的注册表核对）放 `internal/test/repocheck`，各包只测自己的代码。
- `dao/do/entity` 的 Go 文件只能由 `gf gen dao` 生成，禁止用编辑器、补丁、脚本或复制粘贴手工新增、修改，即使顶层 DAO 文件头允许修改也不例外；扩展行为在 `service` 或独立非生成目录封装。生成目录可保留 `.gitkeep`，不放业务代码、手写 Go 文件或临时脚本。发现非 CLI 生成的 Go 文件时，先核对归属和本轮修改范围；在授权范围内删除手写文件后重新生成，不能直接修补生成文件或删除他人改动。

上面的放置规则大多由 `internal/test/repocheck` 的结构测试检查（第 15 节）。

## 3. 新增后台模块：参考实现

新的后台 CRUD 模块照「岗位」（权限前缀 `system:post`）写；需要部门数据范围时，再参考「CMS 文档分类」（`internal/service/content/cms_document.go`、`internal/service/content/field_permission.go`）。

| 层 | 参考文件 |
| --- | --- |
| API | [岗位定义](../../../server/api/admin/system/post/v1/)和 [IPostV1](../../../server/api/admin/system/post/post.go) |
| Controller | [岗位控制器](../../../server/internal/controller/admin/system/post/)，构造函数在 `post_new.go`，转换函数在 `post.go` |
| Input/Output | `internal/model/admin_operations.go` 的 `PostListInput`、`PostItem`、`PostListOutput`、`PostCreateInput`、`PostUpdateInput` |
| Service | `internal/service/system/org/post.go` |
| 路由 | `internal/router/admin/system.go` 的 `/post` 分组 |
| 权限 | `internal/middleware/permission.go` 的 `permissionRules` |
| 前端 | 见[前端开发规范](frontend.md)第 4 节 |

### 3.1 标准接口

| 接口 | 方法 | 请求 | 权限码 |
| --- | --- | --- | --- |
| `/<资源>/list` | GET | `page`（`d:"1"`）、`pageSize`（`d:"10"`，最大 100）、搜索栏字段、`filters`、`createdFrom`/`createdTo` | `<领域>:<资源>:list` |
| `/<资源>/detail` | GET | `id`；只在列表项不含全部可编辑字段时提供，给编辑表单作初值 | `<领域>:<资源>:edit` |
| `/<资源>/create` | POST | 新增字段，不接受顶层 `id` | `:add` |
| `/<资源>/update` | POST | 修改字段和必填的 `id` | `:edit` |
| `/<资源>/delete` | POST | `ids []int64`，`required\|max-length:100` | `:delete` |
| `/<资源>/status` | POST | `ids []int64` + `status`（`in:1,2`） | `:edit` |

- 权限码格式 `<领域>:<资源>:<动作>`，全小写，多词用连字符（`system:dict-type:list`）。
- 按需求裁剪，不强制全部实现；不做后端未实现的假功能。
- 改状态和删除一律按 `ids` 批量传，单条操作也传一个元素的数组（`api/admin/status_contract_test.go`）。
- 启用、停用用模块的编辑权限码：有 `:edit` 用 `:edit`，模块只有 `:manage` 一个写权限时用 `:manage`，不另设 `:status`。有单独业务含义的状态变更才用单独的权限码：发布并投递（`system:notice:status`、`member:notice:publish`、`cms:doc:publish`）、停用整个租户（`tenant:status`）、发票和合同状态（`tenant:commerce:invoice`、`tenant:commerce:contract`），以及没有编辑操作的 Agent 节点（`agent-manager:node:status`）。

### 3.2 API

[新增岗位](../../../server/api/admin/system/post/v1/post_create.go)和[修改岗位](../../../server/api/admin/system/post/v1/post_update.go)各有一个文件，共用 [Fields](../../../server/api/admin/system/post/v1/post.go)。新增请求在 `g.Meta` 声明 `rejectId:"true"`，由 `RejectAmbiguousParams` 拒绝客户端额外提交的顶层主键，包括零值和空值。修改请求显式声明主键并校验必填和取值范围。只有一个配置、无需新增记录的资源只提供修改接口。

- 列表响应是 `Items` + `Total`（`json:"items"`、`json:"total"`），不用 `list`、`rows`。
- 响应里的 `int64` ID 写 `json:"id,string"`，请求里的 ID 用普通 `json:"id"`（`api/admin/id_precision_test.go`）。
- 响应里的时间是字符串，由 controller 用 `viewtime.Format` 转（第 7 节）；列表项内嵌 `AuditInfo`（创建人、修改人、时间）。
- 请求里的字符串、切片、映射字段都要声明上限，且不超过数据库列宽；json 标签等于字段名的规范键名；每条校验规则都写编码（第 6 节）。这些由 `api/admin` 包的测试检查。
- `g.Meta` 写分组内的短路径（`path:"/list"`），路由用 `group.Group("/post", ...)` 建分组。

### 3.3 Controller

在 `server` 运行 `make ctrl`。保留 GoFrame 生成的接口签名，在 `NewV1` 里初始化服务字段。一个操作一个方法文件，例如 [post_v1_create.go](../../../server/internal/controller/admin/system/post/post_v1_create.go)。

```go
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
    err := c.postSvc.Create(ctx, mapPostCreateInput(req))
    return &v1.CreateRes{}, err
}
```

### 3.4 Service

服务使用导出类型。无状态服务由 `New()` 构造，包内有多个服务时显式区分，如 `systemorg.NewPostService()`。持有进程状态的服务通过 `Default()` 等固定入口取得共享实例。具体约定见[服务包边界](backend-service-boundaries.md#服务实例)。

Input、Output 放 `internal/model`，按指针传入。

列表（`List`）：

- 用 `listfilter.ParseListCreatedRange` 解析创建时间范围，`listfilter.Prepare` 解析「更多筛选」。
- 先 `Count()` 再 `Limit((Page-1)*PageSize, PageSize)` 取数。
- 显式写 `Fields(...)`。普通租户列表默认 `id DESC`，字符串主键的平台列表默认 `created_at DESC, id DESC`。已有发布、业务及索引顺序保留并补唯一键。人工顺序用 `sort ASC, id ASC`。不同租户的记录混排时补足租户键。
- 可排序的接口成对接收 `sortBy`、`sortDirection`。在入口调用 `listfilter.WithSort` 校验当前资源的 `sortable`、方向和查看权限，服务层用 `listfilter.Order` 传入固定别名和默认顺序，选择列与唯一键同向。筛选字段和排序字段分别登记，不从请求拼 SQL。后台导出预检、创建、执行沿用原业务范围与独立的排序参数，执行时刷新权限并用 `listfilter.RecheckSort` 复核。
- 仅人工顺序字段用 `*int` 接收，`pgmodel.ManualOrder` 的查询必须限定租户和分组。未传时新增取组内最大值加一，编辑保留原值，显式 0 有效。上限为 PostgreSQL integer 正数上限或更小的业务限制。不可再追加时返回可翻译的错误。
- 树结构变更事务先取 `pgmodel.LockTreeChange`。同级调序用 `pgmodel.Reorder`，校验操作和字段权限，核对整组及原顺序，限制每组最多 1,000 项。禁止局部数据范围、保护项和身份源托管项绕过校验。参见[列表排序设计](../design/2026-12-18-list-sorting.md)。
- 空结果返回 `[]T{}` 而不是 `nil`。
- 用 `audituser.Fill` 补创建人、修改人姓名；在租户事务里用 `audituser.FillTx`。
- 关键字搜索写 `fieldpolicy.KeywordSQL`，存编码的列用 `fieldpolicy.TranslatedKeywordSQL`（第 5 节）。

新增、修改分别实现 `Create` 和 `Update`。新增输入不含主键，修改输入携带主键，缺失记录返回业务错误。两者可共用字段转换、校验和事务辅助函数。禁止根据主键的零值选择写入方式。详见[岗位服务](../../../server/internal/service/system/org/post.go)。

- 写操作放进 `tenancy.WithTenantContext`，事务里每个查询都 `.TX(tx)`，条件都带 `TenantId`。
- 新记录的 ID 用 `snowflake.GenID()`；写入用 `do` 对象，填 `CreatedBy`/`UpdatedBy`，不填 `CreatedAt`/`UpdatedAt`/`DeletedAt`。
- 唯一冲突由数据库唯一索引兜底，按 PostgreSQL 错误码 `23505` 加约束名识别，再转成业务报错（`isPostCodeConflict`）。
- 编辑和改状态检查影响行数：单条看 `RowsAffected`，批量用 `pgmodel.RequireAffected(result, err, len(ids), "<编码>")`。
- 批量 ID 先 `batchids.NormalizeInt64`（去重，上限 100）。业务队列、任务告警和导出任务的取消接口收 `ids` 与 `pendingOnly`。多个 ID 强制只处理等待中的记录，单个 ID 的批量入口也传 `pendingOnly: true`。状态条件必须落实到行锁校验或更新条件中。
- 部门删除仅允许空的手工部门，先按删除前的树检查整批引用，再执行删除，不采用菜单的子节点优先删除顺序。
- 删除：`LockUpdate` 锁住记录，`relations.ValidateDeletedDataReferences(ctx, tx, "<表>", id, true)` 检查引用，先写 `DeletedBy` 再 `.Delete()`（软删除），见第 3.5 节。
- 内置数据的名称存编码，编辑时用 `i18n.KeepSeedKey` 保留编码（第 6 节）。

### 3.5 删除前的引用检查

项目禁止数据库外键，「哪张表的哪一列指向哪张表」登记在 `internal/library/relations`（`TenantReferenceColumns`，代码生成的模块由生成的代码登记）。受保护的表（`relations.ReferenceProtectedTables`：回收站登记的租户资源，即 `recyclecatalog.DeletedDataResources` 里不带 `NoTenant` 的；以及被强关系引用的租户表，含代码生成的模块登记的）被删除时——软删除和物理删除都算——**必须**在删除事务里、删除之前调用引用检查：

- 还没锁住记录时调用 `relations.RestrictDeletedDataChildrenTx(ctx, tx, "<表>", id)`：先锁住记录，不存在时报 `relations.record_missing`；
- 已经锁住记录（模块要先报自己的「不存在」提示）时调用 `relations.ValidateDeletedDataReferences(ctx, tx, "<表>", id, true)`；物理删除（回收站永久删除、不支持软删除的表）传 `false`，强关系和历史引用、回收站里的子记录都算。

确实不需要检查的删除（保留期清理、套餐同步收回菜单、会员本人注销等）按函数登记在仓库检查的豁免名单（`internal/test/repocheck/delete_reference_check_test.go` 的 `deleteReferenceCheckExemptions`）：豁免哪些表、为什么，业务代码里不另写标记。

模块自己的专门提示（如「该用户是部门负责人」「请先删除子菜单」）放在引用检查之前；批量删除逐条检查，有上下级的先删下级（同一批里还没删的下级会被算作引用，见 `system/menu` 的 `menuIdsChildrenFirst`）。平台跨租户删除时，传给检查的上下文要换成被删除记录的租户（`bizctx.WithValues`，见 `agentmanager` 的 `referenceCheckContext`）。还有未删除的子记录以强关系指向它时报 `relations.dependents_exist`，提示按请求语言列出引用方的名称和条数（删除部门时：「仍有数据引用该记录：用户 3 条；任务 1 条。请先处理这些记录」），只数当前租户、未删除、强关系的子记录，不显示表名、ID 和记录内容；名称登记在 `relations` 的 `referenceTableNames`（编码 `relations.tables.<表>`），新增子表时一并登记中英文（`TestReferencingTablesHaveDisplayNames`），代码生成的模块用表注释登记（`RegisterGeneratedTableName`）。回收站永久删除前的检查（`activeOnly` 为 `false`）强关系和历史引用都算，回收站里的子记录也算，报 `relations.purge_dependents_exist`。

代码生成的模块可以引用任何回收站登记的租户资源，所以即使现在没有登记的表引用某个资源，它的删除也要调用检查。

**连带删除**：删除父记录时一起删除的从属记录（`recyclecatalog.DeletedPermissionRelations`，例如运行环境的 Agent 配置、任务的依赖）只经 `relations.SoftDeletePermissionRelationsTx` 删除，它按这份登记逐条软删除并写删除批次，不在模块里另写。引用检查按同一份登记自动查从属记录有没有被别的数据以强关系引用（永久删除时强关系和历史引用都算、回收站里的子记录也算），引用方和条数一并列进提示；从属记录之间、从属记录指向父记录的引用不算。所以引用检查要在连带删除之前调用，检查要看到还没删除的从属记录。模块自己连带删除别的资源表、又不适合登记成从属关系时（例如删除节点时撤销并删除它的证书），在同一处对被连带删除的每条记录做引用检查。

**强关系与历史引用怎么选**（逐条登记在 `relations` 的 `tenantHistoricalReferences`，没列进去的都是强关系）：

| 关系 | 子记录是什么 | 删除父记录时 | 例子 |
| --- | --- | --- | --- |
| 强关系 | 还在起作用的配置或业务数据，父记录删了它就指向一条无效的记录 | 拦下，先处理子记录 | 上级部门、所属分类、部门负责人、会员等级和分组、任务的告警规则 |
| 历史引用 | 已经发生的事：日志、流水、发送和执行记录、收件记录、已撤销的凭证、用过或过期的票据；或父记录删除后自动失效、恢复后重新生效的授权映射 | 照常删除，子记录保留、照样显示 | 登录日志、积分流水、短信发送记录、告警事件、任务执行记录、身份源角色映射 |
| 从属关系 | 随父记录一起删除、一起恢复（`recyclecatalog.DeletedPermissionRelations`，删除时用 `relations.SoftDeletePermissionRelationsTx`） | 不算引用；从属记录被别的数据引用时拦下 | 用户角色、角色菜单、公告收件人、任务依赖、运行环境的 Agent 配置 |

拿不准时选强关系：拦下删除不丢数据，以后可以再放开；历史引用的子记录要能在父记录删除后独立显示（保存追溯需要的名称、编码等快照）。流程（`FlowSnapshotReferences`）和开放 API 令牌（`managedAPIRevocableReferences`）引用用户、角色、部门、配置应用、任务的列是可撤销的授权或快照，不进孤儿关系，删除父记录时不拦。

**开发时的检查**：`internal/test/repocheck/delete_reference_check_test.go` 扫描 `internal` 下的非测试代码，找出对每张受保护的表的删除（`Data(do.<表>{DeletedBy: ...})`、对 `dao.<表>`/`tx.Model(dao.<表>.Table())` 开头的查询或赋过这类查询的局部变量调用 `Delete()`（含 `Unscoped` 之后的物理删除）、SQL 里的 `DELETE FROM <表>` 和 `UPDATE <表> SET ... deleted_at = ...`，以及连带删除从属记录的 `SoftDeletePermissionRelationsTx`、`recycle.SoftDeleteOwnedRelationsTx` 的父表参数），要求所在函数在这之前以同一张表的字面量调用上面两个检查之一，或这个函数在豁免名单里登记了这张表（连带删除了别的受保护表的，对那张表也要检查）；拼 SQL、执行删除的未导出辅助函数，看它在包内的每个调用方调用之前做了没有。漏了就失败并写明哪个文件、哪个函数、哪张表、怎么补。豁免名单里标了 `unreferenced` 的，理由依赖「没有强关系引用这张表」，以后有表以强关系引用它时检查会失败；用不到的条目（函数已不存在、已改为做检查、不再删除登记的表）也会失败。没有模块删除入口的回收站资源写进 `tenantResourcesWithoutModuleDelete`。把查询当参数传进来、表名是变量的删除认不出来，所以每个回收站资源至少要找到一处删除，或写明没有删除入口的理由。

连库的行为测试：代码生成的模块真实登记引用后删除被拦、提示带引用方和条数（`devtool` 的 `TestGeneratedReferencesBlockDeletingTheirParentsPostgres`，含从属的 Agent 配置被引用时删除运行环境），平台跨租户删除按目标租户检查（`agentmanager` 的 `TestPlatformEnvironmentDeleteChecksReferencesInTheTargetTenantPostgres`）。

### 3.6 清理不能留下孤儿

按保留期、过期或定时删除数据的清理（定时任务里的日志清理、运维历史数据清理、附件删除队列、归档租户清理，后台循环里的任务执行历史、流程历史、身份同步记录、Agent 诊断、会员认证记录、通知投递记录），执行后不能留下孤儿巡检会报出的记录。孤儿巡检（`system/maintenance` 的 `ScanOrphanDataCron`，即每天的「数据完整性巡检」）按 `relations.TenantOrphanRelations` 逐条查：强关系要求父记录存在，父表能软删除时还要求未删除；历史引用只要求父记录物理上还在。平台表另有一组关系（`publicOrphanRelationQueries`）。所以清理删除的表只要被别的表引用，不论强关系还是历史引用，都要在同一个事务里处理引用它的记录，按业务语义选做法：

| 做法 | 什么时候用 | 例子 |
| --- | --- | --- |
| 父子一起删 | 子记录只是父记录的组成部分，随父记录一起过保留期 | 任务执行连同分片、尝试、日志；流程实例连同任务、事件；身份同步记录连同明细；分片上传记录连同分片 |
| 父记录等引用它的记录清掉后再删 | 引用它的记录有自己的保留期、可能更晚到期，父记录先删会让它指向不存在的记录 | 还有未清理告警事件、还被子执行引用的任务执行（`jobcenter` 的 `buildDeleteExpiredExecutionsSQL`）；还有付款、退款、发票、合同的订单（归档租户清理的 `tenantPurgePublicChildReferences`）；保留窗口内配置发布的对比基线 |
| 清掉引用列 | 子记录要保留，引用只用来关联，父记录不在了它没有用处 | 配置发布记录指向已删除基线的 `base_release_id` 清成 0；附件永久删除后，删除队列里重新排队的迁移旧副本把 `attachment_id` 清成 0，队列管理显示为「无主文件」 |

不改保留期的长短：「等引用它的记录清掉后再删」只让还被引用的父记录多留一阵，不提前删除没到期的记录。删父记录和处理子记录分在两个事务里时，中途失败或进程退出就会留下孤儿，所以放在同一个事务里（例如过期导出的文件和导出任务的文件引用，`exporttask` 的 `clearExpiredExportArtifact`）。

引用列只写已经存在的父记录：父记录还没建好时子记录不带它的编号，建好父记录的同一个事务里再写上。例如上传时先登记的删除队列记录（上传中，`provisioning`）在附件登记前不带附件编号（`attachment_id` 为 0，队列管理显示为「上传中的文件」），登记附件的同一事务把它标为完成并写上附件编号（`attachment` 的 `insertProvisioningQueueRowTx`、`finalizeAttachmentUploadTx`）；上传失败、登记失败或进程中途退出时它一直不关联附件，删除队列照常按定位快照删除已写入的文件。带着还不存在的编号，巡检恰好在这期间运行就会把它报成孤儿。上传超过等待期、上传中记录已被清理任务领走后上传才写完（或大文件合并接手时发现补偿记录已被领走）时，登记会失败，并为写出的对象另登记一条待删除记录（`queueReclaimedUploadCleanup`），存储里不留下既没有附件记录、也没有待删除记录的文件。

**检查方式**：

- 每项清理在所在包的 `init` 里登记进 `internal/library/cleanupcatalog`（名称和「对全部租户运行一轮」的入口）。什么时候运行仍由定时任务或后台循环决定，目录不调度。
- `internal/test/cleanupcheck` 的连库测试 `TestCleanupsLeaveNoOrphansPostgres` 给每项登记的清理造跨保留期的父子数据（父记录过期子记录没过期、父子都过期、子记录过期父记录还在用），按名称顺序把全部清理运行两轮；造好的数据先巡检一遍，必须报不出孤儿（另造一条临时孤儿确认巡检查得到测试租户）；每运行一项就用孤儿巡检的同一套查询（`ScanTenantOrphans`、`ScanPublicOrphans`）巡检测试租户，都报不出孤儿；最后核对过期的删了、还被引用或没到期的留着。
- 不连库也会跑的 `TestEveryCleanupHasOrphanScenario`、`TestEveryRegisteringPackageIsImported` 要求每项登记的清理在 `cleanupScenarios` 里有测试数据、登记清理的包都被测试文件引入。
- 新增清理时：在所在包登记、在 `cleanupScenarios` 加测试数据、在测试文件里引入所在包。清理删除的是受保护的表时，还要在仓库检查的豁免名单（第 3.5 节）里写明怎么处理引用它的记录。

## 4. 新模块要同步登记的地方

| 事项 | 位置 | 检查 |
| --- | --- | --- |
| 建表、索引、RLS | `manifest/sql/shared.sql`；新租户表加进 `internal/library/tenancy` 的 `tenantScopedTables` | `repocheck/tenant_table_contract_test.go`；索引以 `tenant_id` 开头：`repocheck/tenant_index_contract_test.go` |
| 生成 dao/do/entity | 按[数据库开发规范](database.md)运行 `gf gen dao` | — |
| 路由 | `internal/router/admin/<模块>.go` | — |
| 权限规则 | `internal/middleware/permission.go` 的 `permissionRules`（或免检列表） | `middleware/permission_test.go`：受保护路由都要有规则 |
| 菜单与按钮 | `shared.sql` 的 `admin_menu` 种子：页面行 `type=2`、`component` 写 `#/views/...`；按钮行 `type=3`、带 `auth_code`；标题写 `menu.seed.<Name>` | 种子文字翻译测试 |
| 超管授权 | `shared.sql` 的 `admin_role_menu`，写 `INSERT … SELECT … WHERE code='superadmin'` | `TestSharedInitSQLRoleMenuSeedsReferenceExistingMenus` |
| 套餐 | `public.sql` 的 `tenant_package.menu_ids`；租户菜单由 `service/system/menuseed` 按套餐派生 | — |
| 平台专属权限 | 前缀加进 `service/system/platformmenu/platformmenu.go` | — |
| 文案 | `internal/library/i18n/locales/{zh-CN,en-US}/<领域>.json`；菜单标题在 `menu.json` | `library/i18n` 覆盖测试 |
| 操作日志 | `operlog.json` 的 `operlog.modules.<路由第一段>`、`operlog.actions.<动作>`；要记录「查看」时加进 `service/system/config/list_settings.go` 的 `OperationLogModules` 和 `service/system/config/definitions.go` 里 `sys.log.module` 的默认值 | — |
| 回收站 | `internal/library/recyclecatalog/deleted_data_catalog.go`；`shared.sql` 的回收站资源行；`permission.go` 的 deleted-data 权限码；`menu.seed.<前缀>_deleted_<动作>` 文案 | `TestSeededRecycleBinButtonsMatchTheCatalog` 等 |
| 数据引用 | `internal/library/relations` 的 `tenantSoftDeleteTables`、`tenantHistoricalReferences`、`TenantReferenceColumns`、`referenceTableNames`（代码生成的模块由生成的代码登记，见下文）；删除前做引用检查（第 3.5 节） | `TestOrphanSoftDeleteMetadataMatchesSharedSchema` 等 |
| 字段权限 | 重新生成 `internal/library/fieldpolicy/catalog.json`（第 14 节）；有行级范围的资源注册 `fieldpolicy.RegisterRecordAccess`，没有的在 `repocheck/field_record_scope_test.go` 写明理由 | `field_catalog.py --check` |
| 列表筛选 | `internal/library/listfilter/catalog.json` 加资源（前端共用） | — |
| 生成文档 | `go run ./hack/tools/gen-api-contract`（第 14 节） | `TestGeneratedFilesAreCurrent` 比对 |
| 前端 | API、类型、页面、语言包，见[前端开发规范](frontend.md) | — |

普通 CRUD 不用在代码里调用 `operlog`，中间件会按路由自动记录；只有平台级、关键操作才先 `operlog.Require(ctx)` 再 `operlog.Record(...)`，对象类型登记 `operlog.targets.<类型>` 文案。

### 代码生成的模块

后台「代码生成」（`internal/service/devtool`）生成的模块与手写模块接入同样的机制。资源码是 `<模块>:<表名>`，表名去掉模块前缀、下划线换成连字符（如 `demo:order-item`）；权限码、回收站资源、字段权限资源和「更多筛选」目录的键都用它。上表中由生成代码和生成器完成的部分：

| 事项 | 生成后的状态 |
| --- | --- |
| 路由、权限规则 | 生成器按模块和表名排序重写 `internal/router/admin/generated.go`，各资源用 `NewV1()` 整体绑定。控制器包在 `init` 中登记权限、回收站权限和导出任务。契约工具从正式路由及权限注册表读取结果 |
| 租户表、软删除表 | 生成的 service 在 `init` 里调用 `tenancy.RegisterGeneratedTable`（租户备份、恢复、数据导出和租户数据清理按这份白名单逐表处理，不登记就漏掉这张表的数据）和 `relations.RegisterGeneratedSoftDeleteTable`（引用这张表的强关系要求父记录有效）；已登记的表不变 |
| 引用列 | 生成配置里引用候选列的「引用的表」：生成的 service 在 `init` 里调用 `relations.RegisterGeneratedReference` 登记（强关系，不改已有登记），保存前调用 `relations.LockReferenceParentsTx` 检查父记录，见下文 |
| 菜单、按钮、超管 | 执行生成时写进当前租户的 `admin_menu`、`admin_role_menu`：页面，查看、新增、编辑、删除按钮，以及回收站的 `<资源码>:deleted:list`、`:deleted:restore`、`:deleted:purge` 三个按钮；按钮标题按生成人的请求语言写 |
| 回收站 | 生成的 service 在 `init` 里调用 `recyclecatalog.RegisterGeneratedResource`（显示列表里的字符串列，最多 3 列，跳过敏感列。富文本列在回收站和引用选项里只显示纯文本摘要。删除不级联，不按批次恢复），控制器调用 `middleware.RegisterDeletedDataResource`，`/admin/deleted-data/*` 认这三个权限码；页面的回收站入口见前端规范第 4 节 |
| 树形表 | 父级为本表的 `pid` 或 `parent_id`，标题为业务文本列。列表按 `pid` 懒加载，`nodeId` 回显选中项，`excludeId` 排除自己和后代。按父级筛选使用 `treeParentId`。检索时返回平铺路径。按配置登记实际父级列。服务在同一租户事务内锁定树，检查从根到新父级的节点数与移动子树高度之和，包含根和叶，最多 64 层，拒绝环、断链和超深移动 |
| 列表导出 | 有 `isExport` 列时，控制器通过 [RegisterGeneratedList](../../../server/internal/service/system/exporttask/generated_list.go) 登记 `gen_<表名>` 任务。必须同时具备查看和导出权限，列按生成配置顺序并再次应用字段权限。前端业务权限 `permissions` 和标题翻译键 `titleKey` 由 [generated-permissions.json](../../../server/internal/service/system/exporttask/generated-permissions.json) 提供。取消全部导出列后，重新生成时移除任务登记并停用匹配的导出按钮。再次生成保留现有按钮的停用状态，由管理员启用 |
| 列表筛选 | 接口带 `filters`、`createdFrom`/`createdTo`，service 按第 3.4 节写；执行生成时在 `listfilter/catalog.json` 末尾追加一项（`audit: true`，没有业务字段），已有这一项时不动，保留后来补的字段 |
| 字段权限 | 执行生成时在 `hack/tools/field-catalog/generated-resources.json` 登记资源码、表名和资源名；`hack/contract` 从生成的控制器读出接口，`field_catalog.py` 按这份清单把接口归到资源下；`repocheck/field_record_scope_test.go` 按这份清单认定生成的模块没有行级范围（列表、编辑只按租户） |
| 文案 | 字段提示、页面文字合并写进模块的翻译表和前端语言包 |

导入已有表、可视化建表与生成共用表结构和标识符检查。模块名不能使用 Go 关键字或 `main`，实体名按实际表名推导。可空的 `deleted_at` 新行默认值必须为 NULL。每个非空且无默认值的业务列都要有新增写入来源。拼接查询条件、默认排序和引用探测时，对校验过的标识符加双引号。

字段目录用操作、完整响应路径和生成登记的物理列名、查询参数识别业务字段。顶层 `total` 是分页总数，`items[].total`、`keyword`、`order` 等业务列仍须检查字段权限。树的搜索路径和父级名称遵循标题列权限。

生成的可选整数用指针区分未填写与显式 0。更新可空整数、日期、时间戳和 JSON 时，只有请求明确提交的可写字段才允许清空。JSON 还要检查 UTF-8 序列化长度与数值精度，详情也要防止将无法原样回传的数字交给编辑器。

`GET /admin/reference/options` 按 `pid` 逐层返回直接下级，每次最多 50 项。续取传同一父级和最后一项的 `afterId`，按 ID 升序读取。游标不能与按 ID 回填、路径回填或关键词查询混用。

执行生成后还要更新接口契约和字段权限目录（生成的控制器开头也写着），漏了 `TestGeneratedFilesAreCurrent` 和 `field_catalog.py --check` 会失败：

1. 在 `server` 运行 `go run ./hack/tools/gen-api-contract`。
2. 运行 `python3 hack/tools/field-catalog/field_catalog.py`，再在仓库根目录运行 `web/node_modules/.bin/oxfmt server/internal/library/fieldpolicy/catalog.json`。
3. 重新编译启动后端：翻译表、「更多筛选」目录和字段权限目录都嵌在程序里。

生成器不代跑这几步：生成在后端进程里执行，这些工具要 Go、Python、pnpm 和整个仓库的源码，还会改写全仓共用的生成文件。

表的要求：

- 可视化建表、保存配置、同步字段、预览和执行生成共用 [validateGenStructure](../../../server/internal/service/devtool/gen_safety.go)。表名和列名以小写英文字母开头，只含小写英文字母、数字和下划线。表名最多 46 个字符，给租户隔离策略名留出前缀长度。列名最多 63 个字符，整张表最多 128 列。列类型必须在[控件目录](../../../server/internal/service/devtool/generator/controls.go)中，`varchar` 可以不指定长度，指定时为 1–9999。`numeric` 须指定精度，最多 1000 位，小数位为 0 到精度值。
- 主键按数据库约束的实际顺序检查，必须为 `(tenant_id, id)`。`id` 为 `bigint NOT NULL`，由服务生成雪花 ID。租户列为 `tenant_id varchar(32) NOT NULL`。审计列 `created_by`、`updated_by`、`deleted_by` 为 `bigint`，`created_at`、`updated_at`、`deleted_at` 为 `timestamptz`。生成的删除不级联别的表，无需 `delete_batch_id`。即使配置里没有选某列，表结构也要通过校验。
- 表按[数据库开发规范](database.md)的标准建表模板建在 shared schema，并写进 `manifest/sql/shared.sql`。生成器写不了建表语句、RLS 和索引，预览和执行生成前按初始化 SQL 和数据库目录核对，缺的项一次列出并拒绝（`devtool.table_setup_incomplete`）：初始化 SQL 里有建表语句、`ENABLE`/`FORCE ROW LEVEL SECURITY` 和租户隔离策略；数据库里启用并强制了行级安全，有 `FOR ALL`、按 `current_setting('app.tenant_id', true)` 比较 `tenant_id` 的策略（`WITH CHECK` 不写时 PostgreSQL 用 `USING` 检查写入）；`tenant_id` 不能为空，有以 `tenant_id` 开头的索引；没有数据库外键。这些条件也是生成的模块把表登记进租户表白名单的前提：白名单要与初始化 SQL 里启用 RLS 的表一致（`repocheck/tenant_table_contract_test.go`）。
- 可视化建表默认不带 `sort`。在建表前显式添加人工顺序列时生成 `sort integer NOT NULL DEFAULT 0`，表单使用公共数字输入组件。已有的 `sort` 列支持 `integer` 或 `smallint`，固定使用非负整数输入，列宽与配置的上下限共同限制可用序号。配置已有表时不会更改表结构。生成器 `isSort` 只参与默认顺序，普通表无指定业务列时按 `id DESC`，指定业务列时以 `id ASC` 收尾。表头排序单独登记列表中展示的 `id`、`code` 并受字段权限约束。
- 生成器登记菜单要取得菜单树变更锁。新页面或变更上级时追加到同级末尾，保留已有页面和按钮的同级顺序，不在生成选项里设置菜单序号。
- 后台「可视化建表」通过 [public.vogo_create_visual_table](../../../server/manifest/sql/devtool.sql) 再次校验表结构。请求中只给 `id` 标记 `isPrimary=true`，函数固定按 `(tenant_id, id)` 建主键，主键兼作租户索引。函数设置 `tenant_id` 默认值 `'default'`，启用并强制 RLS，创建租户隔离策略和分区。建好后从数据库目录读出建表语句（列、约束、注释、索引、RLS 和策略，写法同 shared.sql 现有的表），追加到 `shared.sql` 最后的 `COMMIT;` 之前。建表和写文件在同一个 DDL 事务里：写不进文件（`devtool.init_sql_write_failed`）就不建表，文件先写临时文件再改名替换，不留半截内容；`shared.sql` 里已有的同名表拒绝重复建（`devtool.table_in_init_sql`）。和代码生成一样只在开发环境可用。
- [全控件测试](../../../server/internal/service/devtool/gen_controls_pg_test.go) 在一次性库用可视化建表入口创建样例表，用 `gf gen dao` 生成的 [测试夹具](../../../server/internal/service/devtool/testdata/controls/internal) 经 Go overlay 编译实际生成的模块。它验证真实表结构、索引、保存、详情和列表查询。修改样例表结构时同步在一次性库生成夹具。树形、自引用与导出另由 [树形用例](../../../server/internal/service/devtool/gen_tree_pg_test.go) 验证。
- 表里引用别的表 ID 的列由生成器登记，不手写：删除前的引用检查、回收站恢复前的父记录检查和孤儿数据巡检都按登记做。规则在 `internal/service/devtool/gen_references.go`：
  - 自动推断引用的候选列是名字以 `_id` 结尾或叫 `pid` 的 `bigint` 列，不含主键 `id`、`tenant_id` 和 `delete_batch_id`；审计人列 `created_by`、`updated_by`、`deleted_by` 与手写模块一样不当作引用。其他业务 `bigint` 列也可以显式选引用、树选择、级联或单附件控件。普通数字控件需要排除命名推断时选「不是引用」（存为 `-`）。单附件与多附件控件的目标表固定为 `sys_attachment`。
  - 导入表、同步字段时推断默认值，依次看：这张表这一列已有的登记（手写模块的表，只能沿用）；`pid`、`parent_id` 指本表；`<名字>_id` 对应名为 `<名字>` 的表，或与本表同前缀的 `<前缀>_<名字>`（如 `shop_order_item` 的 `order_id` 对应 `shop_order`）；别的表的同名列登记都指向同一张表时沿用（如 `dept_id` 对应 `admin_dept`），指向不止一张（如 `menu_id`）时不猜。
  - 父表只能是本表，或回收站登记的租户资源表（手写模块的和已编进程序的生成模块的，不含平台专用资源）：这些表的记录删除后进回收站，永久删除前做引用检查，被引用的父记录删不掉。日志、会话、队列这类按保留期直接清理的表，和不在租户备份里的平台表不能选：引用它们的记录会变成孤儿。字段配置页的下拉只列这些表（`/admin/platform/gen/selects` 的 `refTables`），本表和「不是引用」由页面加上。`refTables[].isTree` 根据父表登记的 `pid` 或 `parent_id` 单值自引用确定。
  - 列信息接口通过 `refTable` 提供推断结果。保存、预览和执行生成时，引用控件必须显式指定父表。普通整数控件不能带父表。未决定是否引用的候选列再推断一次，推断不出的列一次全部报出（`devtool.reference_unresolved`，表里有、字段配置里没有的候选列也算，要先同步字段），父表不允许的（`devtool.reference_table_invalid`）和与已有登记不同的（`devtool.reference_conflict`）拒绝。
  - [引用选项](../../../server/internal/service/system/recycle/reference_options.go) `GET /admin/reference/options` 与生成器共用父表白名单。按每个资源的页面权限、业务过滤、数据范围和字段权限查当前租户的有效记录。返回字符串 `id` 和可见的识别字段 `fields`，编码值按请求语言显示和搜索。搜索词最多 64 个字符，每次返回至多 50 条。用 `ids[]` 回显时最多查 100 条。树形表传 `pid=0` 查根节点，传父节点 ID 查下一层。树形表按 ID 回显时可传 `includePath=true`，仅在整条路径可见时返回按根到叶排列的 `path`，每一层均检查数据范围、软删除和字段权限。
  - 多选引用和多附件用 `jsonb` 存十进制 ID 字符串数组。保存时去空、去重并保留顺序。生成模块通过 [RegisterGeneratedArrayReference](../../../server/internal/library/relations/generated_references.go) 登记强关系。保存时锁定父记录，删除拦截、回收站恢复和孤儿巡检按数组元素检查。生成前必须有可用于 `@>` 且覆盖全部记录的 GIN 索引。可视化建表对标记 `isMultiValue` 的 `jsonb` 列自动创建 `USING gin (tenant_id, 列名)`。
  - 绑定附件时检查上传人数据范围，排除系统导出文件。附件控件在列表中只签名首项，返回 `<字段>Url` 与 `<字段>Name`。详情的单附件也用 `<字段>Url`，多附件用与 ID 顺序一致的 `<字段>Urls`。生成的字段目录通过 `attachmentUrls` 将签名地址和文件名映射到原附件字段，隐藏附件时同步移除两者。
  - 生成的单值引用都是强关系（不进 `tenantHistoricalReferences`），父表支持软删除时要求父记录有效。生成的保存在写入前按 `FOR SHARE` 锁住编辑表单里引用列的父记录，父记录不存在、属于别的租户或已删除时报字段自己的提示（`<模块>.generated.<表>.<列>_reference_missing`），值为 0 表示没有引用。回收站登记的租户资源的删除都在软删除前调用 `relations.ValidateDeletedDataReferences` 或 `RestrictDeletedDataChildrenTx`（第 3.5 节，`repocheck` 检查），会被生成模块的引用拦下，提示里引用方的名称是生成配置里的表注释（生成的 service 用 `relations.RegisterGeneratedTableName` 登记 `<模块>.generated.<表>.table_name`，文案由生成器写进模块的翻译表）。
  - 引用别的生成模块的表时，那个模块要先生成并编进程序（它在 `init` 里登记回收站资源后才能选）；生成模块之间 `init` 的先后不定，所以登记时不检查父表，父表由生成器在生成前检查。
- 可视化建表、同步和生成时，列名转换成代码里的字段名后也不能重复，例如 `title2` 与 `title_2` 都会生成 `Title2`。保存、预览和执行生成时，按实际表结构校验字段。重复列名、表中不存在的列和与实际列类型不匹配的查询方式会被拒绝。列名对应的 Go、TS 字段名、SQL 类型、长度、索引、默认值和可空性由表结构决定。Go、TS 类型按实际列类型和控件重算。主键、租户、审计及软删除字段不进入业务编辑表单。已保存的查询方式为空时按等值处理，新文本列默认模糊查询。
- 保存、预览和执行生成使用 [validateGenIdentifiers](../../../server/internal/service/devtool/gen_safety.go) 检查实际输出的 Go 字段名及 JSON、TS 属性名。列表请求和 `searchForm` 包括分页、排序、筛选、创建时间及查询展开后的参数。列表项包括主键、审计信息和附件的 `<字段>Url`、`<字段>Name`。编辑请求和详情包含主键及可编辑列，Go 请求还带有 `g.Meta`。同一结构内重名时，`devtool.identifier_conflict` 给出冲突标识符和两个来源，不同结构间可以复用同名字段。
- [控件目录](../../../server/internal/service/devtool/generator/controls.go) 定义适用列类型、属性名和查询方式。[属性校验](../../../server/internal/service/devtool/generator/control_props.go) 检查类型、必填值、上下限和精度。保存与生成共用 [prepareGenColumns](../../../server/internal/service/devtool/gen_controls.go)。`numeric(p,s)` 在 Go 和 TS 中都用字符串。`jsonb` 多值控件用 `[]string` 和 `string[]`，JSON 文本用 `*gjson.Json` 和 `unknown`。普通表和树形表均支持预览和执行生成。
- `unique` 以 PostgreSQL 真实唯一索引为准。预览和执行生成时检查单列或含 `tenant_id` 的两列唯一索引，允许只覆盖 `deleted_at IS NULL` 的活动记录。保存冲突按索引名返回对应字段的翻译提示。`formRole` 只允许可编辑列，文本输入支持全部规则，整数支持正整数与金额，小数支持金额。
- [字段处理](../../../server/internal/library/genfield/fields.go) 按 `numeric(p,s)` 的整数和小数位数检查输入，避免舍入。JSON 编辑字段按紧凑的 UTF-8 序列化结果限制为 100 KiB，接口使用 `json-bytes:102400` 规则，保存时再次检查。富文本使用 bluemonday 白名单清洗，禁止图片，清洗后上限 100 KB，列表和导出用纯文本摘要。日期按 `YYYY-MM-DD` 返回，日期时间使用带偏移的 RFC 3339。
- 可视化编辑器将字段设置写入 `masterColumns`。控件和控件属性存入 `formMode` 和 `props`，`options.visualFields` 只存设计区列名顺序。同步按列名保留顺序和仍适用的配置，新增列按表结构顺序追加。重置按数据库顺序重新推断，保留菜单、栅格等页面设置。布尔和整数开关互换时清除原取值，整数开关的两个值要显式填写且不能相等。
- 在 `server` 运行 `VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run TestControlCatalogGoldenIsCurrent` 更新[控件目录样本](../../../web/apps/web-antd-vogo/src/views/dev/gen/__tests__/control-catalog.json)。[前端测试](../../../web/apps/web-antd-vogo/src/views/dev/gen/__tests__/gen-controls.test.ts) 比对控件、候选范围、推断结果、默认属性和 Go、TS 类型。
- 导入表、同步新增字段和生成列表共用 [`generator.ListColumnWidth`](../../../server/internal/service/devtool/generator/generator.go) 推断初始像素宽度。可视化配置未指定时传 `0`，主键和关联 ID 默认 200，订单号默认 320。已配置的正数优先，生成时限制在 50～360。修改通用字段的默认值时一并检查[前端列宽预设](../../../web/apps/web-antd-vogo/src/utils/list-column-width.ts)。
- 生成的列表、编辑没有部门数据范围；回收站按创建人的数据范围列出，与岗位相同。

搜索栏的查询方式先按物理类型限定，再按控件收窄（见 `generator/query.go` 和 `generator/controls.go`）。保存生成配置和预览、执行生成时都检查，类型用不了的查询方式直接拒绝并列出这一列支持的方式；自动推断的字段配置已按类型选好默认方式：

| 列的类型 | 查询方式 | 请求参数 | 页面控件 |
| --- | --- | --- | --- |
| 文本输入框（varchar、text） | `=`、`!=`、`LIKE`（前缀）、`LIKE %...%`（包含） | `string`，按列宽限长 | 输入框 |
|  | `IN`、`NOT IN` | `[]string`，最多 100 个值，每个值按列宽限长 | 可输入多个值的下拉 |
| 数字（整数、bigint、numeric） | `=`、`!=`、`>`、`>=`、`<`、`<=` | 指针（没传不加条件，能按 0 查） | 数字输入框 |
|  | `IN`、`NOT IN` | 切片，最多 100 个值 | 同文字 |
|  | `BETWEEN` | `<字段>From`、`<字段>To` 两个指针，两端都包含，可以只填一端 | 最小值、最大值两个数字输入框 |
| 布尔 | `=` | `*bool` | 是、否下拉 |
| 日期时间（`timestamp`、`timestamptz`） | `BETWEEN` | `<字段>From`、`<字段>To`，带时区偏移的 RFC 3339，用 `listfilter.ParseListCreatedRange` 解析，终点不包含 | `HistoryRangePicker`，按界面时区换算 |
| 日期（date） | `BETWEEN` | `<字段>From`、`<字段>To`，`YYYY-MM-DD`（`date` 校验），终点不包含 | `HistoryRangePicker`（只选日期），结束日期加一天 |
| 单值字典、普通引用 | `=`、`IN` | 按列类型传单值或数组 | 单选或多选 |
| 图标、颜色、开关、树选择、级联、父级 | `=` | 按列类型传单值 | 等值筛选 |
| 多选字典、多选引用（jsonb） | `?\|`（包含任一） | `[]string` | 多选 |
| JSON 文本、附件、富文本 | 不能查询 | — | — |

时间只给区间：只填起点就是 `>=`、只填终点就是 `<`，与创建时间区间一致。审计列（创建人、修改人和时间）不进搜索栏，在「更多筛选」里。字段权限目录脚本把 `<字段>From`、`<字段>To` 归到这一列本身。

生成模块写入 PostgreSQL 的 `timestamp without time zone` 列前把时刻转成 UTC。区间查询同样用 `ListCreatedRange.UTC().Apply`，避免驱动和数据库忽略偏移后出现时差。`timestamptz` 由 PostgreSQL 按时刻处理。列表、详情、导出用 `genfield.Time` 输出 UTC RFC 3339，保留小数秒。`date` 只收发日历日期，不能跨时区换日。

导出预览和创建接口的 `query` 最多含 256 个键。128 列的生成表扣除主键、租户和六个审计字段后，120 个业务列的区间最多用 240 个键，还要容纳创建时间区间、更多筛选和选中 ID。每个导出类型独立校验字段白名单。生成列表每项文本最多 8192 字节，多选查询最多 100 项，选中记录最多 1000 条。

[前端样例](../../../web/apps/web-antd-vogo/src/views/dev/gen/__tests__/)覆盖普通列表、全控件和树形页面。挂载测试验证筛选、分页、表单回填和提交行为。样例使用本地 API 文件和测试专用的筛选字段目录，类型检查覆盖这些文件，路由排除 `__tests__`。改动前端模板后在 `server` 运行 `VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run TestGeneratedListPageGoldenIsCurrent -count=1` 重建样例。格式化后去掉环境变量重跑，核对生成结果与样例一致。

生成模块与手写模块使用同一套接口和控制器目录。生成器同时输出定义、Go 接口、构造函数和逐操作方法，执行生成后再运行 `gf gen ctrl` 应无变化。生成标记用于保护手写文件，Go 接口文件保留 GoFrame 的文件头。

## 5. 租户、事务与权限

- **请求事务**：已登录的后台请求由中间件 `TenantResolver` 开一个请求事务，设置 `app.tenant_id`、`search_path`（先找本租户 schema 里的分区，再找 shared 和 public，见数据库规范「租户分区」）和语句超时。`WithTenantContext` 的传播方式是 `PropagationRequired`，会并入请求事务。
- **租户条件**：租户业务表的查询、更新、删除一律显式带 `tenant_id`，即使有 RLS 也不省略；取租户 ID 用 `bizctx.TenantIDOrDefault(ctx)`，变量命名 `tenantID`。
- **`transaction:"service"`**：写在 `g.Meta` 上表示跳过请求事务，由 service 自己开短事务（例如要调外部服务的接口）。这类 service：
  - 先拒绝外层已有的事务：`if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil { ... }`；
  - 所有查库都放进 `WithTenantContext` 的回调并绑定 `tx`，补人名用 `audituser.FillTx`。事务外直接 `dao.X.Ctx(ctx)` 的连接没有租户 `search_path`，不带 schema 的表名会找不到，接口报内部错误；列表为空时不查库，所以要造一条数据再验证；
  - 外部调用完成后的收尾用 `WithNewTenantContext`（`PropagationRequiresNew`）。
- **事务里不调外部服务**：HTTP、邮件、Webhook、对象存储等调用放到事务外，或先写队列表再由 worker 投递（第 10 节）。
- **提交后才做的事**：清缓存、发通知等副作用用 `tenancy.AfterCommit` 登记，提交成功后才执行；不在 `WithTenantContext` 返回后直接做（有请求事务时这时还没提交）。
- **public 表**：一律经 `pgmodel.Public(ctx, dao.X)` / `pgmodel.PublicTX(ctx, tx, dao.X)`，不用 `Model.Schema(`。
- **影响行数**：用 `pgmodel.RequireAffected`、`RequireOne`、`RequireSingleRow` 检查。
- **数据范围（部门）**：
  - 读当前操作人的范围：`systemaccess.CurrentDataScope(ctx)` 或 `CurrentDataScopeTx(ctx, tx)`（`internal/service/system/access`）。
  - 套到查询上：`systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{Alias, UserIdColumn, DeptIdColumn}, scope)`；表里没有部门列时先连接创建人表（见 `content/cms_document.go`）。
  - 单条写入前检查：`CheckCreatorDataScopeAccessTx`、`CheckUserDataScopeAccessTx`、`CheckDeptDataScopeAccess`。
  - 新代码不自己拼数据范围条件。
- **字段权限**：入参由中间件 `FieldPermission` 校验，出参由统一响应按目录裁剪。service 里：
  - 关键字搜索写 `fieldpolicy.KeywordSQL(ctx, "code ILIKE ?")`，看不到的列会变成 `NULL ILIKE`；
  - 存编码的列搜索用 `fieldpolicy.TranslatedKeywordSQL(ctx, "name", i18n.SeedKeys("<领域>"), keyword)`；
  - 写入时按字段检查用 `systemaccess.EnsureFieldWritable`。
- 跨租户、跨部门和平台管理必须有明确权限码及后端校验，不能依赖前端隐藏。
- **维护期间只读（维护中）**：租户在维护中时（平台单独给它设了维护，`public.tenant_maintenance` 有它的记录；或平台整体维护，`public.platform_maintenance` 有记录且不是平台租户，见[租户备份](../features/tenant/tenant-backup.md#维护期间租户只能看维护状态)），这个租户的写请求统一拒绝，提示 `tenancy.tenant_in_maintenance`，不在各接口里各写一遍：
  - 写请求按 HTTP 方法判断，全局中间件 `BusinessContext` 把结果标进业务上下文（`bizctx.WriteRequest`）：GET、HEAD 是读，其余都是写。例外登记在 `middleware/restore_guard.go`：登录、退出、登录过程中的验证和再验证、第三方平台推来的授权撤销通知、用 POST 提交的只读接口不按写对待（`restoreAllowedWrites`）；会写数据的 GET 按写对待（`restoreWriteGETRoutes`，现在只有查询分片上传进度，它会接手中断的合并）。新增这类接口要登记进去，`restore_guard_test.go` 检查登记的都是真实路由。
  - 拒绝放在每个请求本来就读租户信息的地方，维护状态用 `tenancy.MaintenanceColumn` 在同一条查询里带出，不另外查库：后台的请求事务在 `TenantResolver`；会员门户、开放接口和 `transaction:"service"` 的接口改数据前都要经 `WithTenantContext` 开租户事务，在 `GetTenantScope`（`tenancy.RejectMaintenanceWrite`）。平台租户发起的请求（平台管理员操作这个租户）不拒绝。新的写路径不绕开 `WithTenantContext` 直接 `SetTenantScopeTx`。
  - 开启维护时先等进行中的写事务结束（最多 60 秒）：上面这些会被拒绝的写事务进入租户数据范围时（`tenancy.EnterTenantScopeTx`，`WithTenantContext` 和请求事务都经过它）拿这个租户和平台的写锁的共享锁，再查一次维护状态；开启维护拿排他锁。读请求、后台任务不拿。做法和取舍见 `library/tenancy/maintenance_write_lock.go` 和[租户备份](../features/tenant/tenant-backup.md#维护期间租户只能看维护状态)。写请求里另开的租户事务要在请求事务结束前提交，不要交给请求结束后还在跑的协程：它会被当成请求事务锁住的一部分，维护不会等它。
  - 登录照常，但登录过程中顺带建数据的地方另外拦：第三方、扫码登录完成时的注册（`memberCreatePasswordlessTx`）注册前查一次维护状态。
  - Task Agent 经 Agent 网关的每条消息都按这个租户的写请求处理（`agentmanager.agentReportContext`），维护中回可重试的维护报错，解除维护时顺延任务租约（`jobcenter.ResumeLeasesAfterMaintenanceTx`）。
  - 读请求顺带写的记录（开放接口令牌的最近使用时间）在维护期间不写：维护期间可能正在恢复，恢复事务锁着这些行，写要等恢复提交，读请求会跟着卡住。新增这类「读时顺带写」的逻辑照此跳过。

### 账号安全操作

后台 `/admin/user/security` 与 `/admin/member/security` 由各自控制器指定账号类型，在 [accountsecurity](../../../server/internal/service/accountsecurity/manage.go) 统一检查实际动作的权限、租户和数据范围，按动作核验操作人动态码。开启租户或个人强制二次验证、要求重新绑定，以及后台重置会清除已有二次验证数据时，在业务写事务、行锁和操作人动态码复核之前调用 `systemconfig.CheckMfaRequirement`，实测本机并核对其他在线节点的报告。仅预读时无二次验证数据的重置可跳过探测，写入时加锁复查，出现新绑定则整笔拒绝。见[主密钥探测与故障恢复](../features/system/encryption-master-key.md)。修改动作时同步更新路由权限并集、服务层逐操作授权、按钮权限与初始化菜单。新增验证码入口要核对操作日志脱敏，新增凭据状态要核对备份恢复与导出规则。投递和缓存清理在事务成功后处理，验证码用途不能互换。行为约定见[账号安全抽屉](../features/security/login-security.md#账号安全抽屉)。

## 6. 报错与给人看的文字

后端产生、给人看的文字一律用编码加参数，按请求语言（`Accept-Language`，支持的语言见 `i18n.Languages`）翻译。数据（用户填写的内容、初始化数据、第三方原文）不翻译。

| 函数（`internal/library/inputerror`） | 用途                                                   |
| ------------------------------------- | ------------------------------------------------------ |
| `Invalid(key, params...)`             | 参数或业务校验不通过，最常用                           |
| `New(code, key, params...)`           | 其他错误码（无权限、不存在等），`code` 决定 HTTP 状态  |
| `Internal(key)`                       | 不返回给调用方的内部原因，例如后台任务把失败原因写进表 |
| `Wrap(err, key)`                      | 同 `Internal`，保留底层错误，`errors.Is/As` 仍可用     |

- 文案登记在 `internal/library/i18n/locales/<语言>/<领域>.json`，每种语言都写；编码形如 `<领域>.<名称>`。不要建 `manifest/i18n`、`manifest/config/i18n` 或 `i18n` 目录：GoFrame 自带的 i18n 会自动加载它们，参数校验器会把报错编码换成固定语言的文字（`internal/test/repocheck` 有测试检查）。
- 不用 GoFrame 自带的 `gi18n`（2026-12-20 评估）：它只按当前语言查一个字符串，参数用 `fmt.Sprintf` 按位置代入，不支持具名参数、参数里嵌套文案或一组文字；只认上下文里一字不差的语言名，没有 `Accept-Language` 判定和缺语言时的回退；翻译表是私有的，列不出全部编码，做不了按译文搜索；接上参数校验后会在校验时就把编码换成文字，接口拿不到 `reason`。存编码的列按查看人语言显示、内置数据编码和一致性测试也都要自己写。能替代的只有加载翻译表这一小块，换了不省代码，理由详见[后端文字按编码翻译](../design/2026-12-05-server-text-i18n.md#补记为什么不用-goframe-的-gi18n)。
- 校验标签每条规则都写编码：`v:"required|max-length:64#post.code_required|post.code_too_long"`。
- 给调用方看的报错用 `inputerror.Invalid/New`，不用 `gerror.New("中文")`、`fmt.Errorf`、`errors.New`：后者没有编码，接口只会返回通用的「系统内部错误」。参数校验不通过直接用 `Invalid`，不写成 `New(consts.CodeParamInvalid, ...)`，也不在模块里另起别名函数。
- 不要把 `err.Error()` 当编码；底层包直接返回按编码创建的报错。
- 内部报错用 `gerror.New/Newf` 新建、`gerror.Wrap/Wrapf` 包装。日志按 `%+v` 打印时，`gerror` 会带出出错位置。只有一次包两个报错（两个 `%w`）时才用 `fmt.Errorf`，用法由 [repocheck](../../../server/internal/test/repocheck/error_stack_test.go) 检查。包装带编码的 `inputerror` 时，业务码和翻译参数会保留，客户端仍按请求语言显示提示，见 [TestWrappedClientErrorKeepsCodeAndLocalizedMessage](../../../server/internal/library/inputerror/input_test.go)。
- controller 不包装 service 的报错，原样返回。
- 写进表、之后再显示的系统文字存编码，参数存同一行的 `text_params`，读出用 `i18n.Stored`；报错写库用 `safelog.PublicMessage`，会写进表的内部报错用 `inputerror.Internal/Wrap`；系统站内信用 `inbox.SystemText`；存编码的列按页面文字搜索用 `i18n.SearchCondition`。
- 初始化 SQL 写入的内置菜单标题，内置角色、部门、岗位、定时任务、字典的名称和备注写内置数据编码 `<领域>.seed.<名称>`（菜单为 `menu.seed.<菜单名>`），统一响应、报错参数和 CSV 导出按语言换成译文，按名称搜索用 `fieldpolicy.TranslatedKeywordSQL`；编辑时提交的文字没改就用 `i18n.KeepSeedKey` 保留编码。新增内置数据要同步登记中英文。
- 系统替用户填进数据列的默认内容按写入人的请求语言生成；发到系统外的文字收件人是请求人时用请求语言，否则用默认语言。服务器日志照旧写中文。
- `internal/library/i18n` 的覆盖测试检查编码都已登记、都被用到，以及上面几条写法。

## 7. 时间

- 数据库存 UTC，PostgreSQL 用 `timestamp with time zone`。
- 接口响应里的时间一律是字符串，由 `viewtime.Format` 转成 UTC RFC 3339（`2026-12-03T08:04:05Z`）；API 响应结构里不放 `gtime` 字段，ORM 扫描目标的时间字段用 `*gtime.Time`（repocheck 检查）。
- 请求里的时间按带时区偏移的 RFC 3339 接收；列表的创建时间范围用 `listfilter.ParseListCreatedRange`，`createdFrom` 包含、`createdTo` 不包含。
- 按天统计、到期等业务日界线按租户时区计算，不用服务器本地时区。
- 订单号、流程编号里的日期取系统时区：`now.In(time.Local)`（`time.Local` 随平台配置 `system.timezone` 更新），不用 UTC，否则北京时间早上 8 点前的编号会显示成前一天。
- 前端按界面时区显示，见[前端开发规范](frontend.md)第 10 节。

## 8. 日志

- 只用 `g.Log()`，第一个参数传 `ctx`：请求链路里 `traceId`、`tenantId`、`userId` 会自动带出（`manifest/config/config.yaml` 的 `ctxKeys`）。后台任务的 ctx 没有这些键，要在内容里手写 `tenant=%s`。
- 格式「中文描述 + key=value」；错误一律写成 `error=%s` 并传 `safelog.DiagnosticError(err)`，不直接用 `%v` 打印原始 err：

  ```go
  g.Log().Errorf(ctx, "调用支付渠道退款失败 provider=%s refund_id=%s error=%s", plan.Provider, plan.Id, safelog.DiagnosticError(err))
  ```

- 级别：`Info` 记录关键业务节点；`Warning` 记录不影响主流程的失败（重试、降级、外部服务异常）；`Error` 记录需要处理的失败。
- 密码、Token、密钥、AK/SK、连接串、完整 SQL 参数和未脱敏的个人信息不得写入日志；操作日志参数用 `safelog.RedactPayload` 脱敏。
- 不用 `fmt.Println`、`println` 输出业务日志。请求失败已由统一响应中间件记录，controller 不重复打印。

## 9. 缓存与 Redis

- 直接用 `g.Redis()`，不另建封装，不用 `gcache` 存跨进程共享的数据。官网的匿名公开内容例外，放在进程内存里、按 Redis 里的版本号失效，用 `readPortal`、`writePortalContent`，见[访问量大时怎么保护数据库](../features/member/public-portal.md#访问量大时怎么保护数据库)。
- 键格式 `vogo:<模块>:<用途>:<标识>`，小写，段内多词用连字符；键前缀定义为所属包的私有常量，不散落在代码里拼字符串。
- 敏感标识（手机号、邮箱、令牌）先做哈希再拼进键。
- 每个键都设过期时间。
- 数据变化后主动失效缓存，失效动作放进 `tenancy.AfterCommit`；需要整批失效时用「版本号加一、键里带版本号」（见 `service/system/dict/dict_options.go`）。

## 10. 统一响应、定时任务与异步

### 10.1 统一响应

中间件 `middleware.ResponseHandler`（`internal/router/routes.go` 全局注册）把 controller 的 `(res, err)` 包成：

```json
{ "code": 0, "data": {}, "message": "success", "timestamp": 1765267445, "traceId": "…" }
```

- 成功时 `code=0`，`data` 先按字段权限裁剪，再把内置数据编码换成译文。
- 失败时 `code` 是错误码，多一个 `reason` 字段放报错编码，`message` 按请求语言翻译，HTTP 状态按错误码映射；内部错误统一返回 `common.internal_error` 的译文，不暴露连接串、密钥或 SQL。
- controller 不手写 JSON 响应。只有 SSE、流式输出和文件下载例外。

### 10.2 定时任务

进程内定时任务走 `sys_cron` 表和引擎 `internal/service/monitor/cron`，不直接用 `gcron`、`gtimer`。新增一个任务：

1. 在 `cron_engine.go` 的 `builtInCronFuncs` 里加一项，任务名用蛇形（`export_task_process`）；平台专属任务同时加进 `isGlobalCronFunc`。
2. 在 `shared.sql` 的 `shared.sys_cron` 种子里加一行：名称写 `cron.seed.<名称>`，`misfire_policy=1`（`repocheck/cron_seed_test.go` 检查）。
3. 在各语言的 `cron.json` 登记文案。

处理函数签名是 `func(ctx context.Context) error`，自己管理短事务；按租户处理时用 `tenancy.ListWritableTenantScopes` 遍历（跳过恢复数据中的租户，见 10.3 节），每个租户一个 `WithTenantContext`（见 `service/system/exporttask/export_task_cleanup.go`）。

任务中心（`service/jobcenter`）把任务派给外部的 Task Agent（`agent/task`）执行，不在里面注册 Go 处理函数。

### 10.3 后台 worker 与异步投递

- 项目没有消息队列。异步一律是「数据库队列表 + 轮询 worker」：业务事务里写入队列行，worker 在事务外投递；领取任务用 `FOR UPDATE SKIP LOCKED`。参考 `notification_delivery`、`sys_export_task`。
- 常驻 worker 写成 `Start(ctx)` + `sync.Once` 起一个 goroutine，内部 `time.NewTicker` 循环并响应 `ctx.Done()`（`service/notification/notification_worker.go`）；在 `internal/cmd/boot.go` 里按顺序启动。按租户公平调度用 `utility/tenantdispatch`，重任务名额用 `utility/tenantslots`。
- 队列表要有保留期和分批清理，见[数据库开发规范](database.md)。
- 会写租户数据的后台任务跳过维护中的租户，解除后下一轮自动继续：逐个租户处理的用 `tenancy.ListWritableTenantScopes`（`ListTenantScopes` 不排除，接口里统计、核对时用它）；自己查 `public.tenant` 选租户的在条件里加 `tenancy.NotInMaintenanceCondition("tenant.id")`（租户号列要带表名，不带时子查询里的 `tenant_id` 指向维护表自己）；一轮里要反复判断的先读一次 `tenancy.LoadMaintenanceTenants`（用 `.Has` 判断），动手前单独判断用 `tenancy.InMaintenance`。跳过会把一次性的全量扫描误标成完成的（存储迁移、重新加密）不能跳过：停在这个租户前面、等维护结束再接着做。逐个后台任务的处理见[租户备份](../features/tenant/tenant-backup.md#维护期间租户只能看维护状态)。

## 11. 配置

- 新增的运行配置做成后台可改的配置，并在代码里给默认值：数据库连不上时按默认值启动，不因此把配置留在配置文件里。
- 需要密钥的配置在后台加密存储（`internal/library/envelope`）。
- Server 代码不读环境变量（线上机器登录不了，没法设）：启动强依赖项写在配置文件里，其余放后台。只放行 Kubernetes 自动注入的实例标识 `POD_NAME`、`POD_UID`、`SERVER_INSTANCE_ID`，由 `internal/test/repocheck/env_usage_test.go` 检查。第三方 SDK 的默认凭据链也会读环境变量，同样不用：S3、MinIO 存储配置不填访问密钥时只用云服务器的实例角色（`library/objectstore` 的 `instanceRoleCredentials`，显式给出实例元数据地址），不读 `AWS_*`、`MINIO_*` 环境变量和 `~/.aws` 共享配置；平台主密钥的 KMS 同样只用六家各自的实例角色（`library/kms`，见[信封加密设计](../design/2026-12-06-envelope-encryption.md)「KMS 对接」）。容器任务角色（ECS）、EKS Pod Identity、IRSA 暂不支持（2026-12-21 定）。
- 配置文件只保留启动强依赖项（运行模式、监听地址、数据库、Redis、Agent 网关监听和证书文件、租户模式、JWT 密钥、日志）。本地开发用 `manifest/config/config.yaml`。线上用 `make build`（即 `scripts/vogo/vogo.sh server`，整套构建用 `build` 或 `package`），仅内嵌前端。部署时在可执行文件同目录只读挂载 `config.yaml`，禁止将真实凭据写入 Git、构建输入、镜像或发布包。生产 PostgreSQL 和 Redis 默认启用 TLS，可分别显式关闭（见 [生产部署说明](../../../server/manifest/config/README.md)）。
- 平台级的运行参数（任务中心、Agent中心、邮件发送、跨域、可信代理、CSP、外连内网地址等）定义在 `internal/service/system/config/platform_runtime.go`：使用方用 `PlatformRuntimeInt`、`PlatformRuntimeString`、`PlatformRuntimeLines`、`PlatformRuntimeSecret` 读进程内快照，每次用时读，改了不用重启；库包不能引用 service 包，由 `internal/cmd/platform_runtime.go` 的 `registerPlatformRuntimeSettings` 用 `OnPlatformRuntimeChange` 把值推给它们（平台发件账户每次发信时现读现解密）；中间件的可信代理和 CSP 由 `middleware.ConfigureClientIP`、`ConfigureSecurityHeaders` 自己登记。快照在启动时、每分钟和本机保存后刷新，读不到数据库时沿用上次的值或默认值。新增这类参数照这个做法，测试用 `SetPlatformRuntimeValuesForTest` 换值。
- 运行模式由配置文件的 `system.mode` 决定（develop、testing、product），不写按 product，`main` 最开始用 `utility/runmode` 设置。

## 12. 公共组件与工具

资源控制器共用的转换函数放在该资源包。模块内多个资源共用的转换函数可放在上级模块包，避免反向导入子包。服务实例由构造函数注入，后台任务和其他服务使用对应的 `New` 或 `Default` 入口。

| 包 | 用途 |
| --- | --- |
| `library/bizctx` | 可信业务上下文：租户、用户、trace、语言 |
| `library/tenancy` | 租户事务、RLS、表白名单、`AfterCommit`、语句超时、维护状态（维护期间只读） |
| `library/pgmodel` | 带 schema 的模型（`Public`、`PublicTX`）、影响行数检查、分批删除 |
| `library/inputerror` | 按编码创建报错 |
| `library/i18n` | 按编码翻译、内置数据编码、存表文字 |
| `library/safelog` | 日志和落库报错脱敏 |
| `library/fieldpolicy` | 字段权限目录、`KeywordSQL`、响应裁剪 |
| `library/listfilter` | 列表「更多筛选」白名单、创建时间范围 |
| `library/trendrange` | 资源趋势图的时间范围和分段，Server 节点和 Agent 节点共用 |
| `library/relations` | 关系元数据、删除前引用检查、孤儿巡检 |
| `library/recyclecatalog` | 回收站资源白名单 |
| `library/cleanupcatalog` | 按保留期或定时删除数据的清理目录（孤儿检查测试逐项运行） |
| `library/operlog` | 关键操作写操作日志 |
| `library/envelope` | 信封加密，敏感配置加密的唯一入口 |
| `library/token` | JWT 与各类签名密钥 |
| `library/outboundhttp` | 出站 HTTP 客户端（防 SSRF） |
| `library/objectstore`、`kms`、`sms` | 对象存储、云 KMS、短信服务商（按能力分包，一家一个文件） |
| `library/botplatform` | 飞书、Lark、企业微信、钉钉、Telegram 机器人协议；业务模块用 `service/bot` |
| `library/notification`、`logforward`、`observability`、`diagnostics` | 邮件与 Webhook 发送、日志外发、指标与链路追踪、pprof 采集 |
| `library/captcha`、`ratelimit`、`ipallowlist`、`clientip`、`requestorigin` | 验证码、限流、IP 黑白名单、可信客户端 IP、可信 Origin |
| `library/accountmfa`、`memberoauth`、`directory` | 二次验证算法、会员身份协议、企业目录适配 |
| `library/antivirus`、`iplocation`、`datadir`、`buildinfo` | 病毒扫描、IP 归属地、数据目录、版本信息 |
| `utility/snowflake` | 雪花 ID |
| `utility/batchids` | 批量 ID 去重、规范化（上限 100） |
| `utility/viewtime` | 时间转 UTC RFC 3339 字符串 |
| `utility/tree` | 按 pid 组装树 |
| `utility/tablefile` | 列表导出 CSV/XLSX |
| `utility/tenantdispatch`、`tenantslots` | 后台投递按租户互不等待；全站、租户、账号的重任务名额 |
| `utility/phone`、`weburl`、`passwordcheck`、`runmode` | 手机号、链接地址、登录密码校验、运行模式 |

## 13. GoFrame 写法要点

- `Where` 的键里有函数、括号或运算时写完整条件加占位符：`Where("LOWER(domain) = ?", host)`。写成 `Where("LOWER(domain)", host)` 会生成 `WHERE (LOWER(domain))` 并丢掉值，编译和单元测试都发现不了。
- `pgmodel.Public` 的原始表名加 `As` 别名再连表时，GoFrame 自动加的软删除条件不带别名，两张表都有 `deleted_at` 就报列名歧义。写成 `.As("t").Unscoped()...WhereNull("t.deleted_at")`，被连接的表在 `ON` 里写 `x.deleted_at IS NULL`（见 `service/tenant/tenant.go` 的 `tenantWithPackageModel`），并补一个真正调用该查询的连库测试。
- GoFrame 给连上的每张带 `deleted_at` 的表都在 `WHERE` 里补「未删除」，`LeftJoin` 也一样：只为显示名字连的表（发起人、审核人、执行分片的节点），那条记录删了，主表这一行就从列表里消失。这类查询写 `Unscoped()`，主表自己的「未删除」显式写在 `WHERE`，被连接的表要不要排除已删除写在 `ON` 里（见 `service/system/user/user_list.go` 的用户列表查询）。所属记录进回收站时子记录跟着隐藏（会员的流水、规则的告警事件）是有意的，写明在注释里。`ON` 里已有 `x.deleted_at IS NULL` 时补的条件不改结果，但会让规划器估错行数，大表的列表照样 `Unscoped()`。
- `OrderDesc`、`OrderAsc` 一次只传一列：`OrderDesc("a,b")` 拼出 `ORDER BY a,b DESC`，只有最后一列倒序。多列写 `OrderDesc("a").OrderDesc("b")`（`internal/test/repocheck/order_columns_test.go` 检查）。
- `Data` 只传 `do` 对象，不传 `g.Map` 或 `map`；`do` 里不写 `CreatedAt`、`UpdatedAt`、`DeletedAt`。
- ORM `Scan` 不扫进标量；`Raw(...).Value()` 不执行带 `RETURNING` 的语句（需要返回值用 `Scan` 或 `Query`）。
- `Raw(...)` 取单行（`Scan` 进结构体、`One`、`Value`）时 GoFrame 会在末尾再补一个 `LIMIT 1`，SQL 自己也写了 `LIMIT` 就叠成语法错误。这类语句用 `tx.GetValue`、`tx.GetOne` 原样执行；扫进切片（`Scan(&rows)`）不会补。
- 事务里所有 ORM 和 Raw SQL 绑定同一个 `tx`，不混用 `g.DB()`。
- 修改接口定义后在 `server` 运行 `make ctrl`（GoFrame CLI v2.10.7 的 `gf gen ctrl` 默认模式），补齐生成的占位实现。删除或改名时手动移除失效的方法文件。再运行一次应无新增文件和内容变化。
- `gf gen dao` 只在表结构变化后运行，流程见[数据库开发规范](database.md)。升级 GoFrame 用 `make up`（`gf up -a`，同时升级命令行工具并自动修复代码）；Agent 的 client 和 task 模块都用 GoFrame，分别在 `agent/client`、`agent/task` 下运行 `gf up -f`，两边版本保持一致。

## 14. 接口变化后要同步的内容

- 动手前先查看同类模块和关键行为测试；局部逻辑、注释、文档修改不自动触发改表或代码生成。
- 表结构变化：按[数据库开发规范](database.md)同步 `manifest/sql/` 初始化 SQL、约束、索引、字段注释和测试，应用到一次性库并确认结构一致后再运行 `gf gen dao`。
- 路由、权限或前端接口变化：同步路由注册、权限表、菜单 SQL、角色菜单、接口文档、前端 API、类型和页面调用。
- 改了 `api` 或路由后，在 `server` 运行 `make ctrl`，完成控制器实现后运行 `go run ./hack/tools/gen-api-contract`，更新 `docs/vogo/generated/admin-api-contract.md` 和 `internal/router/admin-openapi.json`（`/api.json` 内嵌的就是这一份，仓库里只此一份 OpenAPI）。 契约工具在本机随机端口启动正式路由，使用 GoFrame 内置 OpenAPI 并补齐权限、参数约束和响应外壳。
- 新增或改了接口后跑[接口巡检](../../../server/internal/test/apisweep/sweep_pg_test.go)（连库全量测试的最后一个包）。按 `admin-openapi.json` 逐个调用，只有执行代码生成、可视化建表两个会写入源码目录的接口用 `registerNotCalled` 跳过。其余每个接口都要在自己的正向用例中至少成功一次。登录准备、辅助调用、排序检查和后台任务的成功记录不计入调通数。巡检会改平台级设置，须使用按当前初始化 SQL 新建的一次性测试库及独立 Redis。
  - 每种实际发出的正向请求都要调通，包括只填必填项、完整筛选和读取配置后原样保存。遇到权限拒绝时可按用例换用已授权身份重试。自动填参无法成功时，在 `internal/test/apisweep/cases_<模块>_test.go` 补用例，先通过接口创建所需记录、凭据和会话。修改和删除使用各自的测试记录，避免破坏其他流程。通过隔离的本地服务模拟外部依赖，保留真实的身份校验、签名验证和业务处理。
  - 拒绝场景通过 `request.wantError` 对单次请求同时断言 HTTP 状态、业务码和 `reason`。反例单独统计，同一接口仍须调通。网络错误、HTTP 5xx、反例不匹配或应调通的接口没有成功记录都会令巡检失败。可用 `VOGO_APISWEEP_OUT` 指定 JSON 和 Markdown 报告目录，失败请求只记录参数名。
  - 接口调完后按正式启动方式启动后台任务，把每个定时任务立即执行一次并等它们跑完。
- 改了权限表后同样运行 `go run ./hack/tools/gen-api-contract`：接口契约的 Permission 列就是每个接口的权限码；`permission.go` 里有规则却没有对应接口时，生成直接报错。
- 改了 `Res` 结构体后重新生成字段权限目录：在仓库根目录运行 `python3 server/hack/tools/field-catalog/field_catalog.py`，再 `web/node_modules/.bin/oxfmt server/internal/library/fieldpolicy/catalog.json`，否则会有上千行纯格式差异。提交前看目录的差异：
  - 响应里新增的非业务元数据字段（如 `total`、`items` 这类）加进脚本里的 `STRUCTURAL` 集合。它按字段名全局生效，只放到处都是元数据的名字。
  - 其余新字段在 `hack/tools/field-catalog/field-policy-labels.json` 给中文名，并检查差异里有没有意外的 `-` 行。
- 代码搬包、改名、改路径后，全仓 Markdown（含 `docs/vogo/design` 的设计方案、`docs/vogo/history` 的记录、各级 README、AGENTS.md）里描述它的地方一并改。

## 15. 测试

### 15.1 写什么、不写什么

- 测试放在被测代码所在的包里。不属于某一个包的仓库规则检查放 `internal/test/repocheck`。
- bug 先写复现测试；新功能测关键行为：真实调用被测函数，断言结果和副作用。认证、授权、支付、租户隔离、数据权限的改动必须有测试。
- 涉及查库的改动至少有一个真正连库调用的测试，并且先造一条数据再查列表：`search_path`、连表、表达式条件这类问题单元测试和空数据都发现不了。
- 不写这三类测试，发现了直接删：
  - 读源码或 SQL 文本、用字符串检查内容的「复述」测试，并且其行为已有连库测试、生成物最新检查或行为测试覆盖；
  - 检查代码里已经不存在的旧名字、旧设计的测试（项目不做兼容）；
  - 空转、实际检查不到东西的测试。
- 守真实规则（安全、项目约束）且别处没有覆盖的检查保留。

### 15.2 连库测试

- 文件名 `*_pg_test.go`，测试函数名以 `Postgres` 结尾。
- 能连 PostgreSQL 的测试包在 `TestMain` 里调用 `pgtest.Main`（契约测试检查）：

  ```go
  func TestMain(m *testing.M) { pgtest.Main(m) }
  ```

- 业务测试用 `bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {...})`：在默认租户建好操作人、用户、角色，结束后一定回滚，service 的 `WithTenantContext` 会并入它的事务。
- 需要已提交数据时用 `bizfixture.NewCommittedTenant` 或 `pgtest.NewTenant`；这类测试失败时可能留下数据，遇到「领到别人的记录」这类怪失败先重建测试库。不经这两者、直接连库的测试开头先调用 `pgtest.RequireDB(t)`。并发场景用 `pgtest.ContendWithHeldLocks` 复现。
- 连库测试只连 `VOGO_PG_INTEGRATION_DSN` 指定的测试库：没开 `VOGO_RUN_DB_TESTS` 时 `pgtest.Main` 把配置里的数据库换成连不上的地址。需要 Redis 的设置 `VOGO_REDIS_INTEGRATION_ADDR`。
- Go 直接运行和脚本使用同一套测试库限制。连接 URL 只允许显式账号、主机、端口和单个可选的 `sslmode`。库名为 `vogo_deleted_test_<用途>`，只用 ASCII 字母、数字和下划线，总长不超过 63 字节，常驻库 `vogo_deleted_test_sqlperf` 永远排除。连接后还要核对实际库名和登录账号。进程演练用专门的环境变量传递受限格式的进程标记。
- 初始化会变更实例级角色，角色探测也会临时授予成员资格，两者都要求独立一次性 PostgreSQL 实例。实例内除了 `postgres`、`template0`、`template1` 和目标测试库外不得有其他数据库。租户隔离测试直接使用初始化生成的 `vogo_app`，无需另外创建和销毁测试角色。
- 测试库按顺序用 `manifest/sql/public.sql`、`tenant_partitions.sql`、`shared.sql`、`roles.sql`、`devtool.sql` 新建一次性库，不连开发库。没有租户行和分区的租户号写不进任何租户业务表：`pgtest.NewTenant` 已经建好分区；测试里直接插入 `public.tenant` 的租户插入后调 `pgtest.UseTenantPartitions`，临时起名的租户号用 `pgtest.UseTenant`（已提交）或 `pgtest.CreateTenantTx`（在测试事务里，跟着回滚）。`pgtest.Main` 在每个测试包跑完后删掉租户行已被删掉的分区。常规连库测试使用超级用户，不受行级安全限制，但不写 schema 的表名仍按 `search_path` 落到当前租户的分区：一个事务里先后进入几个租户的数据范围时，之后的查询落在最后进入的那个租户上。`VOGO_PG_INTEGRATION_RESET=1` 只用于专用测试库，不能套用到开发或生产数据。
- 常规连库测试初始化一次性库后，再用 [受限账号回归脚本](../../../scripts/vogo/ci/test-postgres-role.sh) 运行租户隔离、授权和导出测试。先验证实际连接是受限的 `vogo_app`，再逐包核对列出的测试都运行且通过。测试改名、缺失或任一子测试跳过都视为失败。直接运行脚本时把 `VOGO_PG_INTEGRATION_DSN` 换成该账号连接，按下述规则配置单独的清理连接和专用 `VOGO_REDIS_INTEGRATION_ADDR`，保持 `VOGO_PG_INTEGRATION_RESET=0`。脚本只接受一次性库，拒绝常驻性能库。
- 进程恢复和身份同步容量测试用受行级安全限制的 `vogo_app` 连接。父进程通过 `VOGO_PG_PARTITION_CLEANUP_DSN` 单独连接同一个一次性库，使用分区所有者账号清理带租户标记的测试分区。两条连接的主机、端口和库名必须相同，连接选项都只允许单个 `sslmode`。业务操作和子进程仍用受限连接。容量测试从本轮租户号的公共前缀开始首批扫描，候选峰值只统计本轮身份源，避免已有租户影响溢出演练。
- 每个数据库调用点（真正把 SQL 发给数据库的那次调用）都要被连库测试执行过：没执行过的 SQL 没有测试保护，也进不了 SQL 性能测试。[完整验证](full-verification.md)的连库测试收集覆盖率，随后由「数据库调用点检查」（`hack/tools/sqlperf` 的 `callsites -strict`）列出没执行过的调用点并失败。只有确实测不了的写进 `hack/tools/sqlperf/callsites-allow.yaml`（「路径 函数 方法」加理由）；补上测试或删掉代码后，名单里对应的条目也要删。要外部服务的路径用测试里的假服务或注入点测，不算测不了。本地查：`scripts/vogo/perf/sqlperf.sh record` 生成 `callsites.json`。

### 15.3 仓库规则检查

`internal/test/repocheck` 检查：分层与依赖方向、目录对应、`service/system` 根目录只放测试、ORM 写法（`do` 不写时间列、`Data` 不传 map、`Scan` 不扫标量、`Raw().Value()` 不带 `RETURNING`）、public 表经 `pgmodel`、租户表白名单与 RLS 一致、初始化 SQL 不含破坏性语句、种子文字都已翻译、定时任务种子、字段守卫范围口径、不建框架 i18n 目录、回收站租户资源的删除前都做引用检查（第 3.5 节）、内部报错用 `gerror` 保留堆栈（第 6 节）等。新增全仓规则时加到这里。

## 16. 运行与验证

命令在 `server/` 下执行。开发启动用 `gf run main.go`。

- 局部改动先运行受影响包的 `go test`；按回归范围选择包路径或 `-run`，不要把示例占位符当作命令执行。
- 跨模块、公共基础设施、认证授权、租户隔离、依赖或构建配置改动运行 `go test ./...`；无法确定影响范围时也运行全量测试，命令见[完整验证](full-verification.md)。
- 静态检查：跑 `go vet ./...` 和 `go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...`（版本固定，升级时先跑一遍再改这里和[完整验证](full-verification.md)）。确实要保留的写法用 `//lint:ignore <检查项> <原因>` 单独放行，不关掉整类检查。
- 数据库隔离、并发或结构变化还需按数据库规范运行真实 PostgreSQL 集成测试；环境缺失时说明未验证项。
- 根据影响覆盖参数校验、租户隔离、权限、事务失败、唯一约束及关键 SQL/ORM 行为。

## 17. 新增后台模块检查清单

1. `shared.sql`：建表（标准列见数据库规范，写成按 `tenant_id` 分区的父表）、索引、唯一约束、RLS、`COMMENT`，并在种子之前给平台租户建分区；租户表加进 `tenantScopedTables`。线上新增表后由建表账号执行 `CALL public.vogo_sync_tenant_partitions();` 给已有租户补分区（见数据库规范「租户分区」）。
2. 用一次性库运行 `gf gen dao`。
3. `api/admin/<模块>/<资源>/v1/<资源>_<操作>.go` 每个接口各写一份 Req/Res，校验标签写编码和上限。
4. `internal/model`：Input/Output。
5. `internal/service/<模块>/<资源>.go`：按第 3.4 节写。
6. `make ctrl` 生成 `internal/controller/admin/<模块>/<资源>/`，在 `NewV1` 初始化服务字段，补齐实现和类型转换。
7. `internal/router/admin/<模块>.go` 路由分组；`middleware/permission.go` 权限规则。
8. 菜单、按钮、超管授权、套餐、回收站、数据引用、操作日志、列表筛选（第 4 节）。
9. i18n 各语言文案。
10. 生成接口契约、字段目录（第 14 节）。
11. 连库测试：列表（造数据后查）、编辑、唯一冲突、删除引用、租户隔离。
12. 前端按[前端开发规范](frontend.md)第 19 节。

## 18. 禁止清单

- 禁止新增 `internal/logic`，禁止在 `internal` 根目录新建目录。
- 禁止手改 `dao/do/entity` 和 GoFrame 生成的接口文件。
- 禁止 service 引用 `api` 的 Req/Res 或 HTTP 请求对象；禁止 `library` 依赖 `service`。
- 禁止租户业务表只按主键查询、更新或删除；禁止事务里混用 `tx` 和 `g.DB()`；禁止事务里调外部服务。
- 禁止给调用方的报错写死中文（`gerror.New("…")`、`fmt.Errorf`）；禁止把 `err.Error()` 当编码；禁止用 `fmt.Errorf` 新建或包装只有一个原因的报错。
- 禁止日志直接打印原始 err 或敏感信息；禁止 `fmt.Println`、`println`。
- 禁止 controller 手写 JSON 响应（SSE、流、下载除外）。
- 禁止 `Data` 传 map、`do` 写时间列、`Where` 表达式键不带 `= ?`。
- 禁止建 `manifest/i18n`、`manifest/config/i18n`、`i18n` 目录。
- 禁止新增配置文件项或环境变量来承载可在后台配置的运行配置。
- 禁止连开发库跑测试或生成代码。
