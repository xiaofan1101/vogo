# Server 生产部署

## 构建与挂载

在仓库根目录执行 `pnpm install` 后，在 `apps/server` 下执行 `make build`。构建机需要 Go、GoFrame CLI、Node 和 pnpm。
脚本 `scripts/vogo/vogo.sh server` 用 `vogo_release` 标签编译 `dist/vogo/server/vogo-server`，默认目标为 linux/amd64。
程序只内嵌管理后台和会员门户。需要一起交付 Agent 模板时用 [scripts/vogo/vogo.sh package](../../../scripts/vogo/README.md)。

1. 用[无密模板](config.example.yaml)在仓库和构建机之外生成这个环境的配置。由运维或密钥管理服务下发，
   生产凭据禁止进入 Git（含私有分支）、构建参数、CI 日志、镜像层、前端资源或发布包。
2. 将一个 YAML 文档只读挂载到**实际可执行文件同目录**。例如程序在 `/opt/vogo/server/vogo-server`，
   配置应为 `/opt/vogo/server/config.yaml`。目录由运维控制，服务账号无写权限。Unix 建议文件权限为 `0400`
   或专用组的 `0440`，禁止其他用户读取、组写入。Windows 通过 ACL 授权给服务账号。
3. 同一环境的所有节点使用同一版本的配置。启动和 `vogo-server encryption check` 只读取该文件，
   工作目录、GoFrame 搜索路径和环境变量都不能覆盖。文件缺失、权限过宽、配置或凭据无效时退出。
   `vogo-server version` 无需配置。更新配置须重启进程。
4. 上线前验证 PostgreSQL 运行角色、Redis PING、证书链、主机名、登录和跨节点会话。
   轮换前先核实密钥依赖，安排一致切换和旧会话失效窗口，验证本地主密钥同步、数据解密及备份恢复。
   如需回退，使用已验证的程序和有效配置，禁止恢复已撤销的凭据。

## 每个环境需要填写的项目

- `system.mode` 使用 `product`。省略时同样执行生产检查，发布版拒绝开发与测试模式。
- `database.default` 使用受限 PostgreSQL 运行账号。生产禁止配置 `database.ddl`。
- `database.default.pass` 和 `redis.default.pass` 使用独立随机密码。禁止空值和仓库默认值。
- `jwt.accessSecret` 和 `jwt.memberAccessSecret` 必须是两个独立的随机密钥，每个至少 32 字节。
- 启用 Agent 网关时，所有节点的 `agentManager.enabled`、`address` 和 `packaging.templateDir` 按部署统一填写。

## PostgreSQL 和 Redis 传输

两项 TLS 默认开启，可以根据公司的网络拓扑独立配置。关闭时程序记录警告，连接失败不会自动改用明文。

| 服务 | 默认行为 | 私有 CA | 显式关闭 TLS |
| --- | --- | --- | --- |
| PostgreSQL | 在 `database.default.extra` 缺省 `sslmode` 时加入 `sslmode=verify-full`，验证证书链和主机名 | 例如 `extra: sslmode=verify-full&sslrootcert=/etc/vogo/pg-ca.crt` | `extra: sslmode=disable`，保留其他已有参数 |
| Redis | `redis.default.tls: true`，校验证书链和连接地址对应的名称 | 将 CA 加入运行环境系统信任库 | `redis.default.tls: false` |

地址应使用证书覆盖的主机名。明文配置需要部署方确认链路保护，如由本机代理终止 TLS。
开发使用 `manifest/config/config.yaml` 中显式关闭 TLS 的本地连接。

生产启动逐一检查 `database.default` 的每个主库和只读节点。实际数据库、登录账号、有效角色、权限不符合配置，或启用 TLS 后 PostgreSQL 报告该连接未加密，均会阻止启动。使用代理时也要确认代理至 PostgreSQL 的连接方式。每个数据库节点单独设置 5 秒探测时限，Redis 随后通过独立连接检查 PING，整个 Redis 探测最多 5 秒。正常业务连接沿用运行配置。

`extra` 或 `link` 查询部分只写一次连接选项。可用 `sslmode`、`sslrootcert`、`sslcert`、`sslkey`、`sslsni`、`application_name`、`fallback_application_name`、`connect_timeout`、`statement_timeout`、`lock_timeout`、`idle_in_transaction_session_timeout`。选项名不能重复，值中不含空白、单引号或反斜线。主机、端口、数据库名和凭据只写在对应连接字段或 `link` 主体，避免覆盖目标。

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

- **同一份配置**：全部节点部署同一版本程序并挂载同一份配置。数据库、Redis、`jwt.accessSecret`、`jwt.memberAccessSecret` 必须一致：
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
