# Vogo 生产部署手册（单实例：Docker Compose 或物理机 systemd）

本手册从一台空服务器开始，部署可对外服务的 Vogo，并配置每天的整库备份、恢复演练和升级流程。
仓库 `docs/deployment.md` 指向本文件；发布包（GitHub Release 的 `vogo-<版本>-linux-<架构>.tar.gz`，
或 `./scripts/vogo/vogo.sh package`）的 `deploy/` 目录带有同一份手册。
服务器上的命令都假定以 root 身份执行（先 `sudo -i`），部署目录是 `/opt/vogo`。

第 1–14 节是 Docker Compose 方案。不用 Docker、把 PostgreSQL、Redis 和 Server 直接装在服务器上的方案见
[第 15 节](#15-物理机部署systemd)，它与 Docker 方案共用密钥清单（第 5 节）、整库备份（第 7 节）和迁移规则（4.6）。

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
12. [上传文件病毒扫描（可选）](#12-上传文件病毒扫描可选)
13. [常见启动失败](#13-常见启动失败)
14. [本方案不包含的内容](#14-本方案不包含的内容)
15. [物理机部署（systemd）](#15-物理机部署systemd)

## 1. 架构与文件

```text
浏览器 ──80/443──▶ caddy ──▶ server:8888 ──▶ postgres:5432
                (自动 HTTPS)  (后台 /admin/、门户 /、接口 /api/v1)
                                    └──────▶ redis:6379
```

- **caddy**：唯一对外开放端口的服务。自动申请和续期 Let's Encrypt 证书，把 HTTP 跳转到 HTTPS，全部请求转发给 server。
- **server**：Vogo Server 镜像。一个二进制同时提供后台、门户和接口，三者同源，所以跨域白名单保持为空。
  以非 root 用户（uid/gid 10001）运行，`GF_GMODE=product`，启动时执行生产检查（见第 13 节）。
- **postgres**：PostgreSQL 16，只在 compose 私有网络内可达。
- **redis**：Redis 7.4，只在私有网络内可达，要求密码，开启 AOF 持久化。
- **migrate**：一次性任务，执行 `vogo-server migrate` 初始化或升级数据库。平时不运行（compose profile `tools`）。

compose 私有网络使用固定子网（默认 `172.28.0.0/24`），Caddy 固定在 `172.28.0.10`。Server 只信任这个地址转发的
`X-Forwarded-For`，从而拿到真实客户端 IP；其他来源伪造的转发头不生效（规则见 `docs/client-ip-trust.md`）。

### 本目录文件

| 文件                                                | 作用                                                                                                      | 是否随发布包分发 |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------------- | ---------------- |
| `README.md`                                         | 本手册                                                                                                    | 是               |
| `docker-compose.yml`                                | 五个服务的定义                                                                                            | 是               |
| `Caddyfile`                                         | Caddy 站点与反向代理配置                                                                                  | 是               |
| `config.example.yaml`                               | Server 配置模板，只有非敏感项                                                                             | 是               |
| `.env.example`                                      | 环境变量清单，只有变量名和生成方法                                                                        | 是               |
| `init-env.sh`                                       | 由 `.env.example` 生成 `.env` 并填好全部必填密钥；在数据目录的 `master-keys/` 生成第一把本地主密钥（5.4） | 是               |
| `backup/vogo-backup.sh`                             | 整库备份与保留清理                                                                                        | 是               |
| `backup/vogo-restore.sh`                            | 恢复数据库、恢复附件、逐表计数                                                                            | 是               |
| `backup/vogo-backup-lib.sh`                         | 上面两个脚本共用的函数                                                                                    | 是               |
| `backup/vogo-backup.service`、`.timer`              | systemd 定时任务（每天 03:00）                                                                            | 是               |
| `backup/vogo-backup.env.example`                    | 定时任务参数模板                                                                                          | 是               |
| `systemd/config.example.yaml`                       | 物理机部署的 Server 配置模板（监听本机、数据库与 Redis 在 127.0.0.1）                                     | 是               |
| `systemd/vogo.env.example`                          | 物理机部署的环境变量清单（变量名与 `.env.example` 相同）                                                  | 是               |
| `systemd/vogo-server.service`                       | 物理机部署的 Server 服务单元（含加固项）                                                                  | 是               |
| `systemd/vogo-healthcheck.sh`、`.service`、`.timer` | 外部健康探测：每分钟检查一次，连续失败时执行告警命令                                                      | 是               |
| `systemd/healthcheck.env.example`                   | 健康探测与告警命令参数模板                                                                                | 是               |
| `systemd/Caddyfile`、`systemd/nginx-vogo.conf`      | 物理机部署的反向代理示例（二选一）                                                                        | 是               |
| `Dockerfile`、`Dockerfile.dockerignore`             | 在仓库根目录构建镜像                                                                                      | 否（只在仓库里） |

部署后在部署目录生成、**不提交、不进发布包**的文件：`.env`（启动用的密钥和密码）、`config.yaml`（实际配置）、
`data/`（全部数据，含本地主密钥 `data/server/master-keys/`，5.4）。

### 名词

- **部署目录**：放上表文件的目录，本文统一用 `/opt/vogo`。
- **`VOGO_DATA_DIR`**：Docker 部署时宿主机上存放全部数据的目录，默认 `/opt/vogo/data`，下面有 `postgres/`、`redis/`、`caddy/`、`server/`。
- **数据目录**：Server 所有落盘内容所在的固定目录，见下一小节。
- **整库备份**：本手册第 7 节的运维备份，备份整个数据库和数据目录里的附件、租户备份，用于灾难恢复。
- **租户备份**：后台「租户备份」功能导出的单个租户数据，文件放在数据目录的 `backups/`；在后台「系统配置 → 导出配置 →
  租户备份和数据导出存放位置」选一个对象存储配置后，新的备份和数据导出同时上传到那里（默认只存本地目录）。它是业务功能，不能代替整库备份；
  整库备份会把这些文件一起带走。

### 数据目录

Server 要写磁盘的内容都放在数据目录下，位置固定，不能配置：

- 生产模式（`GF_GMODE=product`）是 `/data/vogo`。Docker 部署是容器里的 `/data/vogo`，compose 把宿主机的
  `${VOGO_DATA_DIR}/server`（默认 `/opt/vogo/data/server`）挂进去；物理机部署就是本机的 `/data/vogo`。
- 开发模式是服务运行目录下的 `vogo/`。
- 子目录不存在时，Server 启动时自己创建；建不了（例如没有写权限）时不启动。
- 数据目录要属于运行 Server 的账号、权限 700：Docker 是 uid 10001（4.2），物理机是 `vogo`（15.3）。

| 子目录         | 内容                                                                                                                                                 | 整库备份                       |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------ |
| `logs/`        | Server 日志，按天一个文件，JSON 每行一条，同时输出到标准输出（15.11）                                                                                | 否                             |
| `upload/`      | 本地存储的附件。存储配置里本地存储的路径填 `upload/` 下的相对子目录（不能是绝对路径或含 `..`）；内置的本地存储是 `default`，文件在 `upload/default/` | 是                             |
| `backups/`     | 租户备份和租户数据导出                                                                                                                               | 是                             |
| `master-keys/` | 本地主密钥文件（5.4）                                                                                                                                | 否，和 `.env` 一起另外离线保存 |
| `log-forward/` | 日志外发的运行状态 `runtime-state.json`（服务运行日志已发到的时间点）                                                                                | 否                             |
| `tmp/`         | CSV 导出、附件打包等过程中的临时文件                                                                                                                 | 否                             |

只有日志能放到别处：在 config.yaml 配置 `logger.path`，没配置时写到 `logs/`。

## 2. 服务器准备

| 项目 | 要求                                                                                             |
| ---- | ------------------------------------------------------------------------------------------------ |
| 系统 | 64 位 Linux（x86_64 或 arm64），使用 systemd（备份定时任务依赖它）                               |
| 软件 | Docker Engine 与 Docker Compose v2 插件（`docker compose version` 能输出版本）、openssl          |
| 配置 | 建议至少 2 核 4 GB 内存。这是经验值，未做压测；按租户数和访问量调整                              |
| 磁盘 | 数据库 + 附件 + 日志 + Docker 镜像，再加本机备份（约 11 份完整副本，见 7.3）。备份最好放另一块盘 |
| 网络 | 入站开放 TCP 80、443（HTTP/3 另需 UDP 443）；PostgreSQL、Redis 不对外开放                        |
| 域名 | 主域名（以及其他租户域名）的 A/AAAA 记录指向本机；Caddy 申请证书前必须生效                       |
| 时间 | 开启 NTP 同步（证书、JWT 过期、备份目录名都依赖时间）；时区建议 `Asia/Shanghai`                  |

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
# 在仓库根目录、要发布的提交上执行；<版本> 例如 2026.12.03（只能含字母、数字和 . _ + -）
docker build -f deploy/Dockerfile --build-arg VOGO_VERSION=<版本> --build-arg VOGO_COMMIT="$(git rev-parse HEAD)" \
  -t vogo-server:<版本> .
# 构建机与服务器 CPU 架构不同时加 --platform，例如 --platform linux/amd64（跨架构模拟构建很慢）
docker run --rm vogo-server:<版本> version   # 输出 vogo-server version=<版本> commit=<提交> buildTime=<UTC 时间>
```

版本号、提交号和构建时间写进二进制，`vogo-server version`、Server 启动日志第一行（`Vogo Server 启动 version=...`）
和后台「服务监控」页的「运行环境」都能看到。构建上下文不含 `.git`，不传 `VOGO_COMMIT` 时提交号显示 `unknown`。

构建分三个阶段：

1. **frontend**：`pnpm install --frozen-lockfile` 后分别构建后台 `@vben/web-antd-vogo`（base `/admin/`）和门户
   `@vben/portal`（base `/`）。
2. **server**：把两套 `dist` 放进 GoFrame 资源目录的 `public/admin` 和 `public/portal`，`gf pack` 生成
   `internal/packed` 资源代码，运行 `TestEmbeddedProductFrontends` 校验两个入口页及其引用资源都已内嵌，再编译 Server。
   步骤与 `scripts/vogo/vogo.sh` 的生产构建相同。
3. **运行镜像**：alpine + 单个二进制 + tini，uid 10001 运行，内置存活检查 `GET /api/v1/health/live`（见 11.1）。
   镜像不含配置文件和任何密钥。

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

Server 容器以 uid/gid 10001 运行，`data/server` 挂成容器里的数据目录 `/data/vogo`（见第 1 节「数据目录」）。
Docker 自动创建的挂载目录属于 root，Server 无法写入，所以先建好并改属主和权限：

```bash
cd /opt/vogo
mkdir -p data/server
chown 10001:10001 data/server && chmod 700 data/server
```

子目录（`logs/`、`upload/`、`backups/` 等）由 Server 启动时自己创建。`data/postgres`、`data/redis`、`data/caddy`
由各自镜像在首次启动时自行处理，不需要预建。修改了 `VOGO_DATA_DIR` 时，在那个目录下做同样的操作。

### 4.3 生成 .env

```bash
cd /opt/vogo
./init-env.sh          # 生成 .env：7 个必填密钥已随机填好，权限 600，屏幕上不显示任何值；已有 .env 时拒绝覆盖
                       # 同时生成 data/server/master-keys/<指纹>.key：第一把本地主密钥（目录 700、文件 600）；目录里已有文件时不再生成
chown -R 10001:10001 data/server   # init-env.sh 以 root 生成主密钥，容器以 uid 10001 运行，要能读
vi .env                # 只需手工填写站点四项
```

修改了 `VOGO_DATA_DIR` 时，用第三个参数指定主密钥目录：`./init-env.sh .env .env.example <VOGO_DATA_DIR>/server/master-keys`。

| 变量                 | 填写内容                                                                                  |
| -------------------- | ----------------------------------------------------------------------------------------- |
| `VOGO_DOMAIN`        | 主域名，例如 `vogo.example.com`。后台 `https://<主域名>/admin/`，门户 `https://<主域名>/` |
| `VOGO_EXTRA_DOMAINS` | 其他需要证书的租户域名，空格分隔；没有就留空                                              |
| `ACME_EMAIL`         | 接收证书通知的邮箱                                                                        |
| `VOGO_IMAGE`         | 第 3 节导入的镜像，例如 `vogo-server:<版本>`                                              |

其余可选项和每个密钥的说明见第 5 节。**生成后立刻把 `.env` 和 `data/server/master-keys/` 另存一份到离线位置**
（密码管理器或加密存储）。它们都不在整库备份里；本地主密钥丢了，用它加密的数据无法解密（见 5.4）。
一开始就用外部 KMS、从没选过本地主密钥时，可以删掉 `master-keys/` 里的主密钥文件。

### 4.4 准备 config.yaml

```bash
cd /opt/vogo
cp config.example.yaml config.yaml
chmod 644 config.yaml   # 容器内 uid 10001 要能读；文件里没有密钥
```

模板已经按本方案填好（数据库主机 `postgres`、Redis `redis:6379`、日志写数据目录的 `logs/` 并输出到标准输出等），
一般不用改。需要时按注释修改 SMTP 主机、短信网关地址、私网对象存储放行等非敏感项。
**不要把任何密码或密钥写进 config.yaml**，它们只放 `.env`。

**安全响应头**由 Server 统一发送，Caddy 和 Nginx 示例里不重复设置：

| 响应头                      | 值                                                       | 范围                                                                     |
| --------------------------- | -------------------------------------------------------- | ------------------------------------------------------------------------ |
| `X-Content-Type-Options`    | `nosniff`                                                | 全部响应                                                                 |
| `X-Frame-Options`           | `SAMEORIGIN`                                             | 全部响应                                                                 |
| `Referrer-Policy`           | `strict-origin-when-cross-origin`                        | 全部响应                                                                 |
| `Permissions-Policy`        | 关闭摄像头、麦克风、定位、支付、USB 和运动传感器         | 全部响应                                                                 |
| `Strict-Transport-Security` | `max-age=31536000`（不含 `includeSubDomains`）           | 只在 HTTPS 访问时：直连 TLS，或可信代理转发的 `X-Forwarded-Proto: https` |
| `Content-Security-Policy`   | 见 `server.securityHeaders.contentSecurityPolicy` 的注释 | 只在后台 `/admin/` 和门户 `/` 的入口页                                   |

默认 CSP 允许后台菜单内嵌外部 https 页面、显示任意 http/https 图片（租户 Logo、对象存储直链）。需要收紧或放行其他来源时，
在 config.yaml 写完整策略并保留 `script-src`；Server 会把入口页内联脚本的 sha256 自动追加进去，不要写 `'unsafe-inline'`。
改完重启 Server，在浏览器开发者工具的控制台确认没有 `Content Security Policy` 拦截报错。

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
  有比已执行最高编号还低、却没执行过的迁移。处理方法见第 13 节。

### 4.7 启动

```bash
cd /opt/vogo
docker compose up -d                 # caddy 等 server 的存活检查通过后才启动，需要几十秒
docker compose ps                    # server 显示 healthy
docker compose logs -f server caddy  # 观察启动日志，Ctrl+C 退出
```

### 4.8 验证

```bash
curl -fsS https://<主域名>/api/v1/health && echo
# {"status":"ok","checks":{"database":"ok","redis":"ok"}}
```

这是就绪检查：数据库或 Redis 任一不可用时返回 HTTP 503，正文里对应项是 `fail`（规则见 11.1）。

然后用浏览器打开 `https://<主域名>/admin/`。默认超级管理员的账号和初始密码见初始化说明；首次登录会强制修改密码，
改完才能进行其他操作。门户在 `https://<主域名>/`。

接着在「系统管理 → 系统配置 → 加密主密钥」配置主密钥（5.4）：选外部 KMS，或选本地主密钥里 `init-env.sh` 生成的那个指纹。
没配置之前后台顶部一直提示，保存短信、存储、支付等密钥和开启两步验证等功能都不可用。

最后按第 7 节安装整库备份，并立即手工执行一次。

## 5. 密钥清单

启动用的密钥和密码只放在部署目录的 `.env`（权限 600）。docker compose 读取它并按 `docker-compose.yml` 传给容器；
`config.yaml` 里对应项一律留空，环境变量优先于配置文件。`init-env.sh` 用 `openssl rand -hex N` 生成必填密钥：
十六进制字符串不含 `$`、引号和空格，compose 不会误解析；`N` 个随机字节输出 `2N` 个字符。

存进数据库的密钥和敏感数据（短信、存储、支付、身份源等的密钥，两步验证密钥，手机号等）用加密主密钥加密，
不在 `.env` 里，见 5.4。

### 5.1 必填密钥（init-env.sh 自动生成）

「长度」按字节计，十六进制字符串每个字符算 1 字节。

| 变量                             | 用途                                                               | 长度要求                                    | 生成命令                          | 丢失或更换的后果                                                                    |
| -------------------------------- | ------------------------------------------------------------------ | ------------------------------------------- | --------------------------------- | ----------------------------------------------------------------------------------- |
| `VOGO_JWT_ACCESS_SECRET`         | 后台登录 JWT 签名                                                  | ≥32，不能是仓库默认值，三个签名密钥互不相同 | `openssl rand -hex 32`（64 字符） | 全部后台会话失效，重新登录即可；没有数据损失                                        |
| `VOGO_JWT_MEMBER_ACCESS_SECRET`  | 会员登录 JWT 签名                                                  | 同上                                        | `openssl rand -hex 32`            | 全部会员会话失效，重新登录即可                                                      |
| `VOGO_OPENAPI_CREDENTIAL_SECRET` | 开放接口 Token 与 publicKey 签名                                   | 同上                                        | `openssl rand -hex 32`            | 已发出的全部开放接口 Token 和 publicKey 失效，需要在后台重新生成并通知调用方        |
| `VOGO_DB_PASSWORD`               | 数据库角色 `vogo_app`（Server 业务连接）的密码                     | 非空，不能是 `123456`                       | `openssl rand -hex 24`（48 字符） | 丢失：用超级用户重设即可，没有数据损失。更换步骤见 6.2                              |
| `VOGO_DB_DDL_PASSWORD`           | 数据库角色 `vogo_ddl`（可视化建表）的密码                          | 同上                                        | `openssl rand -hex 24`            | 同上                                                                                |
| `VOGO_DB_ADMIN_PASSWORD`         | 超级用户 `postgres` 的密码：PostgreSQL 首次初始化和 `migrate` 使用 | 非空                                        | `openssl rand -hex 24`            | 丢失：在容器内本地重设（6.2）。只改 `.env` 不会改数据库里的密码，migrate 会认证失败 |
| `VOGO_REDIS_PASSWORD`            | Redis `requirepass`，Server 用同一个值连接                         | 非空，不能是 `123456`                       | `openssl rand -hex 24`            | 丢失：重新生成后重建 redis 和 server 即可（6.1）；Redis 里只有会话和缓存            |

**整库备份与 .env 的关系**：`.env` 里没有给数据库数据加密的密钥。用备份恢复时沿用原来的 `.env`，
已发出的开放接口 Token 和 publicKey 才能继续使用；备份里的密文能否解开取决于加密主密钥，见 5.4。
`.env` 与备份分开、离线保存，每次更换密钥后更新离线副本。

### 5.2 站点与网络变量

| 变量                  | 必填 | 说明                                                                                           |
| --------------------- | ---- | ---------------------------------------------------------------------------------------------- |
| `VOGO_DOMAIN`         | 是   | 主域名。也用来生成会员第三方登录回调地址 `VOGO_MEMBER_LOGIN_ORIGIN=https://<主域名>`           |
| `VOGO_EXTRA_DOMAINS`  | 否   | 其他租户域名，空格分隔，Caddy 为它们签发证书                                                   |
| `ACME_EMAIL`          | 是   | Let's Encrypt 账号邮箱                                                                         |
| `VOGO_IMAGE`          | 是   | Server 镜像名与版本，server 和 migrate 共用                                                    |
| `VOGO_DATA_DIR`       | 否   | 宿主机上存放全部数据的目录，默认 `./data`（相对部署目录）；其中 `server/` 是 Server 的数据目录 |
| `VOGO_NETWORK_SUBNET` | 否   | 私有网络子网，默认 `172.28.0.0/24`；与宿主机已有网络冲突时修改                                 |
| `VOGO_PROXY_IP`       | 否   | Caddy 固定地址，默认 `172.28.0.10`；必须在上面的子网内，改子网时一起改                         |

### 5.3 可选密钥（按需填写）

| 变量                                 | 说明                                                                              | 来源       |
| ------------------------------------ | --------------------------------------------------------------------------------- | ---------- |
| `VOGO_SMTP_PASSWORD`                 | 告警邮件 SMTP 密码；同时在 config.yaml 填 `jobCenter.alert.smtp` 的主机、用户名等 | 邮件服务商 |
| `VOGO_SMS_HTTP_TOKEN`                | HTTP 短信网关 Token；同时在 config.yaml 填 `sms.http.endpoint`                    | 短信服务商 |
| `VOGO_IDENTITY_HTTP_ALLOWED_ORIGINS` | 企业身份源（OIDC/OAuth）在私网时放行的精确 Origin，逗号分隔                       | 部署者     |
| `VOGO_IDENTITY_LDAP_ALLOWED_ADDRS`   | 企业 LDAP 允许连接的 `host:port`，逗号分隔                                        | 部署者     |

### 5.4 加密主密钥

存进数据库的密钥和敏感数据都用信封加密：Server 在本地生成数据密钥，用它加密业务数据；数据密钥再用加密主密钥加密，
和业务密文一起存进数据库。主密钥在后台「系统管理 → 系统配置 → 加密主密钥」配置，不在 `.env` 和 `config.yaml` 里。

- 这个分组只有平台（默认租户）能看到，默认只授予超级管理员（权限码 `system:encryption:list`、`system:encryption:manage`）。
- 保存主密钥、删除历史主密钥要输入当前账号的密码；开了两步验证的还要输入动态码。
- 保存前先用新主密钥加密、再解开一次，失败不保存。
- 换了主密钥，全部平台管理员都会收到站内信，操作日志记一条（不含任何密钥）。

主密钥有两种来源，二选一：

| 来源                                                       | 后台填写                                                                                                                                           | 访问方式                                                                          |
| ---------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| 外部 KMS：AWS、阿里云、腾讯云、华为云、Azure、Google Cloud | 服务商；区域（Azure 填 Key Vault 地址）；密钥编号（AWS 可填 ARN，Google 填密钥的资源名）；Azure 还要填密钥版本；可选的专属或内网 KMS 地址（https） | 云服务器的角色（RAM 角色、IAM 角色等），由各家 SDK 的默认凭据链取得；不配置 AK/SK |
| 本地主密钥文件                                             | 选用哪一把（按指纹）                                                                                                                               | Server 读本地主密钥目录里的文件                                                   |

**外部 KMS**

- 在云厂商的 KMS 建一把密钥：Azure 用 RSA 密钥，其他几家用对称密钥。打开删除保护和自动轮换。
  密钥被删除或禁用后，用它加密的数据永久解不开。
- 给 Server 所在的云服务器绑定角色，角色要有这把密钥的加密和解密权限。
- Docker 部署时，容器经云服务器的实例元数据取角色凭据。AWS 实例要求 IMDSv2 时，把实例元数据的响应跳数上限
  （`HttpPutResponseHopLimit`）设为 2，否则容器里取不到凭据。

**本地主密钥文件**

- 主密钥目录是数据目录下的 `master-keys/`，不能配置。Docker 部署是宿主机的 `/opt/vogo/data/server/master-keys/`
  （容器里的 `/data/vogo/master-keys/`）；物理机是 `/data/vogo/master-keys/`。
- 一个文件一把主密钥：内容是 base64 编码的 32 字节随机数，一行。文件名用「指纹.key」，指纹是这 32 字节
  SHA-256 的前 8 字节（16 位十六进制）。Server 按文件内容算指纹，文件名只为方便辨认。
- 目录权限 700、文件 600，都属于运行 Server 的账号（Docker 镜像是 uid 10001，物理机是 `vogo`）。
  文件对组或其他用户有任何权限时不加载，日志记 `本地主密钥文件权限过宽，未加载`。
- Server 每 30 秒重新扫描一次目录，放进新文件后不用重启。
- 也可以用环境变量 `VOGO_LOCAL_MASTER_KEYS`（逗号分隔的 base64）提供主密钥，和目录里的文件一起加载。
  本方案用目录，compose 没有传这个变量。
- 第一把由 `init-env.sh` 生成，就在上面的主密钥目录里；目录里已有文件时不再生成。
- 再加一把（换主密钥时用）：

  ```bash
  cd /opt/vogo/data/server           # 物理机：cd /data/vogo
  K=$(openssl rand -base64 32)
  F=$(printf '%s' "$K" | openssl base64 -d -A | openssl dgst -sha256 -binary | head -c 8 | od -An -tx1 | tr -d ' \n')
  (umask 077; printf '%s\n' "$K" > "master-keys/$F.key"); unset K
  chown 10001:10001 "master-keys/$F.key"   # 物理机：chown vogo:vogo
  echo "$F"                                # 指纹，在后台选它
  ```

  也可以在后台点「生成主密钥」：生产环境页面只显示一次主密钥和指纹，不保存，并给出处理这次请求的 Server 的主密钥目录；
  把主密钥写进 `master-keys/<指纹>.key`，权限和属主同上。

**多台服务器**：本方案是单实例。多台 Server 共用一个数据库时，每台都要放同一组本地主密钥文件（当前主密钥和全部历史主密钥）。
「系统配置 → 加密主密钥」列出每台 Server 持有的指纹（每 30 秒上报一次，90 秒没上报的不显示）。缺文件的那台解不开对应的密文，
日志里写明缺少的指纹（见第 13 节）。

**未配置主密钥时**：服务照常启动，日志警告 `未配置加密主密钥`，平台管理员登录后台时顶部提示。需要加密的功能不可用，
提示「未配置加密主密钥，请平台管理员在「系统管理 → 系统配置 → 加密主密钥」中配置后再使用此功能」：保存短信、邮件、通知渠道、
对象存储、支付、身份源、OAuth、日志外发、配置中心密文项、系统参数密文、Agent 密钥；开启两步验证；会员手机号登录和注册；
找回密码；执行带参数的任务。

**签名密钥**：找回密码验证码、会员手机号哈希、会员 OAuth 校验值等要求「同样输入得到同样结果」，用签名密钥计算。
第一次配置主密钥时系统生成签名密钥，用主密钥加密后存在系统配置里。换主密钥只重新加密它，它本身不变，
已有的手机号哈希照常能查到。

**备份要求**：

- 整库备份里只有被主密钥加密的密文，没有主密钥。只有备份、没有主密钥，恢复出的数据库里这些密文都解不开。
- 外部 KMS：恢复到的环境要能访问同一把 KMS 密钥（同一账号，或被授权的角色）。还有备份在用的 KMS 密钥不能删除。
- 本地主密钥：`master-keys/` 要和 `.env` 一起离线备份，每次加了主密钥后更新离线副本。恢复时把同一组文件放回主密钥目录。
  本地主密钥文件全部丢失，等于用它加密的数据全部丢失。

### 5.5 由 compose 设置、不需要填写的变量

`GF_GMODE=product`、`GF_GCFG_PATH=/app/config`、`TZ=Asia/Shanghai`、
`VOGO_TRUSTED_PROXY_CIDRS=<VOGO_PROXY_IP>/32`、`VOGO_MEMBER_LOGIN_ORIGIN=https://<VOGO_DOMAIN>`。

### 5.6 本方案不使用的变量

以下变量 Server 能识别，但本方案不需要，`docker-compose.yml` 也没有传入：

- `VOGO_CORS_ALLOWED_ORIGINS`：跨域白名单。后台、门户、接口同源，保持为空。
- `AWS_ACCESS_KEY_ID`、`AWS_SECRET_ACCESS_KEY`、`AWS_SESSION_TOKEN`、`AWS_CONTAINER_*`：附件存储使用 S3 且凭据来源选环境变量时才需要；
  一般在后台存储配置里填写凭据（用加密主密钥加密保存）。外部 KMS 用云服务器角色，也不用它们。
- `VOGO_LOCAL_MASTER_KEYS`：本地主密钥的环境变量写法。本方案用主密钥目录（5.4）。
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

### 6.3 更换加密主密钥

换主密钥不改 `.env`，也不用重启 Server。保存后新的密文用新主密钥；原来的主密钥自动进入「历史主密钥」，继续用来解开旧密文。
主密钥的配置方法见 5.4。

1. 准备新主密钥：
   - 外部 KMS：建好新密钥，给云服务器的角色授权。
   - 本地主密钥：按 5.4 再加一把，把同一个文件放到每台服务器的主密钥目录；在「系统配置 → 加密主密钥」确认每台都有这个指纹。
2. 在「系统管理 → 系统配置 → 加密主密钥」选新主密钥并保存（输入当前密码，开了两步验证的还要动态码）。保存前自检，
   保存后全部平台管理员收到站内信。
3. 点「重新加密全部密文」：后台逐租户、逐字段扫描，把旧密文改用新主密钥。只换信封里加密数据密钥的那一条，业务密文不动。
   每批 500 条，页面显示进度和各主密钥还剩多少密文；全平台同时只跑一个。中断（例如 Server 重启）后再点一次，
   已经改好的会跳过。
4. 任务跑完、统计里旧主密钥为 0 后，才能在「历史主密钥」里删除它（同样要输入密码和动态码）。
5. 旧主密钥的保留：
   - 本地主密钥文件在删除历史主密钥之前必须留在每台服务器上，否则那台解不开旧密文。
   - 删除之后，旧主密钥文件（或旧 KMS 密钥）还要离线保留，直到换主密钥前做的整库备份全部过期（约 4 周，见 7.3）。
     那些备份里的密文只能用旧主密钥解开：用它们恢复时，把旧文件放回主密钥目录，或保证旧 KMS 密钥还能访问。
     换主密钥前导出的租户备份文件（数据目录的 `backups/`）也是这样，重新加密任务不改这些文件。

## 7. 整库备份

### 7.1 备份内容

每次备份在备份根目录 `BACKUP_DIR` 下生成一个 `vogo-YYYYMMDD-HHMMSS/` 目录（宿主机本地时间）：

| 文件               | 内容                                                                                                            |
| ------------------ | --------------------------------------------------------------------------------------------------------------- |
| `db.dump`          | `pg_dump -Fc` 导出的整个 `vogo` 库（全部 schema、数据、函数、RLS 策略、对象权限）；一致性快照，备份时不用停服务 |
| `database-acl.tsv` | 库级权限（`pg_dump` 不导出这部分），恢复时重放                                                                  |
| `files.tar.gz`     | 数据目录下的 `upload/`（本地附件）和 `backups/`（租户备份和数据导出），保留数字属主                             |
| `MANIFEST`         | 备份时间、PostgreSQL 版本、表数量、各文件大小                                                                   |
| `SHA256SUMS`       | 以上文件的校验和，恢复前自动核对                                                                                |

备份先写进 `.partial-vogo-...` 临时目录，全部成功才改名，所以名字合规的目录都是完整备份。
数据库先于附件导出：导出后新上传的附件也可能被打包，数据库引用的附件都在包里
（导出后、打包前恰好被删除的附件除外）。

**不在备份里的内容**：

- `.env`、本地主密钥（数据目录的 `master-keys/`）和 `config.yaml`：故意不放进备份目录，不让密钥和加密数据放在一起。
  `.env` 和 `master-keys/` 单独离线保存（5.1、5.4）；`config.yaml` 没有密钥，可以和部署文件一起纳入你自己的配置管理。
  用外部 KMS 时，主密钥在云厂商的 KMS 里，不在本机。
- 数据目录的 `logs/`、`log-forward/`、`tmp/`：日志、日志外发的运行状态和临时文件。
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
vi /etc/vogo/backup.env      # Docker 部署：启用文件中 FILES_DIR、PG_CONTAINER 两行（见下表）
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

| 参数            | 默认值                        | 说明                                                                                                                                                          |
| --------------- | ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `BACKUP_DIR`    | 必填                          | 备份根目录                                                                                                                                                    |
| `FILES_DIR`     | 必填                          | 宿主机上的数据目录：Docker 部署是 `${VOGO_DATA_DIR}/server`（`/opt/vogo/data/server`），物理机是 `/data/vogo`                                                 |
| `FILES_SUBDIRS` | `upload backups`              | `FILES_DIR` 下要打包的子目录，必须都存在。不含 `master-keys/`（本地主密钥另外离线保存，5.4）、`logs/`、`log-forward/`、`tmp/`                                 |
| `PG_CONTAINER`  | 空                            | PostgreSQL 容器名。空表示宿主机上的 PostgreSQL（物理机部署，见 15.10）；Docker 部署设为 `vogo-postgres-1`（compose 项目名 `vogo` + 服务名 `postgres` + 序号） |
| `PG_OS_USER`    | `postgres`                    | `PG_CONTAINER` 为空时，经 `runuser` 执行 `pg_dump` 等命令的操作系统用户                                                                                       |
| `PG_DATABASE`   | `vogo`                        | 要备份的库                                                                                                                                                    |
| `PG_USER`       | `postgres`                    | 经本地套接字连接的数据库用户，不需要密码                                                                                                                      |
| `KEEP_DAILY`    | `7`                           | 每日备份保留几个日期，至少 1                                                                                                                                  |
| `KEEP_WEEKLY`   | `4`                           | 另外保留几个周备份，可为 0                                                                                                                                    |
| `LOG_FILE`      | `$BACKUP_DIR/vogo-backup.log` | 日志文件                                                                                                                                                      |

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

| 情形                                 | 结果                                                                              |
| ------------------------------------ | --------------------------------------------------------------------------------- |
| 本次备份失败                         | 不清理，不删除任何旧备份                                                          |
| 停机或备份中断了几周                 | 按「有备份的日期/周」计数，不按日历天数，旧备份不会因为过期被一次删光             |
| 同一天手工多备份了几次               | 当天只保留最晚的一份（除非它同时是某周的最后一份）                                |
| 系统时间错误生成了「未来」日期的目录 | 它会被当成最新备份，当前周随之错位。保持 NTP 同步；发现后把该目录改名移出         |
| `KEEP_DAILY=1`、`KEEP_WEEKLY=0`      | 只保留最新一份                                                                    |
| 备份目录里混入别人的文件             | 不删别人的文件，目录保留，脚本以非 0 退出                                         |
| 两个备份同时运行                     | 后启动的发现锁 `$BACKUP_DIR/.vogo-backup.lock` 后退出；持锁进程已不存在时自动接管 |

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
export PG_CONTAINER=vogo-postgres-1   # 数据库在容器里；脚本默认连宿主机上的 PostgreSQL
B=$(ls -d /var/backups/vogo/vogo-[0-9]* | sort | tail -n 1); echo "$B"   # 最新一份（不匹配日志文件）
D=vogo_drill_$(date +%Y%m%d)

./backup/vogo-restore.sh database "$B" "$D"       # 校验 SHA256 → 建新库 → 单事务恢复 → 重放库级权限 → 核对表数量
./backup/vogo-restore.sh counts "$D"    > /tmp/drill-counts.tsv
./backup/vogo-restore.sh counts vogo    > /tmp/live-counts.tsv
diff /tmp/live-counts.tsv /tmp/drill-counts.tsv        # 只应在备份之后有写入的表上出现差异，不应有整表为 0 或缺表

./backup/vogo-restore.sh files "$B" /var/tmp/vogo-drill-files
du -sh /var/tmp/vogo-drill-files/* /opt/vogo/data/server/{upload,backups}   # 两边体量应接近

# 清理演练产物
docker compose exec postgres dropdb -U postgres "$D"
rm -rf /var/tmp/vogo-drill-files /tmp/drill-counts.tsv /tmp/live-counts.tsv
```

`vogo-restore.sh` 的规则：目标库不存在就创建，已存在必须是空库；目标目录必须不存在或为空；任何一步失败都以非 0 退出，
数据库恢复失败时删除本次创建的库。日志追加到 `<备份根目录>/vogo-restore.log`。

### 8.2 新环境完整演练

在另一台服务器上按 9.2 完整走一遍（使用同一份 `.env`；本地主密钥用离线保存的 `master-keys/`，外部 KMS 让新服务器的角色
能访问同一把密钥），然后登录后台抽查：租户列表、附件能否打开、支付与配置中心的密文配置能否正常显示
（能显示说明主密钥与备份匹配）。这是唯一能验证「备份 + 离线保存的 .env 和主密钥」确实能恢复业务的方式。

## 9. 正式恢复

恢复从不覆盖现有数据：先恢复到新库、新目录，再停服务、改名切换。原来的库和目录改名保留，确认无误后再人工删除。

### 9.1 本机恢复（数据被误删或损坏，服务器还在）

```bash
cd /opt/vogo
export PG_CONTAINER=vogo-postgres-1   # 数据库在容器里；脚本默认连宿主机上的 PostgreSQL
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

# 3. 切换数据目录；本地主密钥不在整库备份里，从原目录带过来
mv data/server "data/server.before-restore-$TS"
mv data/server.restored data/server
cp -a "data/server.before-restore-$TS/master-keys" data/server/
chown -R 10001:10001 data/server && chmod 700 data/server

# 4. 清空 Redis 中恢复前的会话和缓存（所有人需要重新登录）
docker compose exec redis redis-cli FLUSHALL

# 5. 备份比当前镜像旧时，先迁移；然后启动
docker compose run --rm migrate status
docker compose run --rm migrate          # status 显示已是当前版本时可跳过
docker compose up -d
```

验证业务正常并观察几天后，再删除 `vogo_before_restore_<时间>` 库（`docker compose exec postgres dropdb -U postgres <库名>`）
和 `data/server.before-restore-<时间>` 目录（恢复前的日志在它的 `logs/` 里）。只恢复数据库、不恢复附件时，
跳过第 1 步的 `files` 和第 3 步。

### 9.2 新环境恢复（原服务器不可用）

数据库角色 `vogo_app`、`vogo_ddl`、`vogo_schema_owner` 是整个 PostgreSQL 实例共有的，不在 `db.dump` 里，
所以新环境先用 `migrate` 建立角色并设置密码，再恢复到另一个库名后切换：

1. 按第 2、3 节准备服务器和镜像（镜像版本不低于备份时的版本）。
2. 按 4.1–4.5 放置部署文件、准备目录和 config.yaml，**`.env` 使用原环境离线保存的那份**，不要执行 `init-env.sh`
   （开放接口签名密钥与备份一致，已发出的开放接口 Token 才能继续使用；数据库和 Redis 密码可以沿用）。
   加密主密钥要与备份一致（5.4）：
   - 本地主密钥：第 4 步恢复附件之后，把离线保存的 `master-keys/` 放回 `data/server/`，属于 uid 10001，目录 700、文件 600。
     要有备份时的当前主密钥和全部历史主密钥。
   - 外部 KMS：新服务器绑定能访问同一把 KMS 密钥的角色（同一账号，或被授权）。
3. 按 4.6 启动 postgres、redis 并执行一次 `docker compose run --rm migrate`（在空的 `vogo` 库上建立角色和结构）。
   **不要执行 `docker compose up -d`**。
4. 把备份目录拷到新服务器（例如 `/var/backups/vogo/vogo-20261203-030000`），然后：

   ```bash
   cd /opt/vogo
   export PG_CONTAINER=vogo-postgres-1   # 数据库在容器里；脚本默认连宿主机上的 PostgreSQL
   B=/var/backups/vogo/vogo-20261203-030000
   ./backup/vogo-restore.sh database "$B" vogo_restored
   docker compose exec postgres psql -U postgres -d postgres -v ON_ERROR_STOP=1 \
     -c "ALTER DATABASE vogo RENAME TO vogo_empty" \
     -c "ALTER DATABASE vogo_restored RENAME TO vogo"
   docker compose exec postgres dropdb -U postgres vogo_empty
   rm -rf data/server && ./backup/vogo-restore.sh files "$B" /opt/vogo/data/server
   cp -a <离线保存的 master-keys 目录> data/server/master-keys   # 本地主密钥；用外部 KMS 时跳过
   chown -R 10001:10001 data/server && chmod 700 data/server
   docker compose run --rm migrate status
   docker compose run --rm migrate          # 备份比镜像旧时升级到当前版本
   docker compose up -d
   ```

5. 把 DNS 指向新服务器，按 4.8 验证，按第 7 节安装备份。加密主密钥的配置在数据库里，随备份恢复，不用重新配置；
   在「系统配置 → 加密主密钥」确认本机持有当前和历史主密钥的指纹（本地主密钥）。

## 10. 升级

升级只有向前迁移，没有回退脚本；回退靠升级前的整库备份。

```bash
cd /opt/vogo
# 1. 读新版本的发布说明；对比新发布包里的部署文件
diff -u config.yaml /tmp/vogo-release/deploy/config.example.yaml   # 新增的配置项手工合并进 config.yaml
diff -u .env.example /tmp/vogo-release/deploy/.env.example        # 新增的变量按说明加进 .env
# 其他部署文件（docker-compose.yml、Caddyfile、backup/*、systemd/*、README.md）直接用新版覆盖；不要覆盖 .env 和 config.yaml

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

Server 日志同时写文件：`data/server/logs/YYYY-MM-DD.log`，轮转规则见 15.11。容器的标准输出由 Docker 按每个容器
5 × 50 MB 轮转。需要长期留存或集中检索时，接入你自己的日志采集系统。

### 11.1 健康检查与版本

Server 提供两个不需要登录、不计入限流的检查接口：

| 接口                      | 含义                                                                         | 返回                                                                                                                                              |
| ------------------------- | ---------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /api/v1/health/live` | 存活检查：进程能响应 HTTP                                                    | 总是 200 `{"status":"ok"}`                                                                                                                        |
| `GET /api/v1/health`      | 就绪检查：用 Server 自己的连接执行 `SELECT 1` 和 Redis `PING`，各自 2 秒超时 | 都正常时 200 `{"status":"ok","checks":{"database":"ok","redis":"ok"}}`；任一失败时 503 `{"status":"unavailable","checks":{...}}`，失败项为 `fail` |

- 镜像的 Docker 健康检查用存活检查：数据库短暂不可用时不把 server 判为不健康。部署后验证和外部监控用就绪检查。
- 就绪检查的响应不含错误详情、连接地址或版本；失败原因写在 Server 日志 `就绪检查失败 check=database error=...`。
- 1 秒内的重复请求复用上一次结果，并发请求只探测一次，频繁探测不会给数据库和 Redis 增加压力。
- 版本：`docker compose exec server /app/vogo-server version`，或看后台「服务监控」页的「运行环境」。
- Server 进程之外的告警：内置告警跑在 Server 进程里，Server 退出或卡死时发不出来。`systemd/vogo-healthcheck.*`
  每分钟请求一次就绪检查，连续失败时执行你配置的告警命令（例如调用 webhook），Docker 方案也可以用：
  安装步骤见 15.9，把 `HEALTHCHECK_URL` 改成 `https://<主域名>/api/v1/health`。

## 12. 上传文件病毒扫描（可选）

Server 可以在保存用户上传的文件之前，把文件交给 ClamAV 的扫描守护进程 clamd 检查。在后台「系统配置 → 上传配置」
开启（平台级，只有平台能看、能改，租户不能关掉），默认关闭，关闭时不做任何扫描。保存后立即生效，不用重启 Server。

### 12.1 扫描范围和结果

- **扫描**：所有用户上传的文件，包括文件管理上传、图库图片、会员头像。它们都经同一个附件上传服务，
  在大小、后缀、配额校验之后、写入本地存储或对象存储之前扫描，被拒绝的文件不会落盘或写入对象存储。
- **不扫描**：导出文件、租户备份等系统生成的文件；存储迁移复制的已有附件；用户和会员的 CSV 导入
  （只在内存中解析内容，文件本身不保存）。
- Server 用 clamd 的 `zINSTREAM` 命令把文件分块发过去，不需要 clamd 能读到 Server 的磁盘。

| 情况                                                                | 用户看到的提示                               | Server 日志                                                                                     |
| ------------------------------------------------------------------- | -------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| clamd 回复 `stream: OK`                                             | 正常上传                                     | 无                                                                                              |
| 检出病毒（`stream: <签名> FOUND`）                                  | 文件包含病毒或恶意内容，已拒绝上传           | WARN `安全事件：上传文件检出病毒`，含 tenantId、userId、fileName、size、signature，不含文件内容 |
| clamd 连不上、超时、回复异常（包括 `INSTREAM size limit exceeded`） | 文件安全扫描暂不可用，请稍后重试（HTTP 503） | ERROR `上传文件病毒扫描失败`                                                                    |
| 文件超过「病毒扫描文件上限」                                        | 文件超过安全扫描大小上限                     | ERROR `上传文件超过病毒扫描大小上限`                                                            |
| 读取病毒扫描配置失败                                                | 文件安全扫描暂不可用，请稍后重试             | ERROR `上传文件病毒扫描配置无效`                                                                |

开启后无法得到扫描结论时一律拒绝上传（fail-closed）：clamd 停止期间所有上传都会失败，恢复后自动正常，不需要重启 Server。
Server 启动时：开启扫描则 PING 一次 clamd，失败只记 WARN `启动检查 clamd 不可用`，照常启动
（地址不通且没有任何响应时，启动最多多等「病毒扫描超时秒数」）；生产模式下未开启扫描时记一条提示 `上传文件病毒扫描未开启`。

### 12.2 配置项

后台「系统配置 → 上传配置」里的四项：

| 配置项              | 默认值           | 说明                                                                                                             |
| ------------------- | ---------------- | ---------------------------------------------------------------------------------------------------------------- |
| 开启上传病毒扫描    | 关闭             | 是否扫描。开启或改 clamd 地址时，保存前先连一次 clamd，连不上不能保存（提示里有原因）                            |
| clamd 地址          | `127.0.0.1:3310` | TCP 写 `host:port`；unix socket 写 `unix:/path/clamd.ctl`。按 12.3 在 compose 里加 clamav 服务时写 `clamav:3310` |
| 病毒扫描超时秒数    | `30`             | 单次扫描的总超时（连接、发送文件、等待结果），1～300                                                             |
| 病毒扫描文件上限 MB | `100`            | 能扫描的最大文件（1～5120），**必须与 clamd 的 `StreamMaxLength` 相同**                                          |

大小相关的三处要一起考虑：

- 「病毒扫描文件上限」大于 clamd 的 `StreamMaxLength` 时，两者之间的文件会被 clamd 以 `INSTREAM size limit exceeded` 中断，
  用户看到「暂不可用」；小于时，两者之间的文件被 Server 直接拒绝。所以两者设成同一个数。
- clamd 不扫描超过 `MaxFileSize`（默认 100M）的文件，默认 `AlertExceedsMax no` 时也不报毒。调大 `StreamMaxLength`
  时同时把 `MaxFileSize`、`MaxScanSize`（默认 400M，压缩包解开后的总扫描量）调到不小于它。也可以设
  `AlertExceedsMax yes`，超限文件会报 `Heuristics.Limits.Exceeded...`，在 Vogo 里按检出病毒拒绝。
- 后台「上传大小上限」（默认 100 MB）大于「病毒扫描文件上限」时，超过扫描上限的文件都无法上传；上传配置页会提醒，但不拦截保存。

clamd 把病毒库常驻内存。ClamAV 官方 Docker 文档给出的数字：加载病毒库占用 1.2 GiB 以上，每天更新病毒库后重新加载时
短时间可达 2.4 GiB 以上，建议机器至少 3 GiB、最好 4 GiB 内存。部署前确认服务器内存余量。

### 12.3 方式一：在 compose 里加 clamav 服务（推荐）

本目录的 `docker-compose.yml` 不带 clamav 服务，需要时在 `services:` 下自行加入（与 `server` 同级）：

```yaml
clamav:
  # 用功能版本标签，不用 latest/stable，避免未经测试就升级到新的功能版本
  image: clamav/clamav:1.4
  restart: unless-stopped
  volumes:
    # 病毒库目录，不需要备份（丢失后 freshclam 会重新下载）
    - ${VOGO_DATA_DIR:-./data}/clamav:/var/lib/clamav
    # 需要改 StreamMaxLength 等参数时取消注释，见下文
    # - ./clamav/clamd.conf:/etc/clamav/clamd.conf:ro
  # 只在 compose 私有网络内可达，不要映射到宿主机端口：clamd 的 TCP 接口没有认证
  expose:
    - '3310'
  logging: *default-logging
```

- 镜像同时运行 freshclam（默认每天检查一次病毒库更新）和 clamd，clamd 监听容器内 TCP 3310，并自带健康检查。
- 首次启动要先下载病毒库，几分钟内 clamd 还没就绪；这段时间上传会提示「暂不可用」。不需要让 server 依赖它启动。
- 镜像默认配置不写 `StreamMaxLength`，即 clamd 默认的 100M，与「病毒扫描文件上限」默认的 100 一致。要改时先取出镜像的默认配置再编辑：

```bash
cd /opt/vogo
mkdir -p clamav
docker run --rm --entrypoint cat clamav/clamav:1.4 /etc/clamav/clamd.conf > clamav/clamd.conf
vi clamav/clamd.conf      # 设置 StreamMaxLength 200M、MaxFileSize 200M、MaxScanSize 400M 等（按 12.2）
chmod 644 clamav/clamd.conf
# 在 docker-compose.yml 里取消上面 clamd.conf 挂载行的注释，然后：
docker compose up -d clamav
```

```bash
docker compose up -d clamav
docker compose ps clamav                                  # 等到 healthy
```

然后在后台「系统配置 → 上传配置」：「clamd 地址」填 `clamav:3310`，「病毒扫描文件上限」与 `StreamMaxLength` 相同，
打开「开启上传病毒扫描」后保存。保存时会先连一次 clamd，连不上会提示原因并且不保存；保存成功即生效，不用重启 server。

compose 内用 TCP 即可（只在私有网络内可达）。如果一定要用 unix socket，需要在自定义 `clamd.conf` 里把 `LocalSocket`
放到 clamav 与 server 两个容器共同挂载的卷里，并让 server 的运行用户 uid 10001 能读写这个 socket，
再把 `address` 写成 `unix:<容器内路径>`。

### 12.4 方式二：在物理机上安装 clamd

适用于 Server 直接运行在主机上，或希望 clamd 由主机的包管理器维护。以 Debian/Ubuntu 为例：

```bash
apt-get update
apt-get install -y clamav-daemon clamav-freshclam
systemctl stop clamav-freshclam
freshclam                                   # 首次手工下载病毒库；服务运行时手工执行会因为锁冲突失败
systemctl enable --now clamav-freshclam     # 之后自动更新病毒库
```

编辑 `/etc/clamav/clamd.conf`（Debian/Ubuntu 也可以用 `dpkg-reconfigure clamav-daemon` 修改）：

```text
# 与后台「病毒扫描文件上限」相同；调大时同时调 MaxFileSize、MaxScanSize（见 12.2）
StreamMaxLength 100M

# unix socket：Debian/Ubuntu 默认已开启
LocalSocket /var/run/clamav/clamd.ctl
LocalSocketMode 666

# TCP：只绑定本机或内网地址，不要监听公网（clamd 的 TCP 接口没有认证）
TCPSocket 3310
TCPAddr 127.0.0.1
```

```bash
systemctl enable --now clamav-daemon
systemctl restart clamav-daemon
ss -lnpx | grep clamd.ctl ; ss -lntp | grep 3310      # 确认 socket 和端口在监听
```

如果系统用 systemd 套接字激活（存在 `clamav-daemon.socket`），监听地址可能以 socket 单元为准：
用 `systemctl edit clamav-daemon.socket` 加上相同的 `ListenStream=`，再
`systemctl daemon-reload && systemctl restart clamav-daemon.socket clamav-daemon`，然后重新用 `ss` 确认。

RHEL/Rocky 等发行版：`dnf install -y epel-release && dnf install -y clamd clamav-update`，clamd 配置在
`/etc/clamd.d/scan.conf`（`LocalSocket` 等项默认被注释，按需打开），服务名 `clamd@scan`，
病毒库更新由 `freshclam` 和 `clamav-freshclam` 服务负责；具体以发行版配置文件里的注释为准，其余同上。

后台的「clamd 地址」：

| Server 运行方式      | clamd 地址                                                                                                                                                                                                                            |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 直接运行在同一台主机 | `127.0.0.1:3310` 或 `unix:/var/run/clamav/clamd.ctl`                                                                                                                                                                                  |
| 本方案的 server 容器 | 把 socket 目录挂进 server 容器（`/var/run/clamav:/var/run/clamav`），写 `unix:/var/run/clamav/clamd.ctl`，socket 权限要允许 uid 10001 读写（上面的 `LocalSocketMode 666`）。容器里的 `127.0.0.1` 是容器自己，不能用来连主机上的 clamd |

在后台填好地址、打开扫描并保存即可，不用重启 Server；之后 Server 每次启动时日志里有
`上传文件病毒扫描已开启，clamd 连接正常`。

### 12.5 验证

用 EICAR 标准测试文件（从 eicar.org 获取，它不是病毒，所有杀毒软件都按病毒报告）在后台文件管理上传：

- 应提示「文件包含病毒或恶意内容，已拒绝上传」，存储目录里没有新文件；
- Server 日志有 `安全事件：上传文件检出病毒`，signature 类似 `Eicar-Test-Signature`；
- 停掉 clamd 后上传普通文件，应提示「文件安全扫描暂不可用，请稍后重试」，恢复 clamd 后正常。

## 13. 常见启动失败

先看 `docker compose ps` 哪个服务不正常，再看它的日志 `docker compose logs <服务>`。Server 的启动检查失败时，
日志里有 `启动安全配置校验失败` 或 `启动配置校验失败`，后面是具体原因，容器随后退出并不断重启。

| 现象或日志                                                                                                                    | 原因                                                                                                            | 处理                                                                                                                                                     |
| ----------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `docker compose` 报 `缺少 VOGO_XXX，见 .env.example`                                                                          | `.env` 缺必填项，或当前目录不是部署目录                                                                         | 在部署目录执行；补全 `.env`                                                                                                                              |
| `Pool overlaps with other one on this address space`                                                                          | 私有子网与宿主机已有网络冲突                                                                                    | 改 `VOGO_NETWORK_SUBNET`，同时把 `VOGO_PROXY_IP` 改到新子网内                                                                                            |
| caddy 日志里证书申请失败（`challenge failed`、`timeout`）                                                                     | DNS 未指向本机、80/443 未开放，或触发了 Let's Encrypt 频率限制                                                  | 检查 DNS 和安全组；频率限制要等待，期间不要反复清空 `data/caddy`                                                                                         |
| postgres 一直不 healthy，日志提示 PostgreSQL 数据文件不兼容                                                                   | `data/postgres` 是其他大版本留下的数据                                                                          | 换空目录重新初始化，或按大版本升级流程处理                                                                                                               |
| migrate 报 `password authentication failed for user "postgres"`                                                               | PostgreSQL 初始化之后改过 `VOGO_DB_ADMIN_PASSWORD`；`.env` 改了不会同步到数据库                                 | 按 6.2 在容器内把 `postgres` 的密码改成 `.env` 里的值                                                                                                    |
| `生产模式必须覆盖仓库默认的 jwt.accessSecret`、`... 长度不能少于 32 字节`、`... 必须使用不同密钥`                             | JWT 或开放接口签名密钥未注入、太短或互相重复                                                                    | 用 `openssl rand -hex 32` 重新生成对应项，`docker compose up -d server`                                                                                  |
| `生产模式配置 database.default.pass 不能为空或使用仓库默认密码`（`database.ddl.pass`、`redis.default.pass` 同理）             | 对应密码为空或是 `123456`                                                                                       | 检查 `.env` 的 `VOGO_DB_PASSWORD`、`VOGO_DB_DDL_PASSWORD`、`VOGO_REDIS_PASSWORD`                                                                         |
| Server 报 `password authentication failed for user "vogo_app"`（或 `vogo_ddl`）                                               | 没执行过 migrate；或 migrate 之后改了 `.env` 的数据库密码                                                       | 首次部署执行 4.6；改过密码按 6.2 同步数据库                                                                                                              |
| `生产模式的 Server 数据库角色 ... 必须是 NOSUPERUSER ...` 等角色权限错误                                                      | `config.yaml` 把 `database.default`/`ddl` 的 user 改成了 postgres 或其他角色，或角色权限被手工改动              | user 必须是 `vogo_app`、`vogo_ddl`；权限被手工改过时，按初始化 SQL（`public.sql` 开头的角色与授权语句）改回                                              |
| Server 日志 `数据库版本核对失败`，原因是 `数据库版本 X 低于程序需要的 Y`                                                      | 升级镜像后没有执行 migrate，或恢复了旧版本的备份                                                                | `docker compose run --rm migrate status`，然后 `docker compose run --rm migrate`                                                                         |
| Server 或 migrate 报 `数据库版本 X 高于程序版本 Y`、`数据库比程序新`                                                          | `.env` 的 `VOGO_IMAGE` 比数据库执行过的版本旧（回退了镜像却没有恢复升级前的备份）                               | 换回不低于数据库版本的镜像；要回到旧版本只能按 9.1 恢复升级前的备份                                                                                      |
| Server 报 `数据库没有迁移记录`；migrate 报 `数据库里已有表，但没有迁移记录`                                                   | 库不是用 migrate 建的（例如手工执行了 SQL，或恢复了不含迁移记录的库）                                           | 不要直接运行。只有确认库正是按当前镜像的初始化 SQL 建成的，才执行 `docker compose run --rm migrate baseline` 补记版本；否则换空库重新 migrate 后恢复数据 |
| migrate 报 `另一个 vogo-server migrate 正在执行`                                                                              | 另一个 migrate 容器还在运行                                                                                     | `docker compose ps -a` 找到它，等它结束再执行                                                                                                            |
| migrate 报 `迁移 ... 执行后文件内容被改过` 或 `编号低于已执行的最高版本 ... 却没有执行过`                                     | 发布的镜像里迁移文件不符合规则（改了已发布的文件，或插入了更小的编号）                                          | 不要绕过；换回上一个镜像，把错误信息交给开发方                                                                                                           |
| migrate 报 `执行迁移 NNNNN_xxx 失败（第 N 行）`                                                                               | 该迁移在这个库上执行失败，已整体回滚；之前的迁移已提交                                                          | 不要启动 Server；保留报错，交给开发方修复后用新镜像重跑 migrate，或按 9.1 恢复升级前的备份                                                               |
| 日志 `未配置加密主密钥`；页面提示「未配置加密主密钥，请平台管理员在「系统管理 → 系统配置 → 加密主密钥」中配置后再使用此功能」 | 还没配置加密主密钥。服务照常运行，只是需要加密的功能不可用                                                      | 按 5.4 在后台配置                                                                                                                                        |
| 保存主密钥时提示「处理本次请求的服务器上没有指纹为 X 的本地主密钥文件」；日志 `local master key not found on this node: X`    | 这台服务器的主密钥目录里没有这把主密钥，或文件没有加载（权限、属主、内容不对，见下两行）                        | 把同一个文件放进主密钥目录（Docker：`/opt/vogo/data/server/master-keys/`；物理机：`/data/vogo/master-keys/`），属主是运行账号、权限 600；30 秒内自动加载 |
| 日志 `本地主密钥文件权限过宽，未加载 file=... mode=...`                                                                       | 文件对组或其他用户有权限                                                                                        | `chmod 600 <文件>`，目录 `chmod 700`                                                                                                                     |
| 日志 `本地主密钥文件内容不是 base64 编码的 32 字节，未加载`                                                                   | 文件内容不对（多了字符、少了字符或不是 base64）                                                                 | 文件里只放 `init-env.sh` 或后台「生成主密钥」给出的那一行 base64                                                                                         |
| 主密钥文件已在主密钥目录里，但「系统配置 → 加密主密钥」没有这个指纹，也没有上面两条日志                                       | 目录或文件属于 root（`init-env.sh` 以 root 生成），运行账号读不到                                               | Docker：`chown -R 10001:10001 /opt/vogo/data/server`；物理机：`chown -R vogo:vogo /data/vogo`                                                            |
| 保存主密钥时提示「主密钥自检失败（加密后解不开）：...」                                                                       | 外部 KMS：区域或密钥编号不对、云服务器没有绑定角色、角色没有加密或解密权限、KMS 地址不通                        | 按原因核对 KMS 配置和角色权限；Docker 部署检查容器能否取到实例元数据（5.4）                                                                              |
| 日志 `no master key in the envelope can decrypt its data key`                                                                 | 密文用的主密钥这台服务器用不了：KMS 不可达或没有权限，或本地主密钥文件缺失                                      | 按日志后面的原因处理；本地主密钥按上面几行补齐文件                                                                                                       |
| `生产模式的跨域白名单 server.cors.allowedOrigins ... 不能包含本机地址`                                                        | 在 config.yaml 里加了 localhost 等 Origin                                                                       | 同源部署保持 `allowedOrigins: []`                                                                                                                        |
| `invalid trusted proxy CIDR`                                                                                                  | `VOGO_PROXY_IP` 不是合法 IPv4 地址                                                                              | 改成子网内的合法地址                                                                                                                                     |
| server 日志 `permission denied`（写日志、上传附件、租户备份），或启动即退出、日志 `设置日志目录失败`、`创建数据目录失败`      | `data/server` 不属于 uid 10001，或权限不让它写                                                                  | `chown -R 10001:10001 /opt/vogo/data/server && chmod 700 /opt/vogo/data/server`                                                                          |
| server 反复重启，日志是配置读取错误；`ls -ld config.yaml` 显示它是目录或权限 600                                              | 启动前没有复制 `config.yaml`，Docker 在部署目录自动建了同名空目录；或文件权限不让 uid 10001 读                  | 是目录时 `rmdir config.yaml`；按 4.4 复制并 `chmod 644 config.yaml`，再 `docker compose up -d server`                                                    |
| 所有访客显示同一个 IP，或很快触发登录限流                                                                                     | Caddy 的地址与 `VOGO_PROXY_IP` 不一致，Server 没有信任它转发的客户端 IP                                         | 不要单独修改 compose 里 caddy 的地址；两者都由 `VOGO_PROXY_IP` 决定                                                                                      |
| 会员第三方登录报 `login_origin_not_configured`                                                                                | `VOGO_MEMBER_LOGIN_ORIGIN` 不是合法的 https 地址                                                                | 检查 `VOGO_DOMAIN` 只填域名，不带 `https://` 和路径                                                                                                      |
| 日志提示 `sslmode=disable` 告警                                                                                               | 数据库连接不加密                                                                                                | 本方案数据库只在 compose 私有网络内可达，可以忽略                                                                                                        |
| `/api/v1/health` 返回 503，正文 `"database":"fail"` 或 `"redis":"fail"`                                                       | Server 连不上数据库或 Redis（服务停了、密码不对、连接池耗尽或超过 2 秒没响应）                                  | 看 Server 日志 `就绪检查失败 check=... error=...` 的原因；检查对应服务状态                                                                               |
| 浏览器控制台报 `Refused to ... because it violates the following Content Security Policy directive`                           | 页面要加载的来源不在 CSP 里（例如自定义了 CSP，或嵌入了 http 页面）                                             | 按 4.4 在 `server.securityHeaders.contentSecurityPolicy` 放行该来源，重启 Server                                                                         |
| 物理机：`systemctl status vogo-server` 显示 `status=226/NAMESPACE`                                                            | `ReadWritePaths` 里的目录不存在                                                                                 | 按 15.3 创建 `/data/vogo`，再 `systemctl restart vogo-server`                                                                                            |
| 物理机：日志 `permission denied` 或 `read-only file system`（上传附件、租户备份、写日志）                                     | 数据目录不属于 vogo 用户，或 `logger.path` 指到别处却没加进 service 的 `ReadWritePaths`                         | `chown -R vogo:vogo /data/vogo`；日志放别处时按 15.11 用 `systemctl edit vogo-server` 放行                                                               |
| 物理机：migrate 报 `password authentication failed for user "postgres"`                                                       | 没有把 `postgres` 的密码设成 `vogo.env` 里的 `VOGO_DB_ADMIN_PASSWORD`，或 pg_hba.conf 不允许 127.0.0.1 密码登录 | 按 15.5 重新设置密码；pg_hba.conf 里 `host all all 127.0.0.1/32` 要用 `scram-sha-256`                                                                    |
| 物理机：所有访客显示 127.0.0.1，或很快触发登录限流                                                                            | 反向代理没有设置 `X-Forwarded-For`，或代理不在本机却没改 `VOGO_TRUSTED_PROXY_CIDRS`                             | 用 `systemd/` 下的 Caddyfile 或 Nginx 示例；代理在其他机器时 `systemctl edit vogo-server` 改成代理地址                                                   |
| `vogo-healthcheck` 日志一直是 `status=000`                                                                                    | Server 没有在 `HEALTHCHECK_URL` 上监听（服务停了，或改过监听地址）                                              | `systemctl status vogo-server`；改过地址时同步改 `/etc/vogo/healthcheck.env`                                                                             |

## 14. 本方案不包含的内容

- **Agent 网关**（`agentManager.enabled`）：需要单独的 mTLS 端口和证书，Caddy 不代理它，本方案保持关闭。
  需要时参考 `scripts/vogo/README.md` 的 Agent 说明另行规划。
- **多实例与高可用**：本方案是单实例。PostgreSQL、Redis 没有主从，服务器整机故障按 9.2 从备份恢复，
  恢复点是最近一次备份（最多丢失约 24 小时的数据）。
- **异地备份、完整监控**：备份只写本机 `BACKUP_DIR`；请自行同步到异地，并对 `vogo-backup.service` 失败、
  磁盘使用率配置告警。`systemd/vogo-healthcheck.*` 只覆盖「Server 能否服务」这一项（11.1）。

## 15. 物理机部署（systemd）

不用 Docker 时，把 PostgreSQL 16、Redis 和 Server 装在同一台服务器上，Server 由 systemd 管理，前面放 Caddy 或 Nginx。
密钥、配置项、迁移和备份的规则与 Docker 方案相同，本节只写不同的部分。

### 15.1 架构与目录

```text
浏览器 ──80/443──▶ Caddy 或 Nginx ──▶ 127.0.0.1:8888 vogo-server ──▶ PostgreSQL 16（127.0.0.1:5432）
                  （HTTPS、反向代理）  （systemd，vogo 用户）    └──▶ Redis（127.0.0.1:6379）
```

| 路径                    | 内容                                                                | 属主与权限                                           |
| ----------------------- | ------------------------------------------------------------------- | ---------------------------------------------------- |
| `/opt/vogo/vogo-server` | 程序                                                                | root，755                                            |
| `/opt/vogo/` 其余文件   | 发布包 `deploy/` 目录的全部文件（本手册、`backup/`、`systemd/` 等） | root                                                 |
| `/etc/vogo/config.yaml` | Server 配置，模板 `systemd/config.example.yaml`                     | root:vogo，640                                       |
| `/etc/vogo/vogo.env`    | 启动用的密钥和密码，模板 `systemd/vogo.env.example`                 | root，600（systemd 读取后注入，vogo 用户读不到文件） |
| `/var/lib/vogo/`        | 工作目录，Server 不在这里写文件                                     | vogo，750                                            |
| `/data/vogo/`           | 数据目录（第 1 节「数据目录」）：日志、附件、租户备份、本地主密钥等 | vogo，700                                            |

- Server 只监听 `127.0.0.1:8888`，只信任本机代理转发的 `X-Forwarded-For` 和 `X-Forwarded-Proto`
  （`vogo-server.service` 里 `VOGO_TRUSTED_PROXY_CIDRS=127.0.0.1/32,::1/128`）。
- `vogo-server.service` 用 `ProtectSystem=strict` 把整个文件系统设为只读，只放行数据目录 `/data/vogo`；
  另有 `NoNewPrivileges`、`PrivateTmp`、空的能力集等加固项，说明见文件里的注释。
- 数据库超级用户密码 `VOGO_DB_ADMIN_PASSWORD` 只给 migrate：常驻的 Server 用 `UnsetEnvironment` 去掉了它。

### 15.2 服务器准备

| 项目 | 要求                                                                                             |
| ---- | ------------------------------------------------------------------------------------------------ |
| 系统 | 64 位 Linux（x86_64 或 arm64），systemd 247 及以上（Debian 11、Ubuntu 22.04、RHEL 9 及更新版本） |
| 软件 | PostgreSQL 16、Redis 7、curl、openssl，以及 Caddy 2 或 Nginx（Nginx 另需 certbot 等证书工具）    |
| 其他 | 配置、磁盘、网络、域名、时间要求同第 2 节；入站只开放 TCP 80、443                                |

Ubuntu 24.04 自带 PostgreSQL 16：`apt install -y postgresql-16 redis-server curl openssl`。
其他发行版先按 <https://www.postgresql.org/download/linux/> 添加 PostgreSQL 官方仓库再安装 16。

### 15.3 用户、目录与程序

```bash
useradd --system --user-group --home-dir /var/lib/vogo --no-create-home --shell /usr/sbin/nologin vogo
install -d -m 755 /opt/vogo
install -d -m 750 -o root -g vogo /etc/vogo
install -d -m 750 -o vogo -g vogo /var/lib/vogo
install -d -m 700 -o vogo -g vogo /data/vogo

# 发布包：GitHub Release 的 vogo-<版本>-linux-<amd64|arm64>.tar.gz 和 SHA256SUMS 放在同一目录，先核对
sha256sum -c --ignore-missing SHA256SUMS
rm -rf /tmp/vogo-release && mkdir -p /tmp/vogo-release
tar --no-same-owner -xzf vogo-<版本>-linux-amd64.tar.gz -C /tmp/vogo-release
cp -a /tmp/vogo-release/deploy/. /opt/vogo/
install -m 755 /tmp/vogo-release/server/vogo-server /opt/vogo/vogo-server
/opt/vogo/vogo-server version             # vogo-server version=<版本> commit=<提交> buildTime=<UTC 时间>
```

- `ReadWritePaths` 里的 `/data/vogo` 必须事先存在，否则 Server 启动失败（`status=226/NAMESPACE`）；
  下面的子目录由 Server 启动时自己创建。
- `tar --no-same-owner` 让解出的文件属于 root：备份脚本以 root 运行，`/opt/vogo` 下的文件不能属于其他用户。
- 发布包由推送 `vogo-v*` 标签触发的 `.github/workflows/vogo-release.yml` 生成，版本号是标签去掉 `vogo-` 前缀，
  只含 Server 和部署文件。也可以在与服务器同架构的 Linux 构建机上执行
  `VOGO_VERSION=<版本> ./scripts/vogo/vogo.sh package`，包内布局相同（另有 `agents/`、`RUNNING.md`）；
  它同时构建 Agent 模板，要先按 `scripts/vogo/README.md` 准备 Agent 构建参数。

### 15.4 密钥与配置

```bash
/opt/vogo/init-env.sh /etc/vogo/vogo.env /opt/vogo/systemd/vogo.env.example   # 生成全部必填密钥，权限 600，不显示任何值
                             # 同时生成 /data/vogo/master-keys/<指纹>.key：第一把本地主密钥
chown -R vogo:vogo /data/vogo   # init-env.sh 以 root 生成主密钥，Server 以 vogo 用户运行，要能读
vi /etc/vogo/vogo.env        # 填 VOGO_MEMBER_LOGIN_ORIGIN=https://<主域名>，以及需要的可选项
install -m 640 -o root -g vogo /opt/vogo/systemd/config.example.yaml /etc/vogo/config.yaml
```

变量的含义、长度和丢失后果见第 5 节；`vogo.env` 和 `/data/vogo/master-keys/` 与 Docker 方案的 `.env`、
`data/server/master-keys/` 一样要离线另存一份。启动后在后台配置加密主密钥（5.4）。
`config.yaml` 已按本方案填好（监听本机、数据库与 Redis 在 127.0.0.1、日志写 `/data/vogo/logs/`），一般不用改；
安全响应头和 CSP 的说明见 4.4。

### 15.5 PostgreSQL 与 Redis

```bash
# PostgreSQL：发行版默认只监听本机。创建空库 vogo，把超级用户 postgres 的密码设成 vogo.env 的 VOGO_DB_ADMIN_PASSWORD。
# 密码经标准输入交给 psql，不显示在屏幕上，也不出现在命令行参数和 shell 历史里。
systemctl enable --now postgresql          # RHEL 系的服务名是 postgresql-16
runuser -u postgres -- createdb vogo
( set -a; . /etc/vogo/vogo.env; set +a
  printf "SET log_statement = 'none';\nALTER ROLE postgres PASSWORD '%s';\n" "$VOGO_DB_ADMIN_PASSWORD" ) |
  runuser -u postgres -- psql -X -q -v ON_ERROR_STOP=1

# Redis：发行版默认只监听本机。设置访问密码（与 VOGO_REDIS_PASSWORD 相同），开启 AOF 持久化。
( set -a; . /etc/vogo/vogo.env; set +a
  printf '\n# Vogo\nrequirepass %s\nappendonly yes\n' "$VOGO_REDIS_PASSWORD" ) >>/etc/redis/redis.conf
systemctl restart redis-server             # RHEL 系的服务名是 redis
```

- Server 和 migrate 经 `127.0.0.1` 用密码登录。`pg_hba.conf`（Debian/Ubuntu 在 `/etc/postgresql/16/main/`）里
  `host all all 127.0.0.1/32` 和 `::1/128` 两行的认证方式要是 `scram-sha-256`，发行版默认如此。
- Docker 方案的 PostgreSQL 开启了数据页校验和。物理机想同样开启，要在创建集群时加 `--data-checksums`，
  或停库后执行 `pg_checksums --enable`（可选）。

### 15.6 初始化数据库

migrate 的行为、拒绝执行的情形和 `status` 输出与 4.6 相同。用 `systemd-run` 以 vogo 用户执行：
systemd 读取只有 root 能读的 `vogo.env`，超级用户密码只出现在这一次 migrate 进程里。

```bash
# 新开终端时重新定义一次
vogo_migrate() {
  systemd-run --pty --wait --collect --uid=vogo --gid=vogo \
    -p WorkingDirectory=/var/lib/vogo -p EnvironmentFile=/etc/vogo/vogo.env \
    -E GF_GMODE=product -E GF_GCFG_PATH=/etc/vogo -E TZ=Asia/Shanghai \
    /opt/vogo/vogo-server migrate "$@"
}
vogo_migrate            # 空库：执行内置初始化 SQL，设置 vogo_app/vogo_ddl 的密码，记录数据库版本
vogo_migrate status     # 查看数据库版本与程序版本
```

### 15.7 启动 Server

```bash
install -m 644 /opt/vogo/systemd/vogo-server.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now vogo-server
systemctl status vogo-server --no-pager             # Active: active (running)
curl -fsS http://127.0.0.1:8888/api/v1/health && echo
```

- 启动失败时 `journalctl -u vogo-server -n 100 --no-pager` 看原因，对照第 13 节。
- 改 `config.yaml` 或 `vogo.env` 后 `systemctl restart vogo-server`。
- 本机定制（例如代理不在本机时改 `VOGO_TRUSTED_PROXY_CIDRS`、调整 `LimitNOFILE`）用 `systemctl edit vogo-server`
  写进覆盖文件，升级时直接用新版 `vogo-server.service` 覆盖，不用合并。

### 15.8 反向代理

二选一。两份示例都把客户端自带的 `X-Forwarded-For` 换成 TCP 直连地址、设置 `X-Forwarded-Proto`、原样转发 Host，
去掉 `Server` 响应头（开源版 Nginx 只能去掉版本号，保留 `Server: nginx`），并且不重复设置 Server 已经发送的安全响应头。

**Caddy**（自动申请和续期证书）：按 <https://caddyserver.com/docs/install> 安装后

```bash
install -m 644 /opt/vogo/systemd/Caddyfile /etc/caddy/Caddyfile
vi /etc/caddy/Caddyfile       # 换成主域名（其他租户域名用逗号接在后面）和证书通知邮箱
caddy validate --config /etc/caddy/Caddyfile && systemctl reload caddy
```

**Nginx**：证书要自己申请和续期，例如 `apt install -y nginx certbot python3-certbot-nginx` 后执行
`certbot certonly --nginx -d <主域名>`（certbot 自带续期定时任务），再放置配置：

```bash
install -m 644 /opt/vogo/systemd/nginx-vogo.conf /etc/nginx/conf.d/vogo.conf
vi /etc/nginx/conf.d/vogo.conf   # 换成主域名和证书路径；上传上限 client_max_body_size 跟随后台「上传大小上限」
nginx -t && systemctl reload nginx
```

验证：

```bash
curl -fsS https://<主域名>/api/v1/health && echo
curl -sI https://<主域名>/admin/ | grep -i -E '^(server|strict-transport-security|content-security-policy|x-frame-options):'
# 应有 Strict-Transport-Security 和 Content-Security-Policy；Caddy 下没有 Server 头，Nginx 下只有 Server: nginx
```

然后按 4.8 登录后台和门户。

### 15.9 健康检查与告警

Server 的内置告警跑在 Server 进程里，Server 退出、卡死或数据库不可用时发不出来。`vogo-healthcheck.timer`
每分钟运行一次 `systemd/vogo-healthcheck.sh`，独立于 Server 请求就绪检查（接口说明见 11.1），规则：

- 返回 200 算成功；其他状态码、连接失败、5 秒超时都算失败。每次结果写进 journal。
- 连续失败 `FAILURE_THRESHOLD`（默认 3，约 3 分钟）次时执行一次 `ALERT_COMMAND`；仍未恢复时，每再失败
  `ALERT_REPEAT`（默认 60，约 1 小时）次重复告警，0 表示不重复。
- 告警命令失败（退出码非 0 或超过 30 秒）不算已告警，下一分钟重试。
- 告警过之后第一次成功时记一条「已恢复」，并执行 `RECOVERY_COMMAND`（可选）。

```bash
install -m 600 /opt/vogo/systemd/healthcheck.env.example /etc/vogo/healthcheck.env
vi /etc/vogo/healthcheck.env   # 填 ALERT_COMMAND，例如调用告警机器人 webhook（文件里有示例），可选 RECOVERY_COMMAND
install -m 644 /opt/vogo/systemd/vogo-healthcheck.service /opt/vogo/systemd/vogo-healthcheck.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now vogo-healthcheck.timer
journalctl -u vogo-healthcheck -n 20 --no-pager      # 每分钟一条「就绪检查正常 status=200」
journalctl -u vogo-healthcheck -p warning --since today   # 只看失败和告警
```

演练一次：`systemctl stop vogo-server`，3 分钟内应收到告警；`systemctl start vogo-server` 后应收到恢复通知。
告警命令能用的变量（主机名、HTTP 状态码、响应正文、连续失败次数）见 `vogo-healthcheck.sh` 开头的注释。

### 15.10 整库备份与恢复

备份脚本、保留规则和演练要求与第 7、8 节相同。区别是 PostgreSQL 在宿主机上，这正是脚本的默认设置：`PG_CONTAINER`
为空，脚本以 root 运行、经 `runuser -u postgres` 在本机执行 `pg_dump`/`pg_restore`/`psql`，不需要数据库密码；
附件默认打包数据目录的 `upload` 和 `backups`。第 8、9 节命令里的 `export PG_CONTAINER=vogo-postgres-1` 在物理机上不要执行。

```bash
install -d -m 700 /var/backups/vogo
install -m 600 /opt/vogo/backup/vogo-backup.env.example /etc/vogo/backup.env
vi /etc/vogo/backup.env      # 模板默认就是物理机部署：BACKUP_DIR=/var/backups/vogo、FILES_DIR=/data/vogo
install -m 644 /opt/vogo/backup/vogo-backup.service /opt/vogo/backup/vogo-backup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now vogo-backup.timer
systemctl start vogo-backup.service && systemctl status vogo-backup.service --no-pager
```

恢复按 9.1 的顺序，命令换成本机版本：

```bash
B=/var/backups/vogo/vogo-20261203-030000
TS=$(date +%Y%m%d%H%M%S)
/opt/vogo/backup/vogo-restore.sh database "$B" vogo_restored
/opt/vogo/backup/vogo-restore.sh files "$B" /data/vogo.restored
systemctl stop vogo-server
runuser -u postgres -- psql -d postgres -v ON_ERROR_STOP=1 \
  -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'vogo' AND pid <> pg_backend_pid()" \
  -c "ALTER DATABASE vogo RENAME TO vogo_before_restore_$TS" \
  -c "ALTER DATABASE vogo_restored RENAME TO vogo"
mv /data/vogo "/data/vogo.before-restore-$TS"
mv /data/vogo.restored /data/vogo
cp -a "/data/vogo.before-restore-$TS/master-keys" /data/vogo/   # 本地主密钥不在整库备份里，从原目录带过来
chown -R vogo:vogo /data/vogo && chmod 700 /data/vogo
( set -a; . /etc/vogo/vogo.env; REDISCLI_AUTH="$VOGO_REDIS_PASSWORD" redis-cli FLUSHALL )   # 所有人需要重新登录
vogo_migrate status && vogo_migrate      # 15.6 定义的函数；备份比当前程序旧时升级到当前版本
systemctl start vogo-server
```

### 15.11 日志

- 文件：数据目录的 `logs/YYYY-MM-DD.log`（物理机 `/data/vogo/logs/`，Docker `data/server/logs/`），JSON 每行一条，
  带 `traceId`、`tenantId`、`userId`。
  同时输出到 journal：`journalctl -u vogo-server -f`。journal 有自己的容量上限（`journald.conf` 的 `SystemMaxUse`）；
  磁盘紧张时把 config.yaml 的 `logger.stdout` 改为 `false`，只保留文件。
- 轮转（config.yaml 的 `logger.rotate*`，开发配置 `manifest/config/config.yaml` 相同）：当天文件超过 100 MB
  （`rotateSize`）时切出备份；不再写入满 1 天（`rotateExpire`）的按天文件也转为备份，否则旧的按天文件永远不会被清理；
  备份是同目录下带时间戳的 `.gz` 文件（`rotateBackupCompress`），最多保留 30 个（`rotateBackupLimit`）且不超过 30 天
  （`rotateBackupExpire`），每小时检查一次（`rotateCheckInterval`）。不需要再配 logrotate。
- 日志要放到别处时，在 config.yaml 配置 `logger.path`；目录事先建好、属于 vogo，再用 `systemctl edit vogo-server`
  加一行 `ReadWritePaths=<目录>` 放行写入。

### 15.12 升级

顺序与第 10 节相同：先备份，再停旧 Server、换程序、迁移、启动。

```bash
# 1. 读新版本的发布说明；核对并解开新发布包，对比部署文件
sha256sum -c --ignore-missing SHA256SUMS
rm -rf /tmp/vogo-release && mkdir -p /tmp/vogo-release
tar --no-same-owner -xzf vogo-<新版本>-linux-amd64.tar.gz -C /tmp/vogo-release
diff -u /etc/vogo/config.yaml /tmp/vogo-release/deploy/systemd/config.example.yaml            # 新增配置项手工合并
diff -u /opt/vogo/systemd/vogo.env.example /tmp/vogo-release/deploy/systemd/vogo.env.example   # 新增变量加进 vogo.env

# 2. 升级前备份并改名留存
systemctl start vogo-backup.service && systemctl status vogo-backup.service --no-pager
mv /var/backups/vogo/vogo-<刚才的时间> /var/backups/vogo/keep-before-upgrade-<新版本>

# 3. 停止旧 Server，换程序和部署文件，迁移数据库
systemctl stop vogo-server
cp -p /opt/vogo/vogo-server /opt/vogo/vogo-server.prev
cp -a /tmp/vogo-release/deploy/. /opt/vogo/
install -m 755 /tmp/vogo-release/server/vogo-server /opt/vogo/vogo-server
install -m 644 /opt/vogo/systemd/vogo-server.service /opt/vogo/systemd/vogo-healthcheck.service \
  /opt/vogo/systemd/vogo-healthcheck.timer /opt/vogo/backup/vogo-backup.service /opt/vogo/backup/vogo-backup.timer \
  /etc/systemd/system/
systemctl daemon-reload
vogo_migrate status && vogo_migrate

# 4. 启动并验证
systemctl start vogo-server
/opt/vogo/vogo-server version
curl -fsS https://<主域名>/api/v1/health && echo
```

迁移失败或新版本有严重问题时，换回 `vogo-server.prev`，并用 `keep-before-upgrade-<新版本>` 按 15.10 恢复；
迁移已执行时不要让旧程序直接连上去运行（它会因数据库比程序新而拒绝启动）。

### 15.13 监控与链路追踪

两项都在后台「系统配置 → 监控」里配置（平台级，只有平台能看、能改），不在 `config.yaml` 里，也不用环境变量。
没有保存过时按默认值：Prometheus 指标端点开启、只监听本机；OpenTelemetry 链路追踪关闭。保存后处理这次保存的 Server
进程立即生效，其他进程最迟 1 分钟内生效，不用重启；保存时会校验地址格式、令牌长度等，不合格的保存不了。
「监控」页顶部的「当前生效状态」显示指标端点实际监听的地址、链路追踪上报到哪里，以及没能生效的原因。
读取配置失败时（例如数据库暂时不可用），刚启动的进程按默认值开启，已经在运行的进程保持原样。

**指标端点**

「指标端点监听地址」（默认 `127.0.0.1:9464`）是单独的监听，提供 `GET /metrics`：不在 8888 上，不经过 Caddy/Nginx，
防火墙也不用放行（入站仍只开 80、443）。端口被占用时不影响 Server 运行：继续用原来的端点（刚启动时则不开端点），
「当前生效状态」和 journal 里写明「指标端点监听 … 失败」。

```bash
curl -fsS http://127.0.0.1:9464/metrics | grep -E '^(http_server_request_total|go_goroutines|process_resident_memory_bytes)'
```

| 指标                                                                                      | 含义                                                                                                             |
| ----------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `http_server_request_total`                                                               | 处理完的请求数，标签 `http_route`、`http_request_method`、`http_response_status_code`、`error_code` 等           |
| `http_server_request_duration_milliseconds_total`                                         | 请求耗时合计（毫秒），标签同上；除以请求数得到按路由的平均耗时                                                   |
| `http_server_request_duration_milliseconds_bucket`                                        | 请求耗时直方图（毫秒），用于算分位数；GoFrame 的直方图不带路由标签，只有整体分布                                 |
| `http_server_request_active`                                                              | 正在处理的请求数                                                                                                 |
| `http_server_request_body_size_bytes_total`、`http_server_response_body_size_bytes_total` | 请求、响应字节数                                                                                                 |
| `go_*`                                                                                    | Go 运行时：协程数、GC 暂停、堆内存等                                                                             |
| `process_*`                                                                               | 进程：CPU 时间、常驻内存、打开的文件数、启动时间                                                                 |
| `target_info`                                                                             | `service_name`（「链路追踪服务名」，第一次开启指标端点时的值，改了要重启才更新）和 `service_version`（程序版本） |

`http_route` 是注册路由的模式串（例如 `/api/v1/member/profile`）；静态文件（前端资源）记为 `static`，
没有匹配路由的请求（前端页面回退、接口 404、缺失的静态资源）记为 `unmatched`。非标准的请求方法记为 `_OTHER`，
请求头 Host 不进标签，因此扫描器请求再多随机路径、Host 和方法名也不会产生新序列。
指标端点自己的请求不经过主 Server，不计入上面的 HTTP 指标。

本机 Prometheus 的抓取配置（`prometheus.yml`）和常用查询：

```yaml
scrape_configs:
  - job_name: vogo
    static_configs:
      - targets: ['127.0.0.1:9464']
```

```promql
sum by (http_route) (rate(http_server_request_total[5m]))                                        # 每秒请求数
sum by (http_route) (rate(http_server_request_total{http_response_status_code=~"5.."}[5m]))      # 每秒 5xx
sum by (http_route) (rate(http_server_request_duration_milliseconds_total[5m]))
  / sum by (http_route) (rate(http_server_request_total[5m]))                                    # 平均耗时（毫秒）
histogram_quantile(0.95, sum by (le) (rate(http_server_request_duration_milliseconds_bucket[5m])))  # 整体 P95
```

由其他机器上的 Prometheus 抓取时，端点必须带令牌：

1. `openssl rand -hex 32` 生成令牌，填进「指标访问令牌」。令牌加密保存，页面和配置变更记录只显示「已设置」，不显示内容；
   点「清除」即删除。
2. 「指标端点监听地址」改成本机的内网地址，例如 `10.0.0.5:9464`，和令牌一起保存。不要监听公网地址：令牌经 HTTP 明文传输，
   跨公网抓取要走 VPN 或专线。监听地址不是 `127.0.0.1`、`::1` 而没有令牌，或令牌不足 32 个字符时保存不了。
3. 防火墙只放行 Prometheus 所在机器访问该端口，例如 `ufw allow from <Prometheus 地址> to any port 9464 proto tcp`。
4. Prometheus 带上令牌（令牌文件只放令牌本身，属主 prometheus，权限 600）：

```yaml
scrape_configs:
  - job_name: vogo
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/vogo-metrics-token
    static_configs:
      - targets: ['10.0.0.5:9464']
```

设置了令牌时，本机抓取也要带上。令牌不写日志，比对耗时与令牌内容无关；不带或带错返回 401。

**链路追踪**

Server 经 OTLP/HTTP 把 span 发给本机的 OpenTelemetry Collector 或 Jaeger（两者都接收 OTLP/HTTP，默认端口 4318）：

1. 在本机安装并启动 Collector 或 Jaeger，让它的 OTLP/HTTP 接收端监听 `127.0.0.1:4318`；Jaeger 的界面（16686）同样只监听本机
   或用防火墙挡住，用 SSH 隧道查看：`ssh -L 16686:127.0.0.1:16686 <服务器>`。
2. 后台打开「开启链路追踪」；「链路上报地址」默认 `http://127.0.0.1:4318/v1/traces`，接收端在别处时改成它的完整地址。
3. 保存后 journal 里出现「OpenTelemetry 链路追踪已开启」。上报失败只记警告日志，不影响请求；「当前生效状态」显示最近一次
   发送失败的时间和原因（例如本机没有运行 Collector）。

要转发到云厂商的链路服务时，由本机 Collector 持有厂商的地址和密钥再转发；Server 只向不需要鉴权的接收端上报。

采样和范围：

- 只记录 HTTP 请求链路：请求入口按「链路采样百分比」（默认 10，约十分之一的请求）抽样，同一请求里的数据库、Redis
  操作跟随入口的决定。定时任务、队列等后台任务不产生 trace。
- 不读取请求带来的 `traceparent`、`baggage` 请求头：每个请求都从新的 trace 开始，客户端不能强制采样，也不能指定 traceId。
- 退出时（`systemctl stop`）最多等 5 秒把还没发出的 span 发完。

导出前按白名单脱敏（`apps/server/internal/infra/observability/redact.go`），不在白名单里的属性一律去掉：

| 内容                                                         | 处理                                                                             |
| ------------------------------------------------------------ | -------------------------------------------------------------------------------- |
| 请求头、响应头（`Authorization`、`Cookie`、`Set-Cookie` 等） | 去掉                                                                             |
| 请求 URL、作为 span 名的 URL                                 | 只保留路径，去掉查询参数、片段和主机                                             |
| baggage                                                      | 去掉                                                                             |
| SQL（`db.statement`，带参数）、连接串（`db.link`）           | 去掉；保留 `db.type`、`db.host`、`db.port`、`db.name`、`db.user`、耗时和影响行数 |
| Redis 命令参数                                               | 去掉；保留命令名和耗时                                                           |
| 错误详情（span 状态描述；数据库错误里带 SQL 和参数）         | 去掉，只保留「出错」状态                                                         |
| 请求体、响应体                                               | GoFrame 不记录；即使将来记录，也不在白名单里                                     |

日志里的两个 trace id：

- `traceId`：请求的 `X-Request-Id`。客户端带了合法的值就沿用，否则由 Server 生成，并在响应头 `X-Request-Id` 里返回，
  用来对照用户报障和反向代理日志。
- `TraceId`：OpenTelemetry 的 traceId（32 位十六进制），GoFrame 自动写进日志。开启链路追踪后，被抽中的请求可以用它在
  Jaeger 或链路后端里查到对应的 trace；没被抽中的请求也有 `TraceId`，但后端里查不到。
