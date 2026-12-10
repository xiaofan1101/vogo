# 后端开发规范

适用于 `apps/server/`（GoFrame v2，module 名 `vogo`）。修改后端代码、接口或配置前，读本页与任务相关的章节；下文目录均相对 `apps/server/`。

新代码照第 3 节的参考实现写，不自创新的写法。现有代码里与本页不一致的写法不作为新代码的依据；代码生成器的模板（`internal/service/devtool/tpl`）也按本页，生成结果与本页不一致时改模板。

相关规范：

- 建表、事务、索引、Raw SQL、初始化 SQL：[数据库开发规范](database-development.md)
- 字典：[字典约定](dictionaries.md)
- `service` 子包清单与边界：[服务包边界](server-service-boundaries.md)
- 后端文字翻译的设计与已知局限：[后端文字按编码翻译](../superpowers/specs/2026-12-05-server-text-i18n-design.md)
- 列表筛选：[业务列表筛选](list-page-search.md)
- GoFrame 用法：[仓库 goframe-v2 技能](../../../.agents/skills/goframe-v2/SKILL.md)

## 1. 目录结构

```text
apps/server/
├── api/admin/<模块>/            后台接口的 Req/Res、g.Meta、校验标签，不分版本
├── api/api/<模块>/v1/           开放接口（/api/v1），按版本分目录
├── internal/
│   ├── cmd/                    命令定义和启动编排（启动检查、节点号租约、按顺序启动后台任务）
│   ├── router/                 routes.go 放全局中间件和入口；api/ 放开放接口路由；
│   │                           admin/ 放后台路由：admin.go 是认证与中间件链，<模块>.go 是各模块路由
│   ├── middleware/             trace、租户事务、认证、权限表 permission.go、字段权限、操作日志、统一响应
│   ├── controller/admin/<模块>/ 后台控制器；controller/admin 根包只放代码生成的路由登记和生成的控制器
│   ├── controller/api/<模块>/   开放接口控制器
│   ├── service/<模块>/          业务逻辑；service/system 按子域分子包
│   ├── model/                  service 的 Input/Output 和内部业务模型（大模块用子包，如 model/jobcenter）
│   ├── dao/ model/do/ model/entity/   gf gen dao 生成，禁止手改
│   ├── library/<名称>/          多个使用方共用的项目组件，平铺不分组（清单见第 12 节）
│   ├── consts/                 只有常量的定义
│   └── test/                   测试辅助（pgtest、bizfixture 等）和仓库规则检查 repocheck
├── utility/<名称>/              通用工具：不含业务规则、不读配置、不连数据库和 Redis
├── manifest/sql/               public.sql、shared.sql：当前初始化结构和种子
├── manifest/config/            只放启动强依赖的配置
└── hack/                       hack.mk、gf 的配置、tools/（gen-api-contract、gen-permission-matrix、field-catalog）
```

## 2. 分层与放置

调用方向是 `router → controller → service → dao`，没有 `internal/logic`，也不新增或恢复它。

| 层              | 做什么                                                                                              | 不做什么                                                     |
| --------------- | --------------------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| `api`           | 对外 `Req/Res`、`g.Meta`、参数校验和接口说明                                                        | 不放业务逻辑                                                 |
| `controller`    | 接收 `Req`、入口校验、调用 `service`，把 Output 转成 `Res`；简单且不可复用的逻辑可直接用 `dao + do` | 不开事务，不包装 `service` 返回的报错，不手写响应            |
| `service`       | 复杂逻辑、事务、多表写入、状态流转、权限风控、跨模块复用                                            | 不以 `api` 的 `Req/Res` 为入参或返回值，不引用 HTTP 请求对象 |
| `dao/do/entity` | 数据访问与表结构                                                                                    | 只由 `gf gen dao` 生成                                       |

- 后台接口放 `api/admin/<模块>`，不用 `v1/v2`；开放接口放 `api/api/<模块>/v1`、`v2` 等版本目录。`controller/admin/<模块>`、`service/<模块>` 与 `api/admin/<模块>` 一一对应；开放接口也按模块及版本对应拆分。
- 路由：`routes.go` 只放全局中间件和入口；`/api/v1` 下的公开接口放 `internal/router/api`；后台接口放 `internal/router/admin`，各模块路由放与 `controller/admin/<模块>` 同名的文件，新模块新建文件并在 `Bind` 里调用。路由直接引用 `controller/<admin|api>/<模块>` 包里的控制器，不经过别名聚合。依赖方向只能是 `cmd → router → router/api、router/admin`，其他包不引用它们。
- `service/system` 按子域分成子包（清单见[服务包边界](server-service-boundaries.md)），子包间只能按层单向依赖；根目录只放跨子包的契约测试和集成测试。新功能放进对应子包，找不到合适的子包时先提出新建子包，不放根目录。
- `model` 只放内部公共 `Input/Output`、业务模型和复用结构。
- 分层以外的代码按用途放，不在 `internal` 根目录新建目录：
  - 只有一个使用方的代码放进使用方的包。
  - 多个使用方共用的项目组件平铺放 `internal/library/<名称>`，不再分组。包括：对接外部系统、只管“怎么连、怎么发、怎么写”的包；进程启动时就确定的运行环境（版本、运行模式、数据目录、环境变量里的配置）；安全能力；middleware、controller 和多个 service 共用的项目约定（请求上下文、租户、报错编码与翻译、操作日志、字段权限、列表筛选、数据引用关系、PostgreSQL 查询辅助、回收站资源目录这类共用元数据）。
  - 对接云厂商的按能力分包、包内一家一个文件（如 `kms`、`objectstore`、`sms`），不按厂商分包。
  - 只有常量的（例如内容类型、Agent 敏感配置的保留键、实际生效角色的固定 SQL）放 `internal/consts`。
  - 业务编排一律在 `service`；`library` 不依赖 `service`。
- 通用工具放 `utility/<名称>`（与 `internal` 同级）：不含业务规则，不读配置，不连数据库和 Redis；除标准库和第三方库外只依赖 `internal/library/inputerror`、`internal/consts`。`utility` 根目录不放代码，只放子包。
- 测试辅助（测试库入口、业务夹具等）和会重建数据库的集成测试放 `internal/test/<名称>`；不属于某一个包的仓库规则检查（初始化 SQL、配置文件、全仓源码约束、需要链接全部 service 的注册表核对）放 `internal/test/repocheck`，各包只测自己的代码。
- `dao/do/entity` 的 Go 文件只能由 `gf gen dao` 生成，禁止用编辑器、补丁、脚本或复制粘贴手工新增、修改，即使顶层 DAO 文件头允许修改也不例外；扩展行为在 `service` 或独立非生成目录封装。生成目录可保留 `.gitkeep`，不放业务代码、手写 Go 文件或临时脚本。发现非 CLI 生成的 Go 文件时，先核对归属和本轮修改范围；在授权范围内删除手写文件后重新生成，不能直接修补生成文件或删除他人改动。

上面的放置规则大多由 `internal/test/repocheck` 的结构测试检查（第 15 节）。

## 3. 新增后台模块：参考实现

新的后台 CRUD 模块照「岗位」（权限前缀 `system:post`）写；需要部门数据范围时，再参考「CMS 文档分类」（`internal/service/content/cms_document.go`、`internal/service/content/field_permission.go`）。

| 层           | 参考文件                                                                                               |
| ------------ | ------------------------------------------------------------------------------------------------------ |
| API          | `api/admin/system/post.go`                                                                             |
| Controller   | `internal/controller/admin/system/post.go`，转换函数在同包 `mapping.go`                                |
| Input/Output | `internal/model/admin_operations.go` 的 `PostListInput`、`PostItem`、`PostListOutput`、`PostEditInput` |
| Service      | `internal/service/system/org/post.go`                                                                  |
| 路由         | `internal/router/admin/system.go` 的 `/post` 分组                                                      |
| 权限         | `internal/middleware/permission.go` 的 `permissionRules`                                               |
| 前端         | 见[前端开发规范](frontend-development.md)第 4 节                                                       |

### 3.1 标准接口

| 接口             | 方法 | 请求                                                                                                  | 权限码                                                 |
| ---------------- | ---- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| `/<资源>/list`   | GET  | `page`（`d:"1"`）、`pageSize`（`d:"10"`，最大 100）、搜索栏字段、`filters`、`createdFrom`/`createdTo` | `<领域>:<资源>:list`                                   |
| `/<资源>/detail` | GET  | `id`；只在列表项不含全部可编辑字段时提供，给编辑弹窗作初值                                            | `<领域>:<资源>:edit`                                   |
| `/<资源>/edit`   | POST | `id` 为 0 新增，大于 0 编辑                                                                           | 新增 `:add`，编辑 `:edit`（`createCode`/`updateCode`） |
| `/<资源>/delete` | POST | `ids []int64`，`required                                                                              | max-length:100`                                        | `:delete` |
| `/<资源>/status` | POST | `ids []int64` + `status`（`in:1,2`）                                                                  | `:edit`                                                |

- 权限码格式 `<领域>:<资源>:<动作>`，全小写，多词用连字符（`system:dict-type:list`）。
- 按需求裁剪，不强制全部实现；不做后端未实现的假功能。
- 改状态和删除一律按 `ids` 批量传，单条操作也传一个元素的数组（`api/admin/status_contract_test.go`）。
- 启用、停用用模块的编辑权限码：有 `:edit` 用 `:edit`，模块只有 `:manage` 一个写权限时用 `:manage`，不另设 `:status`。有单独业务含义的状态变更才用单独的权限码：发布并投递（`system:notice:status`、`member:notice:publish`、`cms:doc:publish`）、停用整个租户（`tenant:status`）、发票和合同状态（`tenant:commerce:invoice`、`tenant:commerce:contract`），以及没有编辑操作的 Agent 节点（`agent-manager:node:status`）。

### 3.2 API

```go
// PostEditReq 岗位编辑请求（创建/更新）
type PostEditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"岗位管理" summary:"创建或更新岗位"`
	Id     int64  `json:"id"`
	Name   string `json:"name" v:"required|max-length:64#post.name_required|post.name_too_long"`
	Code   string `json:"code" v:"required|max-length:64#post.code_required|post.code_too_long"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort   int    `json:"sort" d:"0"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// PostStatusReq 岗位状态修改请求
type PostStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"岗位管理" summary:"修改岗位状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#post.ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}
```

- 列表响应是 `Items` + `Total`（`json:"items"`、`json:"total"`），不用 `list`、`rows`。
- 响应里的 `int64` ID 写 `json:"id,string"`，请求里的 ID 用普通 `json:"id"`（`api/admin/id_precision_test.go`）。
- 响应里的时间是字符串，由 controller 用 `viewtime.Format` 转（第 7 节）；列表项内嵌 `AuditInfo`（创建人、修改人、时间）。
- 请求里的字符串、切片、映射字段都要声明上限，且不超过数据库列宽；json 标签等于字段名的规范键名；每条校验规则都写编码（第 6 节）。这些由 `api/admin` 包的测试检查。
- `g.Meta` 写分组内的短路径（`path:"/list"`），路由用 `group.Group("/post", ...)` 建分组。

### 3.3 Controller

```go
var Post = cPost{}

type cPost struct{}

// List 获取岗位列表
func (c *cPost) List(ctx context.Context, req *v1.PostListReq) (res *v1.PostListRes, err error) {
	output, err := systemorg.Post().List(ctx, mapPostListInput(req))
	if err != nil {
		return nil, err
	}
	return mapPostListOutput(output), nil
}

// Edit 创建或更新岗位
func (c *cPost) Edit(ctx context.Context, req *v1.PostEditReq) (res *v1.PostEditRes, err error) {
	err = systemorg.Post().Edit(ctx, mapPostEditInput(req))
	return &v1.PostEditRes{}, err
}
```

`Req` 与 Input、Output 与 `Res` 的转换函数放同包 `mapping.go`，审计信息用 `commonController.MapAuditInfo` 转换。controller 一律返回 `(res, err)`，由统一响应中间件包装（第 10 节）。

### 3.4 Service

取实例写「未导出结构体 + 包级单例 + 导出的取实例函数」，不写接口加注册：

```go
type sPost struct{}

var postService = &sPost{}

func Post() *sPost {
	return postService
}
```

Input、Output 放 `internal/model`，按指针传入。

列表（`List`）：

- 用 `listfilter.ParseListCreatedRange` 解析创建时间范围，`listfilter.Prepare` 解析「更多筛选」。
- 先 `Count()` 再 `Limit((Page-1)*PageSize, PageSize)` 取数。
- 显式写 `Fields(...)`，排序稳定（如 `Order("sort ASC, id ASC")`）。
- 空结果返回 `[]T{}` 而不是 `nil`。
- 用 `audituser.Fill` 补创建人、修改人姓名；在租户事务里用 `audituser.FillTx`。
- 关键字搜索写 `fieldpolicy.KeywordSQL`，存编码的列用 `fieldpolicy.TranslatedKeywordSQL`（第 5 节）。

写入（`Edit`、`Delete`、`SetStatus`）：

```go
err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
	if req.Id > 0 {
		result, err := dao.AdminPost.Ctx(ctx).TX(tx).
			Where(do.AdminPost{Id: req.Id, TenantId: tenantID}).
			Data(do.AdminPost{Name: req.Name, Code: req.Code, Status: req.Status, Sort: req.Sort, Remark: req.Remark, UpdatedBy: userID}).
			Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return inputerror.Invalid("post.not_found")
		}
		return nil
	}
	_, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{
		Id: snowflake.GenID(), TenantId: tenantID, Name: req.Name, Code: req.Code,
		Status: req.Status, Sort: req.Sort, Remark: req.Remark, CreatedBy: userID,
	}).Insert()
	return err
})
if isPostCodeConflict(err) {
	return inputerror.Invalid("post.code_exists")
}
return err
```

- 写操作放进 `tenancy.Service().WithTenantContext`，事务里每个查询都 `.TX(tx)`，条件都带 `TenantId`。
- 新记录的 ID 用 `snowflake.GenID()`；写入用 `do` 对象，填 `CreatedBy`/`UpdatedBy`，不填 `CreatedAt`/`UpdatedAt`/`DeletedAt`。
- 唯一冲突由数据库唯一索引兜底，按 PostgreSQL 错误码 `23505` 加约束名识别，再转成业务报错（`isPostCodeConflict`）。
- 编辑和改状态检查影响行数：单条看 `RowsAffected`，批量用 `pgmodel.RequireAffected(result, err, len(ids), "<编码>")`。
- 批量 ID 先 `batchids.NormalizeInt64`（去重，上限 100）。
- 删除：`LockUpdate` 锁住记录，`relations.ValidateDeletedDataReferences(ctx, tx, "<表>", id, true)` 检查引用，先写 `DeletedBy` 再 `.Delete()`（软删除），见第 3.5 节。
- 内置数据的名称存编码，编辑时用 `i18n.KeepSeedKey` 保留编码（第 6 节）。

### 3.5 删除前的引用检查

项目禁止数据库外键，「哪张表的哪一列指向哪张表」登记在 `internal/library/relations`（`TenantRestoreReferenceColumns`，代码生成的模块由生成的代码登记）。受保护的表（`relations.ReferenceProtectedTables`：回收站登记的租户资源，即 `recyclecatalog.DeletedDataResources` 里不带 `NoTenant` 的；以及被强关系引用的租户表，含代码生成的模块登记的）被删除时——软删除和物理删除都算——**必须**在删除事务里、删除之前调用引用检查：

- 还没锁住记录时调用 `relations.RestrictDeletedDataChildrenTx(ctx, tx, "<表>", id)`：先锁住记录，不存在时报 `relations.record_missing`；
- 已经锁住记录（模块要先报自己的「不存在」提示）时调用 `relations.ValidateDeletedDataReferences(ctx, tx, "<表>", id, true)`；物理删除（回收站永久删除、不支持软删除的表）传 `false`，强关系和历史引用、回收站里的子记录都算。

确实不需要检查的删除（保留期清理、套餐同步收回菜单、会员本人注销等）按函数登记在仓库检查的豁免名单（`internal/test/repocheck/delete_reference_check_test.go` 的 `deleteReferenceCheckExemptions`）：豁免哪些表、为什么，业务代码里不另写标记。

模块自己的专门提示（如「该用户是部门负责人」「请先删除子菜单」）放在引用检查之前；批量删除逐条检查，有上下级的先删下级（同一批里还没删的下级会被算作引用，见 `system/menu` 的 `menuIdsChildrenFirst`）。平台跨租户删除时，传给检查的上下文要换成被删除记录的租户（`bizctx.WithValues`，见 `agentmanager` 的 `referenceCheckContext`）。还有未删除的子记录以强关系指向它时报 `relations.dependents_exist`，提示按请求语言列出引用方的名称和条数（删除部门时：「仍有数据引用该记录：用户 3 条；任务 1 条。请先处理这些记录」），只数当前租户、未删除、强关系的子记录，不显示表名、ID 和记录内容；名称登记在 `relations` 的 `referenceTableNames`（编码 `relations.tables.<表>`），新增子表时一并登记中英文（`TestReferencingTablesHaveDisplayNames`），代码生成的模块用表注释登记（`RegisterGeneratedTableName`）。回收站永久删除前的检查（`activeOnly` 为 `false`）强关系和历史引用都算，回收站里的子记录也算，报 `relations.purge_dependents_exist`。

代码生成的模块可以引用任何回收站登记的租户资源，所以即使现在没有登记的表引用某个资源，它的删除也要调用检查。

**连带删除**：删除父记录时一起删除的从属记录（`recyclecatalog.DeletedPermissionRelations`，例如运行环境的 Agent 配置、任务的依赖）只经 `relations.SoftDeletePermissionRelationsTx` 删除，它按这份登记逐条软删除并写删除批次，不在模块里另写。引用检查按同一份登记自动查从属记录有没有被别的数据以强关系引用（永久删除时强关系和历史引用都算、回收站里的子记录也算），引用方和条数一并列进提示；从属记录之间、从属记录指向父记录的引用不算。所以引用检查要在连带删除之前调用，检查要看到还没删除的从属记录。模块自己连带删除别的资源表、又不适合登记成从属关系时（例如删除节点时撤销并删除它的证书），在同一处对被连带删除的每条记录做引用检查。

**强关系与历史引用怎么选**（逐条登记在 `relations` 的 `tenantHistoricalReferences`，没列进去的都是强关系）：

| 关系     | 子记录是什么                                                                                                                         | 删除父记录时                           | 例子                                                                     |
| -------- | ------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------- | ------------------------------------------------------------------------ |
| 强关系   | 还在起作用的配置或业务数据，父记录删了它就指向一条无效的记录                                                                         | 拦下，先处理子记录                     | 上级部门、所属分类、部门负责人、会员等级和分组、任务的告警规则           |
| 历史引用 | 已经发生的事：日志、流水、发送和执行记录、收件记录、已撤销的凭证、用过或过期的票据；或父记录删除后自动失效、恢复后重新生效的授权映射 | 照常删除，子记录保留、照样显示         | 登录日志、积分流水、短信发送记录、告警事件、任务执行记录、身份源角色映射 |
| 从属关系 | 随父记录一起删除、一起恢复（`recyclecatalog.DeletedPermissionRelations`，删除时用 `relations.SoftDeletePermissionRelationsTx`）      | 不算引用；从属记录被别的数据引用时拦下 | 用户角色、角色菜单、公告收件人、任务依赖、运行环境的 Agent 配置          |

拿不准时选强关系：拦下删除不丢数据，以后可以再放开；历史引用的子记录要能在父记录删除后独立显示（保存追溯需要的名称、编码等快照）。流程（`FlowSnapshotReferences`）和开放 API 令牌（`managedAPIRevocableReferences`）引用用户、角色、部门、配置应用、任务的列是可撤销的授权或快照，不进孤儿关系，删除父记录时不拦。

**开发时的检查**：`internal/test/repocheck/delete_reference_check_test.go` 扫描 `internal` 下的非测试代码，找出对每张受保护的表的删除（`Data(do.<表>{DeletedBy: ...})`、对 `dao.<表>`/`tx.Model(dao.<表>.Table())` 开头的查询或赋过这类查询的局部变量调用 `Delete()`（含 `Unscoped` 之后的物理删除）、SQL 里的 `DELETE FROM <表>` 和 `UPDATE <表> SET ... deleted_at = ...`，以及连带删除从属记录的 `SoftDeletePermissionRelationsTx`、`recycle.SoftDeleteOwnedRelationsTx` 的父表参数），要求所在函数在这之前以同一张表的字面量调用上面两个检查之一，或这个函数在豁免名单里登记了这张表（连带删除了别的受保护表的，对那张表也要检查）；拼 SQL、执行删除的未导出辅助函数，看它在包内的每个调用方调用之前做了没有。漏了就失败并写明哪个文件、哪个函数、哪张表、怎么补。豁免名单里标了 `unreferenced` 的，理由依赖「没有强关系引用这张表」，以后有表以强关系引用它时检查会失败；用不到的条目（函数已不存在、已改为做检查、不再删除登记的表）也会失败。没有模块删除入口的回收站资源写进 `tenantResourcesWithoutModuleDelete`。把查询当参数传进来、表名是变量的删除认不出来，所以每个回收站资源至少要找到一处删除，或写明没有删除入口的理由。

连库的行为测试：代码生成的模块真实登记引用后删除被拦、提示带引用方和条数（`devtool` 的 `TestGeneratedReferencesBlockDeletingTheirParentsPostgres`，含从属的 Agent 配置被引用时删除运行环境），平台跨租户删除按目标租户检查（`agentmanager` 的 `TestPlatformEnvironmentDeleteChecksReferencesInTheTargetTenantPostgres`）。

### 3.6 清理不能留下孤儿

按保留期、过期或定时删除数据的清理（定时任务里的日志清理、运维历史数据清理、附件删除队列、归档租户清理，后台循环里的任务执行历史、流程历史、身份同步记录、Agent 诊断、会员认证记录、通知投递记录），执行后不能留下孤儿巡检会报出的记录。孤儿巡检（`system/maintenance` 的 `ScanOrphanDataCron`，即每天的「数据完整性巡检」）按 `relations.TenantOrphanRelations` 逐条查：强关系要求父记录存在，父表能软删除时还要求未删除；历史引用只要求父记录物理上还在。平台表另有一组关系（`publicOrphanRelationQueries`）。所以清理删除的表只要被别的表引用，不论强关系还是历史引用，都要在同一个事务里处理引用它的记录，按业务语义选做法：

| 做法                           | 什么时候用                                                                 | 例子                                                                                                                                                                                                                  |
| ------------------------------ | -------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 父子一起删                     | 子记录只是父记录的组成部分，随父记录一起过保留期                           | 任务执行连同分片、尝试、日志；流程实例连同任务、事件；身份同步记录连同明细；分片上传记录连同分片                                                                                                                      |
| 父记录等引用它的记录清掉后再删 | 引用它的记录有自己的保留期、可能更晚到期，父记录先删会让它指向不存在的记录 | 还有未清理告警事件、还被子执行引用的任务执行（`jobcenter` 的 `buildDeleteExpiredExecutionsSQL`）；还有付款、退款、发票、合同的订单（归档租户清理的 `tenantPurgePublicChildReferences`）；保留窗口内配置发布的对比基线 |
| 清掉引用列                     | 子记录要保留，引用只用来关联，父记录不在了它没有用处                       | 配置发布记录指向已删除基线的 `base_release_id` 清成 0；附件永久删除后，删除队列里重新排队的迁移旧副本把 `attachment_id` 清成 0，队列管理显示为「无主文件」                                                            |

不改保留期的长短：「等引用它的记录清掉后再删」只让还被引用的父记录多留一阵，不提前删除没到期的记录。删父记录和处理子记录分在两个事务里时，中途失败或进程退出就会留下孤儿，所以放在同一个事务里（例如过期导出的文件和导出任务的文件引用，`exporttask` 的 `clearExpiredExportArtifact`）。

引用列只写已经存在的父记录：父记录还没建好时子记录不带它的编号，建好父记录的同一个事务里再写上。例如上传时先登记的删除队列记录（上传中，`provisioning`）在附件登记前不带附件编号（`attachment_id` 为 0，队列管理显示为「上传中的文件」），登记附件的同一事务把它标为完成并写上附件编号（`attachment` 的 `insertProvisioningQueueRowTx`、`finalizeAttachmentUploadTx`）；上传失败、登记失败或进程中途退出时它一直不关联附件，删除队列照常按定位快照删除已写入的文件。带着还不存在的编号，巡检恰好在这期间运行就会把它报成孤儿。上传超过等待期、上传中记录已被清理任务领走后上传才写完（或大文件合并接手时发现补偿记录已被领走）时，登记会失败，并为写出的对象另登记一条待删除记录（`queueReclaimedUploadCleanup`），存储里不留下既没有附件记录、也没有待删除记录的文件。

**检查方式**：

- 每项清理在所在包的 `init` 里登记进 `internal/library/cleanupcatalog`（名称和「对全部租户运行一轮」的入口）。什么时候运行仍由定时任务或后台循环决定，目录不调度。
- `internal/test/cleanupcheck` 的连库测试 `TestCleanupsLeaveNoOrphansPostgres` 给每项登记的清理造跨保留期的父子数据（父记录过期子记录没过期、父子都过期、子记录过期父记录还在用），按名称顺序把全部清理运行两轮；造好的数据先巡检一遍，必须报不出孤儿（另造一条临时孤儿确认巡检查得到测试租户）；每运行一项就用孤儿巡检的同一套查询（`ScanTenantOrphans`、`ScanPublicOrphans`）巡检测试租户，都报不出孤儿；最后核对过期的删了、还被引用或没到期的留着。
- 不连库也会跑的 `TestEveryCleanupHasOrphanScenario`、`TestEveryRegisteringPackageIsImported` 要求每项登记的清理在 `cleanupScenarios` 里有测试数据、登记清理的包都被测试文件引入。
- 新增清理时：在所在包登记、在 `cleanupScenarios` 加测试数据、在测试文件里引入所在包。清理删除的是受保护的表时，还要在仓库检查的豁免名单（第 3.5 节）里写明怎么处理引用它的记录。

## 4. 新模块要同步登记的地方

| 事项               | 位置                                                                                                                                                                                                                                      | 检查                                                   |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| 建表、索引、RLS    | `manifest/sql/shared.sql`；新租户表加进 `internal/library/tenancy` 的 `tenantScopedTables`                                                                                                                                                | `repocheck/tenant_table_contract_test.go`              |
| 生成 dao/do/entity | 按[数据库开发规范](database-development.md)运行 `gf gen dao`                                                                                                                                                                              | —                                                      |
| 路由               | `internal/router/admin/<模块>.go`                                                                                                                                                                                                         | —                                                      |
| 权限规则           | `internal/middleware/permission.go` 的 `permissionRules`（或免检列表）                                                                                                                                                                    | `middleware/permission_test.go`：受保护路由都要有规则  |
| 菜单与按钮         | `shared.sql` 的 `admin_menu` 种子：页面行 `type=2`、`component` 写 `#/views/...`；按钮行 `type=3`、带 `auth_code`；标题写 `menu.seed.<Name>`                                                                                              | 种子文字翻译测试                                       |
| 超管授权           | `shared.sql` 的 `admin_role_menu`，写 `INSERT … SELECT … WHERE code='superadmin'`                                                                                                                                                         | `TestSharedInitSQLRoleMenuSeedsReferenceExistingMenus` |
| 套餐               | `public.sql` 的 `tenant_package.menu_ids`；租户菜单由 `service/system/menuseed` 按套餐派生                                                                                                                                                | —                                                      |
| 平台专属权限       | 前缀加进 `service/system/platformmenu/platformmenu.go`                                                                                                                                                                                    | —                                                      |
| 文案               | `internal/library/i18n/locales/{zh-CN,en-US}/<领域>.json`；菜单标题在 `menu.json`                                                                                                                                                         | `library/i18n` 覆盖测试                                |
| 操作日志           | `operlog.json` 的 `operlog.modules.<路由第一段>`、`operlog.actions.<动作>`；要记录「查看」时加进 `service/system/config/list_settings.go` 的 `OperationLogModules` 和 `service/system/config/definitions.go` 里 `sys.log.module` 的默认值 | —                                                      |
| 回收站             | `internal/library/recyclecatalog/deleted_data_catalog.go`；`shared.sql` 的回收站资源行；`permission.go` 的 deleted-data 权限码；`menu.seed.<前缀>_deleted_<动作>` 文案                                                                    | `TestSeededRecycleBinButtonsMatchTheCatalog` 等        |
| 数据引用           | `internal/library/relations` 的 `tenantSoftDeleteTables`、`tenantHistoricalReferences`、`TenantRestoreReferenceColumns`、`referenceTableNames`（代码生成的模块由生成的代码登记，见下文）；删除前做引用检查（第 3.5 节）                   | `TestOrphanSoftDeleteMetadataMatchesSharedSchema` 等   |
| 字段权限           | 重新生成 `internal/library/fieldpolicy/catalog.json`（第 14 节）；有行级范围的资源注册 `fieldpolicy.RegisterRecordAccess`，没有的在 `repocheck/field_record_scope_test.go` 写明理由                                                       | CI `field_catalog.py --check`                          |
| 列表筛选           | `internal/library/listfilter/catalog.json` 加资源（前端共用）                                                                                                                                                                             | —                                                      |
| 生成文档           | `go run ./hack/tools/gen-api-contract`、`go run ./hack/tools/gen-permission-matrix`（第 14 节）                                                                                                                                           | CI 比对权限矩阵                                        |
| 前端               | API、类型、页面、语言包，见[前端开发规范](frontend-development.md)                                                                                                                                                                        | —                                                      |

普通 CRUD 不用在代码里调用 `operlog`，中间件会按路由自动记录；只有平台级、关键操作才先 `operlog.Require(ctx)` 再 `operlog.Record(...)`，对象类型登记 `operlog.targets.<类型>` 文案。

### 代码生成的模块

后台「代码生成」（`internal/service/devtool`）生成的模块与手写模块接入同样的机制。资源码是 `<模块>:<表名>`，表名去掉模块前缀、下划线换成连字符（如 `demo:order-item`）；权限码、回收站资源、字段权限资源和「更多筛选」目录的键都用它。上表中由生成代码和生成器完成的部分：

| 事项             | 生成后的状态                                                                                                                                                                                                                                                                        |
| ---------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 路由、权限规则   | 生成的控制器在 `init` 里调用 `RegisterGeneratedRoute`、`middleware.RegisterPermissionRule`，路由前缀和规则路径写成字面量；接口契约和权限矩阵（`hack/contract`）从生成的控制器读出接口、权限和回收站权限码                                                                           |
| 租户表、软删除表 | 生成的 service 在 `init` 里调用 `tenancy.RegisterGeneratedTable`（租户备份、恢复、数据导出和租户数据清理按这份白名单逐表处理，不登记就漏掉这张表的数据）和 `relations.RegisterGeneratedSoftDeleteTable`（引用这张表的强关系要求父记录有效）；已登记的表不变                         |
| 引用列           | 生成配置里引用候选列的「引用的表」：生成的 service 在 `init` 里调用 `relations.RegisterGeneratedReference` 登记（强关系，不改已有登记），保存前调用 `relations.LockReferenceParentsTx` 检查父记录，见下文                                                                           |
| 菜单、按钮、超管 | 执行生成时写进当前租户的 `admin_menu`、`admin_role_menu`：页面，查看、新增、编辑、删除按钮，以及回收站的 `<资源码>:deleted:list`、`:deleted:restore`、`:deleted:purge` 三个按钮；按钮标题按生成人的请求语言写                                                                       |
| 回收站           | 生成的 service 在 `init` 里调用 `recyclecatalog.RegisterGeneratedResource`（显示列表里的字符串列，最多 3 列，跳过敏感列；删除不级联，不按批次恢复），控制器调用 `middleware.RegisterDeletedDataResource`，`/admin/deleted-data/*` 认这三个权限码；页面的回收站入口见前端规范第 4 节 |
| 列表筛选         | 接口带 `filters`、`createdFrom`/`createdTo`，service 按第 3.4 节写；执行生成时在 `listfilter/catalog.json` 末尾追加一项（`audit: true`，没有业务字段），已有这一项时不动，保留后来补的字段                                                                                          |
| 字段权限         | 执行生成时在 `hack/tools/field-catalog/generated-resources.json` 登记资源码、表名和资源名；`hack/contract` 从生成的控制器读出接口，`field_catalog.py` 按这份清单把接口归到资源下；`repocheck/field_record_scope_test.go` 按这份清单认定生成的模块没有行级范围（列表、编辑只按租户） |
| 文案             | 字段提示、页面文字合并写进模块的翻译表和前端语言包                                                                                                                                                                                                                                  |

执行生成后还要更新接口契约、权限矩阵和字段权限目录（生成的控制器开头也写着），漏了 CI 的 `TestGeneratedFilesAreCurrent`、权限矩阵比对和 `field_catalog.py --check` 会失败：

1. 在 `apps/server` 运行 `go run ./hack/tools/gen-api-contract` 和 `go run ./hack/tools/gen-permission-matrix`，再在仓库根目录运行 `pnpm exec oxfmt docs/vogo/generated/admin-permission-matrix.md`。
2. 运行 `python3 hack/tools/field-catalog/field_catalog.py`，再在仓库根目录运行 `pnpm exec oxfmt apps/server/internal/library/fieldpolicy/catalog.json`。
3. 重新编译启动后端：翻译表、「更多筛选」目录和字段权限目录都嵌在程序里。

生成器不代跑这几步：生成在后端进程里执行，这些工具要 Go、Python、pnpm 和整个仓库的源码，还会改写全仓共用的生成文件。

表的要求：

- 主键是名为 `id` 的 `bigint`；有标准列 `tenant_id`、`created_by`、`updated_by`、`deleted_by`、`created_at`、`updated_at`、`deleted_at`。缺任何一列，预览和执行生成都拒绝并列出缺的列：生成的代码按租户查询、写创建人修改人删除人，删除是软删除，回收站按删除人、删除时间列出和恢复。不需要 `delete_batch_id`，生成的删除不级联别的表。
- 表按[数据库开发规范](database-development.md)的标准建表模板建在 shared schema，并写进 `manifest/sql/shared.sql`。生成器写不了建表语句、RLS 和索引，预览和执行生成前按初始化 SQL 和数据库目录核对，缺的项一次列出并拒绝（`devtool.table_setup_incomplete`）：初始化 SQL 里有建表语句、`ENABLE`/`FORCE ROW LEVEL SECURITY` 和租户隔离策略；数据库里启用并强制了行级安全，有 `FOR ALL`、按 `current_setting('app.tenant_id', true)` 比较 `tenant_id` 的策略（`WITH CHECK` 不写时 PostgreSQL 用 `USING` 检查写入）；`tenant_id` 不能为空，有以 `tenant_id` 开头的索引；没有数据库外键。这些条件也是生成的模块把表登记进租户表白名单的前提：白名单要与初始化 SQL 里启用 RLS 的表一致（`repocheck/tenant_table_contract_test.go`）。
- 后台「可视化建表」建出的表直接满足上面的条件：受控建表函数 `public.vogo_create_visual_table` 按模板建表（`tenant_id` 默认 `'default'`、`idx_<表>_tenant` 索引、启用并强制 RLS、租户隔离策略），建好后从数据库目录读出建表语句（列、约束、注释、索引、RLS 和策略，写法同 shared.sql 现有的表），追加到 `shared.sql` 最后的 `COMMIT;` 之前。建表和写文件在同一个 DDL 事务里：写不进文件（`devtool.init_sql_write_failed`）就不建表，文件先写临时文件再改名替换，不留半截内容；`shared.sql` 里已有的同名表拒绝重复建（`devtool.table_in_init_sql`）。和代码生成一样只在开发环境可用。
- 全新表的端到端（生成模块用一张新表，`repocheck` 的白名单与 RLS 一致检查随之通过）没有自动测试：需要 `gf gen dao` 生成的 dao 才能编译生成的代码。现有覆盖是三部分：白名单登记入口的单元测试（`tenancy`、`relations`）、生成代码的编译测试（`TestGeneratedGoCodeCompiles`，含登记调用）、生成前的表检查和可视化建表的连库测试（保证初始化 SQL 里有这张表的 `ENABLE ROW LEVEL SECURITY`）。
- 表里引用别的表 ID 的列由生成器登记，不手写：跨租户恢复备份时按登记改写 ID，删除前的引用检查、回收站恢复前的父记录检查和孤儿数据巡检也按它，没登记时跨租户恢复会留下原租户的 ID。规则在 `internal/service/devtool/gen_references.go`：
  - 引用候选列是名字以 `_id` 结尾或叫 `pid` 的 `bigint` 列，不含主键 `id`、`tenant_id` 和 `delete_batch_id`；审计人列 `created_by`、`updated_by`、`deleted_by` 与手写模块一样不当作引用。字段配置的「引用的表」填父表，或选「不是引用」（存为 `-`）。
  - 导入表、同步字段时推断默认值，依次看：这张表这一列已有的登记（手写模块的表，只能沿用）；`pid`、`parent_id` 指本表；`<名字>_id` 对应名为 `<名字>` 的表，或与本表同前缀的 `<前缀>_<名字>`（如 `shop_order_item` 的 `order_id` 对应 `shop_order`）；别的表的同名列登记都指向同一张表时沿用（如 `dept_id` 对应 `admin_dept`），指向不止一张（如 `menu_id`）时不猜。
  - 父表只能是本表，或回收站登记的租户资源表（手写模块的和已编进程序的生成模块的，不含平台专用资源）：这些表的记录删除后进回收站，永久删除前做引用检查，被引用的父记录删不掉。日志、会话、队列这类按保留期直接清理的表，和不在租户备份里的平台表不能选：引用它们的记录会变成孤儿，跨租户恢复时找不到父记录而失败。字段配置页的下拉只列这些表（`/admin/platform/gen/selects` 的 `refTables`），本表和「不是引用」由页面加上。
  - 保存配置和预览、执行生成时，没指定的候选列再推断一次并存进配置；推断不出的列一次全部报出（`devtool.reference_unresolved`，表里有、字段配置里没有的候选列也算，要先同步字段），父表不允许的（`devtool.reference_table_invalid`）和与已有登记不同的（`devtool.reference_conflict`）拒绝。
  - 生成的引用都是强关系（不进 `tenantHistoricalReferences`），父表支持软删除时要求父记录有效。生成的保存在写入前按 `FOR SHARE` 锁住编辑表单里引用列的父记录，父记录不存在、属于别的租户或已删除时报字段自己的提示（`<模块>.generated.<表>.<列>_reference_missing`），值为 0 表示没有引用。回收站登记的租户资源的删除都在软删除前调用 `relations.ValidateDeletedDataReferences` 或 `RestrictDeletedDataChildrenTx`（第 3.5 节，`repocheck` 检查），会被生成模块的引用拦下，提示里引用方的名称是生成配置里的表注释（生成的 service 用 `relations.RegisterGeneratedTableName` 登记 `<模块>.generated.<表>.table_name`，文案由生成器写进模块的翻译表）。
  - 引用别的生成模块的表时，那个模块要先生成并编进程序（它在 `init` 里登记回收站资源后才能选）；生成模块之间 `init` 的先后不定，所以登记时不检查父表，父表由生成器在生成前检查。
- 生成的列表、编辑没有部门数据范围；回收站按创建人的数据范围列出，与岗位相同。

搜索栏的查询方式按列的类型限定（对照表在 `internal/service/devtool/generator/query.go`）。保存生成配置和预览、执行生成时都检查，类型用不了的查询方式直接拒绝并列出这一列支持的方式；自动推断的字段配置已按类型选好默认方式：

| 列的类型                      | 查询方式                                        | 请求参数                                                                                                | 页面控件                                         |
| ----------------------------- | ----------------------------------------------- | ------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| 文字（varchar、text）         | `=`、`!=`、`LIKE`（前缀）、`LIKE %...%`（包含） | `string`，按列宽限长                                                                                    | 输入框；绑定字典时字典下拉                       |
|                               | `IN`、`NOT IN`                                  | `[]string`，最多 100 个值，每个值按列宽限长                                                             | 可输入多个值的下拉；绑定字典时字典多选           |
| 数字（整数、bigint、numeric） | `=`、`!=`、`>`、`>=`、`<`、`<=`                 | 指针（没传不加条件，能按 0 查）                                                                         | 数字输入框；绑定字典时字典下拉                   |
|                               | `IN`、`NOT IN`                                  | 切片，最多 100 个值                                                                                     | 同文字                                           |
|                               | `BETWEEN`                                       | `<字段>From`、`<字段>To` 两个指针，两端都包含，可以只填一端                                             | 最小值、最大值两个数字输入框                     |
| 布尔                          | `=`                                             | `*bool`                                                                                                 | 是、否下拉                                       |
| 时间（timestamp）             | `BETWEEN`                                       | `<字段>From`、`<字段>To`，带时区偏移的 RFC 3339，用 `listfilter.ParseListCreatedRange` 解析，终点不包含 | `HistoryRangePicker`，按界面时区换算             |
| 日期（date）                  | `BETWEEN`                                       | `<字段>From`、`<字段>To`，`YYYY-MM-DD`（`date` 校验），终点不包含                                       | `HistoryRangePicker`（只选日期），结束日期加一天 |
| JSON                          | 不能查询                                        | —                                                                                                       | —                                                |

时间只给区间：只填起点就是 `>=`、只填终点就是 `<`，与创建时间区间一致。审计列（创建人、修改人和时间）不进搜索栏，在「更多筛选」里。字段权限目录脚本把 `<字段>From`、`<字段>To` 归到这一列本身。

生成的列表页有一份 golden（`apps/web-antd-vogo/src/views/dev/gen/__tests__/generated-list/`，查询示例模块的 `index.vue`、`edit.vue`、`api.ts`；只把接口文件的引用换成同目录的 `./api`，把 `completeListFilterFields` 的引用换成同目录的测试垫片 `complete-list-filter-fields.ts`——golden 的资源键只在执行生成时才合并进 listfilter 目录，真实函数的类型不接受它），前端测试 `generated-list-page.test.ts` 挂载它，断言搜索栏每一类查询、「更多筛选」、分页和批量操作发出的请求。`devtool` 的 `TestGeneratedListPageGoldenIsCurrent` 检查 golden 与模板一致（忽略空白、末尾逗号和 import 顺序，提交时 lefthook 会格式化）；改了前端模板后在 `apps/server` 运行 `VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run TestGeneratedListPageGoldenIsCurrent` 重写再提交。前端类型检查覆盖 golden；golden 不进路由表（`router/access.ts` 排除 `__tests__`）。

目录约定的例外：开头带 `vogo:generated` 标记的生成文件不按手写模块的目录约定放。生成的控制器在 `controller/admin` 根目录（`generated_<模块>_<表>.go`），后台接口在 `api/admin/<模块>`，不另建 controller 目录，模块名也不进业务域白名单；`repocheck/controller_structure_test.go` 的两条目录检查只对带标记的文件、全是生成文件的接口模块放行，手写文件的规则不变（`devtool` 的 `TestGeneratedModulePassesRepositoryChecks` 把生成的模块放进仓库副本核对这一点）。

## 5. 租户、事务与权限

- **请求事务**：已登录的后台请求由中间件 `TenantResolver` 开一个请求事务，设置 `app.tenant_id`、`search_path` 和语句超时。`WithTenantContext` 的传播方式是 `PropagationRequired`，会并入请求事务。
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

## 6. 报错与给人看的文字

后端产生、给人看的文字一律用编码加参数，按请求语言（`Accept-Language`，zh-CN / en-US）翻译。数据（用户填写的内容、初始化数据、第三方原文）不翻译。

| 函数（`internal/library/inputerror`） | 用途                                                   |
| ------------------------------------- | ------------------------------------------------------ |
| `Invalid(key, params...)`             | 参数或业务校验不通过，最常用                           |
| `New(code, key, params...)`           | 其他错误码（无权限、不存在等），`code` 决定 HTTP 状态  |
| `Internal(key)`                       | 不返回给调用方的内部原因，例如后台任务把失败原因写进表 |
| `Wrap(err, key)`                      | 同 `Internal`，保留底层错误，`errors.Is/As` 仍可用     |

- 文案登记在 `internal/library/i18n/locales/<语言>/<领域>.json`，中英文都写；编码形如 `<领域>.<名称>`。不要建 `manifest/i18n`、`manifest/config/i18n` 或 `i18n` 目录：GoFrame 自带的 i18n 会自动加载它们，参数校验器会把报错编码换成固定语言的文字（`internal/test/repocheck` 有测试检查）。
- 校验标签每条规则都写编码：`v:"required|max-length:64#post.code_required|post.code_too_long"`。
- 给调用方看的报错用 `inputerror.Invalid/New`，不用 `gerror.New("中文")`、`fmt.Errorf`、`errors.New`：后者没有编码，接口只会返回通用的「系统内部错误」。参数校验不通过直接用 `Invalid`，不写成 `New(consts.CodeParamInvalid, ...)`，也不在模块里另起别名函数。
- 不要把 `err.Error()` 当编码；底层包直接返回按编码创建的报错。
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
- 前端按界面时区显示，见[前端开发规范](frontend-development.md)第 10 节。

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

- 直接用 `g.Redis()`，不另建封装，不用 `gcache` 存跨进程共享的数据。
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
3. 在 `cron.json` 登记中英文。

处理函数签名是 `func(ctx context.Context) error`，自己管理短事务；按租户处理时用 `tenancy.Service().ListTenantScopes` 遍历，每个租户一个 `WithTenantContext`（见 `service/system/exporttask/export_task.go`）。

任务中心（`service/jobcenter`）把任务派给外部的 Task Agent（`apps/agent/task`）执行，不在里面注册 Go 处理函数。

### 10.3 后台 worker 与异步投递

- 项目没有消息队列。异步一律是「数据库队列表 + 轮询 worker」：业务事务里写入队列行，worker 在事务外投递；领取任务用 `FOR UPDATE SKIP LOCKED`。参考 `notification_delivery`、`sys_export_task`。
- 常驻 worker 写成 `Start(ctx)` + `sync.Once` 起一个 goroutine，内部 `time.NewTicker` 循环并响应 `ctx.Done()`（`service/notification/notification_worker.go`）；在 `internal/cmd/boot.go` 里按顺序启动。按租户公平调度用 `utility/tenantdispatch`，重任务名额用 `utility/tenantslots`。
- 队列表要有保留期和分批清理，见[数据库开发规范](database-development.md)。

## 11. 配置

- 新增的运行配置做成后台可改的配置，并在代码里给默认值：数据库连不上时按默认值启动，不因此把配置留在配置文件里。
- 需要密钥的配置在后台加密存储（`internal/library/envelope`），不新增环境变量；只有 Docker 部署确实无法在后台配置的项才用环境变量。
- `manifest/config` 只保留启动强依赖项（数据库、Redis、监听地址等）。现有 `internal/library/configenv` 读的密钥环境变量保持现状，调整前单独确认。

## 12. 公共组件与工具

新代码先用下面已有的包，不重复造轮子。

| 包                                                                         | 用途                                                             |
| -------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| `library/bizctx`                                                           | 可信业务上下文：租户、用户、trace、语言                          |
| `library/tenancy`                                                          | 租户事务、RLS、表白名单、`AfterCommit`、语句超时                 |
| `library/pgmodel`                                                          | 带 schema 的模型（`Public`、`PublicTX`）、影响行数检查、分批删除 |
| `library/inputerror`                                                       | 按编码创建报错                                                   |
| `library/i18n`                                                             | 按编码翻译、内置数据编码、存表文字                               |
| `library/safelog`                                                          | 日志和落库报错脱敏                                               |
| `library/fieldpolicy`                                                      | 字段权限目录、`KeywordSQL`、响应裁剪                             |
| `library/listfilter`                                                       | 列表「更多筛选」白名单、创建时间范围                             |
| `library/relations`                                                        | 关系元数据、删除前引用检查、孤儿巡检                             |
| `library/recyclecatalog`                                                   | 回收站资源白名单                                                 |
| `library/cleanupcatalog`                                                   | 按保留期或定时删除数据的清理目录（孤儿检查测试逐项运行）         |
| `library/operlog`                                                          | 关键操作写操作日志                                               |
| `library/envelope`                                                         | 信封加密，敏感配置加密的唯一入口                                 |
| `library/token`                                                            | JWT 与各类签名密钥                                               |
| `library/outboundhttp`                                                     | 出站 HTTP 客户端（防 SSRF）                                      |
| `library/objectstore`、`kms`、`sms`                                        | 对象存储、云 KMS、短信服务商（按能力分包，一家一个文件）         |
| `library/notification`、`logforward`、`observability`、`diagnostics`       | 机器人通知、日志外发、指标与链路追踪、pprof 采集                 |
| `library/captcha`、`ratelimit`、`ipallowlist`、`clientip`、`requestorigin` | 验证码、限流、IP 黑白名单、可信客户端 IP、可信 Origin            |
| `library/accountmfa`、`memberoauth`、`directory`                           | 二次验证算法、会员身份协议、企业目录适配                         |
| `library/antivirus`、`iplocation`、`datadir`、`buildinfo`、`configenv`     | 病毒扫描、IP 归属地、数据目录、版本信息、环境变量密钥            |
| `utility/snowflake`                                                        | 雪花 ID                                                          |
| `utility/batchids`                                                         | 批量 ID 去重、规范化（上限 100）                                 |
| `utility/viewtime`                                                         | 时间转 UTC RFC 3339 字符串                                       |
| `utility/tree`                                                             | 按 pid 组装树                                                    |
| `utility/tablefile`                                                        | 列表导出 CSV/XLSX                                                |
| `utility/tenantdispatch`、`tenantslots`                                    | 后台投递按租户互不等待；全站、租户、账号的重任务名额             |
| `utility/phone`、`weburl`、`passwordcheck`、`runmode`                      | 手机号、链接地址、登录密码校验、运行模式                         |

## 13. GoFrame 写法要点

- `Where` 的键里有函数、括号或运算时写完整条件加占位符：`Where("LOWER(domain) = ?", host)`。写成 `Where("LOWER(domain)", host)` 会生成 `WHERE (LOWER(domain))` 并丢掉值，编译和单元测试都发现不了。
- `pgmodel.Public` 的原始表名加 `As` 别名再连表时，GoFrame 自动加的软删除条件不带别名，两张表都有 `deleted_at` 就报列名歧义。写成 `.As("t").Unscoped()...WhereNull("t.deleted_at")`，被连接的表在 `ON` 里写 `x.deleted_at IS NULL`（见 `service/tenant/tenant.go` 的 `tenantWithPackageModel`），并补一个真正调用该查询的连库测试。
- `Data` 只传 `do` 对象，不传 `g.Map` 或 `map`；`do` 里不写 `CreatedAt`、`UpdatedAt`、`DeletedAt`。
- ORM `Scan` 不扫进标量；`Raw(...).Value()` 不执行带 `RETURNING` 的语句（需要返回值用 `Scan` 或 `Query`）。
- 事务里所有 ORM 和 Raw SQL 绑定同一个 `tx`，不混用 `g.DB()`。
- 接口定义变化后按现有模式手写 controller 并在 `internal/router` 绑定。不运行 `gf gen ctrl`：它按 GoFrame 默认目录生成，和本项目按模块分包的控制器结构不符，会生成几百个无用文件。
- `gf gen dao` 只在表结构变化后运行，流程见[数据库开发规范](database-development.md)。升级 GoFrame 用 `make up`（`gf up -a`，同时升级命令行工具并自动修复代码）；Agent 的 task 模块在 `apps/agent/task` 下运行 `gf up -f`。

## 14. 接口变化后要同步的内容

- 动手前先查看同类模块和关键行为测试；局部逻辑、注释、文档修改不自动触发改表或代码生成。
- 表结构变化：按[数据库开发规范](database-development.md)同步 `manifest/sql/` 初始化 SQL、约束、索引、字段注释和测试，应用到一次性库并确认结构一致后再运行 `gf gen dao`。
- 路由、权限或前端接口变化：同步路由注册、权限表、菜单 SQL、角色菜单、接口文档、前端 API、类型和页面调用。
- 改了 `api` 或路由后，在 `apps/server` 运行 `go run ./hack/tools/gen-api-contract`，更新 `docs/vogo/generated/admin-api-contract.md`、`docs/vogo/generated/admin-openapi.json` 和 `internal/router/admin-openapi.json`。
- 改了权限表后运行 `go run ./hack/tools/gen-permission-matrix`，再在仓库根目录 `pnpm exec oxfmt docs/vogo/generated/admin-permission-matrix.md`；CI 会比对。
- 改了 `Res` 结构体后重新生成字段权限目录：在仓库根目录运行 `python3 apps/server/hack/tools/field-catalog/field_catalog.py`，再 `pnpm exec oxfmt apps/server/internal/library/fieldpolicy/catalog.json`，否则会有上千行纯格式差异。提交前看目录的差异：
  - 响应里新增的非业务元数据字段（如 `total`、`items` 这类）加进脚本里的 `STRUCTURAL` 集合。它按字段名全局生效，只放到处都是元数据的名字。
  - 其余新字段在 `hack/tools/field-catalog/field-policy-labels.json` 给中文名，并检查差异里有没有意外的 `-` 行。
- 代码搬包、改名、改路径后，全仓 Markdown（含 `docs/vogo/superpowers` 的历史设计、各级 README、AGENTS.md）里描述它的地方一并改。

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
- 测试库用 `manifest/sql/public.sql`、`shared.sql` 新建的一次性库，不连开发库。CI 的重置测试库配置只用于专用测试库，不能套用到开发或生产数据。

### 15.3 仓库规则检查

`internal/test/repocheck` 检查：分层与依赖方向、目录对应、`service/system` 根目录只放测试、ORM 写法（`do` 不写时间列、`Data` 不传 map、`Scan` 不扫标量、`Raw().Value()` 不带 `RETURNING`）、public 表经 `pgmodel`、租户表白名单与 RLS 一致、初始化 SQL 不含破坏性语句、种子文字都已翻译、定时任务种子、字段守卫范围口径、不建框架 i18n 目录、回收站租户资源的删除前都做引用检查（第 3.5 节）等。新增全仓规则时加到这里。

## 16. 运行与验证

命令在 `apps/server/` 下执行。开发启动用 `gf run main.go`。

- 局部改动先运行受影响包的 `go test`；按回归范围选择包路径或 `-run`，不要把示例占位符当作命令执行。
- 跨模块、公共基础设施、认证授权、租户隔离、依赖或构建配置改动运行 `go test ./...`；无法确定影响范围时也运行全量测试。CI 保留后端全量检查。
- 数据库隔离、并发或结构变化还需按数据库规范运行真实 PostgreSQL 集成测试；环境缺失时说明未验证项。
- 根据影响覆盖参数校验、租户隔离、权限、事务失败、唯一约束及关键 SQL/ORM 行为。

## 17. 新增后台模块检查清单

1. `shared.sql`：建表（标准列见数据库规范）、索引、唯一约束、RLS、`COMMENT`；租户表加进 `tenantScopedTables`。
2. 用一次性库运行 `gf gen dao`。
3. `api/admin/<模块>/<资源>.go`：Req/Res、校验标签写编码、上限。
4. `internal/model`：Input/Output。
5. `internal/service/<模块>/<资源>.go`：按第 3.4 节写。
6. `internal/controller/admin/<模块>/<资源>.go` 和 `mapping.go`。
7. `internal/router/admin/<模块>.go` 路由分组；`middleware/permission.go` 权限规则。
8. 菜单、按钮、超管授权、套餐、回收站、数据引用、操作日志、列表筛选（第 4 节）。
9. i18n 中英文文案。
10. 生成接口契约、权限矩阵、字段目录（第 14 节）。
11. 连库测试：列表（造数据后查）、编辑、唯一冲突、删除引用、租户隔离。
12. 前端按[前端开发规范](frontend-development.md)第 19 节。

## 18. 禁止清单

- 禁止新增 `internal/logic`，禁止在 `internal` 根目录新建目录。
- 禁止手改 `dao/do/entity`，禁止运行 `gf gen ctrl`。
- 禁止 service 引用 `api` 的 Req/Res 或 HTTP 请求对象；禁止 `library` 依赖 `service`。
- 禁止租户业务表只按主键查询、更新或删除；禁止事务里混用 `tx` 和 `g.DB()`；禁止事务里调外部服务。
- 禁止给调用方的报错写死中文（`gerror.New("…")`、`fmt.Errorf`）；禁止把 `err.Error()` 当编码。
- 禁止日志直接打印原始 err 或敏感信息；禁止 `fmt.Println`、`println`。
- 禁止 controller 手写 JSON 响应（SSE、流、下载除外）。
- 禁止 `Data` 传 map、`do` 写时间列、`Where` 表达式键不带 `= ?`。
- 禁止建 `manifest/i18n`、`manifest/config/i18n`、`i18n` 目录。
- 禁止新增配置文件项或环境变量来承载可在后台配置的运行配置。
- 禁止连开发库跑测试或生成代码。
