# Vogo 生产部署手册（Docker Compose 单实例）

本手册从一台空服务器开始，部署可对外服务的 Vogo，并配置每天的整库备份、恢复演练和升级流程。
仓库 `docs/deployment.md` 指向本文件；发布包（`./scripts/vogo/vogo.sh package`）的 `deploy/` 目录带有同一份手册。
服务器上的命令都假定以 root 身份执行（先 `sudo -i`），部署目录是 `/opt/vogo`。

## 目录

1. [架构与文件](#1-架构与文件)
2. [服务器准备](#2-服务器准备)
3. [构建和分发镜像](#3-构建和分发镜像)
4. [首次部署](#4-首次部署)
5. [密钥清单](#5-密钥清单)
6. [更换密钥](#6-更换密钥)
7. [整库备份](#7-整库备份)
8. [恢复演练](#8-恢复演练)
9. [正式恢复](#9-正式恢复)
10. [升级](#10-升级)
11. [日常运维](#11-日常运维)
12. [常见启动失败](#12-常见启动失败)
13. [本方案不包含的内容](#13-本方案不包含的内容)

## 1. 架构与文件

```text
浏览器 ──80/443──▶ caddy ──▶ server:8888 ──▶ postgres:5432
                (自动 HTTPS)  (后台 /admin/、门户 /、接口 /api/v1)
                                    └──────▶ redis:6379
```

- **caddy**：唯一对外开放端口的服务。自动申请和续期 Let's Encrypt 证书，把 HTTP 跳转到 HTTPS，全部请求转发给 server。
- **server**：Vogo Server 镜像。一个二进制同时提供后台、门户和接口，三者同源，所以跨域白名单保持为空。
  以非 root 用户（uid/gid 10001）运行，`GF_GMODE=product`，启动时执行生产检查（见第 12 节）。
- **postgres**：PostgreSQL 16，只在 compose 私有网络内可达。
- **redis**：Redis 7.4，只在私有网络内可达，要求密码，开启 AOF 持久化。
- **migrate**：一次性任务，执行 `vogo-server migrate` 初始化或升级数据库。平时不运行（compose profile `tools`）。

compose 私有网络使用固定子网（默认 `172.28.0.0/24`），Caddy 固定在 `172.28.0.10`。Server 只信任这个地址转发的
`X-Forwarded-For`，从而拿到真实客户端 IP；其他来源伪造的转发头不生效（规则见 `docs/client-ip-trust.md`）。

### 本目录文件

| 文件 | 作用 | 是否随发布包分发 |
| --- | --- | --- |
| `README.md` | 本手册 | 是 |
| `docker-compose.yml` | 五个服务的定义 | 是 |
| `Caddyfile` | Caddy 站点与反向代理配置 | 是 |
| `config.example.yaml` | Server 配置模板，只有非敏感项 | 是 |
| `.env.example` | 环境变量清单，只有变量名和生成方法 | 是 |
| `init-env.sh` | 由 `.env.example` 生成 `.env` 并填好全部必填密钥 | 是 |
| `backup/vogo-backup.sh` | 整库备份与保留清理 | 是 |
| `backup/vogo-restore.sh` | 恢复数据库、恢复附件、逐表计数 | 是 |
| `backup/vogo-backup-lib.sh` | 上面两个脚本共用的函数 | 是 |
| `backup/vogo-backup.service`、`.timer` | systemd 定时任务（每天 03:00） | 是 |
| `backup/vogo-backup.env.example` | 定时任务参数模板 | 是 |
| `Dockerfile`、`Dockerfile.dockerignore` | 在仓库根目录构建镜像 | 否（只在仓库里） |

部署后在部署目录生成、**不提交、不进发布包**的文件：`.env`（全部密钥）、`config.yaml`（实际配置）、`data/`（全部数据）。

### 名词

- **部署目录**：放上表文件的目录，本文统一用 `/opt/vogo`。
- **数据目录**：`VOGO_DATA_DIR`，默认 `/opt/vogo/data`，下面有 `postgres/`、`redis/`、`caddy/`、`server/`。
- **Server 数据目录**：`<数据目录>/server`，含 `upload/`（本地存储的附件）和 `tenant-backups/`（租户备份文件）。
- **整库备份**：本手册第 7 节的运维备份，备份整个数据库和 Server 数据目录，用于灾难恢复。
- **租户备份**：后台「租户备份」功能导出的单个租户数据，文件放在 `tenant-backups/`。它是业务功能，不能代替整库备份；
  整库备份会把这些文件一起带走。

## 2. 服务器准备

| 项目 | 要求 |
| --- | --- |
| 系统 | 64 位 Linux（x86_64 或 arm64），使用 systemd（备份定时任务依赖它） |
| 软件 | Docker Engine 与 Docker Compose v2 插件（`docker compose version` 能输出版本）、openssl |
| 配置 | 建议至少 2 核 4 GB 内存。这是经验值，未做压测；按租户数和访问量调整 |
| 磁盘 | 数据库 + 附件 + Docker 镜像，再加本机备份（约 11 份完整副本，见 7.3）。备份最好放另一块盘 |
| 网络 | 入站开放 TCP 80、443（HTTP/3 另需 UDP 443）；PostgreSQL、Redis 不对外开放 |
| 域名 | 主域名（以及其他租户域名）的 A/AAAA 记录指向本机；Caddy 申请证书前必须生效 |
| 时间 | 开启 NTP 同步（证书、JWT 过期、备份目录名都依赖时间）；时区建议 `Asia/Shanghai` |

Docker 按官方文档安装：<https://docs.docker.com/engine/install/>。时区和 NTP：

```bash
timedatectl set-timezone Asia/Shanghai
timedatectl status          # System clock synchronized: yes
```

> Docker 发布的端口会绕过 ufw/firewalld 的部分规则。本方案只有 caddy 发布 80/443，postgres、redis 不发布端口，
> 所以不需要额外处理；不要给它们加 `ports:`。

## 3. 构建和分发镜像

镜像在一台能联网的构建机上用仓库源码构建，再分发到服务器。构建机需要 Docker（含 BuildKit），建议 8 GB 以上内存
（前端构建的 Node 堆上限是 8 GB）。

```bash
# 在仓库根目录、要发布的提交上执行；<版本> 例如 2026.12.03
docker build -f deploy/Dockerfile --build-arg VOGO_VERSION=<版本> -t vogo-server:<版本> .
# 构建机与服务器 CPU 架构不同时加 --platform，例如 --platform linux/amd64（跨架构模拟构建很慢）
```

构建分三个阶段：

1. **frontend**：`pnpm install --frozen-lockfile` 后分别构建后台 `@vben/web-antd-vogo`（base `/admin/`）和门户
   `@vben/portal`（base `/`）。
2. **server**：把两套 `dist` 放进 GoFrame 资源目录的 `public/admin` 和 `public/portal`，`gf pack` 生成
   `internal/packed` 资源代码，运行 `TestEmbeddedProductFrontends` 校验两个入口页及其引用资源都已内嵌，再编译 Server。
   步骤与 `scripts/vogo/vogo.sh` 的生产构建相同。
3. **运行镜像**：alpine + 单个二进制 + tini，uid 10001 运行，内置健康检查 `GET /api/v1/health`。镜像不含配置文件和任何密钥。

可用 `--build-arg` 覆盖的版本：`NODE_VERSION`、`PNPM_VERSION`、`GO_VERSION`、`GF_VERSION`、`ALPINE_VERSION`，
以及 Go 模块代理 `GOPROXY`（默认 `https://proxy.golang.org,direct`）。

分发方式二选一：

```bash
# 方式一：导出文件拷到服务器
docker save vogo-server:<版本> | gzip > vogo-server-<版本>.tar.gz
# 服务器上：
gunzip -c vogo-server-<版本>.tar.gz | docker load

# 方式二：推送到私有镜像仓库，.env 的 VOGO_IMAGE 写完整地址，例如 registry.example.com/vogo/vogo-server:<版本>
docker tag vogo-server:<版本> registry.example.com/vogo/vogo-server:<版本>
docker push registry.example.com/vogo/vogo-server:<版本>
```

其余三个镜像 `caddy:2`、`postgres:16`、`redis:7.4-alpine` 由服务器在首次 `docker compose up` 时从 Docker Hub 拉取；
服务器不能联网时，同样在构建机 `docker pull` 后 `docker save`/`docker load`。

## 4. 首次部署

### 4.1 放置部署文件

部署文件取自发布包的 `deploy/` 目录，或同一提交的仓库 `deploy/` 目录（不需要 `Dockerfile*`）：

```bash
mkdir -p /opt/vogo
# 从发布包：
mkdir -p /tmp/vogo-release && tar -xzf vogo-<build-id>-<os>-<arch>.tar.gz -C /tmp/vogo-release
cp -a /tmp/vogo-release/deploy/. /opt/vogo/
cd /opt/vogo
```

### 4.2 准备数据目录

Server 容器以 uid/gid 10001 运行。Docker 自动创建的挂载目录属于 root，Server 无法写入，所以先建好并改属主：

```bash
cd /opt/vogo
mkdir -p data/server/upload data/server/tenant-backups
chown -R 10001:10001 data/server
```

`data/postgres`、`data/redis`、`data/caddy` 由各自镜像在首次启动时自行处理，不需要预建。
修改了 `VOGO_DATA_DIR` 时，在那个目录下做同样的操作。

### 4.3 生成 .env

```bash
cd /opt/vogo
./init-env.sh          # 生成 .env：12 个必填密钥已随机填好，权限 600，屏幕上不显示任何值；已有 .env 时拒绝覆盖
vi .env                # 只需手工填写站点四项
```

| 变量 | 填写内容 |
| --- | --- |
| `VOGO_DOMAIN` | 主域名，例如 `vogo.example.com`。后台 `https://<主域名>/admin/`，门户 `https://<主域名>/` |
| `VOGO_EXTRA_DOMAINS` | 其他需要证书的租户域名，空格分隔；没有就留空 |
| `ACME_EMAIL` | 接收证书通知的邮箱 |
| `VOGO_IMAGE` | 第 3 节导入的镜像，例如 `vogo-server:<版本>` |

其余可选项和每个密钥的说明见第 5 节。**生成后立刻把 `.env` 另存一份到离线位置**（密码管理器或加密存储），
它不在整库备份里，丢了会让备份中的加密数据无法解密（见 5.1）。

### 4.4 准备 config.yaml

```bash
cd /opt/vogo
cp config.example.yaml config.yaml
chmod 644 config.yaml   # 容器内 uid 10001 要能读；文件里没有密钥
```

模板已经按本方案填好（数据库主机 `postgres`、Redis `redis:6379`、日志输出到标准输出、租户备份目录等），
一般不用改。需要时按注释修改 SMTP 主机、短信网关地址、私网对象存储放行等非敏感项。
**不要把任何密码或密钥写进 config.yaml**，它们只放 `.env`。

### 4.5 检查配置

```bash
cd /opt/vogo
docker compose config -q && echo OK
```

没有输出错误即通过。缺少必填变量时会直接指出变量名，例如 `缺少 VOGO_DOMAIN，见 .env.example`。
**不要执行不带 `-q` 的 `docker compose config`**，它会把展开后的全部密钥打印到屏幕。

### 4.6 初始化数据库

Server 启动时不会自动建库或迁移，数据库由 `migrate` 任务初始化：

```bash
cd /opt/vogo
docker compose up -d postgres redis
docker compose ps                        # 等 postgres、redis 都显示 healthy
docker compose run --rm migrate          # 空库：执行内置初始化 SQL，创建并设置 vogo_app/vogo_ddl 的密码，记录数据库版本
docker compose run --rm migrate status   # 查看数据库版本与镜像版本
```

- PostgreSQL 首次启动时用 `VOGO_DB_ADMIN_PASSWORD` 初始化超级用户 `postgres`，并创建空库 `vogo`。
- `migrate` 以超级用户连接（只有 migrate 服务拿得到 `VOGO_DB_ADMIN_PASSWORD`，常驻的 server 拿不到），
  在空库上建立全部结构，按 `.env` 设置两个受限角色的密码。
- Server 只用受限角色 `vogo_app`（业务）和 `vogo_ddl`（可视化建表）连接数据库；数据库版本与镜像不一致时拒绝启动。

`migrate status` 只读，输出类似：

```text
程序版本：0
数据库版本：0（2026-12-03 19:17:00 +08:00 执行）
待执行：无
```

「程序版本」是镜像里最大的迁移编号，「数据库版本」是库里已执行的最大编号，「待执行」列出镜像里还没执行的迁移文件。
空库显示 `数据库版本：无（空库，执行 vogo-server migrate 初始化）`。

`migrate` 的行为：

- **空库**（`public`、`shared` 下没有任何表）：在一个事务里执行内置初始化 SQL、按 `.env` 设置 `vogo_app`、`vogo_ddl` 的密码、
  记录版本，任何一步失败都整体回滚。密码以 SCRAM 摘要写入，明文不进数据库日志。
- **已初始化的库**：按编号逐个执行镜像里尚未执行的迁移文件，每个文件一个事务；某个文件失败时它自己回滚，
  之前的文件已提交，迁移停在失败处。数据库密码不会被改动。
- **拒绝执行**：另一个 migrate 正在运行（PostgreSQL advisory lock）；库里已有表却没有迁移记录；
  库里执行过镜像没有的迁移（镜像比数据库旧）；已执行的迁移文件在新镜像里内容变了；
  有比已执行最高编号还低、却没执行过的迁移。处理方法见第 12 节。

### 4.7 启动

```bash
cd /opt/vogo
docker compose up -d
docker compose ps                    # server 变为 healthy 需要几十秒
docker compose logs -f server caddy  # 观察启动日志，Ctrl+C 退出
```

### 4.8 验证

```bash
curl -fsS https://<主域名>/api/v1/health && echo
```

然后用浏览器打开 `https://<主域名>/admin/`。默认超级管理员的账号和初始密码见初始化说明；首次登录会强制修改密码，
改完才能进行其他操作。门户在 `https://<主域名>/`。

最后按第 7 节安装整库备份，并立即手工执行一次。

## 5. 密钥清单

所有密钥只放在部署目录的 `.env`（权限 600）。docker compose 读取它并按 `docker-compose.yml` 传给容器；
`config.yaml` 里对应项一律留空，环境变量优先于配置文件。`init-env.sh` 用 `openssl rand -hex N` 生成必填密钥：
十六进制字符串不含 `$`、引号和空格，compose 不会误解析；`N` 个随机字节输出 `2N` 个字符。

### 5.1 必填密钥（init-env.sh 自动生成）

「长度」按字节计，十六进制字符串每个字符算 1 字节。

| 变量 | 用途 | 长度要求 | 生成命令 | 丢失或更换的后果 |
| --- | --- | --- | --- | --- |
| `VOGO_JWT_ACCESS_SECRET` | 后台登录 JWT 签名 | ≥32，不能是仓库默认值，三个签名密钥互不相同 | `openssl rand -hex 32`（64 字符） | 全部后台会话失效，重新登录即可；没有数据损失 |
| `VOGO_JWT_MEMBER_ACCESS_SECRET` | 会员登录 JWT 签名 | 同上 | `openssl rand -hex 32` | 全部会员会话失效，重新登录即可 |
| `VOGO_OPENAPI_CREDENTIAL_SECRET` | 开放接口 Token 与 publicKey 签名 | 同上 | `openssl rand -hex 32` | 已发出的全部开放接口 Token 和 publicKey 失效，需要在后台重新生成并通知调用方 |
| `VOGO_MEMBER_IDENTITY_HASH_KEY` | 会员第三方身份（OpenID 等）查找哈希 | 32–128 | `openssl rand -hex 32` | 已绑定第三方登录的会员无法再按原身份匹配。没有在线重建索引的工具，**按永久密钥保管，不要更换** |
| `VOGO_PAYMENT_CONFIG_AES_KEY` | 加密数据库中的支付渠道配置 | 恰好 16/24/32，这里用 32 | `openssl rand -hex 16`（32 字符） | 已保存的支付渠道密钥无法解密，需要重新录入全部支付配置。不支持轮换，**按永久密钥保管** |
| `VOGO_CONFIG_CENTER_AES_KEY` | 加密配置中心的密文配置项 | 同上 | `openssl rand -hex 16` | 已保存的密文配置项无法解密，需要重新录入。不支持轮换，**按永久密钥保管** |
| `VOGO_JOB_CENTER_AES_KEY` | 加密任务中心敏感配置、附件存储 SecretKey、企业身份源与通知渠道凭据等 | 同上 | `openssl rand -hex 16` | 丢失：这些凭据无法解密，需要重新录入。更换：支持轮换，见 6.3 |
| `VOGO_AGENT_MANAGER_AES_KEY` | Agent 中心根密钥；本方案不启用网关，但跨租户恢复租户备份时会用到 | 同上 | `openssl rand -hex 16` | 丢失：Agent 中心的 CA 私钥等密文无法解密。网关不启用时影响限于跨租户恢复 |
| `VOGO_DB_PASSWORD` | 数据库角色 `vogo_app`（Server 业务连接）的密码 | 非空，不能是 `123456` | `openssl rand -hex 24`（48 字符） | 丢失：用超级用户重设即可，没有数据损失。更换步骤见 6.2 |
| `VOGO_DB_DDL_PASSWORD` | 数据库角色 `vogo_ddl`（可视化建表）的密码 | 同上 | `openssl rand -hex 24` | 同上 |
| `VOGO_DB_ADMIN_PASSWORD` | 超级用户 `postgres` 的密码：PostgreSQL 首次初始化和 `migrate` 使用 | 非空 | `openssl rand -hex 24` | 丢失：在容器内本地重设（6.2）。只改 `.env` 不会改数据库里的密码，migrate 会认证失败 |
| `VOGO_REDIS_PASSWORD` | Redis `requirepass`，Server 用同一个值连接 | 非空，不能是 `123456` | `openssl rand -hex 24` | 丢失：重新生成后重建 redis 和 server 即可（6.1）；Redis 里只有会话和缓存 |

**整库备份与 .env 的关系**：备份里的支付配置、配置中心密文、任务中心凭据等是用上表 AES Key 加密的密文，
会员第三方身份是用哈希密钥计算的。只有备份、没有当时的 `.env`，恢复出的数据库这几类数据不可用。
所以 `.env` 必须与备份分开、离线保存，并在每次更换密钥后更新离线副本；更换任务中心密钥后，
旧密钥还要保留到最后一份用旧密钥加密的备份过期为止（约 4 周，见 7.3）。

### 5.2 站点与网络变量

| 变量 | 必填 | 说明 |
| --- | --- | --- |
| `VOGO_DOMAIN` | 是 | 主域名。也用来生成会员第三方登录回调地址 `VOGO_MEMBER_LOGIN_ORIGIN=https://<主域名>` |
| `VOGO_EXTRA_DOMAINS` | 否 | 其他租户域名，空格分隔，Caddy 为它们签发证书 |
| `ACME_EMAIL` | 是 | Let's Encrypt 账号邮箱 |
| `VOGO_IMAGE` | 是 | Server 镜像名与版本，server 和 migrate 共用 |
| `VOGO_DATA_DIR` | 否 | 数据目录，默认 `./data`（相对部署目录） |
| `VOGO_NETWORK_SUBNET` | 否 | 私有网络子网，默认 `172.28.0.0/24`；与宿主机已有网络冲突时修改 |
| `VOGO_PROXY_IP` | 否 | Caddy 固定地址，默认 `172.28.0.10`；必须在上面的子网内，改子网时一起改 |

### 5.3 可选密钥（按需填写）

| 变量 | 说明 | 来源 |
| --- | --- | --- |
| `VOGO_SMTP_PASSWORD` | 告警邮件 SMTP 密码；同时在 config.yaml 填 `jobCenter.alert.smtp` 的主机、用户名等 | 邮件服务商 |
| `VOGO_SMS_HTTP_TOKEN` | HTTP 短信网关 Token；同时在 config.yaml 填 `sms.http.endpoint` | 短信服务商 |
| `VOGO_IDENTITY_HTTP_ALLOWED_ORIGINS` | 企业身份源（OIDC/OAuth）在私网时放行的精确 Origin，逗号分隔 | 部署者 |
| `VOGO_IDENTITY_LDAP_ALLOWED_ADDRS` | 企业 LDAP 允许连接的 `host:port`，逗号分隔 | 部署者 |

### 5.4 轮换用变量（平时留空）

| 变量 | 说明 |
| --- | --- |
| `VOGO_JOB_CENTER_AES_KEY_ID` | 任务中心当前密钥编号，留空沿用 config.yaml 的 `v1` |
| `VOGO_JOB_CENTER_AES_PREVIOUS_KEYS` | 任务中心旧密钥，JSON 对象 `{"旧编号":"旧密钥"}`，在 .env 里用单引号括起来 |
| `VOGO_AGENT_MANAGER_AES_KEY_ID`、`VOGO_AGENT_MANAGER_AES_PREVIOUS_KEYS` | Agent 中心密钥的同类变量，启用网关后才需要轮换 |

### 5.5 由 compose 设置、不需要填写的变量

`GF_GMODE=product`、`GF_GCFG_PATH=/app/config`、`TZ=Asia/Shanghai`、
`VOGO_TRUSTED_PROXY_CIDRS=<VOGO_PROXY_IP>/32`、`VOGO_MEMBER_LOGIN_ORIGIN=https://<VOGO_DOMAIN>`。

### 5.6 本方案不使用的变量

以下变量 Server 能识别，但本方案不需要，`docker-compose.yml` 也没有传入：

- `VOGO_CORS_ALLOWED_ORIGINS`：跨域白名单。后台、门户、接口同源，保持为空。
- `AWS_ACCESS_KEY_ID`、`AWS_SECRET_ACCESS_KEY`、`AWS_SESSION_TOKEN`、`AWS_CONTAINER_*`：附件存储使用 S3 且凭据来源选环境变量时才需要；
  一般在后台存储配置里填写凭据（由任务中心密钥加密保存）。
- `POD_NAME`、`POD_UID`、`SERVER_INSTANCE_ID`：多实例部署时区分实例，单实例不需要。
- `VOGO_AGENT_MANAGER_ENABLED`、`VOGO_AGENT_TEMPLATE_DIR`、`VOGO_AGENT_TEMPLATE_VERSION`、`VOGO_AGENT_ENROLLMENT_*`：Agent 网关相关，本方案不启用。
- `VOGO_MEMBER_DEV_HOSTS`：只用于本地开发。
- `VOGO_RUN_DB_TESTS`、`VOGO_PG_INTEGRATION_DSN`、`VOGO_REDIS_INTEGRATION_ADDR`、`VOGO_RUN_PROCESS_TESTS`：只用于测试。

## 6. 更换密钥

改 `.env` 后要**重建**容器才会生效（`docker compose up -d <服务>`）；`docker compose restart` 不会读取新的 `.env`。
每次更换后更新 `.env` 的离线副本。

### 6.1 签名密钥与 Redis 密码

```bash
cd /opt/vogo
# 编辑 .env，把要换的项替换为 openssl rand -hex 32（签名密钥）或 openssl rand -hex 24（Redis 密码）的输出
docker compose up -d server            # 换 JWT / 开放接口签名密钥
docker compose up -d redis server      # 换 Redis 密码：两个服务都要重建
```

### 6.2 数据库密码

`.env` 里的数据库密码只在两个时机写进数据库：PostgreSQL 首次初始化（超级用户），和 `migrate` 在空库上建立角色时。
之后更换要先改数据库里的密码，再改 `.env`。在容器内用本地连接操作（不需要旧密码），用 `\password` 输入，
新密码不会出现在命令行、进程列表或历史记录里：

```bash
cd /opt/vogo
openssl rand -hex 24                    # 生成新密码，复制备用
docker compose exec postgres psql -U postgres -d vogo
#   vogo=# \password vogo_app           （换 VOGO_DB_PASSWORD；vogo_ddl 对应 VOGO_DB_DDL_PASSWORD，postgres 对应 VOGO_DB_ADMIN_PASSWORD）
#   vogo=# \q
# 编辑 .env 填入同一个新密码，然后：
docker compose up -d server             # 换的是 vogo_app 或 vogo_ddl 时
```

### 6.3 任务中心 AES Key 轮换

任务中心支持多把密钥：Server 启动时先确认所有密文都能用当前密钥或旧密钥解密，再把全部密文（含已删除、可恢复的租户）
改用当前密钥加密。

1. 生成新密钥：`openssl rand -hex 16`。
2. 编辑 `.env`（编号从 `v1` 起，每次换一个新编号）：

   ```bash
   VOGO_JOB_CENTER_AES_KEY=<新密钥>
   VOGO_JOB_CENTER_AES_KEY_ID=v2
   VOGO_JOB_CENTER_AES_PREVIOUS_KEYS='{"v1":"<原来的 VOGO_JOB_CENTER_AES_KEY>"}'
   ```

3. `docker compose up -d server`，在 `docker compose logs server` 确认启动成功、没有任务中心密钥错误。
4. 确认无误后清空 `VOGO_JOB_CENTER_AES_PREVIOUS_KEYS`，再 `docker compose up -d server`。
5. 旧密钥离线保留，直到轮换前做的整库备份全部过期；用那些备份恢复时，要把旧密钥重新放回 `PREVIOUS_KEYS`。

支付配置、配置中心的 AES Key 和会员身份哈希密钥不支持轮换，见 5.1。

## 7. 整库备份

### 7.1 备份内容

每次备份在备份根目录 `BACKUP_DIR` 下生成一个 `vogo-YYYYMMDD-HHMMSS/` 目录（宿主机本地时间）：

| 文件 | 内容 |
| --- | --- |
| `db.dump` | `pg_dump -Fc` 导出的整个 `vogo` 库（全部 schema、数据、函数、RLS 策略、对象权限）；一致性快照，备份时不用停服务 |
| `database-acl.tsv` | 库级权限（`pg_dump` 不导出这部分），恢复时重放 |
| `files.tar.gz` | Server 数据目录下的 `upload/`（本地附件）和 `tenant-backups/`（租户备份文件），保留数字属主 |
| `MANIFEST` | 备份时间、PostgreSQL 版本、表数量、各文件大小 |
| `SHA256SUMS` | 以上文件的校验和，恢复前自动核对 |

备份先写进 `.partial-vogo-...` 临时目录，全部成功才改名，所以名字合规的目录都是完整备份。
数据库先于附件导出：导出后新上传的附件也可能被打包，数据库引用的附件都在包里
（导出后、打包前恰好被删除的附件除外）。

**不在备份里的内容**：

- `.env` 和 `config.yaml`：故意不放进备份目录，不让密钥和加密数据放在一起。`.env` 单独离线保存（5.1）；
  `config.yaml` 没有密钥，可以和部署文件一起纳入你自己的配置管理。
- Redis：只有登录会话、限流计数和缓存。丢失的后果是所有人重新登录。
- Caddy 证书：丢失后自动重新申请（注意 Let's Encrypt 的频率限制，不要反复清空 `data/caddy`）。
- 附件存储在 S3、OSS 等对象存储时，那部分文件由对象存储自身的版本和备份机制负责。

### 7.2 安装定时任务

选用 **systemd timer**，不用 cron，原因：

- `Persistent=true`：服务器在 03:00 关机或重启时，开机后补跑一次；cron 会直接错过。
- 日志进 journald，`systemctl status` 能直接看到上一次成功还是失败；cron 失败默认只发本地邮件，很容易没人看到。
- 同一个服务不会并发执行；脚本自己也有锁。
- 参数放在 `EnvironmentFile`，不用写进命令行。

```bash
cd /opt/vogo
install -d -m 700 /etc/vogo /var/backups/vogo
install -m 600 backup/vogo-backup.env.example /etc/vogo/backup.env
vi /etc/vogo/backup.env      # 确认 BACKUP_DIR 和 FILES_DIR（默认 /var/backups/vogo、/opt/vogo/data/server）
install -m 644 backup/vogo-backup.service backup/vogo-backup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now vogo-backup.timer
systemctl start vogo-backup.service   # 立即备份一次，确认能成功
systemctl status vogo-backup.service       # Active: inactive (dead)，且上一次 status=0/SUCCESS
journalctl -u vogo-backup.service -n 50
systemctl list-timers vogo-backup.timer    # 下一次触发时间
```

- 部署目录不是 `/opt/vogo` 时，修改 `vogo-backup.service` 的 `ExecStart` 路径。
- 脚本以 root 运行（需要 `docker exec`），备份目录和文件权限是 700/600。
- 脚本同时把日志追加到 `$BACKUP_DIR/vogo-backup.log`。失败时退出码非 0，
  `systemctl status` 显示 failed，并且**这次不会删除任何旧备份**。
- `BACKUP_DIR` 建议放在另一块磁盘或网络存储上，并用 rsync 等方式定期同步到异地（本方案不包含异地同步）。
- 不能用 systemd 的系统改用 cron 时，一行即可（缺点见上）：
  `0 3 * * * root set -a; . /etc/vogo/backup.env; set +a; /opt/vogo/backup/vogo-backup.sh >/dev/null 2>&1`
  （写入 `/etc/cron.d/vogo-backup`；输出已在 `vogo-backup.log` 里）。

参数（写在 `/etc/vogo/backup.env`）：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `BACKUP_DIR` | 必填 | 备份根目录 |
| `FILES_DIR` | 必填 | Server 数据目录，即 `<数据目录>/server` |
| `FILES_SUBDIRS` | `upload tenant-backups` | `FILES_DIR` 下要打包的子目录，必须都存在 |
| `PG_CONTAINER` | `vogo-postgres-1` | PostgreSQL 容器名（compose 项目名 `vogo` + 服务名 `postgres` + 序号） |
| `PG_DATABASE` | `vogo` | 要备份的库 |
| `PG_USER` | `postgres` | 容器内本地连接的数据库用户，不需要密码 |
| `KEEP_DAILY` | `7` | 每日备份保留几个日期，至少 1 |
| `KEEP_WEEKLY` | `4` | 另外保留几个周备份，可为 0 |
| `LOG_FILE` | `$BACKUP_DIR/vogo-backup.log` | 日志文件 |

### 7.3 保留规则

清理只在**本次备份成功之后**执行，只看目录名里的日期和时间，不看文件修改时间：

1. **参与清理的只有**备份根目录下名字完全符合 `vogo-YYYYMMDD-HHMMSS`、且日期有效的目录。其他文件和目录
   （人工改名留存的备份、`vogo-20261301-030000` 这种无效日期、日志文件）从不删除，也不计入数量。
2. **每日**：按日期从新到旧，取最近 `KEEP_DAILY`（7）个**有备份的日期**，每个日期保留当天时间最晚的一份。
3. **每周**：以最新一份备份所在的 ISO 周（周一到周日）为当前周，取当前周**之前**最近 `KEEP_WEEKLY`（4）个
   **有备份的周**，每周保留该周时间最晚的一份。每天 03:00 备份时就是周日那份。
4. 两条规则保留的并集留下，其余合规备份删除。删除时只删备份自己的五个文件再删空目录；目录里有别的文件时
   保留这些文件和目录、记录警告，并以非 0 退出，提醒人工检查。
5. 中断的任务留下的 `.partial-vogo-*` 临时目录在下次运行时清理。

**例子**：每天 03:00 备份，今天是 2026-12-03（周四），本次备份成功后：

- 每日保留 12-03、12-02、12-01、11-30、11-29、11-28、11-27（7 份）。
- 当前周是 11-30（周一）到 12-06。之前 4 个周的最后一份是 11-29（已在每日里）、11-22、11-15、11-08。
- 共保留 10 份，最早的是 11-08；11-26 及更早、不在上面的都删除。

正常每天备份时，本机保留 10 或 11 份（当天是周日时，上周日不在 7 天之内，多 1 份），最早一份是 22–28 天前的。
每份都是完整副本，磁盘占用约为 11 ×（`db.dump` + `files.tar.gz`），据此规划 `BACKUP_DIR` 的容量。

**边界情形**：

| 情形 | 结果 |
| --- | --- |
| 本次备份失败 | 不清理，不删除任何旧备份 |
| 停机或备份中断了几周 | 按「有备份的日期/周」计数，不按日历天数，旧备份不会因为过期被一次删光 |
| 同一天手工多备份了几次 | 当天只保留最晚的一份（除非它同时是某周的最后一份） |
| 系统时间错误生成了「未来」日期的目录 | 它会被当成最新备份，当前周随之错位。保持 NTP 同步；发现后把该目录改名移出 |
| `KEEP_DAILY=1`、`KEEP_WEEKLY=0` | 只保留最新一份 |
| 备份目录里混入别人的文件 | 不删别人的文件，目录保留，脚本以非 0 退出 |
| 两个备份同时运行 | 后启动的发现锁 `$BACKUP_DIR/.vogo-backup.lock` 后退出；持锁进程已不存在时自动接管 |

只看会保留、会删除哪些备份而不删除：

```bash
(set -a; . /etc/vogo/backup.env; /opt/vogo/backup/vogo-backup.sh prune --dry-run)
```

### 7.4 手工备份与长期留存

```bash
systemctl start vogo-backup.service        # 手工备份一次（会按规则清理）
# 需要长期保留的备份（例如升级前那份），改成不符合命名规则的名字，清理就不会再碰它：
mv /var/backups/vogo/vogo-20261203-101500 /var/backups/vogo/keep-before-upgrade-20261203
```

改名后的备份由你自己决定何时删除。恢复脚本对目录名没有要求。

## 8. 恢复演练

建议每月一次，并在每次升级前一周内至少一次。演练只往**新库、新目录**里恢复，不影响线上数据。

### 8.1 本机快速演练

验证最新备份能完整恢复。恢复过程会占用与线上库相近的磁盘和一些 CPU，选低峰时段：

```bash
cd /opt/vogo
B=$(ls -d /var/backups/vogo/vogo-[0-9]* | sort | tail -n 1); echo "$B"   # 最新一份（不匹配日志文件）
D=vogo_drill_$(date +%Y%m%d)

./backup/vogo-restore.sh database "$B" "$D"       # 校验 SHA256 → 建新库 → 单事务恢复 → 重放库级权限 → 核对表数量
./backup/vogo-restore.sh counts "$D"    > /tmp/drill-counts.tsv
./backup/vogo-restore.sh counts vogo    > /tmp/live-counts.tsv
diff /tmp/live-counts.tsv /tmp/drill-counts.tsv        # 只应在备份之后有写入的表上出现差异，不应有整表为 0 或缺表

./backup/vogo-restore.sh files "$B" /var/tmp/vogo-drill-files
du -sh /var/tmp/vogo-drill-files/* /opt/vogo/data/server/*   # 两边体量应接近

# 清理演练产物
docker compose exec postgres dropdb -U postgres "$D"
rm -rf /var/tmp/vogo-drill-files /tmp/drill-counts.tsv /tmp/live-counts.tsv
```

`vogo-restore.sh` 的规则：目标库不存在就创建，已存在必须是空库；目标目录必须不存在或为空；任何一步失败都以非 0 退出，
数据库恢复失败时删除本次创建的库。日志追加到 `<备份根目录>/vogo-restore.log`。

### 8.2 新环境完整演练

在另一台服务器上按 9.2 完整走一遍（使用同一份 `.env`），然后登录后台抽查：租户列表、附件能否打开、
支付与配置中心的密文配置能否正常显示（能显示说明 `.env` 的 AES Key 与备份匹配）。这是唯一能验证
「备份 + 离线保存的 .env」确实能恢复业务的方式。

## 9. 正式恢复

恢复从不覆盖现有数据：先恢复到新库、新目录，再停服务、改名切换。原来的库和目录改名保留，确认无误后再人工删除。

### 9.1 本机恢复（数据被误删或损坏，服务器还在）

```bash
cd /opt/vogo
B=/var/backups/vogo/vogo-20261203-030000           # 选定要恢复的备份
TS=$(date +%Y%m%d%H%M%S)

# 1. 恢复到新库、新目录（此时线上仍在运行）
./backup/vogo-restore.sh database "$B" vogo_restored
./backup/vogo-restore.sh files "$B" /opt/vogo/data/server.restored

# 2. 停止 Server（postgres、redis 保持运行），切换数据库
docker compose stop server
docker compose exec postgres psql -U postgres -d postgres -v ON_ERROR_STOP=1 \
  -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'vogo' AND pid <> pg_backend_pid()" \
  -c "ALTER DATABASE vogo RENAME TO vogo_before_restore_$TS" \
  -c "ALTER DATABASE vogo_restored RENAME TO vogo"

# 3. 切换 Server 数据目录
mv data/server "data/server.before-restore-$TS"
mv data/server.restored data/server
chown -R 10001:10001 data/server

# 4. 清空 Redis 中恢复前的会话和缓存（所有人需要重新登录）
docker compose exec redis redis-cli FLUSHALL

# 5. 备份比当前镜像旧时，先迁移；然后启动
docker compose run --rm migrate status
docker compose run --rm migrate          # status 显示已是当前版本时可跳过
docker compose up -d
```

验证业务正常并观察几天后，再删除 `vogo_before_restore_<时间>` 库（`docker compose exec postgres dropdb -U postgres <库名>`）
和 `data/server.before-restore-<时间>` 目录。只恢复数据库、不恢复附件时，跳过第 1 步的 `files` 和第 3 步。

### 9.2 新环境恢复（原服务器不可用）

数据库角色 `vogo_app`、`vogo_ddl`、`vogo_schema_owner` 是整个 PostgreSQL 实例共有的，不在 `db.dump` 里，
所以新环境先用 `migrate` 建立角色并设置密码，再恢复到另一个库名后切换：

1. 按第 2、3 节准备服务器和镜像（镜像版本不低于备份时的版本）。
2. 按 4.1–4.5 放置部署文件、准备目录和 config.yaml，**`.env` 使用原环境离线保存的那份**，不要重新生成
   （AES Key 和身份哈希密钥必须与备份一致；数据库和 Redis 密码可以沿用）。
3. 按 4.6 启动 postgres、redis 并执行一次 `docker compose run --rm migrate`（在空的 `vogo` 库上建立角色和结构）。
   **不要执行 `docker compose up -d`**。
4. 把备份目录拷到新服务器（例如 `/var/backups/vogo/vogo-20261203-030000`），然后：

   ```bash
   cd /opt/vogo
   B=/var/backups/vogo/vogo-20261203-030000
   ./backup/vogo-restore.sh database "$B" vogo_restored
   docker compose exec postgres psql -U postgres -d postgres -v ON_ERROR_STOP=1 \
     -c "ALTER DATABASE vogo RENAME TO vogo_empty" \
     -c "ALTER DATABASE vogo_restored RENAME TO vogo"
   docker compose exec postgres dropdb -U postgres vogo_empty
   rm -rf data/server && ./backup/vogo-restore.sh files "$B" /opt/vogo/data/server
   chown -R 10001:10001 data/server
   docker compose run --rm migrate status
   docker compose run --rm migrate          # 备份比镜像旧时升级到当前版本
   docker compose up -d
   ```

5. 把 DNS 指向新服务器，按 4.8 验证，按第 7 节安装备份。

## 10. 升级

升级只有向前迁移，没有回退脚本；回退靠升级前的整库备份。

```bash
cd /opt/vogo
# 1. 读新版本的发布说明；对比新发布包里的部署文件
diff -u config.yaml /tmp/vogo-release/deploy/config.example.yaml   # 新增的配置项手工合并进 config.yaml
diff -u .env.example /tmp/vogo-release/deploy/.env.example        # 新增的变量按说明加进 .env
# 其他部署文件（docker-compose.yml、Caddyfile、backup/*、README.md）直接用新版覆盖；不要覆盖 .env 和 config.yaml

# 2. 导入新镜像（第 3 节），并在升级前做一次备份、改名留存
gunzip -c vogo-server-<新版本>.tar.gz | docker load
systemctl start vogo-backup.service && systemctl status vogo-backup.service --no-pager
mv /var/backups/vogo/vogo-<刚才的时间> /var/backups/vogo/keep-before-upgrade-<新版本>

# 3. 停止旧 Server，改镜像，迁移数据库
docker compose stop server
vi .env                                  # 把 VOGO_IMAGE 改成 vogo-server:<新版本>
docker compose config -q
docker compose run --rm migrate status
docker compose run --rm migrate

# 4. 启动新版本并验证
docker compose up -d
docker compose ps
curl -fsS https://<主域名>/api/v1/health && echo
```

- 先停旧 Server 再迁移：避免旧代码在新结构上继续写数据；新镜像在迁移前也会因版本不一致拒绝启动。
- 迁移失败或新版本有严重问题时：把 `VOGO_IMAGE` 改回旧版本，用 `keep-before-upgrade-<新版本>` 按 9.1 恢复。
  迁移失败时数据库可能已部分变更，不要让旧版本直接连上去运行。
- 更新了备份脚本或 systemd 单元时，按 7.2 重新 `install` 并 `systemctl daemon-reload`。
- 升级第三方镜像（caddy、postgres、redis）：`docker compose pull caddy redis && docker compose up -d caddy redis`。
  PostgreSQL 只在 16.x 小版本内这样升级；升级大版本（17 等）需要用整库备份导出、在新版本上恢复，不能直接换镜像。

## 11. 日常运维

```bash
cd /opt/vogo
docker compose ps                         # 状态与健康检查
docker compose logs --since 1h server     # Server 日志（JSON，含 traceId）；caddy、postgres、redis 同理
docker compose up -d server               # 改 .env 或 config.yaml 后重建 server
docker compose restart server             # 只重启进程（不读取新的 .env）
docker compose down                       # 停止并删除全部容器（数据在 data/，不受影响）；不要加 -v
df -h /opt/vogo /var/backups/vogo         # 磁盘
systemctl list-timers vogo-backup.timer   # 下一次备份
```

容器日志由 Docker 按每个容器 5 × 50 MB 轮转。需要长期留存或集中检索时，接入你自己的日志采集系统。

## 12. 常见启动失败

先看 `docker compose ps` 哪个服务不正常，再看它的日志 `docker compose logs <服务>`。Server 的启动检查失败时，
日志里有 `启动安全配置校验失败` 或 `启动配置校验失败`，后面是具体原因，容器随后退出并不断重启。

| 现象或日志 | 原因 | 处理 |
| --- | --- | --- |
| `docker compose` 报 `缺少 VOGO_XXX，见 .env.example` | `.env` 缺必填项，或当前目录不是部署目录 | 在部署目录执行；补全 `.env` |
| `Pool overlaps with other one on this address space` | 私有子网与宿主机已有网络冲突 | 改 `VOGO_NETWORK_SUBNET`，同时把 `VOGO_PROXY_IP` 改到新子网内 |
| caddy 日志里证书申请失败（`challenge failed`、`timeout`） | DNS 未指向本机、80/443 未开放，或触发了 Let's Encrypt 频率限制 | 检查 DNS 和安全组；频率限制要等待，期间不要反复清空 `data/caddy` |
| postgres 一直不 healthy，日志提示数据目录不兼容 | `data/postgres` 是其他大版本留下的数据 | 换空目录重新初始化，或按大版本升级流程处理 |
| migrate 报 `password authentication failed for user "postgres"` | PostgreSQL 初始化之后改过 `VOGO_DB_ADMIN_PASSWORD`；`.env` 改了不会同步到数据库 | 按 6.2 在容器内把 `postgres` 的密码改成 `.env` 里的值 |
| `生产模式必须覆盖仓库默认的 jwt.accessSecret`、`... 长度不能少于 32 字节`、`... 必须使用不同密钥` | JWT 或开放接口签名密钥未注入、太短或互相重复 | 用 `openssl rand -hex 32` 重新生成对应项，`docker compose up -d server` |
| `生产模式配置 database.default.pass 不能为空或使用仓库默认密码`（`database.ddl.pass`、`redis.default.pass` 同理） | 对应密码为空或是 `123456` | 检查 `.env` 的 `VOGO_DB_PASSWORD`、`VOGO_DB_DDL_PASSWORD`、`VOGO_REDIS_PASSWORD` |
| Server 报 `password authentication failed for user "vogo_app"`（或 `vogo_ddl`） | 没执行过 migrate；或 migrate 之后改了 `.env` 的数据库密码 | 首次部署执行 4.6；改过密码按 6.2 同步数据库 |
| `生产模式的 Server 数据库角色 ... 必须是 NOSUPERUSER ...` 等角色权限错误 | `config.yaml` 把 `database.default`/`ddl` 的 user 改成了 postgres 或其他角色，或角色权限被手工改动 | user 必须是 `vogo_app`、`vogo_ddl`；权限被手工改过时，按初始化 SQL（`public.sql` 开头的角色与授权语句）改回 |
| Server 日志 `数据库版本核对失败`，原因是 `数据库版本 X 低于程序需要的 Y` | 升级镜像后没有执行 migrate，或恢复了旧版本的备份 | `docker compose run --rm migrate status`，然后 `docker compose run --rm migrate` |
| Server 或 migrate 报 `数据库版本 X 高于程序版本 Y`、`数据库比程序新` | `.env` 的 `VOGO_IMAGE` 比数据库执行过的版本旧（回退了镜像却没有恢复升级前的备份） | 换回不低于数据库版本的镜像；要回到旧版本只能按 9.1 恢复升级前的备份 |
| Server 报 `数据库没有迁移记录`；migrate 报 `数据库里已有表，但没有迁移记录` | 库不是用 migrate 建的（例如手工执行了 SQL，或恢复了不含迁移记录的库） | 不要直接运行。只有确认库正是按当前镜像的初始化 SQL 建成的，才执行 `docker compose run --rm migrate baseline` 补记版本；否则换空库重新 migrate 后恢复数据 |
| migrate 报 `另一个 vogo-server migrate 正在执行` | 另一个 migrate 容器还在运行 | `docker compose ps -a` 找到它，等它结束再执行 |
| migrate 报 `迁移 ... 执行后文件内容被改过` 或 `编号低于已执行的最高版本 ... 却没有执行过` | 发布的镜像里迁移文件不符合规则（改了已发布的文件，或插入了更小的编号） | 不要绕过；换回上一个镜像，把错误信息交给开发方 |
| migrate 报 `执行迁移 NNNNN_xxx 失败（第 N 行）` | 该迁移在这个库上执行失败，已整体回滚；之前的迁移已提交 | 不要启动 Server；保留报错，交给开发方修复后用新镜像重跑 migrate，或按 9.1 恢复升级前的备份 |
| `支付配置 AES Key 未配置`、`生产环境必须替换仓库默认的支付配置 AES Key` | `VOGO_PAYMENT_CONFIG_AES_KEY` 为空或是仓库默认值 | 新部署：`openssl rand -hex 16` 生成；已有数据：必须用原来的值 |
| `配置中心 AES Key 必须配置为 16、24 或 32 字节`、`生产环境必须替换仓库默认的配置中心 AES Key` | `VOGO_CONFIG_CENTER_AES_KEY` 长度不对或是默认值 | 同上 |
| `jobCenter.configAesKey must contain 16, 24, or 32 bytes` | `VOGO_JOB_CENTER_AES_KEY` 长度不对 | 同上 |
| `VOGO_JOB_CENTER_AES_PREVIOUS_KEYS must be a JSON object`、`... contains an invalid key ID` | 轮换变量格式错误，或旧编号与当前编号相同 | 写成 `'{"v1":"<旧密钥>"}'`（单引号），旧编号不能等于 `VOGO_JOB_CENTER_AES_KEY_ID` |
| `生产模式的跨域白名单 server.cors.allowedOrigins ... 不能包含本机地址` | 在 config.yaml 里加了 localhost 等 Origin | 同源部署保持 `allowedOrigins: []` |
| `invalid trusted proxy CIDR` | `VOGO_PROXY_IP` 不是合法 IPv4 地址 | 改成子网内的合法地址 |
| server 日志 `permission denied`（上传附件、租户备份） | `data/server` 不属于 uid 10001 | `chown -R 10001:10001 /opt/vogo/data/server` |
| server 反复重启，日志是配置读取错误；`ls -ld config.yaml` 显示它是目录或权限 600 | 启动前没有复制 `config.yaml`，Docker 在部署目录自动建了同名空目录；或文件权限不让 uid 10001 读 | 是目录时 `rmdir config.yaml`；按 4.4 复制并 `chmod 644 config.yaml`，再 `docker compose up -d server` |
| 所有访客显示同一个 IP，或很快触发登录限流 | Caddy 的地址与 `VOGO_PROXY_IP` 不一致，Server 没有信任它转发的客户端 IP | 不要单独修改 compose 里 caddy 的地址；两者都由 `VOGO_PROXY_IP` 决定 |
| 会员第三方登录报 `login_origin_not_configured` | `VOGO_MEMBER_LOGIN_ORIGIN` 不是合法的 https 地址 | 检查 `VOGO_DOMAIN` 只填域名，不带 `https://` 和路径 |
| 日志提示 `sslmode=disable` 告警 | 数据库连接不加密 | 本方案数据库只在 compose 私有网络内可达，可以忽略 |

## 13. 本方案不包含的内容

- **Agent 网关**（`agentManager.enabled`）：需要单独的 mTLS 端口和证书，Caddy 不代理它，本方案保持关闭。
  需要时参考 `scripts/vogo/README.md` 的 Agent 说明另行规划。
- **多实例与高可用**：本方案是单实例。PostgreSQL、Redis 没有主从，服务器整机故障按 9.2 从备份恢复，
  恢复点是最近一次备份（最多丢失约 24 小时的数据）。
- **异地备份、监控告警**：备份只写本机 `BACKUP_DIR`；请自行同步到异地，并对 `vogo-backup.service` 失败、
  磁盘使用率、`docker compose ps` 的健康状态配置告警。
