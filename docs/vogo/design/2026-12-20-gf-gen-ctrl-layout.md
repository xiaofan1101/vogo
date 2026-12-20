# 接口目录改用 gf gen ctrl 规范（按资源拆子模块）

状态：已实施（2026-12-20），Claude 验收通过（见[验收](#验收claude)）。正文保留方案制定时的基线与决策，当前路径见[映射表](2026-12-20-gf-gen-ctrl-mapping.md)，实测差异见[执行记录](#执行记录)。

2026-12-20 用户要求按「方式二」（大模块按资源拆成子模块）写改造方案，并定了 D1–D4，全部按官方做法：每个接口一个控制器文件（D1）、类型名去掉资源前缀（D2）、开放接口一起改（D3）、每个接口一个定义文件（D4）。同日又定了 D5（操作词按官方建议命名）和 D6（「新增或修改」合一的接口拆成新增、修改两个接口），以及 D7（service 的保存函数跟着拆成 `Create`、`Update`）。随后又定了 D8（接口文档改用 GoFrame 内置生成）和 D9（service 改用官方示例的写法，细则用户确认按我拟的执行）。其余规则、数字和步骤是我（Claude）拟的，用户没有单独表态。执行前先核对代码现状，文中数字按 2026-12-20 的工作区统计。2026-12-20 用户要求 codex 一次开发完、由 Claude 验收，方案里不再设中途审阅关口（见「执行约定」）。

## 执行约定

codex 按本方案**一次开发完全部阶段**，中途不停下等人审；全部完成后由 Claude 按第 2 节「完成标准」验收（见「验收」一节），有问题再返工。

- **遇到问题自己处理并记录，不停：** 方案的背景或源码分析和代码现状不符；复现、实测、对比的结果和预期不同；方案没写到的细节；某个做法照写行不通。处理原则：守住已定决策（D 项）和完成标准，选最接近的做法继续；方案写了备选的，按备选。
- **只有两种情况停下：** 继续下去会违反 [AGENTS.md](../../../AGENTS.md) 的硬性规则（例如要写开发库 `vogo`、改常驻开发服务、推送远程、新增数据库外键、手改 `dao/do/entity`）；或者缺少开发所需的环境，根本写不下去。测试环境缺失不算，照常开发，在执行记录里写明哪些没验证。
- **执行记录：** 在本文末尾「执行记录」一节逐条写：和方案不一致的地方（现象、证据、怎么处理的、理由）；自己做的选择；没跑或没通过的检查及原因；需要验收时特别注意的地方。
- **提交：** 每个阶段单独提交，阶段之间不停顿，不推送。
- **验收方式：** 验收由用户把结果转给 Claude 做，codex 不要自己调用 Claude Code 或其他工具来验收。

## 1. 背景

### 1.1 现在的结构

文中「接口」指一个 HTTP 接口；Go 语言的 `interface` 写作「Go 接口类型」。下文路径相对 `apps/server/`。

| 部分 | 现在怎么放 | 规模 |
| --- | --- | --- |
| 后台接口定义 | `api/admin/<模块>/*.go`，不分版本目录。类型名带资源前缀，如 `PostListReq` | 15 个模块、89 个文件（不含测试） |
| 后台控制器 | `internal/controller/admin/<模块>/`。有的一个资源一个控制器（`system` 有 19 个），有的整个模块一个（会员 45 个接口共用 `Member`） | 77 个文件（不含测试）、46 个控制器变量 |
| 后台路由 | `internal/router/admin/<模块>.go` 逐个方法绑定，如 `group.Bind(system.Post.List)` | 47 个路由分组，绑定 477 个接口 |
| 开放接口 | 定义在 `api/api/<模块>/v1/`，控制器在 `internal/controller/api/<模块>/`，路由在 `internal/router/api/api.go` | 8 个模块、14 个定义文件、79 个接口 |
| 生成模块 | 定义写到 `api/admin/<模块>/<表>.go`，控制器写到 `internal/controller/admin/generated_<模块>_<表>.go`（根包），在 `init` 里调用 `RegisterGeneratedRoute` 登记路由 | — |
| 接口契约 | [admin-openapi.json](../../../apps/server/internal/router/admin-openapi.json) 由 `hack/contract` 解析路由源码生成 | 549 个路径、556 个接口 |

[后端开发规范](../development/backend.md)第 13 节禁止运行 `gf gen ctrl`；[结构检查](../../../apps/server/internal/test/repocheck/controller_structure_test.go)的 `TestAdminApiDoesNotUseVersionDirectory` 禁止后台接口使用版本目录。

### 1.2 gf gen ctrl 做什么

依据官方文档「接口规范-gen ctrl」（`gogf/gf-site`，2026-12-07 版）和 2026-12-20 用 gf v2.10.7 在临时目录的实测：

- 接口定义必须放在 `api/<路径>/<子模块>/<版本>/*.go`，`<路径>` 可以多层。实测 `api/admin/system/post/v1/post.go` 生成到 `internal/controller/admin/system/post/`。
- 每个子模块生成：
  - `api/.../post/post.go`：Go 接口类型 `IPostV1`，每次运行都重写，文件头写着 `DO NOT EDIT`；
  - 控制器包里的 `post.go`：只生成一次，放子模块自定义的变量、常量、`init`；
  - `post_new.go`：只生成一次，定义 `ControllerV1` 和返回 `IPostV1` 的 `NewV1()`。`ControllerV1` 少实现一个接口方法就编译不过；
  - 方法文件：默认每个接口一个文件（`post_v1_list.go`）；加 `-m` 时按定义文件合并（`post_v1_post.go`）。新方法默认只返回「未实现」。
- 方法名由类型名决定：`ListReq` 对应方法 `List`。

实测行为：

| 情形 | 结果 |
| --- | --- |
| 方法已写好实现，再运行 | 默认模式和 `-m` 模式都不覆盖 |
| 定义文件里新增一个接口 | 默认模式新建一个文件；`-m` 模式追加到原文件末尾 |
| 删除一个接口后加 `-c` 运行 | 两种模式都不删除对应的方法，不论方法有没有写实现。编译时因为请求类型已不存在而报错，需要手删 |
| 模块目录（如 `api/admin/system/`）下放只有共用类型、没有 `Req` 的文件 | 忽略，不生成任何东西 |
| 模块目录下直接放含 `Req` 的文件（现在的写法） | 把模块名当成版本号。对现有 `api` 运行时新增 573 个空实现文件，不替换现有控制器 |

### 1.3 为什么改

- 定义和实现的对应由工具保证：缺实现编译不过，接口名和方法名不会对不上。
- 新增接口时控制器骨架自动生成；路由按子模块整体绑定，不用逐个方法登记。
- CI 可以检查「运行 `gf gen ctrl` 不产生任何改动」，接口定义和控制器始终一致。
- 和 GoFrame 官方目录一致，官方文档和示例可以直接对照。

代价是一次大范围搬家（第 3 节数字表）。除 D6 拆开的接口外，接口路径、权限码和前端都不变（第 9 节）。

## 2. 目标与完成标准

1. 后台和开放接口都符合 `gf gen ctrl` 的目录要求。在 `apps/server` 运行 `gf gen ctrl`（不加 `-m`，D1）不产生任何改动，CI 检查这一点。
2. 除 D6 拆开的接口外，请求路径、HTTP 方法、参数和响应字段不变。改造前后的 `admin-openapi.json` 逐个接口对照：映射表里没有拆分的接口一一对应，只允许类型名和 `operationId` 变化；拆分的接口按映射表核对新路径和参数。
3. 权限表、限流分类、字段权限的路由键、前端代码只按 D6 改拆开的接口，其余不改。
6. D6 拆开的接口：新增接口不接受 `id`，修改接口 `id` 必填；新增、修改分别只要求新增、修改权限码，有测试证明。按 `id` 判断新增还是修改的权限代码全部删除。
7. service 按 D9 改完：不再有 `sXxx` 加取用函数的写法；带状态的 7 个进程内只有一个实例，有测试证明。
4. 代码生成器生成的模块同样符合，生成后运行 `gf gen ctrl` 不产生改动。
5. 不留旧写法：逐个方法绑定旧控制器变量、`controller/admin` 根包、结构检查和契约工具对旧目录的兼容，都在最后阶段删除。

## 3. 要你定的事与数字

### D1：控制器文件按什么拆（用户已定：官方默认）

用户 2026-12-20 定：用 `gf gen ctrl` 的默认模式，每个接口一个控制器文件。下面保留当时的对比。

两种做法只影响 `internal/controller/` 下一个资源的控制器分成几个文件，接口定义、路由、请求路径都一样。以「系统管理 → 用户」为例，它的定义在两个文件里：`user.go` 有 21 个接口，`user_mfa.go` 有 6 个二次验证接口。

做法一，`gf gen ctrl -m`，一个定义文件对应一个控制器文件：

```text
api/admin/system/user/v1/
├── user.go                    21 个接口的定义
└── user_mfa.go                6 个接口的定义
internal/controller/admin/system/user/
├── user.go                    子模块自定义内容
├── user_new.go                ControllerV1、NewV1()
├── user_v1_user.go            21 个方法的实现（列表、编辑、删除、锁定、导入……）
└── user_v1_user_mfa.go        6 个方法的实现
```

做法二（采用），`gf gen ctrl`（官方默认），每个接口一个文件：

```text
internal/controller/admin/system/user/
├── user.go
├── user_new.go
├── user_v1_get_list.go        每个文件只有一个方法
├── user_v1_edit.go
├── user_v1_delete.go
├── user_v1_lock.go
├── ……
└── user_v1_mfa_setup.go       共 27 个方法文件
```

| | 做法一：`-m` | 做法二（采用）：默认 |
| --- | --- | --- |
| 全部后台的文件数 | 约 285 个（约 95 个子模块 × 3 个文件） | 约 667 个（95 × 2 个固定文件 + 477 个方法文件） |
| 和现在比 | 现在用户的控制器就是 `user.go`、`user_mfa.go` 两个文件，粒度相同 | 拆得更细 |
| 新增接口 | 方法追加到 `user_v1_user.go` 末尾 | 新建 `user_v1_<方法>.go` |
| 删除接口 | 两种都要手删方法，编译报错会指出位置（实测 `-c` 都不清理） | 同左 |
| 两人同时给用户加接口 | 都追加到同一个文件末尾，合并分支时容易冲突 | 各自新建文件，不冲突 |
| 官方立场 | 文档说明 `-m` 是可选项 | 文档推荐，理由就是上一行的冲突 |

我原先推荐做法一（文件数不到一半，粒度和现在一样）；用户选了官方默认的做法二，多人同时改同一个资源时不冲突。

### D2：类型名去不去资源前缀（用户已定：去掉，按官方）

用户 2026-12-20 定：按官方做法去掉资源前缀。下面保留当时的说明。

两种做法都要把定义搬进 `api/admin/system/post/v1/`，所有引用都要改 import 路径；差别只在类型名和方法名。以岗位为例，基线中岗位定义（现位于 [post/v1](../../../apps/server/api/admin/system/post/v1/)）是：

```go
package system

type PostListReq struct { g.Meta `path:"/list" method:"get"` ... }
type PostListRes struct { ... }
type PostItem struct { ... }
type PostEditReq struct { g.Meta `path:"/edit" method:"post"` ... }
type PostStatusReq struct { g.Meta `path:"/status" method:"post"` ... }
```

| | 采用：去掉资源前缀 | 替代：保留原名 |
| --- | --- | --- |
| 定义文件 `api/admin/system/post/v1/post.go` | `GetListReq`、`GetListRes`、`Item`、`EditReq`、`StatusReq`（操作词按 D5） | `PostListReq`、`PostListRes`、`PostItem`、`PostEditReq`、`PostStatusReq` |
| 控制器方法（名字由工具按类型名定） | `GetList`、`Edit`、`Status` | `PostList`、`PostEdit`、`PostStatus` |
| 别处引用时（包名 `v1`，按惯例起别名 `postv1`） | `postv1.GetListReq` | `postv1.PostListReq` |
| 契约里的类型名 | `admin.system.post.v1.GetListReq` | `admin.system.post.v1.PostListReq` |
| `operationId` | 方法名会重复（每个资源都有 `GetList`），按 D8 的补充步骤写成 `system.post.GetList` | 方法名本身基本不重复 |
| 改名量 | 约 480 组请求、响应类型及 `PostItem` 这类辅助类型，连同 29 个测试文件里的引用（操作词另按 D5） | 不改名 |

现在控制器方法名和类型名有不一致的，例如方法 `SetStatus` 对应 `PostStatusReq`。两种做法下都改成由类型名决定，分别是 `Status` 和 `PostStatus`。

推荐去掉前缀的理由：包路径里已经有 `post`，再写 `PostListReq` 是重复；也符合官方建议的「操作 + Req」命名。反正每处引用都要改 import 路径，顺带改名的额外代价不大。

**官方推荐的是去掉前缀。** 依据：
- 官方文档「接口规范-gen ctrl」要求结构体名是「操作 + Req」「操作 + Res」，例子是 `GetOneReq`、`GetListReq`、`DeleteReq`，并说明模块「也可以理解为具体的业务资源」：资源由目录表示，类型名只写操作。
- 官方示例项目 `gogf/gf-demo-user` 的模块是 `user`，类型名是 `ProfileReq`、`SignUpReq`、`CheckNickNameReq`，不写 `User` 前缀。
- 实测保留前缀也能生成（`PostListReq` 生成方法 `PostList`），所以这是命名约定，不是工具限制。

操作词（`List` 还是 `GetList`）见 D5。


### D3：开放接口一起改（用户已定）

用户 2026-12-20 定：开放接口一起改。开放接口的定义已经在 `v1` 目录下，只改控制器（8 个模块、79 个接口）和路由。不改的话，`gf gen ctrl` 默认扫描整个 `api` 目录，会在 `controller/api/<模块>` 里生成一套重复的空控制器（实测）。

### D4：接口定义文件要不要也每个接口一个文件（用户已定：每个接口一个，按官方）

用户 2026-12-20 定：按官方做法，每个接口一个定义文件。下面保留当时的对比。

官方文档说「通常每个 API 需要单独定义一个 go 文件来独立维护，也支持将多个 API 放到一个 go 文件中」。官方示例 `gf-demo-user` 就是一个接口一个定义文件：`api/user/v1/user_sign_up.go`、`user_profile.go` 等。

| | 采用：每个接口一个定义文件（官方示例做法） | 替代：一个资源一个定义文件 |
| --- | --- | --- |
| 岗位的定义 | `api/admin/system/post/v1/` 下 `post_list.go`、`post_edit.go`、`post_delete.go`、`post_status.go`，共用类型（`Item`）放 `post.go` | 只有 `post.go`，4 个接口都在里面 |
| 全部后台定义文件数 | 约 570 个（477 个接口文件 + 约 95 个共用类型文件） | 约 95 个 |
| 和 D1 的配合 | 定义和控制器一一对应：`post_list.go` ↔ `post_v1_list.go` | 一个定义文件对应多个控制器文件 |
| 多人同时改 | 不冲突 | 同一个定义文件末尾追加，可能冲突 |

推荐每个接口一个定义文件的理由：D1 已选每个接口一个控制器文件，是为了多人同时改时不冲突；定义文件不拆的话，冲突又会出现在定义文件上。也和官方示例一致。

### D5：操作词按官方建议（用户已定）

用户 2026-12-20 定：操作词按官方文档「建议性的命名」改。官方的建议只覆盖增删改查五种操作，其他操作没有建议名，沿用现有的。下表的数是现有请求类型按名字结尾统计的：

| 操作 | 现在 | 改后 | 现有数量 |
| --- | --- | --- | --- |
| 查询列表 | `PostListReq` | `GetListReq`，方法 `GetList` | 92 |
| 查询详情 | `PostDetailReq` | `GetOneReq`，方法 `GetOne` | 14 |
| 删除 | `PostDeleteReq` | `DeleteReq`，不变 | 44 |
| 新增、修改（已经分开的） | `XxxCreateReq`、`XxxUpdateReq` | `CreateReq`、`UpdateReq`，不变 | 6、3 |
| 新增或修改合一 | `PostEditReq`、`XxxSaveReq` | 见 D6 | 16、37 |
| 其他（改状态、锁定、导入、重置密码……） | `PostStatusReq` 等 | 官方没有建议名，沿用：`StatusReq`、`LockReq`…… | — |

只改类型名和方法名，请求路径不变（`GetListReq` 的 `g.Meta` 仍是 `path:"/list"`）。

### D6：「新增或修改合一」的接口拆成两个（用户已定）

用户 2026-12-20 定：拆成新增、修改两个接口。我原先推荐本次只改名、另开方案再拆，用户选了一起做。

**现状。** 有 53 个接口（16 个 `Edit`、37 个 `Save`）的名字是「编辑」或「保存」。其中多数用同一个接口新增和修改：请求带 `id` 就修改，不带就新增，例如部门的 `POST /admin/dept/edit`。权限中间件按有没有 `id` 选权限码（[permission.go](../../../apps/server/internal/middleware/permission.go) 的 `isUpdatePermissionRequest`、`requestCarriesRecordID`），有 17 条这样的规则，如岗位新增要 `system:post:add`、修改要 `system:post:edit`。也有一些只保存一份配置，没有新增，例如 `POST /admin/config/settings`、`POST /admin/user/preferences`。

**分类和拆法**（第 1 阶段在映射表里逐个分类）。按 service 的保存函数判断：有插入分支的是第一类，只有更新的是第二类，只有插入的是第三类；一个接口拿不准时按第一类拆，在执行记录里列出：

| 类别 | 判断 | 拆法 | 路径 |
| --- | --- | --- | --- |
| 一：按 `id` 新增或修改 | 不带 `id` 新增，带 `id` 修改 | 拆成 `CreateReq`（没有 `id` 字段）和 `UpdateReq`（`id` 必填） | 最后一段是 `edit`、`save` 的，换成 `create`、`update`，如 `/dept/edit` 拆成 `/dept/create`、`/dept/update`；其他写法在末尾加 `/create`、`/update`，如 `/role/permissions` 拆成 `/role/permissions/create`、`/role/permissions/update` |
| 二：只修改，没有新增 | 修改已有记录（`id` 必填），或保存一份配置 | 只改名为 `UpdateReq` | 最后一段是 `edit`、`save` 的，换成 `update`；其他写法（如 `/settings`、`/preferences`、`/quota`）不变 |
| 三：只新增 | 每次都新建 | 只改名为 `CreateReq` | 最后一段是 `edit`、`save` 的，换成 `create` |

**新增和修改共用的字段**：放进一个共用结构体，两个请求类型都嵌入它；修改请求另加必填的 `id`。

**service 层**：见 D7。

**权限**：
- 17 条按 `id` 区分的规则，拆成两条普通规则：新增路径只要求新增权限码，修改路径只要求修改权限码。
- 其余只有一个权限码的保存接口，拆开后两条路径用同一个权限码。
- 删除 `permissionRule` 的 `createCode`、`updateCode` 字段，以及 `isUpdatePermissionRequest`、`requestCarriesRecordID`。生成模块调用的 `RegisterPermissionRule` 去掉最后两个参数。

**前端**：29 个接口文件里的 `editXxxApi`、`saveXxxApi`，按类别拆成 `createXxxApi`、`updateXxxApi`。约 56 个页面和组件、约 44 个测试文件要跟着改。编辑表单按有没有 `recordId` 调新增或修改。

**同步修改的地方**：

| 位置 | 改什么 |
| --- | --- |
| 字段权限目录 | 重新生成。现有 50 条 `POST …/edit`、`…/save` 路由按新路径拆开 |
| [限流分类](../../../apps/server/internal/library/ratelimit/routes.go) | 核对，有登记的按新路径改 |
| [接口巡检](../../../apps/server/internal/test/apisweep) | 7 个用例文件里约 19 处保存接口，按新路径拆成新增、修改两步 |
| 操作日志 | [oper_log.go](../../../apps/server/internal/middleware/oper_log.go) 对 `/admin/notification-center/channels/save` 的特殊处理改用新路径，以及对应测试 |
| 代码生成器 | 后端模板（请求类型、控制器、权限登记）和前端模板（`api.ts.tpl` 的接口函数、`edit.vue.tpl` 的提交）都拆成新增、修改 |

### D7：service 的保存函数跟着拆（用户已定）

用户 2026-12-20 定：按官方示例跟着拆。下面保留当时的对比。

**现状。** 接口拆开后，service 里的保存函数仍是一个函数按 `Id` 分两条路。以岗位为例，[post.go](../../../apps/server/internal/service/system/org/post.go) 的 `Edit(ctx, *model.PostEditInput)`：`Id > 0` 时读原名称、更新、检查影响行数，否则生成 ID 后插入；排序位置和编码冲突两种情况共用。service 里名为 `Edit…`、`Save…` 的函数有 26 个，分布在 25 个文件里。其中有些和 D6 无关（如保存登录会话的 `SaveSession`），准确对应关系由第 1 阶段的映射表给出。

**官方怎么做。** 官方文档「代码分层设计」说 service 用 `Input/Output` 处理内部调用，负责可复用的业务逻辑，「封装的方法粒度往往比较细」，并特别指出不要让 controller 把请求原样透传给 service。官方示例的 service 一个业务操作一个方法，入参按操作命名：`gf-demo-user` 是 `Create(ctx, model.UserCreateInput)`、`SignIn(ctx, model.UserSignInInput)`；skill 里收录的 `user-http-service` 示例是 `Create(ctx, CreateInput)`。官方没有「一个函数按 `id` 决定新增还是修改」的写法。

| | 采用：跟着拆（官方示例的做法） | 替代：不拆（我原先拟的） |
| --- | --- | --- |
| service | `Create(ctx, model.PostCreateInput)` 和 `Update(ctx, model.PostUpdateInput)`；两者共用的排序位置、冲突报错提成包内小写函数 | 保留 `Edit(ctx, model.PostEditInput)`，按 `Id` 分支 |
| model 的入参 | `PostEditInput` 拆成 `PostCreateInput`（没有 `Id`）和 `PostUpdateInput`（有 `Id`）。`model` 是多个资源共用的包，所以保留资源前缀 | 不变 |
| 控制器 | 新增调 `Create`，修改调 `Update`，一一对应 | 新增、修改都调 `Edit`，靠控制器保证新增时 `Id` 为 0 |
| 读代码 | 新增、修改各自独立，只属于新增的检查（如生成 ID）和只属于修改的检查（如记录不存在、保留内置名称）不混在一起 | 两条路混在一个函数里 |
| 改动量 | 约 26 个 service 函数和对应的 service 测试，代码生成器的 service 模板 | 不改 |

推荐跟着拆：接口已经拆开，service 保持合一的话，「新增」接口仍走一个能修改的函数，只靠控制器传 `Id=0` 保证不越界；拆开后新增函数根本不接收 `Id`。也和官方示例一致。我原先拟「不拆」，是为了把 D6 的改动控制在接口、控制器、权限和前端，但这不符合官方示例的写法。

### D8：接口文档改用 GoFrame 内置生成（用户已定）

用户 2026-12-20 定：接口契约 `admin-openapi.json` 改用 GoFrame 内置的 OpenAPI 生成，不再用自写工具解析源码。下面的做法和评估步骤是我拟的。

**现在。** [hack/contract](../../../apps/server/hack/contract) 用 Go 语法树加正则表达式解析路由文件、控制器和接口定义，自己拼出 OpenAPI，连测试共 2,758 行。产出两份：`internal/router/admin-openapi.json`（服务内嵌、对外提供，接口巡检和字段权限目录都读它）和 `docs/vogo/generated/admin-api-contract.md`（带权限码列）。gen ctrl 改造后路由写法变了，原方案第 2 阶段要改写这套解析。

**GoFrame 内置怎么做**（读 gf v2.10.7 源码核实）：服务启动时 `initOpenApi` 遍历已绑定的路由，对每个按 `g.Meta` 声明的接口调用 `goai.Add`，结果可用 `s.GetOpenApi()` 取得，或在配置 `openapiPath` 后从 `/api.json` 读到。官方文档说明可以在 `s.GetOpenApi()` 返回的对象上补充内容，统一响应外壳用 `goai.Config.CommonResponse` 配置。

**和现有契约的已知差别**：

| 项 | 自写工具 | 内置生成 |
| --- | --- | --- |
| `v` 标签转成约束 | `required`、`in`、`min`、`max`、`length`、`min-length`、`max-length`、`regex`（转 `pattern`）、`email`（转 `format`） | `required`、`in`、`min`、`max`、`length`、`min-length`、`max-length`、`between`；不处理 `regex`、`email` |
| 权限码 | 读 `permission.go`，写进契约 | 没有 |
| 统一响应外壳 | `SuccessResponse`、`ErrorResponse` 两个组件 | 用 `CommonResponse` 配置 |
| 类型名 | 自定规则 | 按包路径自动命名 |
| `operationId` | 用控制器方法名 | 不填（源码里没有赋值） |

接口巡检用到 `pattern`、`format`、`enum`、`default`、`maxLength`（[spec_test.go](../../../apps/server/internal/test/apisweep/spec_test.go)），所以内置生成之后还要补上缺的部分。

**做法：**
1. 生成工具改为：按正式方式绑定全部路由，启动服务（随机端口），取 `s.GetOpenApi()` 后关闭服务，不连数据库。
2. 在取到的对象上补充：`regex`、`email` 等内置不处理的规则；权限码（仍读 `permission.go`）；统一响应外壳；`operationId` 按 `<模块>.<子模块>.<方法>` 填写，如 `system.post.GetList`。补充部分只做「在内置结果上加字段」，不再解析源码。
3. 删除语法树和正则解析（`ast.go`、`router_source.go`、`generated_modules.go` 中解析源码的部分及其测试）。
4. 输出文件和使用方不变：仍写 `admin-openapi.json` 和 `admin-api-contract.md`，CI 的 `TestGeneratedFilesAreCurrent` 照常比对。

**先对比再替换**：替换前，用内置生成加补充步骤产出一份契约，和现有契约逐个接口比较路径、方法、参数、约束、响应字段，结果写进 `docs/vogo/design/2026-12-20-gf-gen-ctrl-openapi-diff.md`。除类型名、`operationId` 和映射表列出的路径变化外，其余差异用补充步骤消除；补充步骤处理不了的，以接口巡检、字段权限目录检查和前端契约测试都能通过为准自行处理，写进执行记录。然后删除旧工具。

### D9：service 改用官方示例的写法（用户已定）

用户 2026-12-20 定：service 的写法按官方示例改，和本方案一起做；下面的细则由我拟定，用户确认按此执行。

**现在。** 43 个 service 用「不导出的类型 + 导出的取用函数」，分布在 29 个包里，例如 [post.go](../../../apps/server/internal/service/system/org/post.go)：`type sPost struct{}`、`var postService = &sPost{}`、`func Post() *sPost`，调用写成 `org.Post().GetList(ctx, in)`。这些类型上共有 518 个导出方法。调用处：生产代码 1,483 处（service 之间 1,004、控制器 437、中间件 16、`cmd` 15、路由 3、`library` 2），测试 846 处，共涉及 430 个文件。另有 34 个 service 包只用包级函数（如 `recycle.ReferenceOptions`），没有这种类型。

**官方示例。** skill 收录的 `user-http-service`：
- `service/user` 包里是导出的 `type Service struct{ bizCtxSvc *bizctx.Service; sessionSvc *session.Service }` 和 `func New() *Service`，依赖的其他 service 在 `New()` 里建好放进字段；
- 控制器把 service 存成字段：`ControllerV1{ userSvc *usersvc.Service }`，在 `NewV1()` 里赋值 `usersvc.New()`，方法里写 `c.userSvc.IsNicknameAvailable(...)`；
- 一个包只有一个业务模块，所以类型就叫 `Service`。

**项目和示例不一样的地方，以及我拟的处理：**

| 情况 | 数量 | 拟定做法 |
| --- | --- | --- |
| 一个包只有一个 service | 18 个包 | 照官方：`type Service struct{...}`、`func New() *Service` |
| 一个包有多个 service（如 `org` 有岗位、部门、员工） | 11 个包、25 个 service | 保留按业务域分包（[服务包边界](../development/backend-service-boundaries.md)），类型按资源命名：`type PostService struct{...}`、`func NewPostService() *PostService` |
| 带进程级状态的 service | 7 个：定时任务引擎（注册表、并发槽）、监控遥测（队列）、监控（CPU 采样）、租户备份（`sync.Once`）、租户、附件、用户（测试替换用的函数字段） | 每次 `New()` 都新建会拆散状态。类型照样导出，但进程内只建一个：包内保留唯一实例，用 `Default()` 取得，不提供 `New()` |
| 控制器调用 service | 437 处 | 照官方：`ControllerV1` 加字段，在 `NewV1()` 里用 `New()` 或 `Default()` 赋值，方法里写 `c.postSvc.GetList(...)`。随第 4、5 阶段迁移控制器时一起写 |
| service 之间调用 | 1,004 处 | 照官方：依赖的 service 在 `New()` 里建好放进字段。同一个包里两个 service 互相依赖时，`New()` 会无限递归，这种情况改为包内函数共享，不放进字段 |
| 中间件、`cmd`、路由、`library` 调用 | 36 处 | 在包级变量里保存一份 `New()` 的结果，或者用 `Default()` |
| 只用包级函数的 service 包 | 34 个 | 不改。官方文档没有要求 service 必须是结构体，示例只是这样写 |

### 数字

以下都是我统计或拟的，你没有单独表态：

| 数字 | 量的是什么 | 取值和来历 |
| --- | --- | --- |
| 约 95 个子模块 | 后台按资源拆出的子模块数 | 按接口路径的资源段统计有 104 个。会员本身的 8 个单接口段（list、edit、delete、status、avatar、import、reset-password、reset-mfa）合成 1 个，监控概览的 3 个（hosts、info、overview）合成 1 个，得 95。跨分组控制器拆分后可能再多 2–3 个。准确清单由第 1 阶段产出 |
| 约 667 个控制器文件 | D1 采用默认模式后的控制器文件数 | 95 × 2 个固定文件 + 477 个方法文件 |
| 约 665 个定义文件 | 按 D4 拆分后 `api/` 下的文件数 | 每个子模块一个 Go 接口类型文件（约 95 个）+ 477 个接口定义文件 + 约 95 个共用类型文件 |
| 29 + 5 个测试文件 | 引用后台接口类型、引用控制器的测试 | `rg` 统计 |
| 15 个 Markdown | 写了 `controller/admin/` 或 `api/admin/` 路径、要同步修改的文档 | `rg` 统计 |
| 53 个保存接口 | D6 要分类处理的 `Edit`、`Save` 接口 | 按请求类型名结尾统计。全部属于第一类时接口总数最多增加 53 个，准确数由映射表给出 |
| 29 / 56 / 44 个前端文件 | D6 要改的接口文件、调用它们的页面和组件、测试 | `rg` 统计 `editXxxApi`、`saveXxxApi` 等 |

## 4. 改完后的目录

以「岗位」「会员等级」和生成模块为例（D1、D4 按用户定的官方做法）：

```text
api/admin/
├── system/
│   ├── audit.go                      共用类型（AuditInfo 等），不含 Req
│   ├── post/
│   │   ├── post.go                   gf gen ctrl 生成：IPostV1，不手改
│   │   └── v1/
│   │       ├── post.go               共用类型（Item）
│   │       ├── post_get_list.go      GetListReq、GetListRes（D5）
│   │       ├── post_create.go
│   │       ├── post_update.go
│   │       ├── post_delete.go
│   │       └── post_status.go
│   └── user/ ……
├── member/
│   ├── member/                       会员本身：list、create、update、delete、status……
│   │   ├── member.go
│   │   └── v1/member.go
│   ├── level/
│   │   ├── level.go
│   │   └── v1/level.go
│   └── ……
└── <生成模块>/<表>/                  代码生成器按同一规则写，见第 8 节
    ├── <表>.go
    └── v1/<表>.go

internal/controller/admin/
├── system/
│   ├── post/
│   │   ├── post.go                   只生成一次：子模块自定义内容
│   │   ├── post_new.go               只生成一次：ControllerV1、NewV1()
│   │   ├── post_v1_get_list.go       每个接口一个文件
│   │   ├── post_v1_create.go
│   │   ├── post_v1_update.go
│   │   ├── post_v1_delete.go
│   │   └── post_v1_status.go
│   └── user/ ……
└── member/level/ ……                  不再有 controller/admin 根包

api/api/config/                       开放接口（D3）
├── config.go                         gf gen ctrl 生成：IConfigV1
└── v1/
    ├── config.go                     共用类型
    ├── config_config.go
    ├── config_raw_config.go
    └── config_notifications.go
internal/controller/api/config/
├── config.go
├── config_new.go
├── config_v1_config.go
├── config_v1_raw_config.go
└── config_v1_notifications.go
```

## 5. 子模块怎么拆

1. **一个子模块就是一个业务资源**，对应接口路径里的资源段：`/admin/post/*` 是 `post`，`/admin/member/level/*` 是 `member/level`。模块本身的核心资源用模块名，例如会员本身是 `member/member`。
2. **一个子模块的接口必须在同一个路由分组下，用同一组中间件。** `group.Bind(post.NewV1())` 会一次绑定全部方法，做不到的拆成两个子模块。现在有 4 个控制器的方法分散在不同分组：

   | 控制器 | 现在的分组 | 去向 |
   | --- | --- | --- |
   | `agentmanager.AgentManager`（34 个方法） | `/agent-manager` 和 `/platform/agent-manager` | 按资源拆，平台侧的子模块名加 `platform` 前缀，如 `platformenvironment` |
   | `common.Auth`（13 个方法） | 登录前的 `/admin/auth`，登录后的 `/auth` | 拆成登录前、登录后两个子模块 |
   | `system.Dept`（8 个方法） | 根分组下的成员接口，和 `/dept` | 成员接口单独成子模块 |
   | `system.Role.FieldAccess` | `/auth` | 归入登录后的子模块 |

3. **包名**：资源段去掉连字符、全小写，如 `notification-center` 写成 `notificationcenter`。路由文件里和常用包重名时（`config`、`user`、`role`），按「模块 + 子模块」起别名，如 `systemconfig`。
4. **模块目录只放共用类型**：`api/admin/<模块>/` 下可以留 `audit.go` 这类不含 `Req` 的文件（实测会被忽略）。含 `Req` 的必须放进子模块的 `v1`。`api/admin/` 根目录下现有的 `status_value_contract_test.go` 会不会被误判没有实测，第 1 阶段确认。
5. **最终路径不变**：拆分子模块时可以调整路由分组前缀和 `g.Meta` 的 `path`，但两者拼出的完整路径必须和改造前一致。D6 拆开的接口按第 3 节 D6 的路径规则改（第 2 节第 2 条）。

## 6. 命名

| 对象 | 规则 |
| --- | --- |
| 请求、响应类型 | 按 D2 |
| 控制器方法 | 由类型名决定（`gf gen ctrl` 规定）。现在方法名和类型名不一致的以类型名为准，例如 `SetStatus` 对应 `PostStatusReq`，按 D2 改为 `Status`；列表、详情按 D5 改为 `GetList`、`GetOne` |
| 控制器 | 固定为 `ControllerV1` 和 `NewV1()` |
| 控制器的辅助函数 | 写成包级函数或小写方法。整体绑定时，`ControllerV1` 上任何不符合处理函数签名的导出方法都会让服务启动失败（GoFrame `ghttp_server_service_object.go` 的 `doBindObject` 调用 `Fatalf`） |
| 子模块自定义内容 | 放在只生成一次的 `<子模块>.go` |
| `operationId` | 内置生成不填，按 D8 的补充步骤写成 `<模块>.<子模块>.<方法>`，如 `system.post.GetList` |
| 契约里的类型名 | OpenAPI 组件按完整包路径命名，如 `vogo.api.admin.system.post.v1.GetListReq`。接口表和扩展字段使用 Go 类型短名，如 `GetListReq` |

方法名、类型名变化不影响运行：操作日志、限流、租户事务、链路追踪读的是路由路径和 `g.Meta` 标签，不读方法名（已核对 `middleware` 下的 `oper_log.go`、`rate_limit.go`、`tenant.go`、`telemetry.go`）。字段权限目录里的 `operation` 字段（[policy.go](../../../apps/server/internal/library/fieldpolicy/policy.go) 的 `Route.Operation`）只做记录，运行时不读，重新生成即可。

## 7. 路由

请求路径 = `/api/v1`（`routes.go`）+ `/admin`（`router/admin/admin.go`，只有后台有）+ 分组前缀 + `g.Meta` 的 `path`。`v1` 目录只是 Go 包名，不进 URL，所以路径不变：

```go
// internal/router/admin/system.go
group.Group("/post", func(group *ghttp.RouterGroup) {
    group.Bind(systempost.NewV1())
})
```

以后新增 `v2` 包时，必须在路由里给它单独的前缀（如 `/api/v2`），否则和 `v1` 的路径冲突，启动时报错。

**生成模块的路由**：控制器搬进 `controller/admin/<模块>/<表>/` 子包后，不能再由子包在 `init` 里登记到根包。根包要 import 子包才能触发 `init`，子包又要 import 根包来登记，形成循环引用。改为：

- 代码生成器维护 [`internal/router/admin/generated.go`](../../../apps/server/internal/router/admin/generated.go)：每次执行生成时，按已有的生成模块重写整个文件，每个模块一行 `group.Group(前缀, ... group.Bind(<包>.NewV1()))`，按模块和表名排序；
- 删除 `RegisterGeneratedRoute`、`GeneratedRoutes` 和 `controller/admin` 根包；
- 导出任务、回收站权限的登记仍写在生成控制器包的 `init` 里，由路由文件 import 时触发。

## 8. 配套改动

| 位置 | 改什么 |
| --- | --- |
| [契约工具](../../../apps/server/hack/contract) | 按 D8 改用 GoFrame 内置生成，补充内置不处理的规则、权限码和响应外壳；删除解析源码的部分。类型名用内置命名，`operationId` 按第 6 节补充 |
| [字段权限目录](../../../apps/server/hack/tools/field-catalog/field_catalog.py) | 重新生成；核对脚本里按 `operationId` 写的特例 |
| [结构检查](../../../apps/server/internal/test/repocheck) | `controller_structure_test.go` 改为检查：模块目录不含 `Req`；每个子模块有 `v1`；控制器子包与接口子模块一一对应；不存在 `controller/admin` 根包。`service_structure_test.go` 相应调整 |
| 代码生成器 | `tpl/go/api.tpl`、`controller.tpl` 改成 `gf gen ctrl` 默认模式的输出格式（定义按 D4 拆文件，控制器每个接口一个文件）；新增 Go 接口类型文件的模板，和 `gf gen ctrl` 的输出逐字一致；输出路径（`gen_generate.go` 写 `api.go`、`controller.go` 的两处）、命名冲突检查的目录（`gen_safety.go` 列出 `api/admin`、`controller/admin` 的两处）；按第 7 节写路由文件；更新生成样例和测试 |
| service 写法（D9） | 43 个 service 和 2,329 处调用（含测试）；代码生成器的 `service.tpl`、`controller.tpl`；结构检查加一条：`internal/service` 下不再出现返回不导出类型的导出函数 |
| 测试 | 29 个引用后台接口类型、5 个引用控制器的测试文件，按新包名和类型名改；D9 涉及的测试调用一起改 |
| CI | `.github/workflows/ci.yml` 后端任务装 gf v2.10.7（前端嵌入检查已在用这个版本），运行 `gf gen ctrl` 后执行 `git diff --exit-code`；再加一步：在临时目录把全控件样例生成出来，运行 `gf gen ctrl` 确认无改动，以证明生成器输出与工具一致 |
| `hack/hack.mk` | 增加 `make ctrl` |
| 文档 | [后端开发规范](../development/backend.md)第 1、2、3、4（代码生成的模块）、12、13、14、17 节和[服务包边界](../development/backend-service-boundaries.md)（D9 的写法）；另外 15 个写了旧路径的 Markdown，按 [AGENTS.md](../../../AGENTS.md) 同步位置和名字，历史文档里的决策、步骤和验收结果不改 |

## 9. 不变的部分

除 D6 拆开的接口外：

- 请求路径、HTTP 方法、参数和响应 JSON。
- [权限表](../../../apps/server/internal/middleware/permission.go)和[限流分类](../../../apps/server/internal/library/ratelimit/routes.go)的路由键、字段权限目录的路由键。
- 前端调用。读契约的前端测试和 Go 测试（接口巡检、中间件、字段权限、结构检查等）都按路径和 `$ref` 解析，没有写死类型名或 `operationId`（已用 `rg` 核对）。

另外：

- 数据库不变。
- service 层只按 D7 拆保存函数、按 D9 改写法，业务逻辑不变：除控制器外，没有生产代码引用 `api/admin` 的类型（已用 `rg` 核对）。

## 10. 执行顺序

每个阶段单独提交，阶段之间不停顿，不推送。完成标准写的是这一阶段做完时代码应有的状态。

| 阶段 | 内容 | 完成标准 |
| --- | --- | --- |
| 1 | 用脚本生成映射表：旧类型、旧控制器方法、HTTP 方法和路径 → 新子模块、新类型、新方法、路由分组；D6 的 53 个接口逐个标出类别和新路径，并列出对应的 service 保存函数和拆分后的 `Create`、`Update`（D7）。写进 `docs/vogo/design/2026-12-20-gf-gen-ctrl-mapping.md`。保存改造前的契约快照，写好对照脚本（不拆分的接口只允许类型名、`operationId` 变化） | 映射表覆盖全部 556 个接口，子模块按第 5 节规则划分，53 个保存接口都有类别和新路径；契约快照和对照脚本可以运行 |
| 2 | 契约工具按 D8 改用内置生成，先产出对比报告，差异按 D8 处理后删除旧工具；结构检查同时识别新旧两种目录（临时，第 8 阶段删除） | 新契约和旧契约只有类型名、`operationId` 不同；旧的解析源码代码已删除；现有测试通过 |
| 3 | service 写法（D9）：43 个 service 改为导出类型和 `New()`、`Default()`，改全部调用和测试；控制器暂时用 `<包>.New().方法()` 调用，第 4、5 阶段迁移控制器时改成字段 | `go build`、`go vet`、staticcheck、全部单测通过；带状态的 7 个有「只有一个实例」的测试；受影响包的连库测试通过 |
| 4 | 迁移后台手写模块，分三批提交：`system`；`member`、`tenant`、`commerce`；其余 11 个模块。每批：定义按 D4 拆进子模块的 `v1` → 按 D2、D5 改名 → 运行 `gf gen ctrl` 生成骨架 → 把实现搬进去 → 改路由 → 改测试。D6 的接口这一步先保持合一（暂名 `EditReq`、`SaveReq`），路径不变 | 每批的契约对照通过；`go build`、`go vet`、受影响包的单测和连库测试通过 |
| 5 | 开放接口 | 同上 |
| 6 | D6：拆开新增、修改。后端请求类型和控制器、service 的保存函数（按 D7）、权限规则（删除按 `id` 判断的代码）、限流、字段权限目录、操作日志、接口巡检用例；前端接口函数、页面和测试。可按模块分批提交 | 契约对照只有映射表列出的路径变化；权限测试证明新增、修改各自只认对应权限码；前端类型检查和相关测试通过 |
| 7 | 代码生成器：模板（含 D6 的新增、修改）、输出路径、路由文件、生成样例 | 全控件矩阵测试通过；生成结果运行 `gf gen ctrl` 无改动 |
| 8 | 收尾：删除旧写法支持和 `controller/admin` 根包；结构检查只认新目录；CI 加 `gf gen ctrl` 检查；`make ctrl`；更新文档 | 第 2 节七条全部满足 |
| 9 | 全量回归 | 第 11 节全部通过 |

## 11. 验证

- **每个阶段**：`go build`、`go vet`、staticcheck，受影响包的单测，契约对照脚本。不拆分的接口方法、路径、参数、响应字段逐项相同；D6 拆开的接口按映射表核对新路径和参数。
- **第 3、4、5、6 阶段每批**：受影响包的连库测试，用一次性库。
- **第 6 阶段另加**：
  - 拆开的 service 函数各有测试：`Create` 不接收 `Id` 并生成新记录，`Update` 对不存在的记录报错；
  - 权限测试，每个拆开的接口各一例：只有新增权限的人能新增、不能修改，只有修改权限的人能修改、不能新增；新增请求带 `id` 被拒，修改请求不带 `id` 被拒；
  - 前端类型检查和相关测试。
- **第 9 阶段**：
  - 全量连库测试；
  - 接口巡检：没有拆分的接口结果和改造前一致（改造前 556 个接口中 527 个调通、27 个符合登记的失败预期、2 个按规则不调用）；拆开的接口全部调通或符合登记的失败预期；没有 HTTP 5xx；
  - 前端测试、类型检查和构建；
  - 生成器全控件矩阵；
  - 启动服务，确认整体绑定没有触发 GoFrame 的启动错误；
  - 浏览器抽查：至少一个手写模块和一个生成模块的新增、编辑保存。

## 12. 风险与弱点

- **规模大**：约 480 个接口方法搬家，拆成约 95 个子模块，容易漏改或改错分组。兜底有四道：契约对照（路径、参数逐项比）、编译期检查（`NewV1()` 返回 Go 接口类型）、GoFrame 启动时的绑定检查、接口巡检。
- **内置生成依赖 GoFrame 版本**（D8）：升级 gf 后自动命名或规则转换可能变化，`TestGeneratedFilesAreCurrent` 会发现契约变动，届时核对后重新生成。
- **工具格式依赖版本**：生成器要逐字复刻 `gf gen ctrl` 的输出。升级 gf 后格式可能变，CI 的 `git diff` 会发现，届时要同步改模板。
- **删除接口要手删方法**：实测两种模式的 `-c` 都不清理，编译会报错提示位置。
- **OpenAPI 文档里的名字会变**：[openapi.go](../../../apps/server/internal/router/openapi.go) 把契约内嵌进服务、对外提供。按 D2、D5，文档里的类型名和 `operationId` 会变，接口本身的路径、参数、响应都不变。用户 2026-12-20 确认项目未上线、没有外部使用者，可以接受。
- **并行冲突**：改动覆盖全部后台接口目录，开工前工作区要干净，期间其他会话不要改 `api`、`controller`、`router` 和生成器模板。
- **D6 改的是权限检查**：拆开后权限按路径判断，不再按 `id` 猜，规则更简单；但 17 条规则一次改完，漏拆或权限码写反会越权。第 6 阶段要求每个拆开的接口都有权限测试。
- **D6 改前端**：约 129 个前端文件（29 个接口文件、约 56 个页面和组件、约 44 个测试）。表单把新增调成修改、或者反过来，类型检查发现不了，靠表单测试和浏览器抽查。
- **D9 改动面最大**：2,329 处调用、430 个文件，靠编译器逐处提示，机械但量大；带状态的 7 个如果误用 `New()` 会出现两份状态，靠「只有一个实例」的测试和结构检查兜底。
- **子模块划分和 D6 分类由 codex 按规则自行决定**：不再中途给用户审，验收时由 Claude 对照映射表核对，划分不合理的返工。

## 验收（Claude）

codex 全部阶段完成后，由 Claude 验收：

1. 逐条核对第 2 节完成标准。
2. 重新运行：`gf gen ctrl` 不产生改动；`go build`、`go vet`、staticcheck；后端单测；契约对照脚本；一次性库上的全量连库测试和接口巡检；前端类型检查、lint、测试和构建。
3. 抽查：映射表的子模块划分和 D6 分类是否符合第 5 节、D6 的规则；D6 的权限测试；D9 带状态 service 的「只有一个实例」测试。
4. 浏览器抽查一个手写模块和一个生成模块的新增、编辑保存。
5. 读执行记录，逐条判断处理是否合理。

不合格的列成返工清单交给 codex，修完再验。

**2026-12-20 验收结果：通过，无返工。** 改动全部在工作区，codex 没有按阶段提交（见下文），提交由用户决定。

- 第 2 节七条逐条核对：
  - 第 1 条：在 `apps/server` 运行 `gf gen ctrl`（v2.10.7），`api`、`internal/controller` 逐文件比对没有差异。CI 后端任务已加 `gf gen ctrl`、`git diff --exit-code` 和未跟踪文件检查。
  - 第 2 条：契约对照脚本显示基线 556 个操作、当前 600 个，未登记差异 0，多余 0。
  - 第 3 条：原来按 `id` 选权限码的 17 条规则逐条拆成新增、修改两条，新增只认新增权限码，修改只认修改权限码。其余保存接口拆开后两条路径用同一个权限码。
  - 第 6 条：新增请求在 `g.Meta` 标 `rejectId`，由参数中间件拒绝顶层 `id` 及其别名；修改请求 `id` 必填。`isUpdatePermissionRequest`、`requestCarriesRecordID`、`createCode`、`updateCode` 已全部删除。44 对路由有权限测试（静态规则和连库各一份），另有按正式绑定检查主键的路由测试。
  - 第 7 条：`internal/service` 下不再有「不导出类型 + 取用函数」的写法。9 个共享实例（方案的 7 个，加任务中心和 Agent 管理）都有并发取用得到同一实例的测试。
  - 第 4 条：在临时 worktree 里用开发工具真实生成了一个模块（建表 `acc_widget`）。生成后运行 `gf gen ctrl` 没有改动，路由文件按第 7 节写入。
  - 第 5 条：`controller/admin` 根包、`RegisterGeneratedRoute`、`GeneratedRoutes` 已删除，结构检查只认新目录。
- 重跑结果：
  - 后端：`go build`、`go vet`、staticcheck 2026.2.2、`go test ./...` 通过；字段目录 `--check` 通过。
  - 连库：`scripts/vogo/ci/test-postgres.sh` 在一次性库上整轮通过，包括初始化、全部包和接口巡检，用时 21 分钟。
  - 前端：类型检查、构建通过；140 个改动文件的 oxlint、ESLint、oxfmt、Stylelint 通过；在仓库根目录跑全量单测，404 个文件、2,419 个用例通过。
- 抽查：
  - 保存操作分类：第 2 类里有两项带插入分支，即通知渠道（按渠道类型保存一份）和流程委托（按当前用户保存一份）。两项都属于「保存一份配置」，分类合理。
  - 写法：手写岗位模块和生成模块的控制器、service 与第 6 节、D9 一致。
- 浏览器：用独立的 18888 服务、一次性库和构建后的前端，真实登录、走真实菜单。
  - 服务启动时没有路由绑定错误。
  - 「组织架构 → 岗位管理」：新增走 `/post/create`，编辑走 `/post/update`。
  - 临时 worktree 里生成的「仪表盘 → 验收物件」：新增走 `/acc/widget/create`，修改走 `/acc/widget/update`。
  - 两处列表都只有一条记录，名称已更新。
- 执行记录逐条判断：
  - 子包共 127 + 8 个，多于方案估计的约 95 个：这是按绑定前缀和中间件拆出来的，合理。
  - 保存操作 55 项，比方案多出流程中心两个以 `Save` 开头的操作：按实际写入流程判断，合理。
  - 操作名 `Test` 改为 `TestConnection`，路径不变：避免 gf 把文件生成成 `_test.go`，合理。
  - 备份的磁盘阈值：codex 只在自己的测试进程里临时调到 8%。本次验收时磁盘可用约 32%，按默认 10% 阈值整轮通过，这一条已复核。
  - 没有按阶段提交：和「执行约定」的「每个阶段单独提交」不一致，codex 按仓库会话规则把改动留在工作区。这不影响代码，提交由用户决定。
- 两处小问题，不影响验收，没有返工：
  - [permission.go](../../../apps/server/internal/middleware/permission.go) 里拆开的规则前后多了空行，打断了 gofmt 的对齐分组，只影响排版。
  - 生成路由文件的导入别名带下划线（如 `acc_widget`），gofmt 和 staticcheck 都不报。

## 执行记录

### 范围与取舍

- 以 `d854cf4ef` 为基线。[迁移映射](2026-12-20-gf-gen-ctrl-mapping.md)逐项记录原有 556 个操作。按资源、绑定前缀和中间件分成 127 个后台子包与 8 个开放接口包。配置客户端、会员、任务触发等开放协议仍用原路径。跨资源类型留在上级模块，控制器方法在各自包中使用服务字段。
- 统计请求名尾部的 `Edit`、`Save` 得到 53 项。核对实际写入流程又找到流程定义和委托两个以 `Save` 开头的请求。55 项中 44 项拆为新增和修改，11 项只改为修改，未发现只新增的合并接口。共 593 条路径、600 个操作，`operationId` 均唯一。17 组权限码分别授权，其余 27 组沿用各自的共用写权限。
- 租户重新开通需要已清除租户的原 ID，使用修改接口。新增租户仍由服务端分配 ID。Agent 配置已有同一运行环境记录时拒绝新增，证书更新找不到记录时报错。会员等级和租户套餐修改检查实际命中行数。新增请求拒绝额外的顶层主键及别名，嵌套字段保留业务含义。
- GoFrame CLI 会把操作名 `Test` 对应的文件生成为 Go 测试文件，正式编译不会包含该方法。身份源、日志外发和存储配置使用 `TestConnection`，保留原 HTTP 路径。代码生成器校验去掉模块前缀后的包名，拒绝数字开头、关键字、`main` 和 `_test` 结尾的资源名。测试临时表也使用有效的资源包名。
- 除 43 组原服务外，还纳入了 5 组以其他方式暴露的服务。定时任务、监控遥测、监控、租户备份、租户、附件、用户以及任务中心和 Agent 管理共 9 个共享入口接受并发实例检查。监控包的遥测入口为 `DefaultTelemetry()`。共用代码通过包内辅助函数复用，新增和修改各有独立的服务入口。
- [内置 OpenAPI 对照](2026-12-20-gf-gen-ctrl-openapi-diff.md)记录了差异和补齐方式。接口定义、控制器和生成模块使用同一套正式绑定，权限信息来自注册表。生成路由复用字段权限工具的资源清单，按模块和资源排序。CLI 维护的 Go 接口文件保留官方文件头，覆盖时还要求同一资源的定义文件有生成标记。

### 验证与复核

- 迁移前后分别对照基线，按方法和路径展开引用。当前可在 `apps/server` 运行 `python3 hack/tools/compare-contract/compare.py`。新增移除主键、修改要求主键，其他字段及原有权限按映射核对。字段目录保留原有 66 个资源、1,810 个字段，登记 325 条路由，另列出 196 条专用路由排除项。
- 使用 GoFrame CLI v2.10.7 在 `apps/server` 运行 `make ctrl`，比较前后 API 和控制器目录 1,869 个文件的路径和内容，未发现差异。生成器另用全控件样例在临时目录运行 CLI。正式路由启动由契约测试及接口巡检验证。
- 浏览器在临时 Vite 入口挂载手写岗位和生成角色的真实表单与请求函数，连接一次性库上的 GoFrame 控制器。页面壳、语言和字典选项使用测试替身，身份由测试租户夹具提供。两次新增均未送出 ID，修改均携带原 ID，重新查询确认两条记录的名称已更新。完整认证和权限链另由接口巡检、权限测试覆盖。
- 早期按包并发连库时租户清理有一次未完成，串行回归 `internal/service/system/maintenance` 已通过。测试中的旧服务调用、把零主键当新增的夹具、字段权限用例选错写路径、平台租户创建后用其他租户注销等问题均按新契约调整。巡检对成对写接口的成功修改请求另发不存在的主键，曾发现会员等级在零命中时错误返回成功。
- 方案中的提交与外部验收按仓库会话规则处理。开发改动保留在工作区，未提交、推送或调用外部验收工具。阶段性检查按改动范围执行，完整连库回归在整合后执行，失败包串行复测。未改动开发库、常驻服务或数据库初始化结构。

### 实测结果

| 范围 | 结果与复核方法 |
| --- | --- |
| 后端 | `go build ./...`、`go vet ./...`、staticcheck 2026.2.2、`go test ./...` 通过。控制器结构、并发实例、路由主键与契约测试已覆盖。 |
| 契约与字段 | `go run ./hack/tools/gen-api-contract` 生成正式文件。基线对照无多余操作、无未登记差异，`field_catalog.py --check` 通过。 |
| 前端 | 主应用类型检查、构建、改动文件的格式与静态检查通过。前两轮有可视化建表用例超时、退款弹窗动画等待失败。分别单独复测通过，随后在仓库根目录运行 `pnpm exec vitest run --dom --maxWorkers=3 --testTimeout=60000`，404 个文件、2,419 条测试在同一轮通过。 |
| 权限和数据保护 | 用仅授予对应按钮的测试账户核对 44 对路由。字段权限、菜单权限变化的二次验证、已使用存储配置的位置保护和密钥保留均已连库复测。 |
| 代码生成 | `TestGeneratedControlMatrixPostgres` 和 `TestGeneratedControlsMatchGoFrame` 通过。另用生成模块的生命周期测试核对正式路由、权限、写入、列表及回收站。生成器整包连库复测通过。 |
| 接口巡检 | 600 个操作，571 个调通，27 个符合已登记的失败预期，2 个按规则不调用，无 HTTP 5xx。原有预期清单未变。44 条新增和 44 条修改均以各自的请求独立成功，修改还验证了不存在的主键。 |

连库使用独立 PostgreSQL 和 Redis。执行 `scripts/vogo/ci/test-postgres.sh` 期间仍在调整代码，部分包因接口签名变动编译失败，另有测试夹具仍按旧方式传参。首轮 12 个失败包全部按包复测通过，另行运行接口巡检。对照 `go test ./...` 的包清单，163 个有测试的包均有通过记录。临时容器和一次性库已移除。

本机磁盘可用比例降至约 9.4% 时，备份按默认 10% 保护阈值中止，连带影响导出、恢复等 7 条接口。仅在租户、备份和巡检复测进程中用工作区外的 Go 测试覆盖文件将 `resourceguard.DiskMinFreeRatio` 设为 8%，保留 5 GiB 绝对下限。生产代码及持久配置未变。独立验收建议在磁盘可用比例高于 10% 的环境按默认值复核。

巡检曾有 4 条写接口只有准备数据时的调用成功。为流程定义、配置中心应用和商务合同提供可用的新增参数，修改会员时排除密码。对成对的新增、修改接口单独断言本次调用成功，以免准备数据的结果掩盖失败。

未运行整条远程 CI，包括单独的 SQL 大数据量性能、竞态检测和容量检查。本次执行范围为本方案第 11 节和相关本地检查。

## 待办

执行中发现的范围外问题记到这里，写明位置和复现方法，不在当前阶段顺手修。

- [x] 2026-12-20 已完成。[宽表滚动与表头冻结](../features/system/list-filters.md#列表布局)及[在线用户信息](../features/system/list-filters.md#在线用户)。
  - 菜单展开后，原来要滚到最后一行才能拖动横向滚动条。排查主应用 108 处业务表格，发现公共主表布局排除了无分页列表。[公共表格](../../../apps/web-antd-vogo/src/components/resizable-table/resizable-table.vue)现允许无分页主表显式启用表体滚动。菜单管理、会员菜单、日志外发、存储配置、Server 节点管理、在线用户已接入，窄屏或空间不足时保留整页滚动。菜单排序提示移到工具栏。
  - [横向滑块](../../../apps/web-antd-vogo/src/components/resizable-table/table-scrollbar.vue)只在列宽溢出时显示，跟随所在表格，在分页之前或该表可视区底部操作。多表格、分栏、抽屉和展开行沿用各自的高度。保留列宽拖动、固定列和原生横滑。
  - [在线用户](../../../apps/web-antd-vogo/src/views/security/online/index.vue)按当前列表分别统计账号和会话，增加姓名、IP 归属地、浏览器、操作系统、已登录时长。[会话服务](../../../apps/server/internal/service/system/session/online.go)过滤后再解析登录环境，不向列表下发原始 User-Agent 和会话标识。保持租户、部门、用户字段权限及按账号强退规则。共用的登录环境识别修正了 Android 和 iOS 的识别顺序。已同步 OpenAPI、16 种语言、列表说明和前端规范。
  - Go 全量单测、构建、vet、staticcheck 和字段目录检查通过。一次性 PostgreSQL、Redis 验证会话和登录日志，接口巡检 600 个操作中 571 个成功、27 个符合预期失败、2 个按规则不调用，无 HTTP 5xx。
  - 前端 404 个测试文件、2,426 个用例全部通过，类型检查、生产构建、格式和静态检查通过。覆盖左右书写方向的滑块联动、隐藏姓名、同秒同 IP 的多设备勾选及批量强退去重。
  - Playwright 使用生产构建和模拟数据验证了上述六个主列表、岗位分页、已删除数据底部抽屉及请求分析多表格。1366×768 下，40 行菜单滚到中段后可直接横移，表头和左右固定列保持原位。拖宽列、折叠树、按钮、键盘和原生横滑均可用。390 像素宽屏幕和 560 像素高窗口改为整页滚动，滑块仍在可视区域。未逐一进行所有页面的浏览器实测。

- [x] 2026-12-20 已完成。[已删除数据打开方式](2026-09-06-deleted-data-lifecycle.md#平台统一的打开方式)由平台统一配置。
  - 原先进入已删除数据后，返回按钮从右上方移到标题左侧，退出时原列表重新查询、排序和页码丢失。现支持原位切换、右侧抽屉（默认）、底部抽屉。查看和返回保留筛选草稿、排序、分页、滚动位置，恢复成功才刷新原列表。已同步[公共列表组件](../../../apps/web-antd-vogo/src/components/business-data-view.vue)、[生成器模板](../../../apps/server/internal/service/devtool/tpl/frontend/index.vue.tpl)、OpenAPI、16 种语言和开发规范。
  - [系统配置](../../../apps/server/internal/service/system/config/settings.go)在「基础配置」提供该项。平台管理员和超级管理员按现有配置权限维护。后端校验生效的内置角色，租户管理员和普通平台账号均不能修改或重置。原有查询、恢复、永久删除权限不变。
  - Go 全量单测、构建、vet、staticcheck、字段目录校验通过。一次性 PostgreSQL 和 Redis 环境验证了角色、配置、回收站、代码生成及中间件，接口巡检 600 个操作中 571 个成功、27 个符合登记的失败预期、2 个按规则不调用，无 HTTP 5xx。
  - 前端 404 个测试文件、2,421 个用例全部通过，类型检查、生产构建、格式和静态检查通过。Playwright 使用生产构建与模拟接口检查了系统配置选项、岗位管理三种打开方式、退出后列表状态、确认框优先响应 Esc 和窄屏右侧抽屉。未对所有业务页逐一进行浏览器联调。

- [x] 2026-12-20 已完成。[tenancy](../../../apps/server/internal/library/tenancy/tenant_scope.go) 改用包级函数。
  - Claude 验收时发现租户事务仍通过空结构体和取用函数调用。该包位于 `internal/library`，未计入 D9 的 43 个服务。验收后单独确认按无状态公共库处理。
  - 移除空结构体和取用函数，将 8 个公开方法及 1 个内部辅助方法改为包级函数。更新 237 个 Go 文件中的 579 处外部调用、包内引用、SQL 调用栈测试、[代码生成模板](../../../apps/server/internal/service/devtool/tpl/go/service.tpl)和[后端开发规范](../development/backend.md)。租户校验、维护限制、事务传播和 RLS 设置保持不变。
  - `go build ./...`、`go vet ./...`、staticcheck、`go test -p=4 ./...` 和 `scripts/vogo/ci/test-postgres.sh` 均通过。全量连库回归使用一次性库和默认磁盘保护阈值，覆盖 163 个测试包。巡检 600 个操作，571 个成功，27 个符合登记的失败预期，2 个按规则不调用，无 HTTP 5xx。
  - Claude 复核通过，无返工（2026-12-20）：
    - 差异除 `tenancy` 包内去掉接收者外，全部是 `tenancy.Service().X` 换成 `tenancy.X`。
    - 代码、模板和文档里没有遗留的 `tenancy.Service()`、`sTenantScope`。生产代码没有按这些函数名识别调用栈的地方，SQL 调用栈测试已改成新名字。
    - 重跑 `go build`、`go vet`、staticcheck 和 `go test ./...`，全部通过。
    - 一次性库上重跑了 `tenancy`、`middleware`、`sqlrecord`、`bizfixture`、`devtool`（含生成器全控件矩阵）和 `diagnostics` 的连库测试，全部通过。全量连库回归以 codex 的记录为准，没有重跑：这次是改名，漏改的调用都会编译失败。
