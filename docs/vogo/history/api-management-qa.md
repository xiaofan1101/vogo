# API 管理验收记录

> 2026-09-10 更新：项目统一采用当前数组契约，文中记录的旧服务 null 兼容已移除；当前实现不再兼容旧服务响应。

日期：2026-09-08。范围包含接口注册、分组、统一 Token，以及它们与角色 API 权限、配置读取和任务触发的接入。

## 已通过

- 主应用类型检查；前端 51 个测试文件、197 个测试全部通过，涵盖动态分组、启停授权边界、旧授权撤销和列表布局契约。
- 后端 `go test ./...`；字段权限目录 `python3 apps/server/hack/tools/field-catalog/field_catalog.py --check`。
- PostgreSQL 事务回滚回归：未注册拒绝、统一 Token、公开范围、跨租户引用、角色撤权、过期/停用/轮换、分组删除约束、失效范围下仍可停用、分组启用不能绕过公开发布权限、定位器失败原子回滚、定位关系巡检及租户状态失效。
- 真实配置发布值读取验证 Token/公开模式和撤权；真实任务触发验证同请求幂等、轮换后旧身份拒绝。所有新增业务测试数据回滚，未向外部服务发送请求。
- 前端生产构建、内嵌资源测试及 Server 构建通过。本地服务 `/api/v1/health` 返回 200，匿名配置 API 和未注册 `/api/v2/` 路由均返回 403。
- 本地先只读确认数据库目标，仅对 `shared` 执行显式迁移。没有执行全租户批量迁移、清库或自动发布接口。

主要命令（当前数据库回归还需显式提供专用 `VOGO_REDIS_INTEGRATION_ADDR`，见 [产品 CI](../development/product-ci.md)）：

```sh
pnpm -F @vben/web-antd-vogo run typecheck
pnpm exec vitest run apps/web-antd-vogo/src
pnpm -F @vben/web-antd-vogo run build
python3 apps/server/hack/tools/field-catalog/field_catalog.py --check
cd apps/server
go test ./...
# 连库测试只用一次性库（库名 vogo_deleted_test_<名字>，先按 scripts/ci/test-postgres.sh 初始化），不连开发库
VOGO_RUN_DB_TESTS=1 VOGO_PG_INTEGRATION_DSN='postgres://postgres:<密码>@127.0.0.1:5432/vogo_deleted_test_<名字>?sslmode=disable' VOGO_REDIS_INTEGRATION_ADDR=127.0.0.1:<临时 Redis 端口> \
  go test -p=1 ./internal/service/system/... ./internal/service/configcenter ./internal/service/jobcenter -run '^TestManagedAPI|^TestRoleWorkspace|^TestConfigClientEnforcesFresh|^TestTriggerRechecksRole' -count=1 -v
```

## 环境检查

- 2026-09-08 已补齐隔离 PostgreSQL 16.8 完整回归：7 包、914 项测试及子测试通过，0 失败、0 跳过。使用临时独立数据库，测试容器已移除，未重建本地业务数据库。完整后端 `go test ./...` 同时通过。
- 当前 Node 22.16.0 低于项目 engines 要求；类型检查、测试与构建成功，但仍存在版本提示和大分块构建提示。

## 真实登录页面补验（2026-09-08）

使用用户已登录的本地 Admin 会话，在独立 Chrome 标签页访问 `http://127.0.0.1:8888/admin/`。以下结果来自实际页面和后端数据，未拦截或替换接口响应。

- **空列表修复**：新数据库的 API 分组页曾因 `items: null` 触发 `Cannot read properties of null (reading 'filter')` 而白屏。先建立失败回归，后将注册、分组、Token、绑定选项四个列表接口统一返回 `items: []`；前端同时兼容旧服务返回的 `null`。修复内嵌后，三个页面空列表以及新增抽屉均正常。
- **分组**：新增、修改名称和排序、保存重读；包含已注册接口时删除被后端拒绝。停用分组后，注册列表显示“分组已停用”；重新启用后恢复对应状态。注销组内接口后可删除空分组。
- **接口注册**：仅选择原本未注册的 `openapi:config:read`，以 Token 模式注册；分别验证停用、启用、直接停用及注销。后台前端接口未出现在可注册目录中。注销后该接口恢复“未注册”。
- **角色 API 权限**：仅新建未绑定用户的测试角色。动态分组跟随分组名称；接口停用时授权开关禁用；启用接口后可授权，保存、返回列表、重新打开后仍为“已授权”，分组计数为 `1/1`。未修改既有角色权限。
- **Token**：仅签发绑定测试角色且业务范围为空的 Token，验证新增、编辑名称、轮换、停用和删除。新增和轮换出现一次性明文窗口，普通编辑不出现；轮换后列表公开定位标识改变。未记录、截图或输出 Token 明文，未向该 Token 授予配置应用、环境、命名空间或任务范围。
- **视觉**：三个页面完成桌面中文操作，以及 `390×844` 英文浅色和深色检查。页面无文档横向溢出，搜索和按钮可换行，表格在内部横向滚动，固定操作列可见；新增分组和 Token 抽屉在窄屏英文下可打开、阅读及取消。验证后恢复中文、原始视口和“跟随系统”主题。
- **范围说明**：本轮浏览器补验以管理链路为主，未再次发布公开 API 或持 Token 调用真实业务接口；外部访问、旧 Token 失效和跨租户拒绝依据上面的服务及 PostgreSQL 回归，不将保存授权页面等同于普通用户外部调用验收。预期的分组删除约束触发业务错误提示时，浏览器曾记录一条 `Object` 错误日志；修复后未再出现空列表 `filter/map` 渲染异常。

测试对象均已清理：

| 对象     | 精确标识                                                                                                   | 最终状态             |
| -------- | ---------------------------------------------------------------------------------------------------------- | -------------------- |
| 分组     | 编码 `qa_live_api_20260908_group`，最终名称 `qa_live_api_20260908_group_renamed`，ID `2097112717327339520` | 已删除               |
| 接口注册 | 名称 `qa_live_api_20260908_registration`，编码 `openapi:config:read`                                       | 已注销，恢复未注册   |
| 角色     | 名称及编码 `qa_live_api_20260908_role`，ID `2097113350432362496`                                           | 已软删除，未绑定用户 |
| Token    | 最终名称 `qa_live_api_20260908_token_renamed`，ID `2097113890205732864`                                    | 已停用后删除         |

空列表修复验证：

```sh
pnpm exec vitest run apps/web-antd-vogo/src/api/open-api/index.test.ts apps/web-antd-vogo/src/views/api-management/__tests__/api-management.test.ts apps/web-antd-vogo/src/views/system/role/__tests__/api-permissions.test.ts
pnpm -F @vben/web-antd-vogo run typecheck
cd apps/server
go test ./internal/controller/admin/system ./internal/service -run 'TestOpenAPI|TestManagedAPI' -count=1
```

前端三个测试文件共 14 项通过；主应用整体 57 个文件、231 项测试通过。后端目标包、类型检查及新增前端文件的 ESLint/Oxlint 检查通过。前端回归覆盖真实组件在空分组、空注册、空 Token 响应下的渲染；转换测试同时验证已有数据、总数、错误和大整数字符串 ID 保持原样。

## 主动补充的逻辑

恢复备份时停用接口并更换定位标识，防止旧备份恢复已撤销访问；轮换需重新取得 Token 明文。公开发布增加独立功能权限，并覆盖重新启用分组的入口。两项都涉及授权边界，应在发布前复核已有调用方及恢复流程。

本轮补验仅增加空列表契约规范化与前端兼容，不改变授权或公开访问规则，没有额外主动业务逻辑。
