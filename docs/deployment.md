# 生产部署

生产部署采用 Docker Compose 单实例方案（Caddy 自动 HTTPS + Vogo Server + PostgreSQL 16 + Redis），
完整手册维护在 [deploy/README.md](../deploy/README.md)，随发布包的 `deploy/` 目录一起分发。手册包括：

- 从零部署：服务器准备、构建和分发镜像、生成 `.env`、初始化数据库（`docker compose run --rm migrate`）、启动与验证；
- 密钥清单：每个环境变量的用途、长度、生成命令，以及丢失或更换的后果；
- 整库备份（systemd timer，每天 03:00，保留 7 个每日 + 4 个每周）、恢复演练、正式恢复；
- 升级步骤与常见启动失败的处理。

部署文件都在仓库根目录的 `deploy/`；改动其中的配置模板、环境变量或备份脚本后运行：

```bash
cd apps/server && go test ./internal/cmd -run TestDeploy   # 配置模板覆盖全部配置项、不含密钥、能通过生产启动检查
bash scripts/tests/deploy_backup_test.sh                    # 备份保留规则、参数校验、init-env.sh、compose 配置
```
