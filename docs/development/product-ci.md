# 产品 CI

`.github/workflows/ci.yml` 对所有 pull request，以及 main / releases 分支推送执行。使用只读仓库权限，不在有写权限的 `pull_request_target` 上构建 PR 代码。原仅对上游仓库生效的 Build detection 已删除。

产品检查范围：

- 后台 `@vben/web-antd-vogo`、门户 `@vben/portal`：类型检查与各自生产构建。
- `web/` 下的 `pnpm test:unit`：全部前端及共享包单元测试，包括门户认证、后台权限、请求处理和 UI 基础组件。
- Server：普通全量 Go 测试，以及真实 PostgreSQL 中所有包的数据库用例。
- Worker 故障演练：使用受限应用角色，真实终止 Cron/备份子进程，等待自然租约过期并校验双进程接管，见 [运行可靠性验收](../history/2026-09-29-runtime-reliability-validation.md)。
- 身份源同步：使用受限应用角色，覆盖正常源、慢源、候选缓存溢出和千人员目录；校验持久任务全部应用、并发上限及租户内组织/员工数量，输出容量指标。耗时不作为跨机器性能承诺。
- [发布制品校验](../../scripts/vogo/ci/test-embedded-frontends.sh)在临时源码副本复用两端刚构建的前端文件。用无效模板和混杂私钥的证书检查打包前拒绝，再用测试根证书生成当前平台发布包，检查解码资源、解包文件、日志及 Server 的启动配置隔离。Agent 目录同时放置另一份构建文件，确认发布只使用本次校验的资源，保留其他构建的文件。
- Agent：bundle/client/scriptspec/task 的 race 测试、vet 与 build；部署、重启及证书生成脚本回归。
- 字段权限契约检查；接口契约和 OpenAPI 是否为最新生成，由 Server 的 Go 测试（`TestGeneratedFilesAreCurrent`）检查。CI OK 依赖以上所有任务成功。

数据库步骤使用 `scripts/vogo/ci/test-postgres.sh`。必须提供 PostgreSQL URL，库名为 `vogo_deleted_test_<name>`，并显式设置 `VOGO_PG_INTEGRATION_RESET=1`；同时通过 `VOGO_REDIS_INTEGRATION_ADDR` 提供专用 Redis 的 `host:port`。CI 为此启动独立 PostgreSQL 和 Redis 服务。初始化及角色探测拒绝包含其他业务库或常驻性能库的实例，直接执行 Go 测试也要核对实际库名与账号。只用于可销毁测试环境，不能指向开发或生产数据。脚本不打印 DSN；缺少数据库或 Redis 配置时，在数据库初始化前停止。

执行顺序为：先运行会重置 schema 的 `internal/test/integration` 初始化与隔离用例；成功后动态发现并串行运行其他所有 Go 包，关闭重置开关，启用 `VOGO_RUN_DB_TESTS=1` 和 `VOGO_PG_SECURITY_ASSERT_INITIALIZED=1`。流程中心、数据库角色校验以及未来新增的包不会因手工包列表漏跑。

API 巡检结束后，CI 使用独立的受限账号步骤 [test-postgres-role.sh](../../scripts/vogo/ci/test-postgres-role.sh) 复核跨租户、部门、字段、会员通知及文件权限。业务连接为 `VOGO_PG_INTEGRATION_DSN` 指定的 `vogo_app`，仅清理时使用同一临时库的 `VOGO_PG_PARTITION_CLEANUP_DSN`。脚本核对实际角色及已执行测试，漏跑和跳过都会失败。

## 依赖公告检查

[安全工作流](../../.github/workflows/vogo-security.yml) 在服务端、Agent、工作区依赖或检查脚本变化时运行，每周一复查。Go 用 `govulncheck` 分别检查 Server 和四个 Agent 模块。前端从 [OSV 公开数据库](https://google.github.io/osv.dev/data/) 下载 npm 的完整快照，在本地按[公告版本区间](https://ossf.github.io/osv-schema/)核对 `web/pnpm-lock.yaml` 的全部锁定版本，包括开发、测试和文档依赖。CI 记录快照时间和 SHA-256，不提交依赖清单给在线审计服务。

在仓库根目录可用已下载的快照复查。命令输出命中的包版本与公告 ID。命中、快照损坏或无法解读的版本均使检查失败。检查范围取决于快照日期，更新工作区依赖后还要重新安装并验证构建。

```bash
go -C server run ./hack/tools/npmcheck ../web/pnpm-lock.yaml /path/to/npm.zip
```

## 本地复验


```sh
bash scripts/vogo/tests/ci_postgres_test.sh
# 先提供专用可销毁测试库 DSN 和 VOGO_REDIS_INTEGRATION_ADDR，再执行：
VOGO_PG_INTEGRATION_RESET=1 bash scripts/vogo/ci/test-postgres.sh
cd web
pnpm --filter @vben/web-antd-vogo --filter @vben/portal run typecheck
pnpm test:unit
pnpm build:antd-vogo
pnpm build:portal
```

CI 产出验证与发布打包是不同步骤；统一发布的静态资源交付契约由发布脚本及部署文档维护。

2026-09-27 调整 CI 时的本地验收见 [产品 CI 验收记录](../history/2026-09-27-product-ci-acceptance.md)。
