# Kafka 3.5 本地认证环境

本目录按认证方式拆分 Kafka 3.5 本地启动配置，用于调试规则引擎的数据源、数据集成和数据输出。镜像使用 `bitnamilegacy/kafka:3.5.2-debian-12-r30`，因为 `bitnami/kafka:3.5.2` 这类短 tag 当前 Docker Hub 已经无法拉取。

| 目录                 | 外部地址          | 认证方式                               |
| -------------------- | ----------------- | -------------------------------------- |
| `plaintext`          | `localhost:19092` | 无认证                                 |
| `sasl-plain`         | `localhost:19093` | SASL/PLAIN                             |
| `sasl-scram-sha-256` | `localhost:19094` | SASL/SCRAM-SHA-256                     |
| `sasl-scram-sha-512` | `localhost:19095` | SASL/SCRAM-SHA-512                     |
| `oauthbearer`        | `localhost:19096` | SASL/OAUTHBEARER，本地 unsecured token |
| `tls`                | `localhost:19097` | TLS 加密，不要求客户端证书             |
| `mtls`               | `localhost:19098` | mTLS，要求客户端证书                   |

默认账号：

- SASL 用户：`vogo`
- SASL 密码：`vogo-secret`
- Broker 内部用户：`admin`
- Broker 内部密码：`admin-secret`
- TLS 证书密码：`changeit`

启动示例：

```bash
cd apps/docker/kafka/plaintext
docker compose up -d
```

TLS/mTLS 首次启动前先生成证书：

```bash
cd apps/docker/kafka/certs
bash generate-certs.sh
```

然后启动：

```bash
cd apps/docker/kafka/tls
docker compose up -d
```

SCRAM 说明：`sasl-scram-sha-256` 和 `sasl-scram-sha-512` 使用 ZooKeeper 模式启动，并在 broker 启动前写入 SCRAM 用户凭据，避免 KRaft 本地初始化 SCRAM 用户不完整导致认证失败。

OAuth 说明：`oauthbearer` 使用 Kafka 自带的 unsecured OAuthBearer callback handler，只适合本地开发验证，不用于生产。
