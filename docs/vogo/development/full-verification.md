# 完整验证

项目不用 GitHub Actions 之类的自动检查（`.github` 已于 2026-12-22 删除）。提交钩子只查暂存的文件；跨模块、高风险改动或发布前，在本地按下面的命令跑齐，跳过的项不算通过。

## 前端

在 `web/` 运行：

```bash
pnpm --filter @vben/web-antd-vogo --filter @vben/portal run typecheck
pnpm exec oxlint --threads=4 apps/web-antd-vogo/src apps/portal/src
pnpm exec oxfmt --check apps/web-antd-vogo/src apps/portal/src
pnpm exec eslint apps/web-antd-vogo/src apps/portal/src
pnpm exec stylelint --allow-empty-input "apps/web-antd-vogo/src/**/*.{vue,css}" "apps/portal/src/**/*.{vue,css}"
pnpm test:unit
pnpm build:antd-vogo
pnpm build:portal
```

`pnpm test:unit` 包含全部前端及共享包的单元测试。两个前端构建完，再在仓库根目录运行[发布制品校验](../../../scripts/vogo/ci/test-embedded-frontends.sh)：

```bash
bash scripts/vogo/ci/test-embedded-frontends.sh
```

它在临时源码副本复用两端刚构建的前端文件。用无效模板和混杂私钥的证书检查打包前拒绝，再用测试根证书生成当前平台发布包，检查解码资源、解包文件、日志及 Server 的启动配置隔离。Agent 目录同时放置另一份构建文件，确认发布只使用本次校验的资源，保留其他构建的文件。

## 后端（不连库）

在 `server/` 运行，需要 gf v2.10.7；设了 `CI=1` 时，找不到 gf 会失败而不是跳过：

```bash
gf gen ctrl && git diff --exit-code -- api internal/controller
CI=1 go test ./internal/service/devtool -run '^TestGeneratedControlsMatchGoFrame$' -count=1
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...
go test ./...
python3 hack/tools/field-catalog/field_catalog.py --check
```

接口契约和 OpenAPI 是否为最新生成，由 `go test ./...` 里的 `TestGeneratedFilesAreCurrent` 检查。

## 后端（连库）

只用于可销毁的测试环境，不能指向开发或生产数据。先准备专用的 PostgreSQL 18.7 和无密码的 Redis，库名为 `vogo_deleted_test_<name>`，再在仓库根目录运行：

```bash
bash scripts/vogo/tests/ci_postgres_test.sh
VOGO_PG_INTEGRATION_RESET=1 VOGO_PG_INTEGRATION_DSN='<管理员连接>' VOGO_REDIS_INTEGRATION_ADDR='<host:port>' VOGO_TEST_COVER_DIR='<覆盖率目录>' bash scripts/vogo/ci/test-postgres.sh
VOGO_PG_INTEGRATION_DSN='<vogo_app 连接>' VOGO_PG_PARTITION_CLEANUP_DSN='<管理员连接>' VOGO_REDIS_INTEGRATION_ADDR='<host:port>' bash scripts/vogo/ci/test-postgres-role.sh
```

[test-postgres.sh](../../../scripts/vogo/ci/test-postgres.sh) 先运行会重置 schema 的 `internal/test/integration` 初始化与隔离用例；成功后动态发现并串行运行其他所有 Go 包，关闭重置开关，启用 `VOGO_RUN_DB_TESTS=1` 和 `VOGO_PG_SECURITY_ASSERT_INITIALIZED=1`，新增的包不会漏跑。初始化及角色探测拒绝包含其他业务库或常驻性能库的实例，直接执行 Go 测试也要核对实际库名与账号。脚本不打印 DSN；缺少数据库或 Redis 配置时，在数据库初始化前停止。

[test-postgres-role.sh](../../../scripts/vogo/ci/test-postgres-role.sh) 用受限账号 `vogo_app` 复核跨租户、部门、字段、会员通知及文件权限，仅清理时使用同一临时库的管理员连接。脚本核对实际角色及已执行测试，漏跑和跳过都会失败。

随后在 `server/` 运行，连接参数同 `test-postgres-role.sh`，另加 `VOGO_RUN_DB_TESTS=1`：

```bash
go run ./hack/tools/sqlperf callsites -strict -coverprofile '<覆盖率目录里的 .out 文件，逗号分隔>'
VOGO_RUN_PROCESS_TESTS=1 go test -p=1 ./internal/service/monitor/cron ./internal/service/tenant/backup -run 'Test(CronProcess|TenantBackupProcess)' -count=1 -v -timeout=4m
VOGO_RUN_CAPACITY_TESTS=1 go test ./internal/service/system/identity -run '^TestIdentityDispatcherCapacityPostgres$' -count=1 -v -timeout=8m
```

- 第一条检查每个数据库调用点都被连库测试执行过，确实测不了的写进 `hack/tools/sqlperf/callsites-allow.yaml` 并写明理由。
- 第二条是 Worker 故障演练：真实终止 Cron/备份子进程，等待自然租约过期并校验双进程接管，见[运行可靠性验收](../history/2026-09-29-runtime-reliability-validation.md)。
- 第三条是身份源同步：覆盖正常源、慢源、候选缓存溢出和千人员目录，校验持久任务全部应用、并发上限及租户内组织/员工数量。耗时不作为跨机器性能承诺。

## Agent 和脚本

在 `agent/` 运行：

```bash
go test -race ./bundle/... ./client/... ./hostdisk/... ./scriptspec/... ./task/...
go vet ./bundle/... ./client/... ./hostdisk/... ./scriptspec/... ./task/...
go build ./bundle/... ./client/... ./hostdisk/... ./scriptspec/... ./task/...
```

在仓库根目录运行：

```bash
bash scripts/vogo/tests/vogo_test.sh
bash scripts/vogo/tests/generate_agent_pki_test.sh
bash scripts/vogo/tests/merge_upstream_test.sh
```

## 依赖公告检查

更新依赖后和发布前运行。Go 用 `govulncheck`，在 `server/` 和 `agent/` 下每个有 `go.mod` 的目录各跑一次：

```bash
go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...
```

前端从 [OSV 公开数据库](https://google.github.io/osv.dev/data/) 下载 [npm 的完整快照](https://osv-vulnerabilities.storage.googleapis.com/npm/all.zip)，在本地按[公告版本区间](https://ossf.github.io/osv-schema/)核对 `web/pnpm-lock.yaml` 的全部锁定版本，包括开发、测试和文档依赖，不把依赖清单提交给在线审计服务。在仓库根目录运行：

```bash
go -C server run ./hack/tools/npmcheck ../web/pnpm-lock.yaml /path/to/npm.zip
```

命令输出命中的包版本与公告 ID。命中、快照损坏或无法解读的版本均使检查失败。检查范围取决于快照日期，更新工作区依赖后还要重新安装并验证构建。
