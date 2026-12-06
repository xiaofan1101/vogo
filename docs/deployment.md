# 生产部署

生产部署是单实例方案，二选一：Docker Compose（Caddy 自动 HTTPS + Vogo Server + PostgreSQL 16 + Redis），
或物理机 systemd（同样的组件直接装在服务器上，Caddy 或 Nginx 反向代理）。
完整手册维护在 [deploy/README.md](../deploy/README.md)，随发布包的 `deploy/` 目录一起分发。手册包括：

- 从零部署：服务器准备、构建和分发镜像、生成 `.env`、初始化数据库（`docker compose run --rm migrate`）、启动与验证；
- 物理机部署（第 15 节）：用户与目录、`vogo-server.service`、反向代理示例、日志轮转、外部健康探测与告警；
- 密钥清单：每个环境变量的用途、长度、生成命令，以及丢失或更换的后果；加密主密钥（外部 KMS 或本地主密钥文件）的配置、备份和更换；
- 整库备份（systemd timer，每天 03:00，保留 7 个每日 + 4 个每周）、恢复演练、正式恢复；
- 上传文件病毒扫描（第 12 节，可选，ClamAV）；
- 健康检查（存活 `/api/v1/health/live`、就绪 `/api/v1/health`）、版本查看、安全响应头与 CSP；
- 升级步骤与常见启动失败的处理。

发布包由推送 `vogo-v*` 标签触发的 `.github/workflows/vogo-release.yml` 构建（linux/amd64、linux/arm64）。

部署文件都在仓库根目录的 `deploy/`；改动其中的配置模板、环境变量、备份或 systemd 文件后运行：

```bash
cd apps/server && go test ./internal/cmd -run 'TestDeploy|TestLoggers'   # 配置模板覆盖全部配置项、不含密钥、能通过生产启动检查、写文件的日志都轮转
bash scripts/tests/deploy_backup_test.sh   # 备份保留规则与物理机模式、参数校验、init-env.sh、健康探测告警规则、compose 配置
bash scripts/tests/vogo_test.sh            # vogo.sh 构建流程、发布包的部署文件清单
```
