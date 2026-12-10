# 产品 CI

`.github/workflows/ci.yml` 对所有 pull request，以及 main / releases 分支推送执行。使用只读仓库权限，不在有写权限的 `pull_request_target` 上构建 PR 代码。原仅对上游仓库生效的 Build detection 已删除。

产品检查范围：

- 后台 `@vben/web-antd-vogo`、门户 `@vben/portal`：类型检查与各自生产构建。
- `pnpm test:unit`：全部前端及共享包单元测试，包括门户认证、后台权限、请求处理和 UI 基础组件。
- Server：普通全量 Go 测试，以及真实 PostgreSQL 中所有包的数据库用例。
- Worker 故障演练：使用受限应用角色，真实终止 Cron/备份子进程，等待自然租约过期并校验双进程接管，见 [运行可靠性验收](../history/2026-09-29-runtime-reliability-validation.md)。
- 身份源同步：使用受限应用角色，覆盖正常源、慢源、候选缓存溢出和千人员目录；校验持久任务全部应用、并发上限及租户内组织/员工数量，输出容量指标。耗时不作为跨机器性能承诺。
- Agent：bundle/client/task 的 race 测试、vet 与 build；部署、重启及证书生成脚本回归。
- 字段权限契约检查；接口契约和 OpenAPI 是否为最新生成，由 Server 的 Go 测试（`TestGeneratedFilesAreCurrent`）检查。CI OK 依赖以上所有任务成功。

数据库步骤使用 `scripts/ci/test-postgres.sh`。必须提供 PostgreSQL URL，库名为 `vogo_deleted_test_<name>`，并显式设置 `VOGO_PG_INTEGRATION_RESET=1`；同时通过 `VOGO_REDIS_INTEGRATION_ADDR` 提供专用 Redis 的 `host:port`。CI 为此启动独立 Redis 服务。只用于可销毁测试环境，不能指向开发或生产数据。脚本不打印 DSN；缺少数据库或 Redis 配置时，在数据库初始化前停止。

执行顺序为：先运行会重置 schema 的 `internal/test/integration` 初始化与隔离用例；成功后动态发现并串行运行其他所有 Go 包，关闭重置开关，启用 `VOGO_RUN_DB_TESTS=1` 和 `VOGO_PG_SECURITY_ASSERT_INITIALIZED=1`。流程中心、数据库角色校验以及未来新增的包不会因手工包列表漏跑。

本地复验命令：

```sh
bash scripts/tests/ci_postgres_test.sh
# 先提供专用可销毁测试库 DSN 和 VOGO_REDIS_INTEGRATION_ADDR，再执行：
VOGO_PG_INTEGRATION_RESET=1 bash scripts/ci/test-postgres.sh
pnpm --filter @vben/web-antd-vogo --filter @vben/portal run typecheck
pnpm test:unit
pnpm build:antd-vogo
pnpm build:portal
```

CI 产出验证与发布打包是不同步骤；统一发布的静态资源交付契约由发布脚本及部署文档维护。不修改业务 API、初始化结构或前端交互。

主动补充的逻辑：测试入口增加可销毁库名和显式重置检查，并验证初始化失败时立即停止，防止本地复用 CI 命令误操作普通数据库。

本地验收：151 个前端测试文件、881 个用例通过；后台与门户类型检查、生产构建通过；专用 PostgreSQL 中初始化隔离用例及其余全部 Go 包通过，包含 flowcenter 和 utility 的角色安全断言；部署/重启/PKI 脚本及字段目录检查通过。工作流 YAML、任务依赖与只读权限已检查。未触发远端 GitHub Actions；本机 Node 22.16 低于仓库声明的版本范围，远端按 `.node-version` 使用 Node 24.16。
