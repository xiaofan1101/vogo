# 任务中心与 Agent 管理

## 架构边界

任务中心只负责任务定义、调度、执行记录、日志、重试和告警，不再维护“执行器组”或内嵌执行器。实际执行能力由独立发布的 `apps/agent/task` 提供；通用连接、证书、配置和诊断能力归 Agent 管理模块。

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

- 任务中心：概览、任务、执行记录、日志、结果、重试、告警规则与告警投递记录。
- Agent 管理 / 运行环境：租户管理员通过租户内接口自动绑定当前租户，不接收外部 `tenantId`；平台管理员通过独立平台接口显式选择目标租户后新增、启停和删除环境。
- Agent 管理 / Agent 节点：节点注册凭证、状态、排空、连接、客户端证书签发和吊销。
- Agent 管理 / Agent 配置：按“运行环境 + Agent 类型”管理路由、阻塞策略、并发、受信执行和远程设置；同时管理环境 CA。
- Agent 管理 / 性能诊断：查看 Agent 上报的 CPU、内存、磁盘、Go 运行时、任务、队列、重连与 WSS RTT 指标。
- `apps/agent/task`：实现 command、shell、Python、Node.js、PHP、PowerShell 和 HTTP Handler，并负责租约、日志、结果、本地持久化与优雅排空。

## 任务调度

任务保存时必须选择运行环境，并可配置 Agent 标签选择器。选择器是标签键值对象；只有同环境、在线、能力匹配且标签全部匹配的 Task Agent 节点才会成为候选。任务不直接绑定节点，因此节点扩缩容后无需修改任务。

主要能力：

- Cron、固定间隔、固定延时和无自动调度；支持 `ignore`、`fire_once`、`catch_up` 过期策略。
- 手动、API、父任务和自动重试触发；API 触发使用 `requestId` 幂等。
- 单机串行、丢弃后续、覆盖之前三种阻塞策略；任务级和环境 Agent 配置级并发上限。
- first、last、round-robin、random、一致性 Hash、LFU、LRU、故障转移、忙碌转移和分片广播。
- 执行超时、租约 fencing、取消、失败重试、父子依赖、实时日志、结果聚合和进度。
- Email 与 HTTPS Webhook 告警，包含冷却、重试、状态、错误和人工重投。

脚本、命令类任务只能选择 `trustedExecution=true` 的 Task Agent 配置，并受 `job-center:job:script` 高风险权限保护。Agent 的进程工作目录约束不是完整沙箱；生产环境仍需使用低权限用户或容器限制文件系统、网络、云凭证和可执行运行时。

## 运行环境与 Agent 配置

运行环境编码只能使用小写字母、数字、下划线和短横线。平台租户的运行环境页面会显示租户筛选和创建表单的租户选择框，编辑后不能迁移所属租户；普通租户页面不显示租户字段，Server 始终从登录上下文绑定当前租户。默认环境不可删除；存在任务、节点或其他关联数据的环境也不能直接删除。停用环境后，新的 Agent 鉴权、任务领取与调度都会失败关闭。

每个运行环境的 Task Agent 配置包含：

- 默认路由策略、阻塞策略、最大并发和受信执行开关。
- `diagnosticIntervalSeconds`：Agent 性能采集间隔。
- `diagnosticRetentionDays`：诊断数据保留天数，范围 1–365，默认 30 天。
- 敏感运行配置：按配置键选择 `plaintext` 或六种云 KMS 密文来源，并在 UI 维护 KMS 参数与云认证方式。

Agent 通过独立 `config` 通道按 revision 拉取配置。Server 在响应 `config.get` 前解密敏感配置，并只把解密后的运行值合并进 `settings`；Agent 不加载云 SDK，也不会收到 KMS 密文、云认证材料或 Server 根密钥。当前 Task Agent 只动态应用诊断采集间隔；其他下发值由对应 Agent 模块的配置消费者使用。影响安全边界或执行语义的本地参数仍需修改 Agent 配置并重启。Server 每 10 分钟按租户、运行环境分批清理过期诊断样本。

## mTLS 与 CA 配置

网关 Server 证书和私钥属于进程启动依赖，仍在 `agentManager.tls.certFile/keyFile` 中配置。用于验证和签发 Agent 客户端证书的 CA 则在前端“Agent 管理 / Agent 配置”中按运行环境保存：

1. 在“运行环境”创建或选择环境。
2. 在“Agent 配置”保存该环境的 Task Agent 配置。
3. 在同页新增 CA，提交 CA 证书 PEM 和 CA 私钥 PEM。私钥只允许写入，不会在列表、详情或日志中回显。
4. 在“Agent 节点”创建节点凭证，保存一次性 Bearer Token。
5. 选择节点和 CA 签发客户端证书，立即保存一次性返回的客户端私钥。
6. 将 Bearer Token、客户端证书、客户端私钥和验证网关 Server 的 CA 证书挂载到 Task Agent，再运行 `-health-check`。

CA 私钥、UI 输入的云认证材料和 `plaintext` 敏感运行值在数据库中使用 AES-GCM 加密，AAD 绑定租户、记录和用途，不能跨租户或跨记录搬用密文。用于包装这些数据库密文的 Server 根密钥只由 `VOGO_AGENT_MANAGER_AES_KEY` 或 `agentManager.encryption.aesKey` 提供，必须是 16、24 或 32 字节。它不能与被保护的认证材料放在同一数据库中，否则无法形成有效的静态加密边界。生产环境应由 Secret Manager、Kubernetes Secret 或部署平台注入该启动密钥。

“Agent 配置 / 敏感运行配置”中的 `plaintext` 指“不调用外部云 KMS”，不表示明文落库：输入值仍由 Server 根密钥加密保存。选择 `aws/gcp/azure/alibaba/tencent/huawei` 时，KMS 密文（Base64）、Key/Region/Endpoint 和认证方式均在 UI 中保存；认证材料写入即加密，列表接口只返回“已配置”标记。Server 使用相应官方 SDK 解密，然后经 mTLS `config` WebSocket 下发明文运行值。

UI 支持的认证方式包括：AWS 默认链、静态密钥、Profile、Web Identity、AssumeRole；Google 默认 ADC 和凭证 JSON；Azure 默认链、客户端密钥、客户端证书、Workload Identity、Managed Identity、Azure CLI、Azure Developer CLI、Azure PowerShell；阿里云默认链、AccessKey、STS、RAM Role ARN、OIDC Role ARN、ECS RAM Role、Credentials URI；腾讯云默认链、静态密钥、Profile、CVM Role、Role ARN、OIDC Role ARN；华为云默认链、静态密钥、Profile、实例元数据和 Pod Identity。默认链或本机 Profile 仍依赖 Server 运行环境，但认证方式必须在 UI 明确选择。

根密钥校验、认证材料解密或云 KMS 调用失败时，Server 拒绝返回该配置并让 Agent 保留上一版本，不会把密文当明文继续运行。修改根密钥前必须先安排 CA 私钥和 Agent 敏感配置重加密；直接替换会使已有密文无法解密。

### 错误日志与排查

任务中心和 Agent 管理在 Server 边界统一记录失败：管理 API 会记录 path、traceId、错误码和完整错误链；WSS 会记录租户、运行环境、Agent 类型、Agent ID、通道、连接、消息类型和完整错误链；网关启动、停止、控制命令泵和诊断数据清理等异步失败也会记录。云 KMS 官方 SDK 返回的 provider、错误类型、请求 ID 和被包装的原始 cause 会保留在 Server 日志中，便于按 traceId 或 Agent 连接上下文排查。

“完整错误链”只用于 Server 日志。写入前会统一脱敏密码、Bearer Token、AK/SK、云认证材料、签名、私钥、KMS 密文和 SQL 字面量；UI 和 Agent wire 仍只收到安全业务错误或通用内部错误，不会返回第三方 SDK 原文。排查时查看 `apps/server/logs/` 及部署平台采集的 Server 标准日志，不要在前端响应或 Agent 本地配置中寻找云 SDK 原始错误。

客户端证书必须包含：

`spiffe://vogo/tenant/<tenant-id>/environment/<environment-code>/agent/<agent-type>/<agent-id>`

Server 会同时校验租户、运行环境、Agent 类型、Agent ID、证书指纹、有效期、吊销状态和环境 CA。Bearer Token 会在每条业务消息前重新鉴权，因此节点停用、凭证轮换、证书或 CA 吊销后，已有连接也会被关闭。

## Agent 协议

当前协议头版本为 `4`。Agent 使用 TLS 1.3 mTLS，并为每种用途建立独立、可重连的 WSS 通道：

| 通道 | 主要用途 |
| --- | --- |
| `control` | 取消、排空、恢复和 ACK |
| `task` | 任务长轮询与领取 |
| `report` | 注册、心跳、启动、续租和完成结果 |
| `log` | 批量日志上报 |
| `config` | 远程配置拉取与 revision 同步 |
| `diagnostic` | 性能诊断数据上报 |

端点为 `/api/v1/agent/ws/{control,task,report,log,config,diagnostic}`，Envelope 为 `{id,type,payload,error}`。请求头包含 `Authorization`、`X-Agent-ID`、`X-Agent-Type`、`X-Agent-Environment` 和 `X-Agent-Protocol-Version: 4`。通道分别拥有队列、读写循环和重连退避，日志或诊断阻塞不会占用控制通道；Server 控制命令泵也不依赖 report 心跳。

Agent 完成回调和日志会先写入容量受限的本地持久化队列。临时失败退避重放，永久拒绝或损坏条目进入 dead-letter。日志与完成输出在入队前会规范化 UTF-8、移除 NUL 并按协议字节预算截断或分块，避免不可写入 PostgreSQL 或超过 WSS 帧上限。

## 部署

Task Agent 与 Server 分别编译、分别发布；Server 不嵌入或启动 Agent。基本流程：

1. 设置 Server 的 `agentManager.enabled=true`、网关监听地址、Server TLS 证书/私钥和加密主密钥来源。
2. 启动 Server，在 Agent 管理 UI 完成环境、配置、CA、节点凭证和节点证书配置。
3. 从 `apps/agent/task/manifest/config/config.example.yaml` 创建私有配置，设置 WSS 地址、环境编码、Agent ID、槽位、工作目录和证书/Token 文件。
4. 执行 `vogo-agent-task -health-check -config <path>`，再启动常驻进程。
5. 滚动发布前在 UI 排空节点，等待运行中任务结束后再停止进程。

也可从仓库根目录使用 `scripts/vogo.sh build|package|run|status|stop` 一键构建和管理 Server、前端与所有可执行 Agent 模块。发布包不包含 Server 配置、Bearer Token、CA 私钥或客户端私钥。

当前在线连接目录只保存在一个 Server 进程内存中，因此 Agent 网关目前是单专用节点，不提供 Active-Active HA；管理页只展示当前网关进程持有的连接。若要多网关节点，需要增加共享连接目录与跨节点消息转发，或使用能保留已验证 mTLS 身份的专用网关。

## 验证与运维

```bash
cd apps/server
go test ./...

cd ../agent
go test -race ./client/... ./task/...
go vet ./client/... ./task/...
go build ./task

cd ../..
pnpm -F @vben/web-antd-vogo run typecheck
pnpm -F @vben/web-antd-vogo run build
bash scripts/tests/vogo_test.sh
```

发布前还应在预发布环境完成真实闭环：创建环境与 CA、签发节点 Token 和客户端证书、建立六条 WSS、创建并触发任务、查看滚动日志和结果、取消/重试、排空/恢复，以及查看性能诊断。云 KMS、SMTP、Webhook 和目标业务网络是外部依赖，单元测试不能替代真实账号与网络连通性验证。
