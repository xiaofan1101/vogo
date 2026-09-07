# API 管理验收记录

日期：2026-09-08。范围包含接口注册、分组、统一 Token，以及它们与角色 API 权限、配置读取和任务触发的接入。

## 已通过

- 主应用类型检查；前端 51 个测试文件、197 个测试全部通过，涵盖动态分组、启停授权边界、旧授权撤销和列表布局契约。
- 后端 `go test ./...`；字段权限目录 `python3 apps/server/hack/field_catalog.py --check`。
- PostgreSQL 事务回滚回归：未注册拒绝、统一 Token、公开范围、跨租户引用、角色撤权、过期/停用/轮换、分组删除约束、失效范围下仍可停用、分组启用不能绕过公开发布权限、定位器失败原子回滚、定位关系巡检及租户状态失效。
- 真实配置发布值读取验证 Token/公开模式和撤权；真实任务触发验证同请求幂等、轮换后旧身份拒绝。所有新增业务测试数据回滚，未向外部服务发送请求。
- 前端生产构建、内嵌资源测试及 Server 构建通过。本地服务 `/api/v1/health` 返回 200，匿名配置 API 和未注册 `/api/v2/` 路由均返回 403。
- 本地先只读确认数据库目标，仅对 `shared` 执行显式迁移。没有执行全租户批量迁移、清库或自动发布接口。

主要命令：

```sh
pnpm -F @vben/web-antd-vogo run typecheck
pnpm exec vitest run apps/web-antd-vogo/src
pnpm -F @vben/web-antd-vogo run build
python3 apps/server/hack/field_catalog.py --check
cd apps/server
go test ./...
go run ./hack/permission-regression test ./internal/service ./internal/service/configcenter ./internal/service/jobcenter -run '^TestManagedAPI|^TestRoleWorkspace|^TestConfigClientEnforcesFresh|^TestTriggerRechecksRole' -count=1 -v
```

## 尚待环境补齐的检查

- 浏览器原后台会话已过期，已请求重新登录；API 管理三个新页面的真实登录后视觉和操作验收尚待完成。既有角色权限页面的历史验收见 `field-permissions/production-qa.md`，不能替代新页面验收。
- 未运行会重置数据库的完整 CI PostgreSQL 集成流程；本地只运行相关回滚用例。完整专用测试库回归由 CI 执行。
- 当前 Node 22.16.0 低于项目 engines 要求；类型检查、测试与构建成功，但仍存在版本提示和大分块构建提示。

## 主动补充的逻辑

恢复备份时停用接口并更换定位标识，防止旧备份恢复已撤销访问；轮换需重新取得 Token 明文。公开发布增加独立功能权限，并覆盖重新启用分组的入口。两项都涉及授权边界，应在发布前复核已有调用方及恢复流程。
