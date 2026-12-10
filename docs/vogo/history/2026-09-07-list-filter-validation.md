# 业务列表筛选验证记录（2026-09-07）

当时的验证过程，不再随代码更新；功能现状见 [业务列表筛选](../features/system/list-filters.md)。

## 验证

2026-09-07 本次验证：主应用 46 个测试文件、177 项测试通过，类型检查通过；后端全量测试及 9 项真实 PostgreSQL 回归通过。桌面深浅主题、390px 窄屏、角色和部门页面已做浏览器检查。重新编译并重启本地 Server / Agent 后，健康接口和管理页面均返回 200，8888 返回的前端文件与本次构建一致。

- 前端：`pnpm exec vitest run --dom apps/web-antd-vogo/src`；`pnpm -F @vben/web-antd-vogo run typecheck`。新增完整字段目录、中文 / 英文选项、字段权限、长 ID / 0 / false、日期边界、树查询及定位条件不丢失已填值的回归。
- 后端：在 `apps/server/` 执行 `VOGO_RUN_DB_TESTS=0 go test ./...`；OpenAPI 通过 `go run ./hack/tools/gen-api-contract` 同步。
- PostgreSQL：设置测试连接后运行 `VOGO_RUN_DB_TESTS=1 go test ./internal/service -run 'TestUserList.*Postgres|TestMemberCheckinTimeRangePostgres|TestCompleteListFilterCatalogPostgres|TestMemberListCompleteFiltersPermissionsPostgres' -count=1`。使用真实数据库逐项执行每个新增条件，以及用户组合查询、分页总数、岗位 ID 精确匹配、微秒时间边界、会员隐藏字段、部门范围、租户隔离、软删除关联；夹具全部事务回滚。
- 浏览器：使用隔离接口夹具验证条件填写、提交参数、清空、条件定位、深浅主题和窄屏布局。夹具用于 UI 验收，真实查询由 PostgreSQL 回归验证。

## 交付说明

没有增加接口路径、菜单权限码、表字段或索引；沿用现有列表权限。API 类型、控制器映射、服务查询和 [OpenAPI](../../../apps/server/internal/router/admin-openapi.json) 同步维护。签到接口新增可选的 `createdFrom` / `createdTo`，按 `created_at` 查询；原 `beginDate` / `endDate` 业务日期条件仍然兼容。
