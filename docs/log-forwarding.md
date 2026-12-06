# 日志外发

把平台里的日志推送到 Kafka、Elasticsearch/OpenSearch、Splunk 或任意能接收 JSON 的 HTTP 地址。设计决定见 [设计文档](superpowers/specs/2026-12-06-log-forwarding-design.md)。

## 在哪配置

- **平台**：默认租户的「系统监控 → 日志外发」，需要 `monitor:log-forward:list`（查看）和 `monitor:log-forward:manage`（新增、修改、启停、删除、测试、重新发送）。平台目标可以外发七种日志，并选择租户范围：只发平台租户、全部租户（含以后新建的）、只发指定租户、全部租户但排除指定租户。
- **租户**：租户的套餐里开通了「日志外发」菜单后，租户管理员在本租户同名页面配置，只外发本租户的日志，不能外发服务运行日志。租户的目标地址必须用加密连接（https，Kafka 开启 TLS），且不能是内网或本机地址。

平台目标第一次发出某个租户的日志、外发设置改变、停用或删除时，该租户的全部管理员会收到站内信（不含目标地址和账号）。平台页面每个目标下的「已通知的租户」列出这些通知。

## 日志种类

| 编码 | 日志 | 什么时候外发 |
| --- | --- | --- |
| `operation` | 操作日志 | 请求结束、结果写好后 |
| `admin_login` | 后台登录日志 | 写入后 |
| `member_login` | 会员登录日志 | 写入后 |
| `cron` | 定时任务日志 | 执行结束后 |
| `sms` | 短信发送记录 | 有发送结果后 |
| `job` | 任务执行日志 | 每段写入后（单条内容超过 16KB 截断） |
| `runtime` | 服务运行日志 | 每行写出后（只限平台目标） |

数据库里的日志每秒检查一次，只读 2 秒前写入的，一批最多 500 条；日志写入后通常 1–3 秒送到。

## 各类目标的设置

| 类型 | 设置 | 发送方式 |
| --- | --- | --- |
| Kafka | broker 地址（`host:port`）、topic、SASL（PLAIN、SCRAM-SHA-256、SCRAM-SHA-512）、TLS | 每条一个消息，消息键是租户编号，消息头带 `id`、`type`；所有副本确认、幂等发送 |
| Elasticsearch/OpenSearch | 地址、索引名（默认 `vogo-logs-{yyyy.MM.dd}`，按日志时间 UTC 展开）、认证（不认证、API Key、用户名密码） | `_bulk`，文档编号就是日志编号，重发不重复 |
| Splunk | HEC 地址（如 `https://splunk:8088/services/collector/event`）、HEC 令牌、index、sourcetype | 一批事件一次请求 |
| 通用 HTTP | 接收地址、可选的认证请求头 | 一批一次 POST，每行一条 JSON（`application/x-ndjson`） |

密码、令牌、API Key 用任务中心配置根密钥（`VOGO_JOB_CENTER_AES_KEY`）加密保存，页面只显示「已设置」。

## 每条日志的格式

```json
{"@timestamp":"2026-12-06T18:16:53.123+08:00","id":"operation:2129…","type":"operation","tenantId":"acme",
 "title":"平台管理 - 状态变更","module":"platform","action":"status","method":"POST",
 "url":"/api/v1/admin/platform/tenant/status","ip":"203.0.113.7","userAgent":"…",
 "user":{"id":"1","name":"admin"},"status":"success","durationMs":25,"traceId":"1vdv…",
 "target":{"type":"tenant","ids":["acme"]},"changes":[…],"request":{…},"response":{…}}
```

`id` 在同一种日志里唯一、重发时不变，接收方可以按它去重。文字（标题、失败原因）按平台默认语言渲染。请求参数、响应和变更前后在写日志时已脱敏，每个目标可以关掉不发。

## 送达语义

- 数据库里的日志：发成功才推进进度，目标故障时攒着，恢复后从断点补发（重试 1 秒起翻倍，最长 5 分钟），至少送达一次。超过本地保留天数被清理的日志补不回来。
- 服务运行日志：平时从内存直接发；发不出去或内存队列超过 1 万行时，改从日志文件按「已发到的时间点」补发（含改名、压缩的备份，最多 30 个、30 天），追上后切回内存。进度存在日志目录的 `.log-forward-state.json`。
- 页面上的「从某个时间重新发送」把所选日志种类的进度退回到该时间再发一遍；进度本来就更早（还有没发出的）时保持不动，不会跳过积压。服务运行日志由各节点从日志文件补发。
- 改了密钥的去向（类型、地址、broker、认证方式、认证请求头名、SASL 方式）时必须重新填写密钥，不能沿用已保存的密钥。

## 容器部署

只往标准输出打日志、不写日志文件的部署，服务运行日志在目标故障期间无法补发，页面会显示丢弃的行数。需要可靠收集时，请由部署方采集容器的标准输出，例如在 Kubernetes 节点上用 Fluent Bit 读取 `/var/log/containers/*.log` 并输出到同一个 Kafka 或 Elasticsearch。
