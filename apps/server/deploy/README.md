# 各线上环境的 Server 配置

每个线上环境一份配置文件 `config.<环境名>.yaml`，例如 `config.prod.aws.main.yaml`、`config.prod.aliyun.main.yaml`。
环境名只能用字母、数字、`.`、`_`、`-`。

## 打包

在 `apps/server` 下执行：

```bash
make build ENV=prod.aws.main
```

它构建后台和门户前端，只把 `config.prod.aws.main.yaml` 这一份作为 `manifest/config/config.yaml` 打进 Server 程序，
再用 gf build 编译出 `dist/vogo/server/prod.aws.main/vogo-server`（默认 linux/amd64）。其他环境的配置不会进包，
构建时会校验内嵌的配置与这份文件逐字节一致。线上不需要另放配置文件，Server 也不读环境变量；GoFrame 先找程序里内嵌的配置，
服务器上另放的 `config.yaml` 盖不过它，要改配置就重新打包。

`make build` 实际执行 `scripts/vogo/vogo.sh server <环境名>`，构建机需要 Go、GoFrame CLI（gf）、Node 和 pnpm，
并已在仓库根目录装好前端依赖（`pnpm install`）。连 Agent 模板一起打发布包用 `scripts/vogo/vogo.sh package <环境名>`，
见 [scripts/vogo/README.md](../../../scripts/vogo/README.md)。

## 新建一个环境的配置

复制本地开发配置 `apps/server/manifest/config/config.yaml`，改这些：

- `system.mode: product`。不写也按 product；写 develop 会放开代码生成等开发功能，线上不要用。
- 数据库：`database.default` 填运维给的运行账号。`database.ddl` 只给本地可视化建表用，线上删掉。
- 密码和密钥：`database.default.pass`、Redis 密码、`jwt.accessSecret`、`jwt.memberAccessSecret` 换成该环境自己的值，
  生产模式启动时拒绝空值和仓库里的默认值（JWT 密钥至少 32 字节）。
- Agent 网关：`agentManager.enabled`、`address`、`packaging.templateDir` 按部署填写。同一环境的全部 Server 节点用同一份配置，
  网关都开着。

## 多个 Server 节点

同一环境部署多个 Server 节点时，它们连同一个 PostgreSQL 和 Redis，管理后台的 HTTP 端口和 Agent 网关端口都放在负载均衡后面。
Agent 网关前的负载均衡必须满足两条：

- **四层、不解开 TLS**：只转发 TCP（如云厂商的网络型负载均衡、HAProxy `mode tcp`、Kubernetes `LoadBalancer` Service），
  Agent 的 mTLS 握手和客户端证书校验在 Server 节点上完成。
- **保留 Agent 的真实来源地址**：网关按来源地址限制握手和接入次数。负载均衡把来源换成自己的地址时，全部 Agent 会被当成
  同一个来源一起限住。按所用产品开启「保留客户端地址」；Kubernetes 的 Service 设 `externalTrafficPolicy: Local`。

不需要会话保持：同一个 Agent 的 6 条通道连到不同节点也能正常工作。滚动发布时逐个停止节点即可，停止的节点先停止接受新连接，
再在 5 秒内分批断开已有连接，Agent 陆续重连到其他节点。设计见
[Agent 网关多节点部署](../../../docs/vogo/design/2026-12-12-agent-gateway-multi-node.md)。

管理后台 HTTP 端口前的负载均衡用 `/api/v1/health` 做健康检查（返回 503 时不转发）。用本地主密钥加密时，主密钥只在
Server 节点的主密钥目录里：后台生成的主密钥只写进处理请求的那台节点，其他节点在后台「Server 中心 → 节点管理」手动同步；
某台节点缺当前主密钥而别的节点有时，它的健康检查返回 503，同步过去后恢复。设计见
[Server 中心与本地主密钥同步](../../../docs/vogo/design/2026-12-12-server-center.md)。

配置文件只放启动必需的项。其他运行参数在后台「系统管理 → 系统配置」里改，只有平台能改，不填用默认值：

| 后台分组 | 配置项 |
| --- | --- |
| 安全策略 | 允许跨域访问的前端地址、可信反向代理、入口页内容安全策略、外连允许访问的内网地址和网段、对象存储传输超时、身份源允许连接的 LDAP 服务器和内网地址 |
| 邮件发送 | SMTP 服务器、端口、账号、密码（加密保存）、发件人、加密方式、证书域名 |
| 任务中心 | 调度、执行租约、心跳、执行日志、清理、告警发送等 18 项 |
| Agent 中心 | 连接超时、心跳、停止等待、连接数和接入限流等 8 项 |
| 配置中心 | 长轮询等待时长 |
| 会员配置 | 会员登录站点地址 |

开放接口凭据的签名密钥不用填：配置加密主密钥时系统生成签名密钥，从它派生。

## 密码随文件提交，只提交到不公开的分支

这些文件里有数据库、Redis 和 JWT 等密码，需要随代码提交。本仓库的 `origin` 是公开仓库，推到 `origin` 的任何分支都会公开，
所以带密码的环境配置只提交到不公开的仓库或分支，不要提交到 `feat/goframe`、`main` 再推送。
