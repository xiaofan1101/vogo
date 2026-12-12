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
Server 节点的主密钥目录里：后台生成的主密钥只写进处理请求的那台节点，其他节点在后台「Server中心 → 节点管理」手动同步；
某台节点缺当前主密钥而别的节点有时，它的健康检查返回 503，同步过去后恢复。设计见
[Server中心与本地主密钥同步](../../../docs/vogo/design/2026-12-12-server-center.md)。

多节点和单节点是同一个程序、同一份配置，节点号、节点登记和节点之间的通知都是自动的，不需要多节点专用的开关。
但下面这些在单节点上用不到，多节点必须准备好：

- **同一份配置**：全部节点用同一个打包产物。数据库、Redis、`jwt.accessSecret`、`jwt.memberAccessSecret` 必须一致：
  JWT 密钥不一致时，登录令牌换个节点就失效，本地主密钥也同步不过去（同步消息和节点公钥的签名由 `jwt.accessSecret` 派生）。
- **数据目录只给本节点用**：每个节点有自己的数据目录 `/data/vogo`（Docker 部署挂宿主机目录），里面的日志、日志外发进度、
  本地主密钥都是本节点自己的。同一台机器上跑多个节点时要用容器隔开，否则数据目录和指标端点 `127.0.0.1:9464` 会冲突。
- **附件放共享存储**：在后台「系统管理 → 存储配置」把默认存储设为对象存储（S3、MinIO、OSS 等）。默认存储是「本地」时，
  文件只写在处理上传请求的那台节点的 `/data/vogo/upload` 下，请求落到别的节点就读不到；一定要用本地存储时，
  把每台节点的 `/data/vogo/upload` 挂成同一个共享目录。
- **租户备份和数据导出放共享存储**：在后台「系统管理 → 系统配置 → 导出配置」把「租户备份和数据导出存放位置」选成一个
  对象存储配置。不选时文件只写在生成它的那台节点的 `/data/vogo/backups` 下，下载、恢复的请求落到别的节点就找不到；
  一定要存本地时，把每台节点的 `/data/vogo/backups` 挂成同一个共享目录。已有的备份仍按各自创建时的位置读取，
  从单节点扩成多节点前先换好存放位置。
- **Agent 网关证书**：在后台上传，证书存在数据库里，全部节点通用；只用配置文件 `agentManager.tls` 指定的证书文件时，
  每台节点都要放一份。

配置文件只放启动必需的项。其他运行参数在后台「系统管理 → 系统配置」里改，只有平台能改，不填用默认值：

| 后台分组 | 配置项 |
| --- | --- |
| 安全策略 | 允许跨域访问的前端地址、可信反向代理、入口页内容安全策略、外连允许访问的内网地址和网段、对象存储传输超时、身份源允许连接的 LDAP 服务器和内网地址 |
| 邮件发送 | SMTP 服务器、端口、账号、密码（加密保存）、发件人、加密方式、证书域名 |
| 任务中心 | 调度、执行租约、心跳、执行日志、清理、告警发送等 18 项 |
| Agent中心 | 连接超时、心跳、停止等待、连接数和接入限流等 8 项 |
| 配置中心 | 长轮询等待时长 |
| 会员配置 | 会员登录站点地址 |

开放接口凭据的签名密钥不用填：配置加密主密钥时系统生成签名密钥，从它派生。

## 密码随文件提交，只提交到不公开的分支

这些文件里有数据库、Redis 和 JWT 等密码，需要随代码提交。本仓库的 `origin` 是公开仓库，推到 `origin` 的任何分支都会公开，
所以带密码的环境配置只提交到不公开的仓库或分支，不要提交到 `feat/goframe`、`main` 再推送。
