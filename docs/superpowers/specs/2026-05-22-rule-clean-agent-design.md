# 数据清洗 Agent 设计

## 当前状态

当前 `rule-clean-agent` 还没有被拆成独立进程。真实执行逻辑仍在 `apps/server` 内：

- 常驻 Kafka runner：`internal/service/rule_ingest_runner.go`
- 输入读取、清洗、输出、checkpoint：`internal/service/rule_connectors.go`
- 字段清洗流水线：`internal/service/rule_cleaner.go`
- 输出分发：`internal/service/rule_dispatch.go`
- server 启动 runner：`internal/cmd/cmd.go`

所以当前不能单独启动一个 `rule-clean-agent`。这些 service 代码可以复用，但还需要抽成执行层、增加 agent/server 通信协议、增加 agent 入口和执行态表。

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

推荐采用“HTTP 管理 API + SSE 配置流 + agent 主动拉取”的组合。

原因：

- agent 一般部署在内网、容器或多机环境，agent 主动连 server 更容易穿透网络边界。
- HTTP API 易调试、易鉴权。
- SSE 可做轻量实时配置变更通知，不必一开始引入 gRPC。
- 即使 SSE 断开，agent 也可以定期 poll 保底。

### 鉴权

所有 agent API 使用独立鉴权，不复用后台管理员 token。

支持两种方式：

- 第一版：`Agent-Id + Agent-Token + HMAC`。
- 后续增强：mTLS，server 给 agent 证书，agent 与 server 双向认证。

请求头：

```text
X-Agent-Id: agent-001
X-Agent-Timestamp: 1770000000000
X-Agent-Nonce: random
X-Agent-Signature: hmac_sha256(method + path + body_hash + timestamp + nonce)
```

server 校验时间窗口、nonce 防重放、agent 状态和权限。

### Agent API

```text
POST /api/v1/rule-agent/register
POST /api/v1/rule-agent/heartbeat
POST /api/v1/rule-agent/tasks/poll
POST /api/v1/rule-agent/tasks/lease
POST /api/v1/rule-agent/tasks/checkpoint
POST /api/v1/rule-agent/fields/report
POST /api/v1/rule-agent/logs/report
POST /api/v1/rule-agent/metrics/report
GET  /api/v1/rule-agent/config/stream
```

职责：

- `register`：agent 启动注册机器、版本、能力、标签。
- `heartbeat`：上报在线状态、负载、运行任务数。
- `tasks/poll`：agent 拉取可执行任务摘要。
- `tasks/lease`：agent 抢占或续约任务租约。
- `tasks/checkpoint`：上报 Kafka offset、S3 lastKey、日志 offset 等。
- `fields/report`：上报字段采样和类型推断。
- `logs/report`：上报接入日志、清洗错误、输出错误、样例。
- `metrics/report`：上报吞吐、延迟、失败率。
- `config/stream`：server 推送配置版本变化、任务启停、强制重载、停止任务。

## 任务下发模型

server 不把任务“推给某台 agent 后就结束”，而是维护任务分配状态。agent 通过租约拿任务。

```text
agent poll tasks
      |
      v
server 返回候选任务 task_id + config_version + shard_plan
      |
      v
agent lease task shard
      |
      v
server 写 sys_rule_clean_lease
      |
      v
agent 执行
```

### 租约规则

- 同一个 `task_id + shard_key` 同时只能被一个 agent 持有。
- agent 定时续约，续约失败要停止对应任务。
- 租约超时后其他 agent 可接管。
- server 可下发 `revoke`，agent 收到后优雅停止任务。
- Kafka 任务优先使用 Kafka consumer group 做分区均衡；server 租约用于任务生命周期和配置版本控制。
- S3/日志/HTTP 任务使用 server shard 规划，避免多 agent 重复读取同一份数据。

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
2. server 通过 SSE 发出 `task.config.updated`。
3. agent 收到后拉取完整配置。
4. 如果只改清洗/输出配置，agent 热更新内存配置。
5. 如果改输入连接、topic、bucket、groupId，agent 重启对应 reader。
6. agent 上报 `config_applied` 或 `config_apply_failed`。

SSE 断开时，agent 每 30 秒 poll 一次任务版本，保证最终一致。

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
   - 支持清洗动作链。
   - 支持预览：原始样本 -> 清洗后样本。

3. 输出
   - 支持多个输出目标。
   - 每个目标有独立 topic/index/bucket/path。
   - 支持失败策略：继续、停止、重试、死信。

新增运维视图：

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

1. 增加 runner mode 配置，让 server 可关闭内置 runner。
2. 抽出执行核心：reader、profiler、cleaner、dispatcher。
3. 新增 agent API 鉴权、注册、心跳。
4. 增加执行态表：agent、lease、field_profile、config_version。
5. 新增 `cmd/rule-clean-agent` 独立入口。
6. 实现任务 poll、lease、checkpoint。
7. 实现字段采集上报和 server 合并。
8. 前端清洗页接入合并字段展示和手动刷新。
9. 实现配置版本和 SSE 配置流。
10. 前端增加 Agent 运维视图。
