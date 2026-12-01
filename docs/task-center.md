# 任务中心与 Agent中心

## 架构边界

任务中心负责 Task Agent 的任务定义、调度默认值、远程运行配置、执行记录、日志、重试和告警，不再维护“执行器组”或内嵌执行器。实际执行能力由独立发布的 `apps/agent/task` 提供；通用连接、接入安全、证书和诊断能力归 Agent中心模块。

每个租户可以创建多个运行环境。运行环境是 Agent、任务和证书的强隔离边界：一个运行环境只属于一个租户，Agent 只能领取同一租户、同一运行环境的任务。创建租户时会在同一事务中创建 `default` 运行环境及 Task Agent 默认配置。

```mermaid
flowchart LR
  UI[管理端 Web] -->|管理 API| Server[Vogo Server]
  Trigger[外部触发方] -->|任务 Bearer API| Server
  Server --> DB[(PostgreSQL)]
  TaskAgent[Task Agent] -->|mTLS WSS 六条独立通道| Gateway[Agent Manager Gateway]
  Gateway --> Server
  Server -->|SMTP 或 HTTPS| Alert[告警接收方]
```

职责划分：

- 任务中心：概览、任务、Task Agent 默认执行策略与远程配置、执行记录、日志、结果、重试、告警规则与告警投递记录。
- Agent中心 / 运行环境：租户管理员通过租户内接口自动绑定当前租户，不接收外部 `tenantId`；平台管理员通过独立平台接口显式选择目标租户后新增、启停和删除环境。
- Agent中心 / Agent管理：展示自动接入的 Agent 节点，并管理待审核批准、状态、排空和连接；不在服务端手工创建节点或私钥。
- Agent中心 / Agent 配置：按“运行环境 + Agent 类型”管理自动签发 CA、证书有效期、一次性接入票据和需要加密/KMS 解密的敏感配置；同时管理环境 CA，不承载具体 Agent 类型的业务执行策略。
- Agent中心 / 性能诊断：查看 Agent 上报的 CPU、内存、磁盘、Go 运行时、任务、队列、重连与 WSS RTT 指标。
- `apps/agent/task`：实现 command、shell、Python、Node.js、PHP、PowerShell 和 HTTP Handler，并负责租约、日志、结果、本地持久化与优雅排空。

## 任务调度

任务保存时必须选择运行环境，并可配置 Agent 标签选择器。选择器是标签键值对象；只有同环境、在线、能力匹配且标签全部匹配的 Task Agent 节点才会成为候选。任务不直接绑定节点，因此节点扩缩容后无需修改任务。

主要能力：

- Cron、固定间隔、固定延时和无自动调度（自动调度相邻两次触发至少间隔 10 秒）；支持 `ignore`、`fire_once`、`catch_up` 过期策略。
- 手动、API、父任务和自动重试触发；API 触发使用 `requestId` 幂等。
- 单机串行、丢弃后续、覆盖之前三种阻塞策略；任务级和环境 Agent 配置级并发上限。
- first、last、round-robin、random、一致性 Hash、LFU、LRU、故障转移、忙碌转移和分片广播。
- 执行超时、租约 fencing、取消、失败重试、父子依赖、实时日志、结果聚合和进度。
- 站内信、Email 与 HTTPS Webhook 告警，包含冷却、重试、投递状态、投递错误和人工重投。

任务定义只保存 `handler_type`，管理 API 和前端不再提供可独立配置的 `handler_name`；下发 Agent 时，协议字段 `handlerName` 直接由 `handler_type` 派生。任务参数、执行快照、触发参数和告警接收人只接受带 key ID 的加密信封，启动阶段只轮换仍由 previous key 加密的密文，不接收或回填明文格式。

每条任务告警规则只保存一个 `channel`（`inbox`、`email` 或 `webhook`），一个渠道最多配置 20 个同类型接收人，同一规则同一接收人的静默时间不少于 60 秒；每个租户最多 100 条未删除的告警规则（含停用，回收站恢复同样计数）。规则的 `job_id` 为 0 表示全局规则，匹配本租户所有任务，只有全部数据范围的用户能保存或恢复。邮件经平台 SMTP 发件账户发出，接收人必须是本租户已启用用户的邮箱（保存规则时校验，生成告警事件时和投递领取时再按当时的启用用户邮箱过滤，不符的接收人跳过或取消并记录日志）；每个租户每小时最多发出 100 封告警邮件（与系统监控告警及其测试邮件合计，两者共用同一个发件账户，额度统计和收件人复核由 `internal/service/alertmail` 统一实现），超出的邮件事件取消并写明原因，不再发送，站内信和 Webhook 不受此限制；Webhook 保持 HTTPS 与内网地址防护。告警载荷和邮件、站内信正文只包含任务名称、执行 ID、执行状态和发生时间，不包含 Agent 上报的错误文本（可能来自被调用的目标服务），详情在后台执行记录中查看。告警投递最多同时处理 8 个租户，单个租户每轮最多用 15 秒开始新的投递，超出后已领取未发送的事件放回队列，一个不响应的接收地址不会拖住其他租户。需要同时发送邮件和 Webhook 时应创建两条规则；API、SQL 约束和前端编辑器使用同一单渠道契约。

脚本、命令类任务只能选择 `trustedExecution=true` 的 Task Agent 配置，并受 `job-center:job:script` 高风险权限保护。派发时按环境当前配置复核：环境未启用受信执行时，排队或重试中的脚本尝试被取消并记录原因，不会派发。关闭受信执行时，环境内仍有脚本任务定义或未结束的脚本执行（含任务改类型、换环境后按旧快照排队的执行）会拒绝关闭，需先取消或等待结束；不自动取消运行中的脚本，避免静默终止进程。Agent 的进程工作目录约束不是完整沙箱；生产环境仍需使用低权限用户或容器限制文件系统、网络、云凭证和可执行运行时。

### 触发授权、配额与上限

“能否触发某个任务”只有一处判断：任务在操作人的数据范围内，脚本或命令类任务还需要 `job-center:job:script`。后台手动触发、手动重试、开放 API 发布公开接口、签发/修改/轮换绑定任务的 Token，以及开放 API 的任务选项都使用这一判断。脚本或命令类任务不能发布为公开接口；公开接口调用时若任务已被改成脚本类型，按凭据复核拒绝。部门 ID 为 0 的任务不属于任何部门，只有全部数据范围的用户能看到、修改、触发或绑定它；保存任务时非全部范围用户的任务归属到其部门。回收站中的任务、依赖、执行、分片、尝试、日志、告警规则和告警事件使用同一个数据范围条件，列表、恢复和彻底删除都经过它；恢复任务按保存任务的规则复核归属部门、脚本权限、参数和运行环境，恢复依赖与保存依赖使用同一个检查（两端数据范围、子任务的脚本任务权限、不成环）。

| 限制 | 值 | 说明 |
| --- | --- | --- |
| 单次执行分片数 | 1000 | 含分片广播展开后的 Agent 数；分片与尝试按批写入 |
| 自动调度最小间隔 | 10 秒 | Cron 相邻两次触发、固定间隔、固定延时；保存和启用任务时校验 |
| 租户未结束执行数 | 1000 | queued/dispatching/running/cancelling |
| 租户未结束分片数 | 10000 | 同上 |
| 租户每分钟新建执行数 | 600 | 统计最近一分钟写入的全部执行，含 `discard_later` 跳过、`cover_early` 覆盖和立即结束的执行 |
| 租户每分钟新建分片数 | 10000 | 同上，按执行的分片数累计 |
| 排队尝试最长等待 | 24 小时 | 可领取后超过 24 小时、且没有 Agent 能认领时按失败结束，执行进入终态后由保留期清理回收；有能认领的 Agent 时继续排队。“能认领”与派发共用一个定义：环境内在线（心跳未超时）的 Task Agent 能力和标签匹配，且该环境有启用的 Task Agent 配置，脚本类任务还要求配置启用受信执行 |
| 每租户每轮调度预算 | 2 秒 / 200 次执行 | 用尽后剩余到期任务留到下一轮 |

后台、开放 API、调度（含 `catch_up` 补跑）、重试和父任务依赖触发都检查租户配额。未结束配额只约束同时在途的数量，执行一结束就释放；速率配额约束写入量。`discard_later` 跳过的触发仍落一条 `skipped` 执行（带快照，参与告警和父子依赖），`cover_early` 被覆盖的执行是真实运行过的执行，两者都不合并为计数，而是同样计入速率配额。手动触发和开放 API 触发超出配额时返回错误；调度触发超出时跳过本次并记录日志，任务保持启用并推进下次时间。父任务依赖触发在 Agent 完成事务内进行，不持有租户配额锁，检查为软上限；超出配额时跳过该子任务并记录日志，不影响父执行的结算、取消和调度。

任务定义的文本与集合字段都有上限，后台接口和服务层校验一致：

| 字段 | 上限 | 说明 |
| --- | --- | --- |
| 编码 / 名称 | 64 / 128 字符 | 与列宽一致 |
| 描述 | 2000 字符 | 只在任务详情展示，不进入执行快照 |
| Cron 表达式 / 时区 | 128 / 64 字符 | 与列宽一致；固定间隔任务的时区同样校验长度 |
| Agent 标签选择器 | 20 个键值对；键非空且不超过 128 字节，值不超过 512 字节 | 键值上限与 Agent 注册标签相同 |
| 父任务依赖 | 20 个 | 保存时每条依赖都要锁定父任务并做成环检查 |
| 处理器参数 | 序列化后 256 KiB | 其中 HTTP URL 8 KiB、headers 128 个（键 128 字节、值 8 KiB）、body 128 KiB；命令 4096 字节；脚本 128 KiB；参数和环境变量各 256 个 |
| 手动触发参数 / 幂等键 | 256 KiB / 64 字符 | 幂等键拼进 `trigger_key`（128 字符） |
| 取消、重试原因 | 500 字符 | 写进执行及其全部未结束的分片和尝试 |

执行列表和详情返回的执行、分片、尝试错误信息在 SQL 中截断为前 512 个字符。执行详情每个分片只返回最近 3 次尝试，并附该分片的尝试总数 `attemptCount`；一次执行最多 1000 个分片、每个分片最多 101 次尝试，详情不随重试次数增长。全部尝试通过“执行记录 / 分片明细 / 全部尝试”（`GET /admin/job-center/executions/shard-attempts`）按分片分页读取，按尝试序号升序，每页最多 200 条。

执行日志按游标增量读取，每页最多 1000 块且内容累计不超过 1 MiB，超出时提前结束并返回 `hasMore`。每个执行尝试的日志累计不超过 10 MiB（每块另计 256 字节开销，最多约 4 万块）；超出后 Server 丢弃后续日志块并为该尝试写入一条 `system` 截断提示，Agent 仍收到成功响应，并在越过上限后停止上传该尝试的输出。Agent 先合并输出再生成日志块：攒满 `agent.logChunkBytes` 立即生成，不足一块的输出最多等 200ms、换流或任务结束时生成，逐行输出的任务不会因为每行一块的开销提前用完预算；只有成功写入本地队列的块计入 Agent 侧预算。Server 按尝试分别用短事务写入：带上限条件的原子更新计费成功才写入日志块，不锁定多个尝试行；同一尝试同一序号的块是重传，视为成功，不计费也不写截断提示。日志推送连接每秒最多通知一次，期间的变化合并到下一次；执行详情抽屉每秒最多刷新一次详情，一次刷新最多读取 5 页日志，页面最多保留约 4M 字符的最近日志。

执行、日志块和告警事件按租户保留期清理：维护任务每 10 分钟运行一次，每个租户每类数据在 20 秒预算内按每批 1000 行（每批一个独立短事务）循环删除，直到删完或用完预算。单个租户每分钟最多新建 600 个执行，一个间隔最多 6000 个、新过期的也最多 6000 个，即 6 批；20 秒预算允许每批平均 3.3 秒，清理能跟上最大产生速度。预算用尽仍有积压时记录告警日志，剩余数据留到下一轮。

执行结果汇总只保存每个分片的状态、退出码和不超过 4 KiB 的输出摘要，整个汇总不超过 1 MiB，超出时后续分片只保留状态并标记 `summaryTruncated`。分片完整结果通过“执行记录 / 分片明细 / 查看结果”（`GET /admin/job-center/executions/shard-result`）按分片读取。

## 运行环境与配置边界

运行环境编码只能使用小写字母、数字、下划线和短横线。平台租户的运行环境页面会显示租户筛选和创建表单的租户选择框，编辑后不能迁移所属租户；普通租户页面不显示租户字段，Server 始终从登录上下文绑定当前租户。默认环境不可删除；存在任务、节点或其他关联数据的环境也不能直接删除。停用环境后，新的 Agent 鉴权、任务领取与调度都会失败关闭。

“任务中心 / Task Agent 配置”包含：

- 默认路由策略、阻塞策略、最大并发和受信执行开关。
- Task Agent 远程 JSON 配置。
- `diagnosticIntervalSeconds`：Agent 性能采集间隔，范围 5–3600 秒，默认 30 秒。Server 要求同一节点两次受理的上报至少相隔该间隔的一半，过密的上报被拒绝、不入库。
- `diagnosticRetentionDays`：诊断数据保留天数，范围 1–365，默认 30 天。

“Agent中心 / Agent 配置”包含：

- 自动签发客户端证书所使用的 CA、证书有效期（1–3650 天，默认 90 天）和短期一次性 Agent 接入票据。
- 敏感运行配置：按配置键选择 `plaintext` 或六种云 KMS 密文来源，并在 UI 维护 KMS 参数与云认证方式。

两处 UI 在内部维护同一条“运行环境 + Agent 类型”配置记录，但 API 和权限彼此隔离：任务中心只能修改 Task 执行字段及公开 JSON，Agent中心只能修改接入、证书和敏感字段，任一侧保存都保留另一侧字段。Agent 通过独立 `config` 通道按 revision 拉取配置。Server 在响应 `config.get` 前解密敏感配置，并只把解密后的运行值放入保留字段 `__vogoRuntimeSecrets`；Agent 不加载云 SDK，也不会收到 KMS 密文、云认证材料或 Server 根密钥。

Task Agent 会把同一 revision 中的诊断间隔、环境总并发上限、Handler/命令白名单、HTTP 限制、运行限制和运行时密钥作为一个整体校验并热更新；任一字段无效时整版拒绝并继续使用上一版。首次启动尚未成功应用一个有效 revision 时，Agent 上报零可用槽位且不领取任务。环境的 `maxConcurrency` 是 Server 对该环境全部 Task Agent 的总调度上限；单节点实际并发为“环境上限与该 Agent 二进制内置 `agent.slots` 的较小值”，不会因远程配置扩大本地安全上限。Server 每 10 分钟按租户、运行环境清理过期诊断样本：每批 1000 行、各自独立事务，删满一批就继续，每个运行环境每轮最多用 20 秒；删不完的留到下一轮并记录告警日志。

## mTLS 与 CA 配置

平台管理员在前端“Agent中心 / Agent 配置 / Gateway 服务端证书”保存完整 Server 证书链和私钥。私钥由 Agent Manager AES 根密钥加密入库且不会回显；管理 Server 即使尚未配置证书也能启动，Agent Gateway 会保持未就绪，待证书保存并校验通过后再开始监听。运行中的 Gateway 会原子热换证书，其他 Server 实例每 30 秒从共享数据库检查并加载新版本；刷新失败时继续使用上一张有效证书，监听端口的瞬时冲突或 WSS 服务异常退出也会在同一刷新周期自动重试。`agentManager.tls.certFile/keyFile` 是数据库证书尚未配置或记录暂时无法读取时的部署文件回退。

Server 只能验证上传链本身、私钥匹配和 `serverAuth` 用途，无法读取已经交付出去的 Agent 二进制。因此部署人员必须把 UI 展示的根证书 SHA-256 指纹与实际编入 Agent 模板的 `server-ca.crt` 逐字核对。用于验证和签发 Agent 客户端证书的 CA 则在同一页面按运行环境保存：

首次自建 PKI 时，可以在仓库根目录执行：

```bash
./scripts/generate-agent-pki.sh \
  --server-name scheduler.example.com \
  --dns agent-gateway.example.com \
  --ip 10.0.0.10
```

默认输出目录为 `.vogo/pki`。将 `server-fullchain.crt` 和 `server.key` 上传到
“Gateway 服务端证书”；也可以把它们配置到 `agentManager.tls.certFile/keyFile` 作为启动回退。构建 Agent 基础模板时通过
`VOGO_AGENT_SERVER_CA` 将 `server-ca.crt` 直接编入二进制，并让固定基础配置中的
`server.tls.serverName` 匹配证书 DNS SAN。将
`agent-client-ca.crt` 和 `agent-client-ca.key` 导入下面的“证书 CA”页面。
`server-ca.key` 只用于以后重新签发网关证书，不应提供给运行中的 Server 或 Agent。
脚本不会生成 Agent 客户端叶子证书；叶子证书必须继续通过自动接入流程签发。

1. 在“运行环境”创建或选择环境。
2. 在“Agent 配置 / 证书 CA”新增 CA，提交 CA 证书 PEM 和 CA 私钥 PEM。私钥只允许写入，不会在列表、详情或日志中回显。
3. 编辑该环境的 Agent 接入配置，选择自动签发 CA，并设置 1–3650 天的证书有效期。
4. 点击 Agent 配置行的“下载 Agent”，选择 OS、架构和首次接入方式。选择“一次性票据”时，Server 即时签发票据并只追加到本次下载二进制的末尾；选择“人工审批”时不追加票据。
5. Agent 启动后先读取二进制内置的共享 SaaS 地址与 Server 根 CA，再读取末尾的租户、运行环境和可选票据；随后在本地生成 ECDSA P-256 私钥和 CSR，通过 `POST /api/v1/agent/enroll` 接入。有效票据使节点直接可用；无票据则创建 `pending` 节点，必须在“Agent管理”页面批准。两种方式都只返回节点专属 Bearer Token 和客户端证书，CA 私钥与 Agent 私钥不会通过网络下发。
6. Agent 将私钥、客户端证书和节点 Bearer Token 原子写入本地数据目录，然后建立六条 mTLS WSS 通道。运行中的 Agent 会持续检查证书有效期，在续期窗口内使用同一私钥重新申请证书，原子换证后主动重连六条通道，不需要重启进程。

带票据下载会先使用无票据 footer 完整预检模板；签发后若最终构包或响应对象构造失败，Server 会补偿撤销该票据。HTTP 响应写入与数据库状态无法组成同一事务：如果安装包已构造成功、但连接在传输中断开，Server 无法可靠判断客户端是否收到文件，票据会保持有效直到被使用或自然过期。因此下载出的带票据二进制必须作为敏感交付物处理；传输失败时不能假设前一次票据已自动撤销，应先确保旧文件和传输通道受控，必要时等待其短有效期过期后再下载新包。

同一机器上的不同 Agent 类型共享稳定的 `machineId`，每个具体 Agent 实例使用独立稳定的 `agentId`；同类型部署多个实例时也必须分别持有自己的 `agentId`。默认通过共享的 `machineIdFile` 和每实例独立的 `idFile` 持久化，重启或镜像升级不得重新生成。数据库唯一身份仍是“租户 + 运行环境 + Agent 类型 + Agent ID”，`machineId` 作为主机绑定参与接入、凭证鉴权和证书身份校验。

一次性票据只保存 SHA-256 摘要，消费时原子绑定 `machineId + agentId`，不能用于创建第二个节点。已停用或撤销的节点不能借票据恢复。若 Agent 本地私钥丢失，需先删除服务端原节点记录，再以同一 Agent ID 重新接入，避免票据持有者接管已有节点身份。

如果 Server 已提交凭据签发或轮换、但响应在网络中丢失，Agent 收到旧 Bearer 的 `401` 后会使用同一私钥签名的 CSR 做一次无票据恢复；已有节点必须匹配原公钥，新身份仍只能进入 `pending`，不会绕过一次性票据或人工批准。

通用系统镜像不得包含带票据的租户成品包。批量镜像应使用无票据包，让每台克隆机器生成不同的 `machineId/agentId` 后进入 `pending` 审批；无人值守交付则为每个预批准实例分别下载一个带票据的二进制。若错误克隆同一个票据包，只有第一个成功绑定的实例会直接可用，其余实例会进入 `pending`；服务端已经原子消费票据。

CA 私钥、UI 输入的云认证材料和 `plaintext` 敏感运行值在数据库中使用 AES-GCM 加密，AAD 绑定租户、记录和用途，不能跨租户或跨记录搬用密文。用于包装这些数据库密文的 Server 根密钥只由 `VOGO_AGENT_MANAGER_AES_KEY` 或 `agentManager.encryption.aesKey` 提供，必须是 16、24 或 32 字节。它不能与被保护的认证材料放在同一数据库中，否则无法形成有效的静态加密边界。生产环境应由 Secret Manager、Kubernetes Secret 或部署平台注入该启动密钥。

“Agent 配置 / 敏感运行配置”中的 `plaintext` 指“不调用外部云 KMS”，不表示明文落库：输入值仍由 Server 根密钥加密保存。选择 `aws/gcp/azure/alibaba/tencent/huawei` 时，KMS 密文（Base64）、Key、Region 或 Vault URL，以及认证方式均在 UI 中保存；认证材料写入即加密，列表接口只返回“已配置”标记。Server 使用相应官方 SDK 解密，然后经 mTLS `config` WebSocket 下发明文运行值。

租户 UI 只允许把该租户自己的显式凭据随配置加密提交：AWS `static`；Google `credentials_json`（仅标准 token URI 的 service account）；Azure `client_secret`、`client_certificate`（证书内容直接提交，Vault URL 仅允许官方域名）；阿里云 `access_key`、`sts`、`ram_role_arn`（均使用显式 AK/SK）；腾讯云 `static`、`role_arn`（显式 SecretId/SecretKey）；华为云 `static`。所有云的自定义 Endpoint，以及默认凭据链、Profile、实例元数据、CLI、Managed/Workload/Web Identity、本地 token 文件和 Credentials URI 均不向租户开放，避免租户借用 Server IAM、读取 Server 文件或把 Server 变成 SSRF 代理。保存、测试和 `config.get` 会执行同一 allowlist；旧的不安全配置必须替换或清除后才能继续下发。AWS、阿里云、腾讯云、华为云的 region 必须是云厂商的 region 标识（小写字母和数字、以连字符分隔，如 `cn-north-4`），部分 SDK 会把 region 拼进请求域名；华为云还必须是 SDK 已知的 KMS region。

根密钥校验、认证材料解密或云 KMS 调用失败时，Server 拒绝返回该配置并让 Agent 保留上一版本，不会把密文当明文继续运行；若这是首次配置同步，Agent 保持零可用槽位。UI 的“测试”操作只验证已经保存的指定密钥，并且永不返回解密明文。

HA 根密钥轮换必须分三次滚动发布：先让所有 Server 仍以旧密钥为 primary、同时在 `previousKeys` 认识新密钥；再让所有 Server 以新密钥为 primary、同时保留旧密钥；待 Gateway 私钥、所有租户 CA 私钥和 Agent 敏感配置的旧 `keyId` 已迁移并审计为零后，最后一次发布才移除旧密钥。不能把新密钥直接替换旧值，也不能在集群实例尚未全部认识两把密钥时提升 primary。

不能直接停用仍被启用配置或有效节点证书引用的客户端 CA。轮换时先创建新 CA 并把环境配置切换过去，等待旧证书完成续签或逐个吊销，再停用旧 CA；当前版本不提供强制全部在线 Agent 立即换证的控制命令。

### 错误日志与排查

任务中心和 Agent中心在 Server 边界统一记录失败：管理 API 会记录 path、traceId、错误码和完整错误链；WSS 会记录租户、运行环境、Agent 类型、Agent ID、通道、连接、消息类型和完整错误链；网关启动、停止、控制命令泵和诊断数据清理等异步失败也会记录。云 KMS 官方 SDK 返回的 provider、错误类型、请求 ID 和被包装的原始 cause 会保留在 Server 日志中，便于按 traceId 或 Agent 连接上下文排查。

“完整错误链”只用于 Server 日志。写入前会统一脱敏密码、Bearer Token、AK/SK、云认证材料、签名、私钥、KMS 密文和 SQL 字面量；UI 和 Agent wire 仍只收到安全业务错误或通用内部错误，不会返回第三方 SDK 原文。排查时查看 `apps/server/logs/` 及部署平台采集的 Server 标准日志，不要在前端响应或 Agent 本地配置中寻找云 SDK 原始错误。

客户端证书必须包含：

`spiffe://vogo/tenant/<tenant-id>/environment/<environment-code>/machine/<machine-id>/agent/<agent-type>/<agent-id>`

Server 会同时校验租户、运行环境、机器 ID、Agent 类型、Agent ID、证书指纹、有效期、吊销状态和环境 CA。Bearer Token 会在每条业务消息前重新鉴权，因此待审核节点不能建立业务通道，节点停用、凭证轮换、证书或 CA 吊销后，已有连接也会被关闭。

节点状态与票据的约束：

- 待审核（`pending`）节点只能通过“批准”离开审核状态，启用、停用操作不接受待审核节点；不批准的节点直接删除。
- 签发一次性票据（含下载带票据安装包）除下载权限外还需要 `agent-manager:node:approve`，因为带票据的节点免审批接入。
- 删除节点时作废它使用过的票据（状态改为 `revoked`，保留使用记录），同一票据不能再建出新节点。
- 节点重新接入或证书续期不改变管理员设置的排空（`draining`）状态；排空确认回执只作用于在线、离线或排空中的节点，不会覆盖停用或吊销。

网关准入限制（网关只请求、不在 TLS 层校验客户端证书，证书在认证时按租户 CA 校验，因此认证前先做以下限制）：

- 所有接入请求（首次接入、带票据接入、证书续期）按 TCP 来源限流，默认每分钟 60 次（`agentManager.enrollment.rateLimitPerMinute`）；长连接握手按来源限流，默认每分钟 600 次（`agentManager.connection.rateLimitPerMinute`，每个 Agent 有 6 条长连接）。IPv4 按单个地址、IPv6 按 /64 计数，不信任代理转发头。
- 网关同时保持的 TCP 连接数上限默认 10000（`agentManager.connection.maxConnections`），超出的新连接在内核队列等待。接入请求体须在 30 秒内读完。
- 带当前版本号的 `config.get` 只确认版本、不解密，不受限制；需要完整下发（解密运行时密钥，可能调用 KMS）时同一节点至少间隔 10 秒，被拒绝的 Agent 在下一次 5 秒轮询时重试。
- 同时生成的 Agent 安装包最多 2 个，超出时提示繁忙；安装包就绪检查按后台高成本只读限流，模板摘要按文件大小和修改时间缓存。

## Agent 协议

当前协议头版本为 `1`。Agent 使用 TLS 1.3 mTLS，并为每种用途建立独立、可重连的 WSS 通道：

| 通道 | 主要用途 |
| --- | --- |
| `control` | 取消、排空、恢复和 ACK |
| `task` | 任务长轮询与领取 |
| `report` | 注册、心跳、启动、续租和完成结果 |
| `log` | 批量日志上报 |
| `config` | 远程配置拉取与 revision 同步 |
| `diagnostic` | 性能诊断数据上报 |

端点为 `/api/v1/agent/ws/{control,task,report,log,config,diagnostic}`，Envelope 为 `{id,type,payload,error}`。请求头包含 `Authorization`、`X-Agent-Tenant-ID`、`X-Agent-Machine-ID`、`X-Agent-ID`、`X-Agent-Type`、`X-Agent-Environment` 和 `X-Agent-Protocol-Version: 1`。通道分别拥有队列、读写循环和重连退避，日志或诊断阻塞不会占用控制通道；Server 控制命令泵也不依赖 report 心跳。

Agent 完成回调和日志会先写入容量受限的本地持久化队列。临时失败退避重放，永久拒绝或损坏条目进入 dead-letter。日志与完成输出在入队前会规范化 UTF-8、移除 NUL 并按协议字节预算截断或分块，避免不可写入 PostgreSQL 或超过 WSS 帧上限。

## 部署

Task Agent 与 Server 分别编译、分别发布；Server 不嵌入或启动 Agent。基本流程：

1. 设置 Server 的 `agentManager.enabled=true`、网关监听地址和加密主密钥来源；Server TLS 证书可使用部署文件回退，也可在管理 Server 启动后由平台管理员上传。
2. 启动 Server，在 Agent中心 UI 上传并核对 Gateway 服务端证书根指纹，再完成环境、客户端 CA、配置和证书有效期；无人值守部署使用一次性接入票据，人工审核部署则不需要票据。
3. 在“Agent 配置”按目标 OS/架构下载环境专属二进制；无需外部 Agent 配置文件。共享 SaaS WSS 地址和 Server 根 CA 已在发布时内嵌，租户、环境和可选票据位于二进制末尾。
4. 执行 `vogo-agent-task -health-check`，再启动常驻进程。首次运行会在本地数据目录生成稳定机器/Agent ID、客户端私钥/证书和节点 Token。
5. 滚动发布前在 UI 排空节点，等待运行中任务结束后再停止进程。

也可从仓库根目录使用 `scripts/vogo/vogo.sh`。直接执行或使用 `run` 时，脚本会重新编译前端并通过 GoFrame 将它嵌入编译后的 Server，同时编译当前平台的全部可执行 Agent；每个本地 Agent 会追加 `tenantId=default`、`environment=default` 且无一次性票据的 footer。构建先写入 `.dev/.build.*` 临时目录并验证，全部成功后自动按 Agent → Server 停止托管旧进程、替换本地产物，再按 Server → 健康检查 → Agent 启动，无需手动先执行 `stop`。编译失败保留旧服务与旧程序；停止失败则退出，不继续替换和启动。资源打包使用新临时文件，不会要求确认覆盖。`status/stop` 通过 `.dev/runtime` 管理进程，重启复用已有 Agent 身份和数据。本地默认生成并使用隔离的 `.dev/pki` localhost 证书；首次仍需在 Agent 配置 UI 导入并绑定客户端签发 CA。CA 尚未就绪时 Agent 会保持运行并退避重试；无票据接入成功后节点保持 `pending`，需要人工批准后才可用。`build/package` 仍执行生产构建并输出到 `dist/vogo`；生产构建应显式提供 Agent 基础配置、CA 和目标平台，发布包不包含 Server 配置、Bearer Token、CA 私钥或客户端私钥。

Gateway 服务端证书会通过共享数据库在 Server 实例间同步，但在线连接目录仍只保存在单个 Server 进程内存中。因此 Agent 网关目前是单专用节点，不提供连接层 Active-Active HA；管理页只展示当前网关进程持有的连接。若要多网关节点，需要增加共享连接目录与跨节点消息转发，或使用能保留已验证 mTLS 身份的专用网关。

## 验证与运维

```bash
cd apps/server
go test ./...

cd ../agent
go test -race ./bundle/... ./client/... ./task/...
go vet ./bundle/... ./client/... ./task/...

cd ../..
pnpm -F @vben/web-antd-vogo run typecheck
pnpm -F @vben/web-antd-vogo run build
bash scripts/tests/vogo_test.sh
bash scripts/tests/generate_agent_pki_test.sh
```

发布前还应在预发布环境分别完成两条真实闭环：一次性票据接入后节点直接可用；无票据接入后节点保持 `pending`，批准后才建立六条 WSS。随后验证创建并触发任务、滚动日志和结果、取消/重试、排空/恢复及性能诊断。同一测试机器再部署第二种 Agent，确认共享 `machineId`、独立 `agentId`；同类型多实例应使用相互隔离的安装目录。性能诊断表格使用服务端分页，趋势分析窗口最多读取最近 2000 条样本，节点对比最多同时选择 5 台，超过范围时 UI 会明确提示截断。云 KMS、SMTP、Webhook 和目标业务网络是外部依赖，单元测试不能替代真实账号与网络连通性验证。
