# 服务包拆分验收记录（2026-09-28）

按架构审查 F08 拆分 `internal/service` 根包时的本地验收，不再随代码更新；现行的包划分见 [服务包边界](../development/backend-service-boundaries.md)。

HTTP 路由、Req/Res、JSON 字段、共享前端类型和权限码没有改变。此次无需新增菜单、i18n 或数据库结构，不涉及数据迁移。

2026-09-28 本地验收：

| 检查         | 命令与结果                                                                                                                                          |
| ------------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| 全量后端     | `VOGO_RUN_DB_TESTS=0 VOGO_PG_INTEGRATION_DSN='' go test ./...`（在 `apps/server`）通过                                                              |
| 真实数据库   | 提供专用 PG/Redis 地址后执行 `VOGO_PG_INTEGRATION_RESET=1 bash scripts/ci/test-postgres.sh` 通过；包含初始化、RLS、角色安全断言和所有包的数据库用例 |
| 并发检测     | `go test -race` 覆盖 `bizctx`、`pgmodel`、`sessioncache`、`tenancy`、会员、系统与回收站包，通过                                                     |
| CI 入口      | `bash scripts/tests/ci_postgres_test.sh` 通过，覆盖错误目标、缺失 Redis、初始化失败与执行顺序                                                       |
| 字段权限     | `python3 apps/server/hack/tools/field-catalog/field_catalog.py --check` 通过：76 个资源、1794 个字段、292 条路由                                    |
| 前端与共享包 | Node 24.19 下执行标准 `pnpm test:unit`：153 个文件、887 个用例通过                                                                                  |
| 差异检查     | `git diff --check`、暂存区差异检查通过                                                                                                              |

本机默认 Node 22.16 不在仓库声明的支持范围；该运行环境中的整套表单异步校验测试曾失败，切换到已安装的 Node 24.19 后全量通过，未修改前端代码。此次没有 UI 或外部 HTTP 契约变更，未重复浏览器验收。远端 GitHub Actions 尚未触发；本地通过不代替远端 CI 状态。

主动补充的逻辑：为服务拆分补充显式 Redis 测试配置和 CI Redis 服务，避免测试包隐式依赖及误连开发缓存；通用租户白名单使用只读查询，防止跨域调用方改写规则。前者只作用于测试与 CI，后者保留原有校验规则，不改变生产认证、授权或会话语义。复核重点为跨模块调用、租户边界、测试覆盖范围和专用测试环境配置。
