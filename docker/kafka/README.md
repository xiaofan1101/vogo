# 本机 Kafka 3.5.1

每种认证方式一个目录，地址都是 `localhost:9092`，同一时间只能启动一套，换一套前先停掉当前这套。镜像是 `bitnamilegacy/kafka:3.5.1`，单节点 KRaft，不需要 ZooKeeper。只用于本机开发：端口只绑定 `127.0.0.1`，密码是仓库默认的开发口令。

| 目录 | 认证方式 | 日志外发能不能连 |
| --- | --- | --- |
| `plaintext` | 无认证，不加密 | 能 |
| `sasl-plain` | SASL/PLAIN | 能 |
| `sasl-scram-sha-256` | SASL/SCRAM-SHA-256 | 能 |
| `sasl-scram-sha-512` | SASL/SCRAM-SHA-512 | 能 |
| `oauthbearer` | SASL/OAUTHBEARER，接受无签名令牌 | 不支持 |
| `tls` | TLS，不要求客户端证书 | 能，Server 所在机器要先信任测试 CA |
| `mtls` | TLS，要求客户端证书 | 不支持 |

SASL 各套的账号都是 `vogo`，密码 `vogo-secret`。

## 启动和停止

在仓库根目录运行，换目录名就换一种认证方式：

```bash
docker compose -f docker/kafka/sasl-plain/docker-compose.yaml up -d --wait
docker compose -f docker/kafka/sasl-plain/docker-compose.yaml down
```

`tls` 和 `mtls` 第一次启动前先生成证书：

```bash
bash docker/kafka/certs/generate-certs.sh
```

证书放在 `docker/kafka/certs/`，不进 Git。服务端和客户端证书有效期 825 天，到期重新生成后重启这两套。客户端要信任的 CA 是 `kafka.truststore.pem`；`mtls` 的客户端证书和私钥是 `client.crt`、`client.key`。

## 用命令行收发

除 `plaintext` 外，各目录的 `client.properties` 已挂进容器，命令行工具带上它就能通过认证：

```bash
docker exec -it vogo-kafka-sasl-plain kafka-console-consumer.sh --bootstrap-server localhost:9092 --consumer.config /etc/kafka-client/client.properties --topic vogo-logs --from-beginning
```

主题不用先建，第一次写入时自动创建。

## 注意

- 数据在各目录的 `data/` 下，不进 Git。Linux 上容器以 uid 1001 运行，第一次启动前先建好 `data/` 并 `chown 1001`。
- SCRAM 的账号只在第一次启动、初始化 `data/` 时写入，以后改 `docker-compose.yaml` 里的密码不会生效，要用 `kafka-configs.sh` 改，或停掉后清空 `data/` 重新初始化。
- 提示 9092 端口已被占用时，先停掉正在运行的那一套；`docker ps` 能看到是哪个容器。
