# 公开门户接口归属

公开内容契约位于 `apps/server/api/api/content/v1`，控制器位于 `internal/controller/api/content/v1`。站点配置、首页、文章列表和详情的 DTO 在公开 API 内明确定义，不再使用后台 CMS 类型或后台租户配置别名。

会员注册、密码登录和个人资料契约位于 `api/api/member/v1/portal.go`，由现有 `controller/api/member` 处理，与该模块中的第三方认证、短信认证及会员自助能力一致。个人资料入口复用现有会员令牌解析，后续仍由会员服务验证会话、租户和账号状态。

删除原 `api/admin/content/portal.go`、后台 Portal 控制器及聚合入口，同步路由绑定和生成 OpenAPI。源码归属变更不改变现有 `/api/v1/site/config`、`/cms/*`、`/member/register`、`/member/login`、`/member/profile` 的 HTTP 路径、参数或 JSON 字段。后台内容编辑仍由原后台模块负责。

验证：展开新旧 OpenAPI 的全部引用后，七个入口的请求与响应契约逐项一致；公开内容响应类型归属、嵌套内容映射、会员字符串 ID、未登录拒绝访问、全量 Go 测试及字段权限目录检查通过。前端 UI、共享类型、SQL 和 i18n 不受影响；服务包进一步拆分仍属于 F08。没有额外主动逻辑。
