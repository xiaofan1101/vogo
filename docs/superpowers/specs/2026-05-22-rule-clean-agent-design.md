# 数据清洗 Agent 设计

## 当前状态

当前已经完成第一阶段拆分：

- `apps/agent` 已作为独立进程存在，具备 WebSocket client、hello、heartbeat、协议结构、并发计划和字段采集去重能力。
- `apps/server` 已提供 `/api/v1/data-integration/agent/ws` WebSocket 入口，能记录 agent 在线状态、字段采样、任务执行态、分片执行态。
- 后台已新增“规则引擎 / 执行节点”页面，可查看在线 Agent、运行任务和执行分片。
- “数据清洗”第二步已支持过滤规则，执行链路为 `过滤 -> 清洗 -> 输出`。
- “数据清洗”第一步已支持 JSON/JSON Lines 与文本表头日志两种输入格式；第二步已支持按任务配置 JSON 嵌套解析深度，默认不限制。
- “数据清洗”不再预置固定字段；新建任务通过“采样字段”读取小批量历史数据生成原始字段。
- “数据清洗”不再使用总开关；字段动作或过滤规则有配置时自动启用，没有配置时原始数据直接进入输出配置。
- “数据清洗”支持输出抽样比例，抽样发生在进入下游输出前；例如 10% 表示每 100 条最多输出 10 条。
- 清洗异常策略中的 `keep_raw` 表示清洗失败时将原始 payload 继续输出到下游，而不是只写日志。
- JSON 嵌套字段在前端按点路径展示，例如 `payload.user.profile.email`。
- Kafka 任务已支持按最新、最老、指定位点启动消费；默认消费组按任务生成，避免多个任务共用同一个消费组。
- 现有 Kafka runner、输入读取、输出分发等真实执行逻辑仍在 `apps/server/internal/service` 内，后续需要继续抽到 agent 执行层。

所以当前 agent 可以单独启动并连接 server，但还没有完整承接 Kafka/S3/HTTP/日志读取和下游输出执行。下一阶段重点是把 `rule_connectors.go`、`rule_cleaner.go`、`rule_dispatch.go` 中的执行核心抽成 server/agent 共享包，再由 agent 真正执行。

## 目标

把数据清洗拆成控制面和执行面：

- `vogo-server`：控制面，只负责后台管理、任务配置、字段模板、权限、审计、运行状态、日志聚合。
- `rule-clean-agent`：执行面，可部署多台，负责接收任务、读取输入、采集字段、执行清洗、输出数据、回传日志和指标。

核心要求：

- server 将数据清洗任务下发给 agent。
- agent 根据输入集成信息读取数据。
- agent 回传采集到的原始字段、样例、类型推断和运行日志。
- server 合并字段，前端展示合并后的字段，用于配置字段模板和清洗动作。
- 清洗配置、字段模板、输入配置、输出配置变更后，server 要实时通知 agent 更新。
- 多个 agent 可以同时跑，支持横向扩容、任务迁移和故障接管。

## 总体架构

```text
┌──────────────────────────┐
│        vogo-server        │
│  配置 / 权限 / 审计 / UI   │
│  任务调度 / 字段聚合       │
└───────────┬──────────────┘
            │ Agent API + 配置流
            │
┌───────────▼──────────────┐
│     rule-clean-agent A    │
│  Kafka/S3/HTTP/Log Reader │
│  Field Profiler           │
│  Cleaner                  │
│  Output Dispatcher        │
└──────────────────────────┘

┌───────────▼──────────────┐
│     rule-clean-agent B    │
│  同一套执行逻辑，多实例扩容 │
└──────────────────────────┘
```

server 不直接消费 Kafka/S3/日志。server 保存配置并负责调度，agent 执行任务并回传运行结果。

## Agent 与 Server 通信机制

采用 WebSocket 长连接，一步到位做双向实时通信。

原因：

- agent 一般部署在内网、容器或多机环境，agent 主动连 server 更容易穿透网络边界。
- 同一条连接上，agent 可以主动上报字段、日志、指标、checkpoint。
- server 可以实时下发任务分片、配置版本、暂停、恢复、撤销、重载等控制消息。
- 相比 SSE + HTTP POST，WebSocket 更适合实时日志流、任务控制和高频指标。
- 断线后 agent 主动重连，server 根据分片 lease 和 checkpoint 做故障接管。

### 鉴权

所有 agent WebSocket 连接使用独立鉴权，不复用后台管理员 token。

支持两种方式：

- 第一版：`Agent-Id + Agent-Token + HMAC`。
- 后续增强：mTLS，server 给 agent 证书，agent 与 server 双向认证。

请求头：

```text
GET /api/v1/data-integration/agent/ws
X-Agent-Id: agent-001
X-Agent-Token: token
X-Agent-Timestamp: 1770000000000
X-Agent-Nonce: random
X-Agent-Signature: hmac_sha256(path + timestamp + nonce + token_hash)
```

server 校验时间窗口、nonce 防重放、agent 状态和权限。

### WebSocket 消息

```text
agent.hello
agent.heartbeat
agent.fields.report
agent.logs.report
agent.metrics.report
agent.checkpoint.report
agent.config.applied
agent.config.failed

server.hello_ack
server.task.assign
server.task.revoke
server.task.pause
server.task.resume
server.task.config
server.task.stop
```

职责：

- `agent.hello`：agent 启动后注册机器、版本、能力、标签、slot 容量。
- `agent.heartbeat`：上报在线状态、负载、运行分片数、剩余 slot。
- `agent.fields.report`：上报字段采样和类型推断。
- `agent.logs.report`：上报接入日志、清洗错误、输出错误、样例。
- `agent.metrics.report`：上报吞吐、延迟、失败率、积压量。
- `agent.checkpoint.report`：上报 Kafka offset、S3 lastKey、日志 offset、HTTP cursor。
- `server.task.assign`：server 下发分片 lease 和当前配置版本。
- `server.task.config`：server 推送输入、清洗、输出、并发配置。
- `server.task.revoke/pause/resume/stop`：server 控制 agent 上的分片运行。

## 任务下发模型

server 不把整个任务只交给一台 agent。任务只是逻辑配置，真正被调度的是分片。

```text
Task 数据清洗任务
  -> Shard / WorkUnit 执行分片
  -> Lease 分片临时归属
  -> Agent Slot 执行容量
```

调度目标：

- 所有在线 agent 都可以参与同一个大任务。
- 空闲 agent 因为可用 slot 更多，会拿到更多分片。
- 单个 agent 内部继续用 worker pool 并发读取、清洗、输出。
- 大任务可以通过增加分片数和 agent 数横向扩容。

```text
agent 通过 WebSocket 上报 slot / capability
      |
      v
server 计算 shard_plan
      |
      v
server 下发 server.task.assign
      |
      v
agent 持有 task_id + shard_key + config_version 的 lease
      |
      v
agent 多 goroutine 执行 reader -> cleaner -> dispatcher
```

### 租约规则

- 同一个 `task_id + shard_key` 同时只能被一个 agent 持有。
- agent 定时续约，续约失败要停止对应任务。
- 租约超时后其他 agent 可接管。
- server 可下发 `revoke`，agent 收到后优雅停止任务。
- Kafka 任务按 partition 分片，consumer group 负责底层 rebalance，server 记录分片归属、配置版本和 checkpoint。
- S3 任务按 bucket/prefix/object/key range 分片。
- 日志任务按文件、offset range、tail shard 分片。
- HTTP 任务按分页、时间窗口、cursor、业务 key 分片。

### 三层并发

```text
跨机器并发：多个 agent 同时跑一个任务的不同分片
单机分片并发：一个 agent 同时跑多个 shard
单分片流水线并发：reader workers -> clean workers -> output workers
```

任务并发配置：

```json
{
  "parallelism": {
    "mode": "auto",
    "maxAgents": 8,
    "shardCount": 64,
    "readerConcurrency": 4,
    "cleanWorkers": 16,
    "outputWorkers": 8,
    "maxInFlight": 5000,
    "batchSize": 200
  },
  "ordering": {
    "mode": "none"
  },
  "checkpoint": {
    "mode": "after_output_success"
  }
}
```

顺序保证：

- `none`：不保证顺序，性能最高。
- `partition`：Kafka partition 内尽量保序。
- `key`：同一个业务 key 保序，不同 key 并发。
- `strict`：严格顺序，性能最低。

## 配置版本与实时更新

每个清洗任务维护一个 `config_version`。以下配置变化都会递增版本：

- 输入数据源配置变更。
- 输入任务集成参数变更。
- 字段模板变更。
- 清洗配置变更。
- 输出配置变更。
- 任务启停状态变更。

agent 持有任务时必须带着版本运行：

```json
{
  "taskId": "2057...",
  "configVersion": 12,
  "source": {},
  "integration": {},
  "fieldTemplate": {},
  "clean": {},
  "outputs": []
}
```

实时更新流程：

1. server 保存新配置并递增 `config_version`。
2. server 通过 WebSocket 下发 `server.task.config`。
3. agent 收到后校验 `config_version`。
4. 如果只改清洗/输出配置，agent 热更新内存配置。
5. 如果改输入连接、topic、bucket、groupId，agent 重启对应 reader。
6. agent 上报 `config_applied` 或 `config_apply_failed`。

WebSocket 断开时，agent 自动重连；server 按 lease 过期时间回收分片，agent 重连后可继续申请或接收新的分片。

## 字段采集与合并

字段采集由 agent 执行，server 负责聚合。

### Agent 采集内容

每条样本解析后，agent 提取字段路径：

```json
{
  "taskId": "2057...",
  "sourceCode": "risk-kafka",
  "sampleId": "event-id",
  "fields": [
    {
      "path": "payload.user.id",
      "type": "string",
      "sample": "10001",
      "count": 128,
      "nullCount": 0,
      "firstSeenAt": "2026-05-22T00:00:00Z",
      "lastSeenAt": "2026-05-22T00:01:00Z"
    }
  ]
}
```

### Server 合并规则

server 按 `tenant_id + task_id + field_path` 合并：

- `type`：多类型时标记为 `mixed`，保留类型分布。
- `sample`：只保留有限样例，敏感字段脱敏。
- `count/nullCount`：累加。
- `firstSeenAt`：取最早。
- `lastSeenAt`：取最新。
- `source`：记录字段来自 Kafka/S3/HTTP/日志和哪个任务。
- `field_hash`：按 `field_path + type` 生成，server 返回 `FieldSnapshot` 给 agent。
- `snapshot_version`：只有发现新字段或类型变化时递增；agent 本地已知字段不再重复上报。

前端“数据清洗”的清洗配置页展示：

```text
原始字段 | 推断类型 | 样例 | 字段模板映射 | 是否启用 | 清洗功能 | 输出字段 | 参数
```

这样用户可以看到真实输入字段，再决定是否套用字段模板、重命名、脱敏、转换类型、删除字段、默认值等。

### 字段模板关系

字段模板不绑定数据源。它是“目标结构”或“标准事件结构”。

数据清洗任务中：

- agent 上报真实原始字段。
- server 展示原始字段。
- 用户选择字段模板。
- 前端把原始字段映射到模板字段。
- 清洗配置保存为 `raw_field -> template_field -> clean_actions`。

## 数据流

```text
Kafka/S3/HTTP/日志
      |
      v
agent reader 读取原始数据
      |
      v
agent profiler 抽样字段并回传 server
      |
      v
agent filter 根据最新 filter_config 过滤
      |
      v
agent cleaner 根据最新 clean_config 清洗
      |
      v
agent dispatcher 输出到:
  - 规则引擎
  - Kafka
  - S3
  - Elasticsearch
  - OpenSearch
  - Splunk
  - HTTP/Webhook
  - Feishu/Lark
      |
      v
agent logs/metrics/checkpoint 回传 server
```

## 日志格式与解析深度

每个数据清洗任务的输入配置保存日志解析方式：

- `payloadFormat=json`：支持 JSON 对象、JSON 数组、JSON Lines。
- `payloadFormat=text`：支持“表头 + 数据行”的文本日志，适用于类似 AWS VPC Flow 这种空白分隔日志，也支持逗号、Tab、竖线分隔。
- `textHeader`：可手动填写表头；不填写时使用第一行非空内容作为表头。
- `textDelimiter`：控制文本字段分隔符。

清洗配置保存 `parseDepth`：

- 默认 `0` 或空值表示不限制嵌套解析深度。
- 设置为正整数后，超过深度的 JSON 对象或数组不再继续展开，作为整体 JSON 字符串或对象样例保留。
- server 读取 Kafka/S3/日志时按任务清洗配置限制 payload 展开。
- agent 字段采集时按 `maxParseDepth` 限制字段路径展开，避免深层嵌套日志把字段采样和网络上报放大。

### 字段采样

新建任务时不配置任何默认字段。用户进入清洗步骤后点击“采样字段”：

- Kafka 默认从历史数据采样，可以切换为最新数据或指定位点。
- S3 从已有对象中采样，适合长时间没有新增对象的 bucket/prefix。
- 日志文件从文件历史内容采样，可配置采样字节数。
- 采样以数量或超时时间先到为准，避免长时间阻塞。
- 已保存任务采样后，server 会把字段写入字段聚合缓存，后续 agent 上报新字段时也会自动合并并在 WebSocket ack 中返回最新字段快照。

### Kafka 起始位点与消费组

Kafka 任务配置包含：

- `groupId`：每个数据清洗任务独立消费组；为空时 server 使用 `vogo-rule-{tenantId}-{taskCode}`。
- `startMode=latest`：新消费组或重置后从最新数据开始。
- `startMode=earliest`：新消费组或重置后从最老数据开始。
- `startMode=specific`：按 `startOffset` 或 `startOffsets` 从指定位点开始，任务重启时会重置到指定 offset。

## 数据表设计

新增执行态表：

- `sys_rule_clean_agent`
  - `id`
  - `agent_id`
  - `name`
  - `version`
  - `host_name`
  - `ip`
  - `labels jsonb`
  - `capabilities jsonb`
  - `status`
  - `last_heartbeat_at`
  - `created_at`
  - `updated_at`

- `sys_rule_clean_lease`
  - `id`
  - `tenant_id`
  - `task_id`
  - `shard_key`
  - `agent_id`
  - `config_version`
  - `checkpoint jsonb`
  - `status`
  - `expires_at`
  - `updated_at`

- `sys_rule_clean_field_profile`
  - `id`
  - `tenant_id`
  - `task_id`
  - `field_path`
  - `field_type`
  - `type_stats jsonb`
  - `sample_values jsonb`
  - `count`
  - `null_count`
  - `first_seen_at`
  - `last_seen_at`

- `sys_rule_clean_config_version`
  - `id`
  - `tenant_id`
  - `task_id`
  - `version`
  - `change_type`
  - `changed_by`
  - `created_at`

已有日志表继续保留，后续可扩展字段：

- `agent_id`
- `task_id`
- `config_version`
- `raw_payload`
- `cleaned_payload`
- `field_profile_id`

## 前端功能增强

数据清洗任务建议继续采用三步：

1. 集成
   - 选择输入数据源。
   - 配置 topic、bucket、prefix、日志路径、HTTP token 等。
   - 显示 agent 可用能力，例如哪些 agent 支持 Kafka/S3。

2. 清洗
   - 第一列展示 agent 采集到的原始字段。
   - 支持刷新字段采样。
   - 支持选择字段模板。
   - 支持字段映射。
   - 支持过滤规则：条件组、AND/OR、多字段组合、常用比较/包含/正则/区间/in 操作符。
   - 支持清洗动作链。
   - 支持预览：原始样本 -> 清洗后样本。

3. 输出
   - 支持多个输出目标。
   - 每个目标有独立 topic/index/bucket/path。
   - 支持失败策略：继续、停止、重试、死信。

新增执行节点视图：

- Agent 列表：在线、离线、版本、标签、能力、运行任务数。
- 任务分配：哪个任务在哪台 agent 上跑。
- 字段采集：字段数量、最新采样时间、样例。
- 配置版本：当前版本、agent 已应用版本、失败原因。
- 吞吐指标：读取 TPS、清洗 TPS、输出 TPS、错误率、延迟。

## 高可用与安全

- agent token 加密存储，支持定期轮换。
- agent 与 server 通信必须带签名和时间戳，防重放。
- agent 只拿自己租约内的任务完整配置。
- 敏感配置下发给 agent 前由 server 解密，传输层必须 HTTPS；后续可改成 agent 本地 KMS 解密。
- 字段样例上报前 agent 应执行敏感字段脱敏，例如 password、token、secret、authorization。
- server 保存样例时再次脱敏，避免前端泄露敏感数据。
- agent 断线后租约过期，其他 agent 自动接管。
- 配置版本不一致时 agent 必须暂停旧配置输出，避免旧清洗逻辑继续污染下游。

## 可扩展能力

- Dead Letter Queue：清洗失败或输出失败的数据进入死信队列，可在后台重放。
- 回放测试：选择历史样本，用新清洗配置回放预览。
- 灰度发布：清洗配置先发布到部分 agent 或部分分区。
- 版本回滚：任务配置支持回滚到上一版。
- 采样率控制：字段采集可设置采样率，避免高吞吐场景写爆数据库。
- 背压控制：输出端慢时暂停读取或降低消费速率。
- Schema Drift 检测：发现新字段、字段类型变化、字段消失时产生告警。
- 质量规则：空值率、格式错误率、枚举异常、数值范围异常。
- 多租户配额：按租户限制任务数、agent 并发、吞吐、字段采样量。
- Agent 标签调度：任务可指定只跑在带 `region=cn`、`network=private`、`capability=s3` 的 agent 上。

## 实现顺序

1. 新增 `apps/agent` 独立进程和 WebSocket client。
2. server 新增 `/api/v1/data-integration/agent/ws` WebSocket 入口。
3. 实现 agent hello、heartbeat、字段上报、日志上报、指标上报、checkpoint 上报。
4. 实现分片调度：`task_id + shard_key + config_version` lease。
5. 增加 agent slot 调度，让空闲机器获得更多分片。
6. 抽出执行核心：reader、profiler、cleaner、dispatcher。
7. agent 内实现 reader/clean/output worker pool。
8. 增加执行态表：agent、lease、field_profile、config_version。
9. 前端清洗页接入合并字段展示和手动刷新。
10. 前端增加 Agent 执行节点视图和任务分片视图。
11. 把 server 内现有真实执行逻辑抽到 agent 运行。
