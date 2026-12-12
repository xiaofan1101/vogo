# Server 目录结构设计（2026-12-08 定稿）

本文对照 GoFrame 官方模板、HotGo 和几个知名 Go 项目，评估 `apps/server` 当前的目录结构，给出目标结构和分阶段的迁移步骤。
文中的方案、名字和分阶段是本文拟的，用户 2026-12-08 确认按建议执行，决定见第八节。

> 当天后来又按 GoFrame 社区案例修订了一次：`boot` 并回 `cmd`，`base`、`env`、`infra`、`security` 合并为平铺的 `internal/library`。第二至八节是修订前的记录，现行结构以第九节为准。

## 一、参照对象

| 项目 | 和本项目的关系 | 它怎么组织 |
| --- | --- | --- |
| GoFrame 官方模板（`gf init`，仓库技能 `框架设计/工程开发设计/工程目录设计.md`） | 本项目用的框架，`gf gen dao`、`gf pack` 按它的目录工作（不用 `gf gen ctrl`：控制器按模块分包，和它生成的结构不符） | 根目录 `api`、`hack`、`internal`、`manifest`、`resource`、`utility`、`main.go`；`internal` 下 `cmd`、`consts`、`controller`、`dao`、`model/{do,entity}`、`service/<模块>`、`packed`。路由在 `cmd` 里注册 |
| HotGo（`bufanyun/hotgo/server`） | 同样基于 GoFrame 的后台系统 | 在官方模板上加了：`internal/router`（`admin.go`、`api.go`、`home.go`、`websocket.go`，路由从 `cmd` 拆出）、`internal/global`（启动初始化）、`internal/crons`、`internal/queues`、`internal/library`（缓存、验证码、令牌、存储、支付等项目公共能力，20 个包）、`internal/model/input/<区域>in`（按区域拆输入模型）；`utility` 只放通用工具 |
| Go 官方《Organizing a Go module》 | 通用约定 | 服务端项目的业务代码放 `internal`，命令放 `cmd`；包名短而有意义，避免 `util`、`common` 这类空泛名字 |
| Kratos 模板、Gitea、Grafana | 规模更大的 Go 服务端项目 | 共同点：路由注册单独成层（Gitea `routers/`、Grafana `pkg/api`），启动编排单独成层（Kratos `internal/server`），通用基础能力集中放（Gitea `modules/`、Grafana `pkg/infra`），业务按领域分包（Gitea `services/<领域>`、Grafana `pkg/services/<领域>`） |

不照搬的部分：

- **GoFrame 旧版的 `logic` + `service` 接口两层**（HotGo 在用）：项目规则已经禁止 `internal/logic`，`service/<模块>` 直接实现，和 GoFrame 当前文档一致。
- **Kratos 的 `biz`/`data`/`server` 分层**：和 GoFrame 的生成工具不兼容。
- **`pkg/` 目录**：`internal` 已经限制了可见性，再套一层 `pkg` 没有意义。

## 二、现状（2026-12-08，提交 `43a9b620a`）

```text
apps/server/
├── main.go
├── main                 ← 本机编译出的 73 MB 二进制（已忽略，不进 git）
├── api/{admin,api}/     接口定义，96 个文件
├── hack/                开发工具：cli（自研代码生成）、contract、permission-regression、两个 go 程序、python 脚本，另有 10 个本机空目录
├── internal/
│   ├── cmd/             8 个文件；cmd.go 932 行，其中 Main 命令一个函数约 800 行：启动检查 + 全部路由注册 + 启动 14 个后台任务
│   ├── controller/{admin,api}/<模块>/
│   ├── service/<模块>/  21 个模块
│   ├── dao/             生成
│   ├── model/           35 个文件、465 个类型平铺在一个包里，另有 agentmanager、flowcenter、jobcenter 三个子包，do、entity 生成
│   ├── middleware/      23 个文件
│   ├── consts/ packed/
│   ├── base/            11 个项目公共约定包（今天刚整理）
│   ├── env/ infra/ security/
│   └── integration/ testutil/
├── manifest/            config（1 个跟踪文件 + 3 个本机文件）、sql、i18n（只有 .gitkeep）、protobuf（只有占位）、2 个本机空目录
├── resource/            public（打包的前端）、template（只有 .gitkeep）、2 个本机空目录
└── utility/<名称>/      8 个通用工具包
```

## 三、问题

| # | 问题 | 依据 |
| --- | --- | --- |
| 1 | **`cmd` 职责过多**：一个 800 行的函数同时做启动检查、注册约 590 处路由和中间件、启动 14 个后台任务；还混着启动安全检查、节点号租约、前端静态文件服务 | HotGo 把路由拆到 `router`、启动初始化拆到 `global`；Gitea、Grafana、Kratos 也都把路由和启动编排分开 |
| 2 | **翻译文案放在代码包里**：124 个 JSON 在 `internal/library/i18n/locales`，`manifest/i18n` 却是空的（实施时发现不能移，见 4.2） | GoFrame 约定 `manifest` 放交付用的数据（配置、SQL、i18n），HotGo 也把 i18n 放在 `manifest/i18n` |
| 3 | **本机遗留**：14 个空目录（`hack` 下 10 个一次性迁移和临时工具目录，`manifest`、`resource` 下 4 个迁移和上传目录）、根目录的二进制、`manifest/config` 里的本机证书和注册表文件、两个没用到的模板占位 | 这些不在 git 里，但在 IDE 里显示，让人误以为还有迁移工具 |
| 4 | **`hack` 根目录混放**：两个 `//go:build ignore` 的 go 程序和 python 脚本、json 和子目录工具放在一起 | 小问题；每个工具一个子目录更好找 |
| 5 | **`model` 平铺 465 个类型**：靠文件名前缀区分模块，只有 3 个模块有子包 | GoFrame 模板本身就是平铺；HotGo 按区域拆成约 7 个包（不是每个模块一个）。属于可选优化，见第五节 |

已经合理、不建议动的：`api`、`controller`、`service` 按模块一一对应；`dao`、`do`、`entity` 由工具生成；`base`、`env`、`infra`、`security` 四组公共能力（和 HotGo 的 `library` 作用相同，分得更细）；`utility` 只放通用工具；`integration`、`testutil` 测试支持（后来合并为 `internal/test`）；`consts`、`packed`、`middleware`。

## 四、目标结构

```text
apps/server/
├── main.go                 只做 cmd.Main.Run
├── api/
│   ├── admin/<模块>/        后台接口 Req/Res
│   └── api/<模块>/v1/       前台与开放接口 Req/Res
├── internal/
│   ├── cmd/                只放命令定义：main（调用 boot）、version
│   ├── boot/        【新】  启动编排：启动检查、节点号租约、按顺序启动后台任务、优雅退出
│   ├── router/      【新】  routes.go（全局中间件和全部接口路由）、server.go、frontend.go、site_files.go、openapi.go
│   ├── controller/{admin,api}/<模块>/
│   ├── service/<模块>/
│   ├── middleware/
│   ├── dao/                生成
│   ├── model/              Input/Output；do、entity 生成（是否按模块拆见第五节）
│   ├── consts/  packed/
│   ├── base/  env/  infra/  security/   项目公共能力（不变）
│   ├── test/                       测试支持：辅助包和集成测试（2026-12-08 由 testutil、integration 合并而来）
├── manifest/
│   ├── config/             只放仓库里的开发配置
│   └── sql/                初始化 SQL
├── resource/public/        打包进二进制的前端
├── utility/<名称>/          通用工具（不变）
└── hack/
    ├── cli/                自研代码生成命令
    ├── contract/  permission-regression/
    └── tools/       【整理】gen-api-contract/、gen-permission-matrix/、field-catalog/ 各一个子目录
```

`internal` 根目录从 14 个变成 16 个（加 `boot`、`router`），每个目录只有一种职责。

### 4.1 `cmd` 拆成 `cmd`、`boot`、`router`

| 现在在 `cmd` | 去向 | 说明 |
| --- | --- | --- |
| `Main` 命令定义、`version.go` | 留在 `cmd` | `Main` 只剩一行：`return boot.Run(ctx)` |
| 启动检查 `database_security.go`、`startup_services.go`、`startup_config.go` | `boot/` 原文件名 | 启动前的生产检查 |
| 节点号租约 `snowflake_lease.go` | `boot/snowflake_lease.go` | 启动时领取、运行中续期 |
| 启动顺序（检查 → 指标 → 节点号 → 中间件配置 → 建服务 → 数据目录与主密钥 → 注册路由 → 14 个后台任务 → 监听） | `boot/boot.go` 的 `Run` | 一处列出启动顺序和失败处理 |
| 全局中间件、接口文档、`/api/v1` 下全部路由（含后台） | `router/routes.go` 的 `Bind` | 原样搬成一个函数：路由树的嵌套和挂载顺序一眼能核对，生成接口契约的工具按它解析；以后要拆成按模块的文件，再单独做 |
| 建 HTTP 服务、安全头钩子、前端页面和静态文件 | `router/server.go`、`router/frontend.go` |  |
| 站点文件 `site_files.go`、接口文档页 `openapi.go` 与 `admin-openapi.json` | `router/` | `openapi.go` 是路由，不是命令 |
| 25 个测试文件 | 跟着被测代码走：10 个到 `router`、7 个到 `boot`，其余 8 个与启动无关，留在 `cmd` | 读源码的契约测试改读 `routes.go`、`boot.go` |

依赖方向：`cmd → boot → router → controller → service`；`boot` 不被业务代码引用。结构测试加一条：`service`、`controller` 不能引用 `cmd`、`boot`、`router`。

### 4.2 翻译文案留在 `internal/library/i18n/locales`（原计划移到 `manifest/i18n`，已取消）

实施时做实验发现：GoFrame 的参数校验器会把每条自定义报错交给框架自带的 i18n 翻译，而框架自带的 i18n 会自动加载
`manifest/i18n`、`manifest/config/i18n`、`i18n` 三个目录。翻译文件放进 `manifest/i18n` 后，校验报错的编码
`common.batch_limit` 直接变成了固定的中文「单次批量操作最多支持 100 项」，不再按请求语言翻译，后端「编码加按语言翻译」
的设计会被破坏。用户 2026-12-08 选择不移动：

- 翻译表留在 `internal/library/i18n/locales/<语言>/`，由同一个包用 `go:embed` 读取；
- 删掉空的 `manifest/i18n/.gitkeep`；
- 后端规则写明不要建这三个目录，`internal/test/repocheck` 的测试检查它们不存在。

### 4.3 清理本机遗留（不进 git）

- 删除 14 个空目录（都没有文件）：`hack/{flow,identity,member-auth,notification,open-api,role-permission}-migrate`、`hack/notification-qa-cleanup-20260908`、`hack/codegen_tempdb`、`hack/sqlsnapshot`、`hack/sqlverify`、`manifest/{migrations,tenant_migrations}`、`resource/{migrations,upload}` 中的空目录。
- 根目录的 `main` 二进制删除；以后本地编译输出到已忽略的 `.dev/` 或 `dist/`（`vogo.sh` 已经这样做）。
- `manifest/config` 里的 `agent_ca.crt`、`agent_ca.key`、`agent_registry.json`：代码不再读取它们，是早期本机生成的文件。删除前要用户确认（含私钥）。
- 删除没用到的占位：`manifest/protobuf/.keep-if-necessary`（项目没有 gRPC）、`resource/template/.gitkeep`（没有模板渲染）。

### 4.4 `hack` 每个工具一个子目录

`gen_api_contract.go`、`gen_permission_matrix.go` 各自放进 `hack/tools/<名称>/main.go`，`field_catalog.py` 和 `field-policy-labels.json` 放进 `hack/tools/field-catalog/`；`hack.mk`、`config.yaml`（`gf` 的配置）留在 `hack` 根目录，`gf` 按这个位置找配置。

## 五、`model` 要不要按模块拆（已定：方案 A）

| 方案 | 做法 | 好处 | 代价 |
| --- | --- | --- | --- |
| A：保持平铺（建议） | 不动 | 与 GoFrame 模板一致；跨模块共用的类型不用决定归属 | 465 个类型在一个包里，靠文件名前缀找 |
| B：按模块拆 | `model/<模块>/`，和 `service` 模块一一对应；包名要和 service 包区分（例如 HotGo 的 `sysin` 写法，`systemin`） | 和 api/controller/service 对齐，打开一个模块就能看到它的全部输入输出 | 447 个文件要改引用和调用前缀；被多个模块共用的类型要逐个定归属，容易引出新的跨模块依赖 |

## 六、迁移步骤（每步单独可编译、可测试、可提交）

| 步骤 | 内容 | 改动量（估） | 验证 |
| --- | --- | --- | --- |
| 0 | 清理本机遗留（4.3） | 不进 git | 无 |
| 1 | 拆 `cmd` 为 `cmd`、`boot`、`router`（4.1） | 约 12 个文件、930 行搬移，路由代码原样搬 | 全量测试；结构测试新增依赖方向检查；本地启动一次核对路由数量不变（`gf` 启动日志里的路由表） |
| 2 | 已取消，改为删掉 `manifest/i18n` 占位并加检查（4.2） | 2 个文件 | `i18n` 包测试 |
| 3 | `hack` 工具分目录（4.4） | 5 个文件 | 运行一次各工具的 `--check` 或干跑 |
| 4 | （仅当选方案 B）`model` 按模块拆 | 约 450 个文件 | 全量测试 |

每步完成后同步后端规则、`docs/vogo/development/backend-service-boundaries.md` 和全仓文档里的路径（按「改代码同步改文档」的约定）。

## 七、风险和自知的弱点

- 第 1 步搬的是启动和路由这条主链路。路由注册的顺序、中间件挂载顺序必须原样保留，否则权限、限流、租户上下文可能挂错位置。只能原样搬，不在搬的同时改逻辑；启动后要核对路由表。
- `router` 拆出后，`cmd` 里依赖启动顺序的隐含前提（例如先初始化节点号，再注册会生成 ID 的路由）要在 `boot` 里写明，不然以后容易被打乱。
- 本文没有调研 Gitea、Grafana 的全部细节，只引用了它们路由、基础能力、领域分包的共同做法。

## 八、用户的决定（2026-12-08）

1. 第 0～3 步照做，每步单独编译、测试、提交；第 2 步实施时发现会破坏报错翻译，用户改选不移动（4.2）。
2. `model` 选方案 A，保持平铺。
3. 新目录名用 `boot`、`router`。
4. `manifest/config` 里的 `agent_ca.crt`、`agent_ca.key`、`agent_registry.json` 删除；`.gitignore` 里对应的三条一并删除。

## 九、修订：参照 GoFrame 社区案例（2026-12-08）

用户指出 `env`、`infra`、`boot`、`security` 在其他项目里没见过，要求把 [GoFrame 社区案例](https://goframe.org/showcase) 列出的项目全部查一遍。

### 9.1 调研范围

案例页共 60 个仓库（GitHub 56 个、Gitee 4 个；PasteLayer 没有给仓库地址），逐个拉取完整文件树。其中 23 个是 GoFrame 标准布局的应用，其余是库、IDE 插件或自有布局的工具（crawlergo、skywalking-go、magma、KubeCube 等），不作参考。

### 9.2 23 个应用在 GoFrame 自带目录之外加的目录

| 目录 | 个数 | 使用的项目（GitHub 星数，2026-12-08） | 放什么 |
| --- | --- | --- | --- |
| `internal/router` | 6 | hotgo（2077）、gfast（1968）、EasyGoAdmin、devinggo、gf_cms、goframe-vue-element-admin | 路由注册 |
| `internal/library` | 4，另有 gfast 放在根目录 | hotgo（22 个包）、xygo-admin（14 个）、gmanager、goframe-vue-element-admin | token、captcha、storager、sms/ems、location、contexts、hgorm、security、fieldperm 等，平铺 |
| `internal/global` | 4 | hotgo、xygo-admin、letga、web-firewall | 全局初始化、运行模式 |
| `boot` / `bootstrap` | 3 / 1 | golershop（340）、letga（28）在根目录，gfast 在 `internal/app/boot`；FssAdmin（2）用 `bootstrap` | `init()` 里初始化 casbin、token、nacos，或挂载模块 |
| `infrastructure` | 0 | 只有 AppKernia、hummingbird 这类 DDD 分层项目 | 数据库适配 |
| `env`、顶层 `security` | 0 | `security` 只在 xygo-admin 的 `library/security` 里出现 | — |

启动编排在官方模板、hotgo、xygo-admin 里都写在 `internal/cmd`。

### 9.3 决定和结果

用户选择（原话「按 B 改」）：

- `base`（11 个包）、`env`（4 个）、`infra`（6 个）、`security`（18 个）原名平铺移到 `internal/library/`，共 39 个包，没有重名；`library` 下的包不依赖 `service`，由结构测试检查。
- `boot` 的 5 个文件并回 `internal/cmd`，启动函数改为包内的 `run`；启动链从 `cmd → boot → router` 变为 `cmd → router`。
- `router`、`utility`、`test` 不动。

`internal` 根目录现为：`cmd`、`consts`、`controller`、`dao`、`library`、`middleware`、`model`、`packed`、`router`、`service`、`test`。

已知弱点：39 个包平铺后，从目录上看不出哪些属于安全能力、哪些是业务公共约定。

### 9.4 router 按区域和模块拆分（2026-12-08）

用户要求像 hotgo 那样拆 `routes.go`（742 行），需要改的生成器一起改，避免文件越来越大；拆完又要求后台模块文件放进子目录，公开接口同样处理，子目录名用 `admin`、`api`。结果：

| 位置 | 内容 |
| --- | --- |
| `router/routes.go` | `Bind`：全局中间件、接口文档，`/api/v1` 分组里调用 `api.Bind`、`admin.Bind` |
| `router/server.go`、`frontend.go`、`site_files.go`、`openapi.go` | 组装 HTTP 服务：建服务、前端页面回退、robots 与 sitemap、接口文档页（不是按业务模块的路由组，留在根目录） |
| `router/api/api.go` | `/api/v1` 下不需要后台登录的接口 |
| `router/admin/admin.go` | `/api/v1/admin`：未登录的认证接口、登录后的中间件链，按模块调用各模块的路由函数，以及代码生成器登记的模块 |
| `router/admin/<模块>.go` | 各模块的后台路由，与 `controller/admin/<模块>` 同名（13 个：system、monitor、platform、member 等）；平台控制面 `/admin/platform` 单独一个文件 |

子目录在 Go 里是独立的包；结构测试把 `router/api`、`router/admin` 加进启动链路，只能由 `router` 调用（`cmd → router → router/api、router/admin`）。只测后台路由的契约测试（后台中间件顺序、未登录路由的限流登记、退出登录的位置、平台专属路由）随代码挪进 `router/admin`。

`hack/contract` 原来只读 `routes.go`、按行的嵌套层级推算前缀；现在读整个 `internal/router`（含子包），把单独一行的 `Xxx(group)` 或 `pkg.Xxx(group)` 调用按包原地展开后再推算，定义了却没调用的路由函数直接报错。拆分前后用 GoFrame 实际注册的路由表（535 条，含处理函数和中间件）逐行比对一致，接口契约、OpenAPI、权限矩阵三个生成文件不变。顺带删掉了一个空的 `/system` 分组。

### 9.5 hack 清理（2026-12-09）

- 删除 `hack/permission-regression`：它直接读 `manifest/config` 里的数据库配置（默认是开发库）并打开连库测试，会往开发库写夹具数据；连库测试现在只用一次性库，按 `scripts/vogo/ci/test-postgres.sh` 的方式运行。
- `hack/hack.mk` 删除用不上的 `service`（项目不用 logic 层）、`enums`、`pb`、`pbentity`（项目没有 protobuf），只留 `up`、`build`、`ctrl`、`dao`。
- 自研代码生成器已从 `hack/cli` 挪到 `internal/service/devtool`（见提交 c54246832、f60527141）。
