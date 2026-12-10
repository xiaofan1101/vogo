# 生成文件

这里放工具生成的文档，不手改。改了接口、路由或权限规则后，在 `apps/server` 运行 `go run ./hack/tools/gen-api-contract` 重新生成，和代码一起提交。

| 文件                                           | 内容                                                           | 谁检查                                                             |
| ---------------------------------------------- | -------------------------------------------------------------- | ------------------------------------------------------------------ |
| [admin-api-contract.md](admin-api-contract.md) | 全部接口的方法、路径、请求和响应类型、权限码和说明，按路径排序 | CI 的 Go 测试 `TestGeneratedFilesAreCurrent`：和重新生成的结果比对 |

Permission 列的取值：

- 权限码：需要登录，并且角色有其中一个权限码（多个用逗号分隔；`create=…; update=…` 表示新增和修改各要不同的权限码）。
- `exempt`：登录即可，不检查权限码，例如退出登录、读取自己的权限码。
- `public`：不用登录，例如登录、第三方登录回调、会员端和公开接口。

同一次生成还会写 `apps/server/internal/router/admin-openapi.json`。OpenAPI 只有这一份：开发模式下服务端的 `/api.json` 和 `/swagger` 内嵌的就是它，字段权限目录脚本 `field_catalog.py` 和前端的接口对照测试也读它。

`internal/middleware/permission.go` 里有规则却找不到对应接口时（接口删了、规则没删），生成会直接报错，列出这些规则。
