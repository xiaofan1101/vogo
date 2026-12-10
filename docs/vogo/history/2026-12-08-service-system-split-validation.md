# `service/system` 拆包验证记录（2026-12-08）

拆包执行后的验证过程，不再随代码更新；方案和执行结果见 [`service/system` 拆包](../design/2026-12-08-service-system-split.md)。

## 验证

每一步都单独跑过编译、`go vet ./...`、不连库的 `go test ./internal/...`，以及受影响包的连库测试（一次性库 `vogo_deleted_test_split`，用 `public.sql`、`shared.sql` 现建，每次从模板重建）。最后一次全量结果（在 `apps/server`）：

| 检查                                                                                                                                                                                                              | 结果                |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------- |
| `go build ./...`、`go vet ./...`                                                                                                                                                                                  | 通过                |
| `VOGO_RUN_DB_TESTS=0 go test ./...`                                                                                                                                                                               | 通过                |
| 连库 `go test -p=1`，除 `internal/test/integration` 外的全部 127 个包                                                                                                                                             | 通过                |
| 权限回归那组测试（`TestManagedAPI*`、`TestRoleWorkspace*`、`TestConfigClientEnforcesFresh*`、`TestTriggerRechecksRole*`、`TestOpenAPIRoleRevocation*`、`TestFieldWritePreserves*`、`TestFieldExportRevocation*`） | 19 个全部执行并通过 |
| 身份源容量演练 `TestIdentityDispatcherCapacityPostgres`（`VOGO_RUN_CAPACITY_TESTS=1`）                                                                                                                            | 通过，113 秒        |
| `go run ./hack/tools/gen-api-contract` 后 `docs/vogo/generated`、`internal/router/admin-openapi.json`                                                                                                             | 无变化              |
| `git diff --check`                                                                                                                                                                                                | 通过                |

没跑的：`internal/test/integration`（它会重置数据库的 schema 和角色，本地 PostgreSQL 是多个会话共用的，留给 CI）；前端（这次没改前端）；浏览器验证（接口、路由、权限码都没变）。
