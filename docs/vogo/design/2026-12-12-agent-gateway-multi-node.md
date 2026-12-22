# Agent 网关多节点部署设计（2026-12-12 定稿）

Server 部署多个节点时，Agent 怎么连 Server。状态：**第八节 6 项用户已于 2026-12-12 定（都按建议）；同日按第十节实施完，本地两节点验证通过，记录见第十一节**。第六节的数字也都已由用户 2026-12-12 定：刷新周期 5 秒、停止时分批断开 5 秒是用户直接给的；过期时间 15 秒和「停止等待不到 10 秒时用它的一半」是我提的建议，用户确认采用。

## 一、名词

本文每个概念只用下面这一个名字：

| 名字 | 指什么 |
| --- | --- |
| Server 节点 | 一个运行中的 `vogo-server` 进程。多节点部署时有多个，它们共用同一个 PostgreSQL 和 Redis。注意和「Agent 节点」区分：后者是 Agent中心页面上一台 Agent 的记录（表 `shared.agent_node`）。 |
| Agent 网关 | Server 节点里给 Agent 用的 mTLS WebSocket 服务，监听配置文件的 `agentManager.address`（默认 `:8443`）。管理后台的 HTTP 端口（默认 `:8888`）是另一个服务，不在本文范围。 |
| 通道 | Agent 和 Agent 网关之间的一条 WebSocket 长连接。一个任务 Agent 同时开 6 条：`control`（下发命令）、`task`（领任务）、`report`（注册、心跳、续租、完成）、`log`（上传执行日志）、`config`（取远程配置）、`diagnostic`（性能上报和剖析文件）。6 条各自独立断线重连。 |
| 连接目录 | 记录「哪个 Agent 的哪条通道连在哪个 Server 节点上」的清单。管理后台「Agent 管理 → 连接」看到的就是它。 |
| 四层负载均衡 | 只转发 TCP、不解开 TLS 的负载均衡（如 AWS NLB、阿里云 NLB/CLB 的 TCP 监听、HAProxy `mode tcp`、Kubernetes `LoadBalancer` Service）。TLS 握手和客户端证书校验仍在 Server 节点上完成。 |
| 诊断采集结果 | 管理员在「性能诊断」里发起一次剖析采集后得到的记录和 zip 文件（CPU、内存、协程等 pprof），单个 zip 最大 32 MiB（`diagnostics.MaxFileBytes`）。 |

## 二、为什么现在要定

现在的约定写在 [apps/agent/README.md](../../../apps/agent/README.md) 的「Gateway topology」和 [任务中心](../features/system/task-center.md) 第 217 行：连接目录只存在一个 Server 进程的内存里，所以 **只能在一个专用 Server 节点上开 Agent 网关**，所有 Agent 指向这个节点，不支持网关多活。

这个约定和 2026-12-11 定下的打包方式冲突：当时线上每个环境一份配置文件，构建时将整份配置打进程序，Server 不读环境变量，也不读服务器上另放的配置。现行 `make build` 只内嵌前端，部署时统一挂载 `config.yaml`（见 [deploy/README.md](../../../apps/server/deploy/README.md)）。同一环境的所有 Server 节点因此是同一个程序、同一份配置，`agentManager.enabled` 要么全开要么全关，做不到「只在一个节点上开网关」，除非给网关节点单独再建一份环境配置、单独打一个包。

另外，专用网关节点本身是单点：它停了，全部 Agent 断开，任务无法下发，直到它恢复。

## 三、现状核对（2026-12-12 按代码）

逐项看 Agent 相关的功能在多个 Server 节点下会怎样。「多节点」指同一环境有 2 个以上 Server 节点、都开着 Agent 网关、Agent 经四层负载均衡随机连到其中一个；一个 Agent 的 6 条通道可能分别落在不同节点上。

### 已经支持多节点、不用改的

| 功能 | 现在怎么做（代码位置） | 为什么不受影响 |
| --- | --- | --- |
| 接入、换证 | `POST /api/v1/agent/enroll`（`service/agentmanager/enrollment.go`），票据、节点、证书都在 PostgreSQL | 任何节点处理结果都一样 |
| 每条消息前的鉴权 | 握手和每条业务消息都查库复核 Bearer Token、证书指纹、吊销状态（`service.go` 的 `reauthenticate`） | 不依赖本机状态 |
| 领任务、续租、完成、心跳 | `task`、`report` 通道的消息由 `TaskProvider.Handle` 写库，任务租约在库里（`service/jobcenter`） | 同一 Agent 的消息落在哪个节点都行 |
| 下发命令（取消、排空、诊断采集） | 持有 `control` 通道的节点每秒查库取待发命令（`controlLoop` → `TaskProvider.Control`），诊断采集请求在 Redis（`vogo:diagnostics:requests`） | 命令存在共享的库和 Redis 里，谁持有 `control` 谁发 |
| 远程配置 | `config.get` 按版本号查库返回（`AgentConfiguration`） | 同上 |
| 执行日志内容 | `log` 通道的日志写库（`jobcenter/agent.go` 的 `AgentLogs`） | 同上 |
| Agent 在线、离线 | 心跳写 `agent_node.last_seen_at`，调度程序把超时的标成 `offline`（`jobcenter/scheduler.go`） | 状态在库里 |
| Agent 网关的服务端证书 | 平台管理员上传后存库，各节点定时从库刷新（`gatewayCertificateRefreshLoop`） | 已在节点间同步 |
| 跨通道推送 | `sendOutbound` 只在 `Handle` 返回推送项时用，现有消息处理都不返回推送项 | 实际没有「一条通道的消息触发另一条通道推送」的情况 |

### 多节点下会出问题的

| 编号 | 功能 | 现在怎么做 | 多节点下会怎样 |
| --- | --- | --- | --- |
| P1 | 连接目录 | `Registry` 是进程内的 map（`registry.go`），管理页 `ConnectionSnapshots` 只读本进程 | 管理页只显示处理这次请求的那个节点上的连接，刷新一次可能换一批 |
| P2 | 主动断开 | 停用、删除 Agent 和换证后调 `registry.Disconnect`（`admin_node.go:146`、`:318`，`enrollment.go:436`），只断本进程的连接 | 连在别的节点上的通道不会立即断开，要等该节点下一次心跳时复核鉴权失败才断，最长一个心跳间隔（默认 25 秒） |
| P3 | 诊断采集结果 | 记录和 zip 写在本机数据目录（`library/diagnostics/store.go`，`datadir.Diagnostics`） | 管理员在节点 A 发起采集，记录建在 A 的磁盘上；Agent 的 `diagnostic` 通道连在节点 B，B 找不到记录，回报失败（`agent.profile_not_found`）。下载、列表也只看得到本机的。**现在「一个网关节点 + 多个管理节点」的部署已经有这个问题** |
| P4 | 实时日志推送 | Agent 上传日志后 `notifyExecutionLogs` 只通知本进程的推送连接（`jobcenter/log_stream.go`） | 管理员看日志的推送连接在节点 B、Agent 的 `log` 通道在节点 A 时，页面不会自动刷新。**现在多个管理节点时已有这个问题** |
| P5 | 接入前限流 | 按来源地址的握手次数、接入次数，按 Agent 的诊断上报间隔、配置下发间隔，都是进程内计数（`connection_limit.go`、`node_interval_limiter.go`） | 每个节点各算各的，N 个节点时实际上限变成 N 倍 |
| P6 | 来源地址 | 握手限流和记录的 IP 取 TCP 对端地址（`enrollmentSourceIP(request.RemoteAddr)`） | 负载均衡不保留来源地址时，所有 Agent 看起来都来自负载均衡的地址，握手限流会把全部 Agent 当成一个来源一起限住 |
| P7 | 节点停止 | 停止时一次性关掉本节点全部连接（`Stop` → `CloseAll`） | 这些 Agent 在 0.1～5 秒内（Agent 的重连退避 `reconnectMin`～`reconnectMax`）同时涌向其他节点，握手时的鉴权查库集中在几秒内 |

## 四、方案总览

```text
                    一个固定域名 agent.example.com:8443（打进 Agent 模板，现在就是这样）
                                        │
                      四层负载均衡（只转发 TCP，不解开 TLS，保留来源地址）
                  ┌─────────────────────┼─────────────────────┐
           Server 节点 1          Server 节点 2          Server 节点 3      ← 都开 Agent 网关
                  └──────────┬──────────┴──────────┬──────────┘
                        PostgreSQL               Redis
              （Agent、证书、命令、任务、     （连接目录、断开通知、日志通知、
                日志、诊断采集结果）            限流计数、诊断采集请求）
```

1. 同一环境的所有 Server 节点都开 Agent 网关，不再有专用网关节点。
2. Agent 仍只连模板里那一个地址，前面放四层负载均衡。**Agent 不用改**：它本来就是 6 条通道各自断线重连，连到哪个节点都行。
3. 不做「同一 Agent 的 6 条通道必须连同一个节点」的粘连：第三节已核对，现有消息处理都只依赖库和 Redis。
4. 补上第三节的 P1～P7，具体规则见第五节。

## 五、规则

### 5.1 连接目录放进 Redis（解决 P1）

- 每个 Server 节点在 Redis 里有一个哈希：键 `vogo:agent:connections:<Server 节点号>`，节点号用现有的雪花节点号（`server_node.node_id`，0～1023；Server 节点表 2026-12-12 由 `server_node_lease` 改名，见 [Server中心与本地主密钥同步](2026-12-12-server-center.md)）。
- 哈希的一个字段是一条通道连接，字段名是连接编号，值是 JSON：租户、运行环境、Agent 类型、Agent ID、机器 ID、通道、连接时间、最后收到消息的时间、对端地址、证书指纹。不存 Token、证书原文或任何密钥。
- 写入：每个节点每 5 秒把本节点全部连接整份重写一遍（含「最后收到消息的时间」）：先写临时键、设过期时间 15 秒，再改名成正式键，读的一方不会读到写了一半的清单。新建立和已断开的连接最多 5 秒后在页面上出现或消失。实施时去掉了草案里「建立时 HSET、断开时 HDEL」的逐条写入：它和整份重写会互相覆盖，大批重连时还多出每秒上千次写入，而 5 秒的延迟已经是用户定下的刷新周期。整份重写也让 Redis 重启或主从切换丢了数据后，下一次刷新就能补全。节点崩溃后没人续期，15 秒内它的整个哈希自动消失；节点正常停止时直接删掉它的哈希。
- 读取：管理页先从 `server_node` 取租约有效的节点号，再逐个 `HGETALL`，按租户过滤后合并。同一 Agent 的同一通道同时出现在两个节点上时（旧连接还没超时），两条都显示，按连接时间新的排前面，并标出所在节点。
- 本进程内的 `Registry` 保留，用来在本节点上发消息和断开；Redis 里的只是给人看的副本。

2026-12-22 起按 Agent 存取：哈希的一个字段是一个 Agent，字段名是「租户:Agent 节点编号」，值是这个 Agent 在本节点上的全部通道连接；管理页先查出当前一页的 Agent，再用 `HMGET` 只取这些 Agent 的字段，不再读回全部连接。节点名不写进 Redis，读取时按 `server_node` 显示成「名称 #节点号」。写入周期、过期时间和多条连接的显示规则不变。

### 5.2 断开通知（解决 P2）

- 停用、删除 Agent、换证后，处理请求的节点除了断开本机连接，再往 Redis 发布订阅频道 `vogo:agent:disconnect` 发一条消息：租户、运行环境、Agent 类型、Agent ID、原因。
- 每个开着 Agent 网关的节点都订阅这个频道，收到后断开本机上这个 Agent 的全部通道。
- 兜底：Redis 发布订阅不保证送达（订阅端正在重连时会丢消息）。丢了也没关系，现有的心跳复核（每个心跳间隔查一次库，默认 25 秒）仍会把已停用、已吊销的连接断掉。

### 5.3 诊断采集结果放共享存储（解决 P3，存哪里见第八节 D3）

- 诊断采集结果（记录和 zip）不再写本机磁盘，改存 PostgreSQL（D3）：记录在 `shared.diagnostic_capture`，zip 按 256 KiB 切片存在 `shared.diagnostic_capture_chunk`（Agent 回传本来就是 256 KiB 一片，逐片插入，不在一个 `bytea` 上反复追加）。两张表都是带 RLS 的租户表。
- 发起采集时记录随请求事务提交后才把请求交给对象领取，避免别的节点上的对象先领到请求却读不到记录。
- 采集请求队列已经在 Redis，不用改。
- Server 自己的性能诊断（对某个 Server 节点采集）也用同一个存储：采集仍在目标节点上进行，结果写共享存储，管理员在哪个节点都能列出和下载。
- 现有的过期清理改成清共享存储。

### 5.4 实时日志通知跨节点（解决 P4）

- Agent 上传日志后，除了通知本进程，再往 Redis 发布订阅频道 `vogo:job:execution-log` 发一条消息：租户、执行编号。
- 每个节点订阅该频道，收到后调用本进程现有的 `logStreams.notify`。页面收到通知后仍按现有逻辑重新拉取日志，且现有的「最短间隔合并」（`executionLogSnapshotMinInterval`）不变。
- 消息丢了只影响自动刷新的及时性，日志内容在库里，不会丢。

### 5.5 限流按全局算（解决 P5，见第八节 D5）

- 按来源地址的握手次数、接入次数改用现有的 Redis 限流（`library/ratelimit`）：Redis 不可用时它会退回本进程计数，这个行为不变。
- 按 Agent 的诊断上报间隔、配置下发间隔改用 Redis 的 `SET key NX PX <间隔毫秒>`：设置成功表示可以受理。
- 「最大连接数」（后台「系统配置 → Agent中心」，默认 10000）仍按每个 Server 节点各自计：它保护的是单个进程的内存和文件句柄，不是全局配额。

### 5.6 来源地址（解决 P6，见第八节 D4）

负载均衡必须把 Agent 的真实地址带给 Server 节点，有两种做法：

- 负载均衡本身保留来源地址：多数云厂商的网络型负载均衡可以开启「保留客户端地址」（具体看所用产品的说明）；Kubernetes 的 `LoadBalancer` Service 设 `externalTrafficPolicy: Local`。Server 不用改。
- PROXY protocol v2：负载均衡在每条 TCP 连接开头加一段头，写明真实地址。Server 的 Agent 网关要加一个配置项「接受 PROXY 头」，开了以后只认来自负载均衡地址的连接带的头。

### 5.7 节点停止时分批断开（解决 P7）

- 停止时先停止接受新连接（关闭监听端口，负载均衡的健康检查随之失败，不再转发新连接过来）。
- 再把本节点的连接在 5 秒内均匀断开，剩下的停止等待时间（后台「Agent中心 → 停止等待」，默认 10 秒）留给收尾。停止等待设得不到 10 秒时，改用停止等待的一半，保证断开在停止等待内完成。
- 滚动发布前仍按现有做法在 UI 排空 Agent 不是必须的：通道断开后任务租约在库里，Agent 重连到别的节点后续租即可。

### 5.8 以后的开发约束

- Agent 网关里不能依赖「同一 Agent 的另一条通道也连在本节点」。要推给 Agent 的东西一律先写库或 Redis，由持有对应通道的节点去取（现在的 `control` 就是这样）。
- `sendOutbound` 现在没有调用方产生推送项。实施时删掉它和 `Handle` 返回值里的推送项，避免以后有人按单节点的假设用它。

## 六、数字及来历

| 数 | 量的是什么 | 为什么是这个数 | 改大、改小的后果 | 谁定的 |
| --- | --- | --- | --- | --- |
| 5 秒 | 连接目录的刷新周期 | 管理页上「最后收到消息的时间」最多滞后 5 秒。每次整份重写：每节点 1 万条连接约 1 万个字段、约 2 MB，即每节点约 2 MB ÷ 5 秒 = 0.4 MB/秒 | 改小：Redis 写入更多；改大：页面更旧，过期时间要跟着加大 | 用户定的（2026-12-12） |
| 15 秒 | 连接目录在 Redis 里的过期时间 | 3 × 5 秒：连续两次刷新失败（如 Redis 抖动约 10 秒）也不会误删；节点崩溃后最多 15 秒从页面消失。只用 2 倍（10 秒）时，一次刷新失败再加一点时间偏差就会误删 | 改小：抖动时容易误删正常节点的连接（下一次成功刷新会整份补回）；改大：崩溃节点的连接在页面上残留更久，和它们重连到新节点后的连接重复显示更久 | 用户确认采用（2026-12-12） |
| 25 秒 | 断开通知丢失时的最长断开延迟 | 就是现有的「心跳间隔」默认值（`agentManager.pingIntervalSeconds`，后台可改 5～300 秒），心跳时复核鉴权 | 沿用现值，不在本方案里改 | 现有配置 |
| 0.1～5 秒 | Agent 断线后重连的等待时间 | Agent 模板里的 `reconnectMin: 100ms`、`reconnectMax: 5s`，带随机抖动 | 沿用现值 | 现有配置 |
| 5 秒 | 节点停止时把连接分批断开所用的时间 | 停止等待默认 10 秒：5 秒断开，5 秒收尾 | 其他节点每秒收到的重连约为「本节点连接数 ÷ 5」，见第七节；分批时间固定后，调大停止等待不再降低这个峰值 | 5 秒用户定的；「停止等待不到 10 秒时用它的一半」用户确认采用（都在 2026-12-12） |
| 600 次/分钟 | 每个来源地址的握手上限（现有配置，默认值） | 现有注释：一个任务 Agent 6 条通道，600 次允许同一出口地址后约 100 个 Agent 在一分钟内全部重连 | 改成全局计数后，这个数不再随节点数放大。共用出口的 Agent 超过 100 个时要调大，算式见第七节 | 现有配置 |

## 七、边界情形

**同时重连有多快、压力多大。** 设一个环境 3 个 Server 节点，各连 1 万条通道（约 1667 个 Agent）。

- 节点正常停止（5.7）：1 万条通道在 5 秒内均匀断开，剩下 2 个节点每秒合计收到约 10000 ÷ 5 = 2000 次握手，每次握手查库鉴权（Agent、证书、吊销状态几条查询）。分批时间固定 5 秒，这个峰值只随单个节点的连接数变：每节点 3 万条就是 6000 次/秒。
- 节点崩溃：没有分批，1 万条通道在 0.1～5 秒内一起重连，约 2000 次/秒，持续约 5 秒。这是本方案下最差的情况，数据库要能扛住这几秒。
- 共用出口地址的 Agent：如果 1000 个 Agent 在同一个公网出口后面，且全部要重连（例如只有一个 Server 节点时它重启），需要 1000 × 6 = 6000 次握手；按全局 600 次/分钟算要 10 分钟才能全部连上。这种部署要把「每来源每分钟握手次数」调到至少 6000。多节点时一次只有一个节点的 Agent 重连，压力按 1/N 摊开。

**同一通道在两个节点上各有一条连接。** Agent 网络闪断后重连到了节点 B，节点 A 上的旧连接要等读超时（默认 75 秒）才发现。这段时间里：

- `control` 通道两个节点都会下发同一条命令。现有的「每个心跳间隔重发直到应答」本来就会重复下发，Agent 已能处理：排空、恢复、取消重复执行结果相同（`apps/agent/task/internal/agent/manager.go`），剖析采集按命令编号去重（`internal/profiling/worker.go`），不是新问题。
- 连接目录会显示两条，按 5.1 的规则排序显示。

**负载均衡把 6 条通道分到不同节点。** 正常情况，不影响功能（第三节已核对）。

**Redis 不可用。**

- Agent 的连接和任务不受影响：鉴权、任务、命令都在 PostgreSQL。
- 管理页的连接列表读不出来，显示「暂时无法读取连接目录」，不显示成「没有连接」。
- 断开通知、日志通知会丢失：断开靠心跳复核兜底（最长 25 秒），日志页靠手动刷新。
- 限流退回各节点自己计数（现有行为）。
- 诊断采集请求本来就在 Redis，发起采集会失败（现有行为）。

**PostgreSQL 不可用。** Agent 握手和所有消息都要查库，全部失败，和现在一样。

**只有一个 Server 节点。** 方案完全兼容：连接目录、发布订阅都只有一个节点参与，行为和现在一致，只是多了几次 Redis 读写。

**已知弱点。**

- 节点崩溃时的瞬时重连没法分批，只能靠数据库扛住几秒的握手鉴权高峰。
- 停止时分批断开的时间固定 5 秒，单节点连接很多时重连峰值也跟着高，要降峰只能改代码里的这个值。
- Redis 发布订阅会丢消息：丢了只影响断开和日志刷新的及时性，有心跳复核和手动刷新兜底，不影响数据正确性。

## 八、决定

2026-12-12 用户回复「都按建议」，下表 6 项都按「决定」一列执行。

| 编号 | 问题 | 选项 | 决定及理由 |
| --- | --- | --- | --- |
| D1 | Agent 怎么找到 Server 节点 | ① 一个域名 + 四层负载均衡；② 一个域名解析出多个 Server 节点地址（DNS 轮询），不用负载均衡 | 定①。②也不用改代码，但 Agent 连到哪个节点由 DNS 缓存决定，分布不均；某个节点宕机后，DNS 记录没删前会有 Agent 先连它失败再试下一个。①是前提，下面 D4 才有意义 |
| D2 | 哪些 Server 节点开 Agent 网关 | ① 同一环境全部开；② 单独一组网关节点 | 定①。②要给网关节点另建一份环境配置、单独打包和发布，管理节点和网关节点的版本还要保持一致 |
| D3 | 诊断采集结果存哪里 | ① PostgreSQL（新表存记录，zip 用 `bytea`）；② 对象存储；③ 配置了对象存储（非本地磁盘）就用对象存储，否则用 PostgreSQL | 定①。PostgreSQL 一定存在，单个文件最大 32 MiB，有过期清理，量可控。②不行：平台的存储可以配成「本地磁盘」，那样还是各节点各存一份。③多一套分支，等真遇到库的容量问题再说 |
| D4 | 负载均衡怎么带真实来源地址 | ① 要求负载均衡保留来源地址，写进部署文档，Server 不改；② Server 支持 PROXY protocol v2，加配置项 | 定①：先要求负载均衡保留来源地址，Server 不改；以后用的负载均衡做不到时，再加② |
| D5 | 接入前的限流按什么范围算 | ① 全局（Redis）；② 维持每个节点各自算 | 定①。②的实际上限随节点数变，加节点等于放宽限流，配置的数字失去意义 |
| D6 | 停用、吊销 Agent 后多快断开 | ① Redis 发布订阅立即通知 + 心跳兜底；② 只靠心跳复核，最长 25 秒 | 定①。改动小（一个频道、一个订阅），停用和吊销是安全操作，应该立即生效 |

## 九、不做的方案和原因

- **七层网关解开 TLS、把 Agent 身份放在请求头里转发**（如 Envoy、Nginx 校验客户端证书）：客户端 CA 是按租户、按运行环境在后台动态配置的，七层网关要同步这些 CA 和吊销状态，还要让 Server 信任网关加的头，多一个需要保护的信任环节，收益只是把 TLS 握手挪出 Server。
- **按 Agent 粘到固定节点**（如按 Agent ID 一致性哈希）：需要七层能力或 Agent 先查询再连接；第三节已核对现有功能不需要粘连。
- **Agent 内置多个网关地址、自己轮换**：要改 Agent 模板和配置格式，四层负载均衡已经解决同样的问题。

## 十、实施步骤与完成条件

1. Redis 连接目录和管理页读取（5.1），删 `sendOutbound` 的推送项（5.8）。
2. 断开通知（5.2）、实时日志通知（5.4）。
3. 诊断采集结果改存共享存储（5.3，按 D3）。
4. 限流改全局（5.5，按 D5）、节点停止分批断开（5.7）、来源地址（5.6，按 D4）。
5. 文档：改 [apps/agent/README.md](../../../apps/agent/README.md) 的「Gateway topology」、[任务中心](../features/system/task-center.md) 第 217 行的单网关说明、[deploy/README.md](../../../apps/server/deploy/README.md) 加负载均衡要求。

完成条件：本地用两个 Server 节点（不同端口、同一个库和 Redis）加一个 HAProxy `mode tcp` 做四层负载均衡，验证以下各项都正常：

- 任务 Agent 接入、领任务、日志实时刷新；
- 在另一个节点上停用 Agent 后立即断开；
- 管理页看到两个节点上的全部连接；
- 跨节点发起诊断采集并下载结果；
- 停掉一个节点后，Agent 在 5 秒内连到另一个节点，运行中的任务续租成功、正常结束。

每一项都有对应的自动化测试。

## 十一、实施记录（2026-12-12）

### 本地两节点验证

两个 Server 节点（HTTP 18888/18889、网关 18443/18444，同一个一次性库和同一个 Redis）前面放一个四层转发：没有装 HAProxy，用一段 Go 写的 TCP 转发代替，按连接轮流转给两个网关、不解开 TLS，某个网关停了就转给下一个，效果等同 HAProxy `mode tcp` 加健康检查。任务 Agent 连转发地址，6 条通道分散在两个节点上。结果：

| 完成条件 | 结果 |
| --- | --- |
| 任务 Agent 接入、领任务、日志实时刷新 | 通过。日志写在 A 节点的 `log` 通道上，B 节点上的订阅每行都在约 5 毫秒内收到通知 |
| 在另一个节点上停用 Agent 后立即断开 | 通过。在 B 节点停用，A、B 两个节点上的通道在同一毫秒断开 |
| 管理页看到两个节点上的全部连接 | 通过。从 A、B 两个节点读到的连接一样，都标明所在节点 |
| 跨节点发起诊断采集并下载结果 | 通过。`diagnostic` 通道在 B 节点时，从 A 发起、从 B 发起都完成，两个节点都能下载 |
| 停掉一个节点后，Agent 在 5 秒内连到另一个节点，运行中的任务续租成功、正常结束 | 通过。20 秒的 shell 任务跑到第 4 秒时给持有 `report` 通道的节点发 SIGTERM：该节点在 0、1.67、3.34 秒分批断开 3 条连接后退出，Agent 随即连到另一个节点，续租和完成上报都走另一个节点，任务只用了 1 次尝试、20 行日志齐全、成功结束；停掉的节点的连接目录随即删除 |

自动化测试：连接目录（`TestConnectionDirectoryRoundTripOnRedis`、`TestSnapshotsGroupAgentsPerServerNode`、`TestConnectionSnapshotsRequireAllDataScopePostgres`）、断开通知（`TestDisconnectEventClosesTheAgentOnThisNode`）、跨节点事件（`TestSubscribeDeliversOtherNodesEventsOnRedis`、`TestExecutionLogEventsFromOtherNodesReachLocalSubscribers`）、全局限流（`TestHandshakeAllowanceIsSharedAcrossGatewayInstances`、`TestAllowKeyMinimumIntervalOnRedis`）、诊断结果入库（`internal/library/diagnostics/store_pg_test.go`）、分批断开（`TestRegistryClosesConnectionsGradually`、`TestConnectionDrainPeriodFitsTheShutdownWait`）。「停节点后任务续租」没有单独的自动化测试：租约、尝试状态都在库里，换节点不改变它们，只做了上面的本地验证。

### 验证中发现并已修的问题

- **Agent 报不了剖析结果**（原有问题，和多节点无关）：Agent 传输层把以 `.result` 结尾的类型留给响应，而采集结果的消息类型叫 `diagnostic.profile.result`，一发就被本地拒绝，记录一直停在「采集中」。两端改名为 `diagnostic.profile.finish`；Agent 的传输层导出 `IsResponseType`，测试 `TestRequestMessageTypesAreNotMistakenForResponses` 检查 Agent 发出的每种请求类型都不会被当成响应。
- **请求遥测聚合写入死锁**：每个节点按 map 的随机顺序逐行写同一分钟的聚合桶，两个节点同时写时按相反顺序锁行，PostgreSQL 判定死锁、整批进重试队列。改为按唯一键排序后再写（`TestConcurrentNodesFlushOverlappingBucketsWithoutDeadlockPostgres`）。
- **配置确认和取任务死锁**：取任务先锁 Agent 节点、再锁配置；配置通道确认配置版本时先锁配置、再改节点。同一 Agent 的两条通道同时到达就死锁，多节点时这两条通道通常在不同节点上，更容易碰到。配置确认改为只读已提交的配置、不锁配置行（`TestConfigurationAcknowledgementFollowsTheTaskPollLockOrderPostgres`）。

### 验证中发现、随后修复的问题

- **Agent 重启后一直是「排空中」**（原有问题）：Agent 正常停止时报 `draining`，Server 把它存成「排空中」；Agent 重启后报的是不排空，但 Server 分不出这是管理员要求的排空还是 Agent 自己停机时的排空，一律保留，节点从此领不到任务，要管理员手动点「恢复」。改为在 `agent_node.drain_requested` 单独记「管理员要求排空」：注册、心跳和下发排空命令都看这个字段，Agent 自己报的排空只在本次进程内有效；排空回执迟于管理员「恢复」到达时也不再把节点写回排空中。测试见 `apps/server/internal/service/agentmanager/node_drain_pg_test.go`。
- **Agent 日志里的错误显示成 `{}`**（原有问题）：`apps/agent/task/internal/logging` 把普通 `error` 原样放进结构化字段，GoFrame 输出 JSON 时变成空对象，看不到原因。改为把错误写成它的文字（`TestErrorFieldsAreLoggedWithTheirMessage`）。

### 验证中发现、随后另做设计的问题

- **本地主密钥要分发到每个节点**：用「本地主密钥」时，每个节点的主密钥目录都要有同一个主密钥文件，缺的节点解不开 CA 私钥等密文。2026-12-12 新增「Server中心 → 节点管理」，由管理员手动从持有它的节点同步，切换前检查每台在线节点都持有，见 [Server中心与本地主密钥同步](2026-12-12-server-center.md)。
