# Vogo 整体架构与 Server 实现审查

审查日期：2026-09-27。代码基线：`feat/goframe` / `297143f73`。开始审查时工作区干净。

本报告保留基线代码的审查结果。F01–F14 及目录、页面职责问题均已按授权完成整改并分别提交；F01–F04 见 [四项优先整改交付说明](2026-09-27-architecture-priority-fixes.md)，其余问题的进度与验收边界见下表。

| 问题             | 状态                            | 验证与说明                                                                                                                                                                                     |
| ---------------- | ------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| F01–F04          | 已提交 `2b0c6fe86`              | 见四项优先整改交付说明                                                                                                                                                                         |
| F05              | 已提交 `ad2446fc5`              | 真实 PG 复现并修复业务失败、延迟提交失败和 403 误报成功；关键修改先持久占位，收尾失败保留待确认，普通读取继续有界队列；状态和筛选前后端同步                                                    |
| F06              | 已提交 `146b56da2`              | 默认直连 IP；可信 CIDR 与从右向左的 XFF 解析；业务上下文及配置客户端统一入口，覆盖伪造、多跳、IPv6 和无效配置                                                                                  |
| F07              | 已提交 `a24a978b8`              | 有界调度、每租户/来源并发限制、新鲜度排序、排队耗时与过期执行保护，见 [身份同步调度](../features/organization/identity-sources.md)                                                             |
| F08              | 已提交 `6d9f5e176`              | 根 Service 包清空；按业务域组织、通用上下文与结果校验归位，更新全部调用方及生成器；全量 Go、隔离 PG/Redis、并发与前端回归通过，详见 [服务包边界](../development/backend-service-boundaries.md) |
| F09              | 已提交 `8dc8222a1`              | 认证、凭据状态、应用配置及健康检查响应由 API 自行定义，控制器显式映射；JSON 字段范围、字符串 ID、可选凭据和错误返回回归覆盖；OpenAPI 同步                                                      |
| F10              | 已提交 `12c47d972`、`a21850080` | 租户级请求标识、唯一约束和事务锁；返回原流水与余额；前端保留未知结果请求；真实 PG 并发与隔离验证，见 [积分幂等契约](../features/member/member-points.md)                                       |
| F11              | 已提交 `e0c185dd9`              | 通过通知域投递到管理员收件箱；按到期时间及接收人持久去重；分页、快照复核与失败汇总，见 [到期提醒](../features/tenant/tenant-expiry-reminders.md)                                               |
| F12              | 已提交 `2ae2705bc`              | 后台/门户类型与生产构建、全量前端共享包测试、全部 PG 包及角色安全断言；专用测试库顺序执行，见 [产品 CI](../development/product-ci.md)                                                          |
| F13              | 已提交 `3bae0b63a`              | 后台和门户统一内嵌 Server，真实资源打包及双入口验证进入 CI，见 [统一构建](../../../scripts/vogo/README.md)                                                                                     |
| F14              | 已提交 `8906f3dcb`              | 删除纯字符串会员会话及专用匹配函数；只接受当前 JSON 契约，覆盖三种登录方式、版本、身份、会话标识和无效格式；不迁移 Redis 数据，无额外主动逻辑                                                  |
| 目录：公开门户   | 已提交 `9e26ce893`              | 公开内容/会员 API 与 Controller 归位，响应类型自行持有；七个接口展开契约一致，全量 Go 通过，见 [公开门户归属](../features/member/public-portal.md)                                             |
| 页面：会员列表   | 已提交 `037f83f13`              | 五个独立表单/弹窗拥有各自状态和提交流程；保留积分幂等与头像资源释放，类型、相关前后端契约测试及浏览器交互通过，见 [页面职责](../development/frontend-page-boundaries.md)                       |
| 页面：Agent 配置 | 已提交 `2f7bd50f1`              | 配置编辑、CA、网关证书和安装包下载独立持有状态；类型、全量前端测试及浏览器关键交互通过；复现并修复无可用包时空状态崩溃，见 [页面职责](../development/frontend-page-boundaries.md)              |
| 页面：配置中心   | 已提交 `bbaf71317`              | 工作区加载与十个编辑器/弹窗按职责拆分；类型、生产构建、全量前端 887 个测试及桌面/窄屏交互通过，见 [页面职责](../development/frontend-page-boundaries.md)                                       |
| 目录：产品入口   | 已提交 `fc8c28f42`              | 三种语言的 README 明确产品、参考应用、运行依赖、启动、构建与部署关系；本地链接和命令对照现有脚本检查通过，无业务变更或额外主动逻辑                                                             |

F08 已于 2026-09-28 获得继续授权，按 Go 类型引用及 AST 声明完成拆分，未保留兼容转发层。

F05 的审计契约见 [操作审计](../features/security/operation-audit.md)，F06 的部署信任约定见 [客户端 IP 与反向代理](../features/security/client-ip-trust.md)。

2026-09-29 补充 [运行可靠性与容量验收](2026-09-29-runtime-reliability-validation.md)：Cron/备份进程级强杀及双进程恢复通过，多租户身份同步的四组容量演练通过正确性断言。千人员目录场景揭示了 30 秒刷新余量不足的容量边界。远端 CI、真实第三方平台及完整部署拓扑联调仍需各自环境验收。

## 1. 结论

**整体技术路线合理，适合继续采用模块化单体；目录框架基本合理，但业务包边界没有落实一致；Server 有较好的安全和工程基础，也存在上线前需要修复的正确性、任务可靠性问题。目前不能认定为已经全面遵循最佳实践。**

最需要处理的不是换框架或重建目录，而是：

1. 短信发送的外部调用与数据库事务边界不匹配，失败时会丢失本地发送记录和幂等占位。
2. 微信退款把渠道受理当成退款成功，缺少异步退款状态收敛。
3. Cron 与备份任务的可靠性没有达到同仓库 JobCenter、通知 Worker 的实现水平。
4. 审计结果、客户端 IP 信任边界、身份源同步调度存在具体缺口。
5. `service` 根包跨域耦合、API 直接复用内部模型，削弱了现有分层规则。
6. CI 和统一发布脚本没有完整覆盖实际产品及关键集成测试。

| 审查维度            | 判断                         | 主要依据                                                                                            |
| ------------------- | ---------------------------- | --------------------------------------------------------------------------------------------------- |
| Monorepo 与整体部署 | 合理，继续保留               | 后台、门户、Agent、共享 UI 与 Server 有明确产品用途；当前没有必须拆成微服务的证据                   |
| Server 分层         | 方向正确，落实不一致         | `api → controller → service → dao` 清晰；大量领域仍共用根 `service` 包，部分 API 与内部模型直接绑定 |
| 多租户与权限        | 基础较好，需持续行为验证     | 可信租户上下文、后端权限矩阵、RLS、schema 白名单、后台与会员会话隔离均有实现                        |
| 事务与外部副作用    | 需要优先修正                 | 请求级事务与业务短事务意图冲突，部分异步支付结果没有状态机承接                                      |
| 后台任务            | 同仓库实现水平不一致         | JobCenter/通知有持久领取机制；Cron 的多实例配置、备份恢复、身份源公平调度仍有缺口                   |
| 可维护性            | 中等，有具体耦合证据         | 辅助函数跨业务域调用、上下文函数归属随意、部分页面与业务文件职责过多                                |
| 测试与交付          | 有基础，但不能据此推定可上线 | 后端普通测试通过；数据库测试有条件跳过，CI 漏掉部分数据库包与门户构建                               |

Go 官方并没有规定适用于所有服务的唯一目录树；GoFrame 也明确允许按工程实际调整目录与分层。这里依据的是依赖方向、业务职责与运行后果，而非目录是否长得像某个模板。[Go 项目组织说明](https://go.dev/doc/modules/layout)、[GoFrame 工程目录设计](https://goframe.org/docs/vogo/design/project-structure)。

## 2. 当前架构与值得保留的部分

### 2.1 实际结构

```mermaid
flowchart TD
    Admin[后台 apps/web-antd-vogo] --> HTTP[Server HTTP API]
    Portal[会员门户 apps/portal] --> HTTP
    Agent[Agent client / task / bundle] --> AgentManager[AgentManager]
    subgraph Server[apps/server 当前同一进程]
        HTTP --> Middleware[认证 / 租户 / 权限 / 字段权限]
        Middleware --> Controller[Controller]
        Controller --> Service[业务 Service]
        Workers[Cron / JobCenter / 身份同步 / 通知等 Worker] --> Service
        AgentManager --> Service
    end
    Service --> PG[(PostgreSQL public / shared)]
    Service --> Redis[(Redis 会话 / 缓存 / 限流)]
    Service --> External[身份平台 / 支付 / 短信 / 对象存储]
```

- `apps/server/`：GoFrame v2.10.0 后端，包含 HTTP、租户业务、平台控制能力与后台任务。
- `apps/web-antd-vogo/`：实际后台主应用，Vue / Vben / Ant Design Vue。
- `apps/portal/`：会员门户，身份与后台管理员区分。
- `apps/agent/`：`bundle/client/task` 多 Go module；Server 对 Agent bundle 有显式本地模块依赖。
- `packages/`、`internal/`：前端共享组件及构建、检查工具；根 `internal` 与 Server 的 `internal` 属于不同工程上下文。
- `apps/docker/`：中间件环境；仓库同时保留若干 Vben 演示应用与上游工作流。

HTTP API 外层前缀是 `/api/v1`，后台接口实际位于 `/api/v1/admin/...`。权限代码中的 `/admin/...` 是归一化路径，不能据此认为服务有两个相同入口。参见 [routes.go](../../../apps/server/internal/router/routes.go)。

Worker 与 HTTP 同进程本身不构成错误；[boot.go](../../../apps/server/internal/cmd/boot.go) 明确集中启动这些组件。需要先补齐任务的持久状态、领取与停机恢复，再根据负载决定是否支持独立 Worker 进程。

### 2.2 已有的良好设计

1. **认证与授权有真实后端边界。** 后台链路包含认证、租户、维护状态、账号状态、权限、字段权限检查；权限矩阵默认拒绝未注册后台路径，平台接口另有限制。不能只从菜单是否显示判断权限。
2. **租户隔离不是单一前端约定。** token、租户上下文、SQL 条件、事务级租户设置、RLS 与 schema 约束共同参与隔离。整改事务时必须保留这些保护。
3. **后台账号与会员账号分离。** 会话、身份来源及版本校验有独立语义，应继续保留；外部身份认证不直接等同于本地业务权限。
4. **GoFrame 的代码生成与业务分层已有约束。** DAO/DO/entity 集中生成；Service 不依赖 HTTP/API Req/Res 的方向还有结构测试。没有必要重新引入 `internal/logic`。
5. **部分异步任务已经有较好模式。** JobCenter 使用持久到期记录及领取机制；[通知 Worker](../../../apps/server/internal/service/notification/notification_worker.go#L121) 明确拒绝在已有事务内运行，并区分事务、外部发送和结果确认，可作为其他模块改造参照。
6. **数据写入已有严肃约束。** 金额使用整数分，部分余额操作具备业务号幂等与流水；关联数据有同租户校验、锁与删除检查。项目明确不使用外键，应完善这些应用层约束，而非直接违背项目决策新增外键。
7. **日志和错误有集中保护。** 存在敏感信息脱敏、通用内部错误映射和 trace 上下文。下文指出的是具体缺口，不代表这些已有保护无效。

## 3. 问题清单与优先级

等级说明：P1 表示核心流程正确性或可靠性问题，相关能力上线前应优先修复；P2 表示明确的工程、安全或功能缺口；P3 表示契约清理与维护改进。标注部署条件的问题不等于当前所有环境都已触发。

“调用链已确认”指代码与框架实现能够支持该结论，不代表本轮已经在真实数据库、第三方平台或多实例环境完成故障复现。

### F01 · P1 · 请求级事务使短信发送记录和幂等占位随错误一起回滚

**依据：**

- [TenantResolver](../../../apps/server/internal/middleware/tenant.go#L112) 用数据库事务包住请求处理，回调返回 `r.GetError()`；路径例外列表没有实际接口 `POST /api/v1/admin/sms/send`。
- [短信控制器](../../../apps/server/internal/controller/admin/sms/sms.go#L80) 原样传递上下文与 Service 错误。
- [WithTenantContext](../../../apps/server/internal/library/tenancy/tenant_scope.go#L232) 使用 `PropagationRequired`。已核对安装的 GoFrame v2.10.0：存在事务时复用当前事务，内层回调退出不会独立提交。
- [sms.go](../../../apps/server/internal/service/sms/sms.go#L505) 先准备发送记录，在 [607 行](../../../apps/server/internal/service/sms/sms.go#L607) 调网关，再更新状态；[633 行](../../../apps/server/internal/service/sms/sms.go#L633) 在失败或结果未知时返回 error。

**后果：**看似分成“准备、发送、收尾”的三个阶段，实际上仍处在一个请求事务中。网关可能已经发送短信，本地 `sending/unknown/failed` 记录与幂等键却被回滚。重复请求可能再次触发外部发送；HTTP 等待也持续占用数据库事务。已有 `Idempotency-Key` 会发给网关，但是否阻止重复取决于网关契约，不能代替本地记录。

**建议：**租户解析负责可信上下文；业务操作显式拥有短事务。先提交发送意图，再执行网络请求，最后独立事务记录结果，或采用持久 Outbox。每个数据库事务仍需正确设置 RLS/schema 上下文。不要继续靠不断增加路径例外维持隐含事务边界。

**验收：**真实 PostgreSQL + 可控短信网关，覆盖超时后查询结果、供应商已发送但连接中断、收尾失败、同一请求重试。当前 [sms_test.go](../../../apps/server/internal/service/sms/sms_test.go#L105) 的源码字符串检查没有覆盖中间件与事务组合。

验证状态：调用链与框架事务传播语义已确认；本轮未发送短信、未执行数据库故障复现。

### F02 · P1 · 微信退款把“请求受理”直接写成“退款成功”

**依据：**[refundPaymentProvider](../../../apps/server/internal/service/commerce/commerce_official_provider.go#L315) 只返回 error；微信分支在验签后直接返回，没有解析退款业务状态。[RefundCreate](../../../apps/server/internal/service/commerce/commerce.go#L680) 无错误即执行 `finalizeCommerceRefund`，并返回 `Status: "success"`。

**后果：**微信返回有效签名的 `PROCESSING` 响应时，本地也会立即标记成功；后续关闭或异常无法正确反映。验签证明响应真实性，不证明退款已完成。微信官方明确区分 `SUCCESS / CLOSED / PROCESSING / ABNORMAL`，受理后需要查询或通知确认最终结果。[微信退款申请说明](https://pay.wechatpay.cn/doc/v3/merchant/4013071031)、[退款状态说明](https://pay.wechatpay.cn/doc/v3/merchant/4013071036)。

**建议：**支付适配层返回结构化退款结果；本地状态区分受理、处理中、成功及异常，并通过渠道查询/通知收敛。保留现有稳定退款号幂等，只有确认成功才将本地退款记录置为 `success`，其他业务联动按既定退款规则处理。

**验收：**渠道处理中、成功、关闭、异常、通知重复/乱序、网络未知、渠道成功但本地落库失败。同步检查初始化 SQL、API、后台显示和对账任务。

验证状态：代码缺失状态解析已确认，并核对官方协议；未连接支付沙箱。属于支付、持久化高风险整改。

### F03 · P1（多实例条件）· Cron 配置只更新当前实例，锁不能保证每次计划只执行一次

**依据：**[cron_engine.go](../../../apps/server/internal/service/monitor/cron/cron_engine.go#L49) 启动时加载任务；[cron.go](../../../apps/server/internal/service/monitor/cron/cron.go#L246) 的编辑、删除和状态操作修改本机调度器。[执行函数](../../../apps/server/internal/service/monitor/cron/cron_engine.go#L195) 未持有任务 ID 以重新确认启用状态/配置版本。锁是固定 30 分钟租期，没有续租，也没有按“任务 + 计划触发时刻”建立唯一执行记录。

**后果：**A、B 两实例运行时，A 上停用或改配置不会刷新 B 的本地调度；B 仍可能执行旧任务。互斥锁只能避免持锁期间重叠：两个实例稍有错峰且任务很快完成时，同一轮计划仍可能先后各执行一次；运行超过租期又会失去互斥保护。

**建议：**持久保存计划触发状态，领取前校验任务状态与版本，用唯一运行标识承接重试，执行权采用可续租的租约。仓库 [JobCenter scheduler](../../../apps/server/internal/service/jobcenter/scheduler.go#L137) 已有持久调度与领取思路，应统一可靠性约定。

**验收：**双实例停用/编辑、错峰触发、任务超时、实例退出后接管。单实例下没有跨实例配置问题，但仍需定义进程重启与任务超时行为。

验证状态：本地调度与锁实现已确认；本轮未进行多实例运行测试。

### F04 · P1 · 备份任务由裸 goroutine 执行，缺少持久恢复机制

**依据：**[Export](../../../apps/server/internal/service/tenant/backup/tenant_backup.go#L434) 保存 `queued` 后直接 `go s.runExportJob(context.Background(), job)`；[runExportJob](../../../apps/server/internal/service/tenant/backup/tenant_backup.go#L486) 丢弃执行返回的错误。没有发现针对这些待执行/执行中记录的恢复领取循环。

**后果：**重启、发布或进程崩溃后任务可能永久停留在 `queued/running`。开始或结束状态写入失败的错误也可能被吞掉。请求越多并行备份越多，缺少明确并发上限；Background 上下文没有保留请求追踪信息和受控停机关系。

**建议：**改为持久任务领取、有界 Worker、租约与中断恢复；明确已有文件如何校验、续办或重做，保留安全校验，避免重复任务写坏同一路径。状态收尾失败要可重试、可观察。

**验收：**排队后重启、执行中退出、数据库短暂不可用、对象存储失败、并发请求达到上限。不能只检查接口是否返回 `queued`。

验证状态：任务启动与错误处理链路已确认；未停止真实服务或操作备份文件。

### F05 · P2 · 操作审计在最终结果确定前判断成功

**依据：**[OperLog](../../../apps/server/internal/middleware/oper_log.go#L86) 在 `Next()` 后读取响应 buffer，默认成功，只通过已有 JSON 的 `code` 判断失败；没有读取业务 error。[统一 ResponseHandler](../../../apps/server/internal/middleware/response.go#L33) 在更外层，稍后才生成错误 JSON；租户事务也可能在审计入队以后提交失败。

**后果：**控制器正常返回业务错误时，审计可能先看到空 buffer 而写成成功；事务失败也可能与日志中的成功相矛盾。

**建议：**在业务事务和最终响应结果确定后收集审计，直接使用业务错误和 HTTP 结果，不解析自己尚未生成的响应正文。区分允许丢弃的运行日志与需要持久保证的关键操作审计；当前内存队列满时丢弃的策略不能自动用于所有审计类型。

**验收：**控制器失败、提交失败、成功，以及需要纳入审计的权限拒绝场景。保持现有敏感信息脱敏。

验证状态：中间件顺序与取值时机已确认；未执行数据库审计写入复现。

### F06 · P2（网络部署条件）· 客户端 IP 直接信任转发头

**依据：**[BusinessContext](../../../apps/server/internal/middleware/business_context.go#L22) 直接使用 `r.GetClientIp()`；当前 GoFrame 优先取 `X-Forwarded-For` 首项，未检查可信代理网段。该值进入 [会员短信 IP 限流](../../../apps/server/internal/service/member/member_sms.go#L106)、[企业登录 IP 限流](../../../apps/server/internal/service/system/identity/identity_login.go#L418) 和审计。

**触发条件与后果：**后端直接暴露，或代理透传/追加客户端未清洗的转发头时，客户端可改变 IP 限流键与审计来源。账号、手机号等其他限额仍有效；若网关严格覆盖转发头并限制后端访问，该入口风险会受到阻断。

本轮通过无网络、无数据库的独立程序验证：保持 `RemoteAddr=192.0.2.10:45000` 不变，设置不同 XFF，得到不同有效 IP：

```text
XFF=""                         -> 192.0.2.10
XFF="198.51.100.7"             -> 198.51.100.7
XFF="198.51.100.8, 192.0.2.10" -> 198.51.100.8
```

**建议与验收：**集中解析客户端 IP，默认取直接连接地址，仅在连接来自配置的可信代理网段时解析转发链。测试直接访问、伪造头、可信代理和多跳链路，并与部署配置一起验收。

### F07 · P2 · 一个慢身份源会阻塞其他租户的同步，可能使健康身份过期

**依据：**[identity_worker.go](../../../apps/server/internal/service/system/identity/identity_worker.go#L52) 单 goroutine 逐租户同步，每租户的准备与目录读取流程共用两分钟上下文，另有最多 45 秒收尾期限；每轮每租户只选一个待同步源/任务。[identity_sync.go](../../../apps/server/internal/service/system/identity/identity_sync.go#L419) 刷新身份有效期限；[后台身份校验](../../../apps/server/internal/service/system/identity/identity_source.go#L443) 强制要求身份仍在有效期内。[有效期最低可配置 60 秒](../../../apps/server/internal/service/system/identity/identity_source.go#L234)。

**后果：**慢 LDAP/HR 源使后续正常租户没有及时同步的机会。同步排队时间超过身份有效期时，原本健康的员工账号也会被拒绝继续访问。身份过期应拒绝访问的安全策略可以保留，问题在调度没有保障新鲜度。

**建议：**保留现有持久任务与领取机制，增加有界并发、租户/源并发限制、基于新鲜度余量的调度，以及排队延迟指标。不能改成无限 goroutine，也不能用放宽失效校验掩盖阻塞。

**验收：**慢源和正常源并存、多租户多源、接近过期的任务优先处理、关闭服务时退出。具体容量阈值需压测，当前不声称已经达到某个吞吐瓶颈。

### F08 · P2 · 根 service 包跨业务域耦合，包边界未落实

当前 `internal/service` 根包有 **115 个非测试 Go 文件、约 3.9 万行**；连同子包约 5.8 万行。规模只是线索，实质问题是领域之间共享同包私有函数：

- [notification_worker.go](../../../apps/server/internal/service/notification/notification_worker.go#L118) 使用短信模块的 `requireSingleSmsLogRow`。
- [member_auth_credentials.go](../../../apps/server/internal/service/member/member_auth_credentials.go#L35) 使用身份源模块的 `identityOne`。
- 通用租户上下文函数位于 [cron_engine.go](../../../apps/server/internal/service/monitor/cron/cron_engine.go#L385)，用户上下文函数位于 [member.go](../../../apps/server/internal/service/member/member.go#L219)。

**后果：**包内调用没有领域边界，删除或重构短信、身份源、Cron 会牵动看似无关的业务。按文件名前缀分组只能改善浏览，Go 编译器仍无法限制依赖。

**建议：**按项目已有规则将 Service 拆成业务子包，业务私有辅助函数留在所属包；真正通用的上下文能力归入 `bizctx`，数据库结果校验按清晰职责归属。跨域通过少量明确能力调用。现有 `jobcenter/configcenter/agentmanager/flowcenter` 可作为包级组织参照，但不要让子包再反向导入整个根 Service 形成依赖中心。

不建议为每个 DAO 增加只有转发作用的 Repository/Interface；也不保留根 Service 的旧入口转发层。按“全新开发”要求同步修改所有调用方。

### F09 · P2 · API 响应直接绑定内部 Model，公共契约边界较弱

**依据：**[会员认证 API](../../../apps/server/api/api/member/v1/auth.go#L11) 多处使用 `type XxxRes = model.Xxx`；[后台会员认证配置](../../../apps/server/api/admin/member/auth.go#L28) 也直接使用内部模型。Service 没有反向依赖 API 是正确的，但 API 直接别名内部类型，仍会把内部变化自动带到外部。

**后果：**内部 Output 添加字段或调整 JSON 标签时，公开返回结构可能随之变化，不再经过显式接口审查。这里确认的是契约耦合，未证明当前已经泄露密钥。

**建议：**对外 Req/Res 明确归属于 API，Controller 负责映射，Service 使用内部 Input/Output。已有 [system/mapping.go](../../../apps/server/internal/controller/admin/system/mapping.go#L10) 可参考。对认证、配置、权限类响应增加 JSON 契约验证，保护字段范围。

这也符合 GoFrame 对 API 与内部模型职责分离的建议。[GoFrame 工程目录设计](https://goframe.org/docs/vogo/design/project-structure)。

### F10 · P2 · 积分调整有事务原子性，但没有业务请求幂等

**依据：**[积分调整请求](../../../apps/server/api/admin/member/member.go#L181) 没有请求唯一标识；[AdjustPoints](../../../apps/server/internal/service/member/member.go#L1054) 每次增加/扣减积分并生成新的流水。

**后果：**数据库已经提交，但浏览器未收到响应或请求被重复提交时，同一笔业务可能重复调整积分。事务只能保证单次调整与流水一起成功，不能识别两次请求是否是同一笔业务。

**建议：**请求携带业务唯一标识，数据库在租户范围建立唯一约束；同标识同参数返回原结果，参数不同则拒绝。参考 [余额调整已有业务号](../../../apps/server/internal/service/member/member_operations.go#L453) 的做法，同步前端、API、内部模型与初始化 SQL。

验证状态：请求与写入路径已确认；本轮未进行真实重复写入测试。

### F11 · P2 · 租户到期提醒绕过通知服务，只写通知主表

**依据：**[tenant_cron.go](../../../apps/server/internal/service/tenant/tenant_cron.go#L95) 直接插入 `AdminNotice`，未建立接收人；[通知收件箱](../../../apps/server/internal/service/notification/notice.go#L343) 从 `AdminNoticeRecipient` 关联查询通知。

**后果：**数据库有“到期提醒”，用户收件箱却看不到；任务日志仍以租户数量记录“已发送”，还会掩盖部分写入失败。重复运行也会产生新的主表记录。

**建议：**租户业务调用通知域能力，明确租户管理员等接收人集合，以到期提醒阶段建立去重键。已有 [RecordSystemInbox](../../../apps/server/internal/service/notification/notification_sources.go#L15) 能承接接收人和来源标识，应核对契约后复用。

这也是需要领域边界的具体例子：跨业务直接写对方表，很容易漏掉对方完整的数据约束。

### F12 · P2 · CI 未覆盖所有关键数据库包和实际前端产品

**依据：**[ci.yml](../../../.github/workflows/ci.yml#L36) 前端只检查主应用类型与四个指定测试文件；后端先执行普通 `go test ./...`，数据库步骤只列出部分包，[数据库命令](../../../.github/workflows/ci.yml#L75) 未包含 `flowcenter`。

- [flowcenter/postgres_test.go](../../../apps/server/internal/service/flowcenter/postgres_test.go#L41) 在未开启数据库开关时跳过，现有 CI 中没有重新执行这些用例，涉及投票、权限变化、并发与 RLS。
- [database_security_pg_test.go](../../../apps/server/internal/cmd/database_security_pg_test.go#L15) 需要另外的角色安全断言开关，CI 未开启。
- 门户类型检查、构建及其他前端关键测试未纳入当前 CI；`.github/workflows/build.yml`（已删除，产品构建改由[产品 CI](../development/product-ci.md)执行）的构建任务只对上游 `vbenjs/vue-vben-admin` 执行，不能当作 Vogo 的构建保障。

**建议：**以实际产品清单定义 CI：后台、门户、共享包受影响行为、Server、Agent，以及专用空测试库中的全部关键 PostgreSQL 测试。权限与字段矩阵检查应保留。源码结构测试适合约束 import/目录，不应代替事务、并发、恢复的行为测试。

### F13 · P2（交付缺口）· 统一发布流程没有包含门户构建

**依据：**[vogo.sh](../../../scripts/vogo/vogo.sh#L22) 选择后台前端包，构建和复制静态资源时处理后台 dist，未构建门户；门户虽然有单独构建命令，却没有接入该统一发布路径。[frontend.go](../../../apps/server/internal/router/frontend.go) 在没有门户资源时将根入口重定向到后台。

**后果：**从干净代码执行现有统一发布流程，不能保证会员门户被产出并交付。人工提前放入门户资源或独立部署可以解决运行，但这不是当前脚本自身提供的保障。

**建议：**明确选择门户独立部署或与 Server 一起交付，并落实相应构建产物、路由、环境配置、发布文档和 CI 验证。无需强制把门户打包到 Server，但必须有唯一清楚的产品交付契约。

### F14 · P3 · 会员会话仍有无当前写入方的旧格式兼容

**依据：**[decodeMemberSession](../../../apps/server/internal/service/member/member_session.go#L39) 把非 JSON 值作为密码会话解析；[当前会话写入](../../../apps/server/internal/service/member/member_session.go#L59) 统一调用 JSON 格式写入。

**判断：**这是与项目“全新开发、只保留当前契约”不一致的残留。当前没有证据证明它单独构成越权漏洞，但不应继续维护两套会话格式。

**建议：**删除旧解析分支与其过时测试，统一 JSON 会话校验。不要为了删除兼容逻辑新增旧会话迁移或自动修补 Redis 数据。

## 4. 目录是否合理：建议保留骨架，修正业务归属

### 4.1 仓库根目录

`apps/ + packages/ + scripts/ + docs/` 对这个项目是合理的。后台、门户、Agent 是不同运行产物，用多个应用目录正常；没必要拆成多个仓库。

需要改善的是“哪个是实际产品”的可见性：

- 文档首页写清 Server、主后台、Portal、Agent 的启动、依赖、构建和部署关系。
- `web-antd/web-antdv-next/web-ele/web-naive/web-tdesign` 等示例如果仍用于上游同步或 UI 参考，应明确用途，并与实际产品构建范围区分；如果已确认无用途，可以删除。不能仅因目录多就认定架构错误。
- 根 `internal/` 是前端工程工具，Server 的 `internal/` 是 Go 包可见性边界，命名相同不需要强行统一。
- Server 的 `utility/` 与 `internal/utility/` 应按具体能力归属判断，避免继续形成杂物目录；不要求一次性搬动所有工具代码。（2026-12-08 已落实：`internal/utility` 并入与 `internal` 同级的 `utility/<名称>`，根 `utility` 包按能力拆开，令牌在 `internal/library/token`，启动检查和雪花节点租约在 `internal/cmd`。）

### 4.2 Server 建议组织

以下是目标职责示意，不是本轮已执行的搬迁，也不要求每个业务都创建空目录：

```text
apps/server/
├── api/
│   ├── admin/<module>/          # 后台当前契约，不新增 v1/v2 兼容层
│   └── api/<module>/v1/         # 对外 API，按现有项目规则版本化
├── internal/
│   ├── cmd/                    # 启动、路由组装、组件生命周期
│   ├── controller/
│   │   ├── admin/<module>/
│   │   └── api/<module>/v1/
│   ├── service/
│   │   ├── auth/               # 后台认证与会话
│   │   ├── user/               # 后台账号
│   │   ├── identity/           # 外部身份与组织同步
│   │   ├── member/             # 会员及其认证能力，必要时继续按职责拆分
│   │   ├── tenant/
│   │   ├── commerce/
│   │   ├── notification/
│   │   ├── content/
│   │   ├── monitor/
│   │   └── ...                 # 保留 jobcenter/configcenter 等已有独立模块
│   ├── model/                  # 内部模型，按业务职责组织
│   │   ├── do/                 # 生成代码
│   │   └── entity/             # 生成代码
│   ├── dao/                    # 生成代码
│   ├── middleware/
│   ├── bizctx/                 # 可信请求/任务业务上下文
│   └── security/               # 现有明确安全职责组件
├── manifest/sql/               # 当前初始化结构
└── hack/                       # 生成、契约检查等开发工具
```

优先遵循这些边界：

上图业务域名是建议归属。当前后台认证、用户、身份源、通知等功能有部分归在 `api/admin/system` 与 `controller/admin/system`；若维持该模块归属，Service 应放入 `service/system/` 并按职责拆分。若提升为独立模块，必须同步调整 API、Controller、Service 的包归属，保持项目要求的一一对应，不能只搬 Service。源码包归属调整本身不要求改变既定 HTTP 路径。

1. Controller 负责入口与响应映射，业务事务、状态流转归 Service；简单不可复用 CRUD 可继续直接调用 DAO，符合当前项目规则。
2. Service 包按业务能力拆分，跨域通过明确函数/接口；接口只放在需要替换实现或隔离依赖的边界，不给每个结构体机械配接口。
3. 生成代码保持集中管理，不手工重写 DAO/DO/entity。
4. 租户访问能力应有清楚、可测试的事务 API；不能抽取成一个会悄悄吞掉外层事务语义的“通用工具”。
5. 外部平台适配与本地业务状态分离：适配器返回渠道结果，业务决定本地状态、重试和幂等。

另一个归属问题是：基线公开门户契约 `api/admin/content/portal.go` 放在 `api/admin/content/`，但实际注册到公开路由；第三方会员认证又位于 `api/api/member/v1/`。这不自动构成鉴权漏洞，但会误导维护者理解“admin”。应根据实际受众重新归位，并同步 Controller、文档和调用方，不能保留旧入口转发。（已落实：公开站点契约在 `api/api/content/v1/portal.go`，官网会员契约在 `api/api/member/v1/portal.go`。）

### 4.3 前端与目录边界的关联

主后台总体采用 Vben 路由、页面、API 与共享组件模式，未发现必须替换的基础架构。需要按职责拆解的页面包括配置中心约 2,094 行、Agent 配置约 1,441 行、会员列表约 1,005 行。文件行数本身不等于缺陷，应看是否同时承担加载、多个表单、权限、协议配置和弹窗状态。

建议将独立表单/弹窗拆成组件，把可复用的请求状态和业务交互放入 composable；页面保留协调职责。不要把整个巨型页面原封不动搬进一个巨型 composable。本轮没有进行完整浏览器体验审查，因此不对所有页面的可用性作结论。

## 5. 建议实施顺序与完成条件

| 阶段                       | 范围                                 | 完成条件                                                                                 |
| -------------------------- | ------------------------------------ | ---------------------------------------------------------------------------------------- |
| 第一阶段：核心正确性       | F01 短信、F02 退款、F05 审计、F06 IP | 外部副作用与事务分离；退款按真实结果收敛；最终失败可准确审计；伪造转发头不能改变风控来源 |
| 第二阶段：任务可靠性       | F03 Cron、F04 备份、F07 身份同步     | 重启可恢复；多实例无旧配置继续执行问题；计划触发有幂等语义；慢租户不阻塞健康租户         |
| 可与前两阶段并行：功能缺口 | F10 积分、F11 到期提醒               | 积分请求幂等；通知可被接收人看到；这些修复不等待目录重构                                 |
| 第三阶段：业务与包边界     | F08/F09/F14                          | Service 按域组织；API 显式契约；旧会话兼容删除                                           |
| 与整改同步推进             | F12/F13、架构与部署文档              | 关键用例进入 CI；后台与门户均有明确构建交付路径；文档反映当前唯一实现                    |

任务可靠性与数据正确性整改属于较高风险，不能只移动文件或修改注释。支付、会话、RLS、幂等与恢复涉及 API、前端状态、内部模型、初始化 SQL、权限、测试及文档；实施时必须逐项检查受影响层。schema 变更直接维护初始化 SQL，现有数据库不由代理擅自清空，不创建历史升级链。

暂不建议仅以“最佳实践”为名引入微服务、全量 DDD/CQRS、统一 MQ 或全仓 Repository 层。先复用已有可靠机制，补齐可观测、可恢复、可验证的业务边界，再用实际容量与团队协作需求决定是否增加架构复杂度。

## 6. 基线审查验证记录（2026-09-27）

以下保留首次审查时的验证范围，不代表当前整改状态。整改结果见文首状态表；2026-09-29 补充的 Cron/备份真实进程故障演练及身份源同步压测见 [运行可靠性与容量验收](2026-09-29-runtime-reliability-validation.md)。

### 已完成

- 核对根、Server、前端与数据库规则，结合 GoFrame 仓库技能和官方目录建议审查。
- 并行追踪 Server 分层、认证/租户/审计、数据库/支付/异步任务，主审再次核对主要调用链。
- 检查实际路由、Service、初始化 SQL、测试开关、前端目录、构建脚本和 CI；不是仅通过目录名或文档判断。
- 核对当前安装的 GoFrame 请求错误处理与事务传播源码。
- 执行无网络、无数据库的客户端 IP 解析实验，结果见 F06。
- 在 `apps/server/` 执行：

  ```sh
  VOGO_RUN_DB_TESTS=0 \
  VOGO_PG_INTEGRATION_DSN= \
  VOGO_PG_INTEGRATION_RESET=0 \
  VOGO_PG_SECURITY_ASSERT_INITIALIZED=0 \
  go test -json ./...
  ```

  退出码 **0**，无失败。55 个包测试通过；统计顶层测试为 **914 通过、133 跳过**。包含子测试时为 1,276 通过事件、140 跳过事件；两种口径不能相加。另有 34 个包无可执行测试。

### 未执行及限制

- **真实 PostgreSQL 集成测试未执行**：本轮未配置和重置专用空测试库，显式关闭数据库测试，避免操作现有开发数据。跳过不等于验证通过。
- 未执行真实第三方支付/短信/身份源验收；协议结论来自代码和官方文档。
- 未进行服务重启故障注入、双实例调度实验、压力测试、实际代理配置验收。
- 未重跑前端构建、浏览器回归或完整 CI；本轮没有业务代码变更。CI 覆盖问题来自工作流与测试开关的逐项检查。
- 这是架构与关键路径审查，不是每一行代码的完整安全认证；没有发现的问题不能据此证明不存在。

**主动补充的逻辑：没有额外主动逻辑。** 本轮仅形成审查报告，未实施任何整改，也未提交代码。前端 UI、后端 API、共享类型、SQL、注释、测试与 i18n 均未改动。
