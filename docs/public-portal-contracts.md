# 公开门户接口归属

公开内容契约位于 `apps/server/api/api/content/v1`，控制器位于 `internal/controller/api/content/v1`。站点配置、首页、文章列表和详情的 DTO 在公开 API 内明确定义，不再使用后台 CMS 类型或后台租户配置别名。

会员注册、密码登录和个人资料契约位于 `api/api/member/v1/portal.go`，由现有 `controller/api/member` 处理，与该模块中的第三方认证、短信认证及会员自助能力一致。个人资料入口复用现有会员令牌解析，后续仍由会员服务验证会话、租户和账号状态。

删除原 `api/admin/content/portal.go`、后台 Portal 控制器及聚合入口，同步路由绑定和生成 OpenAPI。源码归属变更不改变现有 `/api/v1/site/config`、`/cms/*`、`/member/register`、`/member/login`、`/member/profile` 的 HTTP 路径、参数或 JSON 字段。后台内容编辑仍由原后台模块负责。

验证：展开新旧 OpenAPI 的全部引用后，七个入口的请求与响应契约逐项一致；公开内容响应类型归属、嵌套内容映射、会员字符串 ID、未登录拒绝访问、全量 Go 测试及字段权限目录检查通过。前端 UI、共享类型、SQL 和 i18n 不受影响；服务包进一步拆分仍属于 F08。没有额外主动逻辑。

## 官网模板与首页板块

`/api/v1/site/config` 与 `/api/v1/cms/home` 的 `site` 包含 `template`（`clean` / `gradient` / `midnight`），来自租户级运行配置 `site.template`，非法或缺失时返回 `clean`。

`site` 同时返回生效的品牌和页脚信息：`logo`、`favicon`、`primaryColor`（`#RRGGBB` 或空串，空串时门户使用模板默认色）来自系统参数的品牌设置，套餐不允许自定义品牌时为平台品牌；`copyrightOwner`（未设置时为系统名称）、`icp`、`servicePhone`、`serviceEmail` 来自页脚信息，不受套餐限制。没有设置的项继承平台的值，存储值不合法时按默认值返回。备案号跟着域名走：没有绑定自有域名的租户在平台域名下访问，未填写时返回平台的备案号；绑定了自有域名的租户只返回自己填写的备案号。品牌与页脚按租户缓存在 Redis（5 分钟），保存系统参数、修改套餐、修改租户或恢复备份时清除。

`/api/v1/cms/home` 的 `blocks` 只返回应展示的官网板块：code 必须属于 `announcement`、`hero`、`features`、`showcase`、`pricing`、`cases`、`cta`、`footer`，按此顺序排列，且满足服务端 `SiteSectionVisible` 判定（停用、空列表或缺少必填标题的板块不返回）。首屏与页脚缺失时由门户使用界面文案兜底，不写入数据库。
