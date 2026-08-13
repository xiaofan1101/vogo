# 任务中心

## 架构与功能边界

任务中心由 Vogo Server 控制面、通用 Agent Manager 网关和独立的 `apps/agent/task` 执行面组成。Server 负责持久化调度、路由、租约、重试、日志、告警与权限；任务 Agent 主动连接专用 mTLS WSS 网关，Server 不需要反向连接 Agent。`apps/agent` 是可扩展工作区，后续 Agent 类型作为 `task` 的同级目录独立开发和发布，并复用 `apps/agent/client` 的网关客户端和传输协议。

```mermaid
flowchart LR
  UI[任务中心 Web] -->|管理 API| Server[Vogo Server]
  Trigger[外部触发方] -->|Bearer API| Server
  Server --> DB[(PostgreSQL)]
  Agent[Vogo Task Agent] -->|mTLS WSS control| Gateway[Agent Manager]
  Agent -->|mTLS WSS task| Gateway
  Agent -->|mTLS WSS report| Gateway
  Agent -->|mTLS WSS log| Gateway
  Gateway --> Server
  Server -->|SMTP 或 HTTPS| Alert[告警接收方]
```

已实现的主要能力：

- Cron、固定间隔、固定延时和无自动调度；支持 `ignore`、`fire_once`、`catch_up` 过期策略。
- 手动、API、父任务和自动重试触发；触发请求通过 `requestId` 幂等。
- 单机串行、丢弃后续、覆盖之前三种阻塞策略；任务级和执行器组级并发上限。
- first、last、round-robin、random、一致性 Hash、LFU、LRU、故障转移、忙碌转移和分片广播路由。
- 执行超时、租约 fencing、取消、失败重试、父子依赖、实时日志和执行进度。
- 执行器组、Agent 注册/凭证轮换/启停/排空/恢复/删除，以及在线状态和槽位管理。
- Email 与 HTTPS Webhook 告警，包含冷却、重试、投递状态、Webhook SSRF 防护和 SMTP TLS。
- HTTP、command、shell、Python、Node.js、PHP、PowerShell Handler。脚本和命令只能保存到受信执行器组，并受独立高风险权限保护。

任务中心不是通用数据工作流平台：当前父子条件用于轻量依赖，不提供可视化 DAG、数据集成、Java Bean/GLUE 或 Kubernetes 工作流编排。旧 `sys_cron` 继续承载 Server 内部维护任务，不自动迁移到任务中心。

## 数据、租户与权限

任务表位于租户数据 schema；shared 模式使用强制 PostgreSQL RLS，isolated 模式使用租户 `search_path`。Server 启动会先幂等升级 shared 和已有 isolated schema，再启动调度循环。Agent 和 API 触发定位表只在 `public` 保存不可执行的租户/记录定位信息，完整凭证仅展示一次，业务表只保存哈希。

任务列表、执行快照、重试和告警规则遵守部门数据范围。执行器组与 Agent 没有部门归属，因此其管理接口只允许全数据范围用户。脚本任务和受信执行器组还要求 `job-center:job:script`。租户停用、过期或处于宽限期后，公开 Agent 与 API Trigger 凭证会立即拒绝认证，不会继续领取、启动或续租任务。菜单、按钮权限、默认平台角色和租户套餐菜单需要一起授权；既有非平台租户在套餐加入任务中心菜单后，应执行一次套餐菜单同步。

任务 Handler 参数、API 触发审计参数、告警接收地址和执行快照中的 Handler 参数使用独立 AES-GCM 密钥加密存储。AAD 绑定租户、业务记录和用途，跨租户备份恢复会先按源租户解密，再按目标租户与新 ID 加密。操作日志默认启用任务中心模块，但会递归脱敏脚本、Header、环境变量、Token、参数、输出和日志内容。

## Server 部署配置

开发配置位于 `apps/server/manifest/config/config.yaml` 的 `jobCenter` 节。生产环境必须通过 Secret/KMS 注入 `VOGO_JOB_CENTER_AES_KEY`，内容必须恰好为 16、24 或 32 字节；配置文件的 `jobCenter.configAesKey` 仅作为本地开发回退。所有 Server 实例必须使用同一密钥。

不能直接替换生产密钥：启动时会读取并回填旧明文数据，错误密钥会使认证标签校验失败并阻止任务中心启动。密钥轮换应保留旧密钥、离线完成解密与重新加密、验证备份恢复后再同时切换所有实例。租户备份包含密文，因此恢复时也需要对应密钥。

跨租户恢复不会复制可用凭证：任务 API 触发会被关闭并清空 Token，Agent 会保留为不可认证的 `pending` 记录，且不会创建 public locator。为避免克隆数据立即产生外部副作用，恢复后的任务和告警规则全部停用、活动执行归一为已取消并清除租约、历史告警事件也不会重新投递。恢复完成后必须人工复核任务、接收地址与执行器组，再重新签发任务 API 与 Agent 凭证并按需启用；源租户凭证不能用于目标租户。

关键运行参数：

- `schedulerIntervalMs`、`schedulerBatchSize`：调度扫描间隔和单租户批量上限。
- `misfireGraceMs`、`misfireCatchUpLimit`：正常迟到宽限和补偿次数上限。
- `leaseSeconds`、`heartbeatTimeoutSeconds`、`longPollTimeoutSeconds`：执行租约、Agent 离线判定和单次 `task.poll` 等待上限（请求承载在长期 WebSocket 上）。
- `logChunkMaxBytes`、`terminalLogGraceSeconds`：日志块限制和终态后本地日志冲刷窗口。
- `cleanup.*`：清理周期、单租户批量，以及日志、终态执行和终态告警投递记录的保留天数。清理使用租户事务和 `SKIP LOCKED`，不会删除运行中执行、待投递或仍可重试的告警。
- `alert.*`：告警批量、退避、超时、响应上限、重定向以及 SMTP TLS 配置。

启动任务中心的 schema 升级、加密回填或配置校验失败时，Server 会失败退出，避免在部分升级或无法解密的状态下继续调度。

## Agent 部署

Agent 工作区和任务执行器的完整配置、容器说明见 `apps/agent/README.md` 与 `apps/agent/task/README.md`。基本步骤：

1. 在“任务中心 / 执行器管理”创建执行器组和 Agent 凭证。
2. 将一次性 Bearer Token 放入 `VOGO_AGENT_BEARER_TOKEN` 或权限为 `0600` 的挂载文件。
3. 从 `apps/agent/task/manifest/config/config.example.yaml` 创建私有配置，设置 WSS 网关 URL、Agent ID、执行器组、槽位（1–1000）、工作目录和启用 Handler，并挂载客户端 CA/证书/私钥。
4. 运行 `vogo-agent-task -health-check`，再启动常驻进程；滚动发布前先从管理端排空 Agent。

Agent 通信强制使用 TLS 1.3 双向认证，同时保留 Bearer 作为租户与 Agent 记录的第二层身份绑定。当前协议头版本为 `3`；`X-Agent-Protocol-Version` 不匹配时会在业务鉴权前快速拒绝。客户端证书 URI SAN 必须是 `spiffe://vogo/tenant/<tenant-id>/agent/<agent-type>/<agent.id>`，同时绑定租户、Agent 类型与 Agent ID；Task Agent 的 `<agent-type>` 固定为 `task`。四条独立连接为 `control`（控制命令）、`task`（任务领取）、`report`（心跳、租约和结果）与 `log`（批量日志）。Server 在 control 连接上运行独立命令泵，即使 report 处理阻塞，取消、排空和恢复命令仍可下发；日志通道拥塞也不会占用控制通道。注册响应会下发当前有效日志块上限，Agent 的 `logChunkBytes` 超过该值或协议 65536 字节上限时会拒绝启动。Agent 完成回调和日志都先写入受限容量的本地持久化队列；临时网络失败按退避重放，永久拒绝进入 dead-letter，避免占用执行槽位。

从旧 HTTP Agent 升级到本版本属于中断式切换：旧 `/api/v1/job/v1/agent/*` 接口已移除，必须同步升级 Task Agent。启用 WSS 网关前，应先排空旧 Agent，并检查既有 Agent ID 满足 `^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`。历史版本允许创建的中文、空格或其他不合规 ID 无法通过 v3 握手，也不能通过轮换凭证修改；需要删除该 Agent 记录后以合规 ID 重新创建、签发凭证和五段 SPIFFE 证书，再启用网关。如果已经使用过不含 Agent 类型的 v3 预览版证书，也必须按新 URI SAN 重新签发。

当前连接目录保存在单个 Server 进程内存中，因此本版本只支持一个专用 Agent 网关入口：仅在一个 Server 节点启用网关监听，并让所有 Agent 直连该稳定地址；“Agent 管理”页只展示这个网关节点持有的连接。不要直接把四条端到端 mTLS 连接放到普通多节点负载均衡后面：L4 无法读取 `X-Agent-ID`，常规 L7 终止 TLS 又会替换 Server 需要校验的 Agent 证书。本版本不提供 Agent 网关 Active-Active HA；要实现它，需要 Redis、NATS 等共享连接目录与跨节点转发，或能保留已验证 Agent 身份的专用 mTLS 网关。

脚本工作目录约束不是完整沙箱。生产 Agent 应使用独立低权限用户或容器，只挂载专用 workspace，并限制文件系统、网络、云凭证和可执行运行时。`command` 默认拒绝未列入 `handlers.allowedCommands` 的程序；HTTP Handler 默认拒绝私网、回环、链路本地、云元数据和其他特殊地址，确需访问的内部网段必须显式加入 `http.allowedCidrs`。

## 公共协议

- 外部触发：`POST /api/v1/job/v1/trigger`，使用任务 API Bearer Token 和稳定的 `requestId`。
- Agent：mTLS WSS `/api/v1/agent/ws/{control,task,report,log}`，Envelope 为 `{id,type,payload,error}`。
- 管理端：`/api/v1/admin/job-center/*`，使用后台登录、租户、菜单权限和部门数据范围中间件。

所有公开协议中的数据库 ID 和租约令牌按 JSON 字符串传输，避免 JavaScript 64 位整数精度丢失。触发 `params` 只作为加密审计数据保存，绝不会覆盖任务定义中的脚本、命令、URL、Header、环境变量或工作目录。分片广播为进程 Handler 注入不可覆盖的 `VOGO_TASK_SHARD_INDEX/TOTAL`，为 HTTP Handler 注入 `X-Vogo-Shard-Index/Total`。

## 验证与运维

发布前至少执行：

```bash
cd apps/server
go test ./...
VOGO_RUN_DB_TESTS=1 go test -p=1 ./internal/integration ./internal/service ./internal/service/jobcenter -count=1

cd ../agent
go test -race ./client/... ./task/...
go vet ./client/... ./task/...
go build ./task
```

前端执行任务中心定向单测、应用 typecheck 和生产构建。还应在预发布环境完成一次真实闭环：创建 Agent 凭证、注册 Agent、创建任务、触发、查看滚动日志与结果、取消/重试、排空/恢复，并验证 Email/Webhook 接收端。SMTP、Webhook 和目标业务网络属于外部依赖，单元测试不能替代真实连通性检查。
