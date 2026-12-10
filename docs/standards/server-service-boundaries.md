# Server 服务包边界

对应架构审查 F08。`internal/service/` 根目录只承载业务子目录，不再存在根 Go 包、旧入口转发或兼容别名。Controller、中间件、启动器和已有业务模块都直接引用具体能力。

## 业务归属

| 包 | 职责 |
| --- | --- |
| `service/system` | 根目录不放正式代码，只放跨子包的契约测试和集成测试；业务按下面的子包拆分（2026-12-08，见 [拆包方案](../superpowers/specs/2026-12-08-service-system-split-design.md)） |
| `service/system/csvio`、`credential` | CSV 导入导出；密码策略、哈希、历史、过期，临时密码，校验并发槽与限流，二次验证密钥与恢复码 |
| `service/system/access` | 当前操作人的权限读取：数据范围、字段权限、权限码、平台权限保护，账号与角色是否生效；其他业务服务只为权限读取依赖它 |
| `service/system/guard` | 账号与授权变更前的检查：授权上限、内置管理员与平台超管保护、目录托管账号保护、角色可分配性、账号配额 |
| `service/system/session` | 后台会话版本号、在线会话、踢下线 |
| `service/system/auditlog` | 登录日志（含失败计数、异地登录提醒）、操作日志 |
| `service/system/openapi`、`dict`、`menu`、`org`、`role`、`user`、`auth`、`identity` | 开放 API、字典、菜单、部门岗位员工、角色、用户、后台登录、企业身份源 |
| `service/system/attachment`、`storage`、`gallery`、`maintenance` | 附件与对象存储；存储配置与迁移；图库与锁屏；定时维护 |
| `service/system/config`、`exporttask`、`recycle` | 运行配置、异步导出、删除数据恢复与清除；各自管理状态流转 |
| `service/member` | 会员资料、等级分组、积分余额、会员认证与登录配置 |
| `service/content` | 内容与文档、分类、页面及内容块 |
| `service/commerce` | 套餐购买、支付、退款和供应商实现 |
| `service/tenant` | 租户管理、套餐授权和生命周期编排 |
| `service/tenant/runtime`、`backup`、`renewal` | 配额与公开租户查询、备份恢复、续期计算 |
| `service/notification`、`service/sms` | 通知任务与投递、短信模板与发送；通知不再调用短信私有结果校验；短信服务商的签名和调用在 `library/sms` |
| `service/notification/channel`、`inbox`、`receiver` | 多个调用域共享的通知通道、收件人写入和收件地址校验 |
| `service/monitor`、`cron` | 观测与告警、定时任务编排 |
| `service/dashboard`、`service/devtool` | 业务概览、开发工具与代码生成 |
| `service/agentmanager`、`configcenter`、`jobcenter`、`flowcenter` | 保持已有业务边界，调用新的明确模块入口 |

成员会话缓存及菜单路径校验是会员域的独立能力；内容类型常量（`consts.CmsArticleType`、`consts.CmsDocumentType`）和回收站资源目录（`library/recyclecatalog`）是多个模块共用的元数据，分别放在 `internal/consts` 和 `internal/library/`，数据引用检查（`relations`）依赖它们而不依赖业务 Service。拆分这些子包用于解除具体循环依赖，不增加 DAO 转发层。

## 通用能力

下面这些被 middleware、controller 和多个 service 共用的项目约定都在 `internal/library/` 下。

- `bizctx` 持有可信用户与租户上下文。原 Cron、会员文件里的上下文辅助函数已移除，各调用方直接使用此包。
- `tenancy` 持有租户事务、schema 白名单及受控建库。管理编排和备份恢复共同调用；已有 RLS、事务传播、回滚和 PostgreSQL 受控 DDL 语义保持一致。表白名单和 schema 校验规则保持私有，对外只提供查询函数及表名副本。
- `pgmodel.RequireOne`、`RequireSingleRow` 检查数据库错误和影响行数。原身份源、短信中的重复实现已移除；业务错误码、提示与底层错误传播保持一致。
- `relations` 持有关系元数据及完整性检查。备份值的还原函数只有备份恢复在用，放在 `service/tenant/backup`；Redis 分页扫描删除只有会员会话在用，放在 `service/member/sessioncache`。日期显示、手机号、ID 去重分别在 `utility/viewtime`、`utility/phone`、`utility/batchids`。
- 对接外部系统的包（云厂商按能力分包、包内一家一个文件：KMS、对象存储、短信服务商；以及日志外发、机器人通知、指标与链路追踪、性能剖析）、进程运行环境（版本、数据目录、环境变量配置）和安全能力（访问令牌与签名密钥在 `internal/library/token`）也都平铺在 `internal/library/`；不读配置、不连数据库的通用工具（雪花 ID、ID 去重、树、时间格式、手机号、链接地址、租户并发名额、表格文件、运行模式判断、登录密码校验）在与 `internal` 同级的 `utility/`。放置规则见 [后端开发规范](backend-development.md)。

业务私有函数仍留在所属模块。跨域真正需要的操作显式导出；不存在为维持根包调用方式而保留的包装函数。`internal/library/` 下的包都不反向依赖业务 Service，由结构测试检查。

## 调用方与生成器

HTTP 路由、Req/Res、JSON 字段、共享前端类型和权限码没有改变。此次无需新增菜单、i18n 或数据库结构，不涉及数据迁移。

代码生成器整个放在 `internal/service/devtool` 下：`generator` 整理模板数据并渲染，`parser` 经应用连接池读表结构，`tpl/go` 和 `tpl/frontend` 分别是后端代码与 `apps/web-antd-vogo` 前端页面的模板。

代码生成器的服务文件写入 `internal/service/<module>/generated_<table>.go`，使用模块包名与 `bizctx`；生成的 Controller 引用该模块。渲染测试检查路径、包名和导入，防止后续生成代码重新建立根 Service 包。

代码生成把模块名、表名拼进输出路径和源码，把表注释原样拼进 Go 源码（text/template 不转义），字段说明、表注释写进后端翻译表和前端语言包，菜单名写进菜单，所以保存配置和预览、执行前都要校验：模块名只允许 `^[a-z][a-z0-9]{0,31}$`、表名只允许 `^[a-z][a-z0-9_]{0,62}$`；字段说明、表注释、菜单名拒绝控制字符和 `` ` ' " \ < > { } $ ``，菜单图标只允许图标标识符字符；字段的 Go/TS 名称与类型、SQL 类型和长度在生成时按真实表结构（经应用连接池读取）重算，不采用客户端提交的值，配置里不在表中的字段拒绝；表缺标准列（`tenant_id`、`created_by`、`updated_by`、`deleted_by`、`created_at`、`updated_at`、`deleted_at`）时拒绝并列出缺的列。输出路径必须落在各自的生成目录内，两份共用登记表（`internal/library/listfilter/catalog.json`、`hack/tools/field-catalog/generated-resources.json`）只放开这两个文件本身；每个生成的源码文件开头带 `vogo:generated` 标记，强制覆盖只能覆盖带标记的文件，翻译表、语言包和登记表是合并写入，不带标记。生成的请求结构体按列宽声明字符串长度上限（不限长的列取 65535），批量删除最多 100 个 ID 并在服务层规范化。改状态同样按 `ids` 批量传、按编辑权限码（`:edit`）放行，不单独登记状态按钮；写操作放进租户事务，编辑和改状态检查影响行数，删除前锁住记录并检查引用。生成的列表项还带审计信息（创建人、修改人和时间），页面照[前端开发规范](frontend-development.md)的列表页写法生成：`BusinessDataView` 外框、批量操作、`TableStatusSwitch`、审计列，状态列和排序列排在审计列之前，编辑弹窗用 `v-model:open`。生成的列表项总带 `id`（编辑、删除、状态开关按它调接口），「列表显示」只决定表格显示哪些列；编辑请求、详情总带 `id`，主键不作为可编辑字段，配置里把 `id` 设为可编辑时忽略。生成的接口校验标签按项目约定写编码：页码、ID、状态、批量上限复用 `common` 的编码，字段的必填和长度提示用 `<模块>.generated.<表>.<字段>_required|_too_long`，执行生成时把中英文文案合并进 `internal/library/i18n/locales/<语言>/<模块>.json`：先删掉这张表以前生成的编码，其余编码和顺序不动，新编码按字典序插入。生成的页面（`index.vue`、`edit.vue`）界面文字都用 `$t`：按钮和提示复用前端已有的 `common.*`、`ui.*`，表名和字段名登记在前端语言包 `apps/web-antd-vogo/src/locales/langs/<语言>/<模块>.json` 的 `generated.<表>.title`、`generated.<表>.fields.<字段>`，执行生成时同样合并写入（整组替换这张表以前生成的文字，其余键和写法不动，新键按字典序插入）；说明里的 vue-i18n 特殊字符（`@`、`|` 等）写成字面插值 `{'@'}`。生成菜单只更新本配置登记过的页面菜单（`gen_codes.menu_id`）及其按钮：名称、路由或权限码已被其他菜单占用时拒绝，上级菜单不能是按钮或本菜单的下级。执行报错只带仓库内的相对路径。

生成的模块与手写模块一样接入回收站、字段权限和「更多筛选」（各项做法和执行生成后要运行的工具见[后端开发规范](backend-development.md)第 4 节「代码生成的模块」）。资源码是 `<模块>:<表名>`，表名去掉模块前缀、下划线换成连字符；权限码、回收站资源、字段权限资源和筛选目录的键都用它。生成的 service 在 `init` 里登记回收站资源（`recyclecatalog.RegisterGeneratedResource`，不能覆盖已有资源），控制器在 `init` 里登记路由、权限规则和回收站接口要认的权限码（`middleware.RegisterDeletedDataResource`，资源未登记时启动失败）；菜单在查看、新增、编辑、删除之外再登记回收站的查看、恢复、永久删除三个按钮。列表接口带 `filters`、`createdFrom`/`createdTo`，审计列不作为搜索栏的查询字段；搜索栏的查询方式按列的类型限定（文字、数字、布尔、时间、日期各自支持的方式见后端规范第 4 节，`BETWEEN` 生成起止两个参数，`IN`、`NOT IN` 生成最多 100 个值的切片），保存配置和生成时都校验，类型用不了的方式拒绝。执行生成时在「更多筛选」目录末尾追加这个资源（已有时不动，目录其余内容一个字节不改），在字段权限目录脚本读的生成模块清单里整项替换资源码、表名和资源名；控制器把路由前缀和权限规则路径写成字面量，接口契约（`hack/contract`）据此读出生成模块的接口，字段权限目录据清单把接口归到资源下。带生成标记的控制器（`controller/admin` 根目录）和全是生成文件的接口模块（`api/admin/<模块>`）是目录约定的例外，`repocheck` 的目录检查只对它们放行。生成的 service 在 `init` 里还把表登记进租户业务表白名单（`tenancy.RegisterGeneratedTable`）和软删除表（`relations.RegisterGeneratedSoftDeleteTable`），已登记的表不变；生成配置里「引用的表」指定的引用列也在 `init` 里登记进关系元数据（`relations.RegisterGeneratedReference`，不能改掉已有登记；有引用列的表还用 `relations.RegisterGeneratedTableName` 登记删除被拦时提示里的表名称），跨租户恢复、删除前的引用检查和孤儿巡检都认它，保存时锁住父记录检查它还在（`relations.LockReferenceParentsTx`）；引用候选列（`bigint`、名字以 `_id` 结尾或是 `pid`）推断不出又没指定、或父表不是本表和支持回收站的租户业务表时，保存配置和生成都拒绝；因此预览和生成前按初始化 SQL 和数据库目录核对表是不是标准的租户业务表（RLS、租户隔离策略、`tenant_id` 非空和索引、没有外键），缺的项一次列出并拒绝。接口契约和权限矩阵都从生成的控制器读权限，回收站接口带上生成模块的 `:deleted:list|restore|purge`。可视化建表按标准建表模板建表，并在同一个 DDL 事务里把建表语句追加进 `shared.sql`，写不进就不建表。生成的列表页有一份 golden（只把接口文件和「更多筛选」字段的引用换成 golden 目录里的文件），后端测试保持它与模板一致，前端测试挂载它检查请求参数，前端类型检查也覆盖它。

## 回归范围

原有测试随模块归位。共用的 PostgreSQL 事务夹具、源码契约读取和上传文件工具进入 `internal/test/`。跨域生命周期测试保留全部原有场景；附件工作器的少量测试入口仅存在于 `export_test.go`，不会进入生产二进制。

结构测试检查整个 Service 目录：禁止根包、反向导入根 Service、Service 引用 API DTO 或 HTTP 请求上下文；原 ORM 与显式租户事务检查仍覆盖全部模块。新增通用结果校验测试覆盖零行、多行、数据库错误传播和错误码；上下文测试覆盖可信租户、用户及默认租户行为。

数据库回归显式使用专用 PostgreSQL 与 Redis。需要会话缓存的 Service 测试通过 `pgtest.Main` 配置测试环境，不再依赖其他测试文件偶然注册 Redis 驱动。CI 提供 Redis 服务；本地需要设置 `VOGO_REDIS_INTEGRATION_ADDR`，缺失地址时在初始化数据库前失败。详见 [产品 CI](product-ci.md)。

2026-09-28 本地验收：

| 检查 | 命令与结果 |
| --- | --- |
| 全量后端 | `VOGO_RUN_DB_TESTS=0 VOGO_PG_INTEGRATION_DSN='' go test ./...`（在 `apps/server`）通过 |
| 真实数据库 | 提供专用 PG/Redis 地址后执行 `VOGO_PG_INTEGRATION_RESET=1 bash scripts/ci/test-postgres.sh` 通过；包含初始化、RLS、角色安全断言和所有包的数据库用例 |
| 并发检测 | `go test -race` 覆盖 `bizctx`、`pgmodel`、`sessioncache`、`tenancy`、会员、系统与回收站包，通过 |
| CI 入口 | `bash scripts/tests/ci_postgres_test.sh` 通过，覆盖错误目标、缺失 Redis、初始化失败与执行顺序 |
| 字段权限 | `python3 apps/server/hack/tools/field-catalog/field_catalog.py --check` 通过：76 个资源、1794 个字段、292 条路由 |
| 前端与共享包 | Node 24.19 下执行标准 `pnpm test:unit`：153 个文件、887 个用例通过 |
| 差异检查 | `git diff --check`、暂存区差异检查通过 |

本机默认 Node 22.16 不在仓库声明的支持范围；该运行环境中的整套表单异步校验测试曾失败，切换到已安装的 Node 24.19 后全量通过，未修改前端代码。此次没有 UI 或外部 HTTP 契约变更，未重复浏览器验收。远端 GitHub Actions 尚未触发；本地通过不代替远端 CI 状态。

主动补充的逻辑：为服务拆分补充显式 Redis 测试配置和 CI Redis 服务，避免测试包隐式依赖及误连开发缓存；通用租户白名单使用只读查询，防止跨域调用方改写规则。前者只作用于测试与 CI，后者保留原有校验规则，不改变生产认证、授权或会话语义。复核重点为跨模块调用、租户边界、测试覆盖范围和专用测试环境配置。
