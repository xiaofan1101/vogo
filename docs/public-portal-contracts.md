# 公开门户接口归属

公开内容契约位于 `apps/server/api/api/content/v1`，控制器位于 `internal/controller/api/content/v1`。站点配置、首页、文章列表和详情的 DTO 在公开 API 内明确定义，不再使用后台 CMS 类型或后台租户配置别名。

会员注册、密码登录和个人资料契约位于 `api/api/member/v1/portal.go`，由现有 `controller/api/member` 处理，与该模块中的第三方认证、短信认证及会员自助能力一致。个人资料入口复用现有会员令牌解析，后续仍由会员服务验证会话、租户和账号状态。

删除原 `api/admin/content/portal.go`、后台 Portal 控制器及聚合入口，同步路由绑定和生成 OpenAPI。源码归属变更不改变现有 `/api/v1/site/config`、`/cms/*`、`/member/register`、`/member/login`、`/member/profile` 的 HTTP 路径、参数或 JSON 字段。后台内容编辑仍由原后台模块负责。

验证：展开新旧 OpenAPI 的全部引用后，七个入口的请求与响应契约逐项一致；公开内容响应类型归属、嵌套内容映射、会员字符串 ID、未登录拒绝访问、全量 Go 测试及字段权限目录检查通过。前端 UI、共享类型、SQL 和 i18n 不受影响；服务包进一步拆分仍属于 F08。没有额外主动逻辑。

## 官网模板与首页板块

`/api/v1/site/config` 与 `/api/v1/cms/home` 的 `site` 包含 `template`（`clean` / `gradient` / `midnight`），来自租户级运行配置 `site.template`，非法或缺失时返回 `clean`。

`site` 同时返回生效的品牌和页脚信息：`logo`、`favicon`、`primaryColor`（`#RRGGBB` 或空串，空串时门户使用模板默认色）来自系统参数的品牌设置，套餐不允许自定义品牌时为平台品牌；`copyrightOwner`（未设置时为系统名称）、`icp`、`servicePhone`、`serviceEmail` 来自页脚信息，不受套餐限制。没有设置的项继承平台的值，存储值不合法时按默认值返回。备案号跟着域名走：没有绑定自有域名的租户在平台域名下访问，未填写时返回平台的备案号；绑定了自有域名的租户只返回自己填写的备案号。品牌与页脚按租户缓存在 Redis（5 分钟），保存系统参数、修改套餐、修改租户或恢复备份时清除。

`/api/v1/cms/home` 的 `blocks` 只返回应展示的官网板块：code 必须属于 `announcement`、`hero`、`features`、`showcase`、`pricing`、`cases`、`cta`、`footer`，按此顺序排列，且满足服务端 `SiteSectionVisible` 判定（停用、空列表或缺少必填标题的板块不返回）。首屏与页脚缺失时由门户使用界面文案兜底，不写入数据库。

## 公开内容的返回字段

官网接口匿名可达，返回结构只含展示需要的字段：

- 文章摘要（首页 `articles`、`/cms/articles`）：`id`、`title`、`slug`、`summary`、`cover`、`seoTitle`、`seoKeywords`、`seoDescription`、`publishedAt`，不含正文。官网列表页和首页只显示摘要，正文最多 20 万字符，逐篇带回会让一次匿名请求放大成几十 MB，所以服务端不查询也不返回。
- 文章详情（`/cms/article/detail`）：文章摘要的字段加正文 `content`。
- 首页页面 `page`：`id`、`title`、`slug` 和三项 SEO；板块 `blocks`：`id`、`pageSlug`、`code`、`title`、`subtitle`、`content`、`image`、`linkUrl`、`extra`。
- 不返回创建人、修改人的用户 ID 和姓名（姓名含后台登录用户名，后台登录正好只需要租户和用户名），也不返回状态、排序、备注、类型这类后台管理字段；公开列表不再查询操作人姓名。

文章和文档同存 `cms_article` 表，以 `type` 区分（`article` / `doc`）。官网文章接口只返回文章，`/cms/articles` 不再接受 `type` 参数；文档只经文档中心接口 `/docs/*` 公开。后台文章接口同样只处理文章：列表、编辑、启停、删除、字段权限和数据范围检查都限定 `type='article'`，不能借文档 ID 操作文档。别名只在同类内唯一（唯一索引 `(tenant_id, type, slug)`），文章与文档可以同名，同类重复时返回“别名已被占用”。

## 前端入口与深链接

服务端直接托管官网（根路径）和后台（`/admin`）的构建产物。没有匹配到接口和静态文件的请求由 404 处理回退：

- `/api/` 下的路径保留统一的 JSON 404。
- 带静态资源扩展名（`.js`、`.css`、`.map`、图片和字体等）的缺失文件返回 404，不回退成入口页，部署后旧页面请求已删除的分包时浏览器按加载失败处理。
- 其余路径是前端路由，返回对应入口页 `index.html`：清掉全局中间件已写入的 404 信封，按 `text/html` 返回，带 `Cache-Control: no-cache`，部署后浏览器总能拿到引用新资源的入口。

## Markdown 渲染

官网文章、文档、会员公告和后台文档预览都用 `packages/utils/src/safe-markdown.ts` 渲染后再 `v-html`：原始 HTML 全部转义；链接只允许 `http(s):`、`mailto:`、`#` 和以单个 `/` 开头的站内路径（`//host`、`/\host` 会被浏览器当成外站，按纯文本输出）；链接地址只允许一层成对括号。渲染在浏览器主线程同步执行，正文上限 20 万字符的任意输入都必须线性时间完成：拆行时 Unicode 行分隔符 U+2028 / U+2029 与换行同样处理；行内链接的标签不含 `[`、地址的两种分支首字符互斥；代码块对去掉行尾空白的行匹配；标题和列表用 `[\s\S]+$` 匹配到行尾，空白与正文两段重叠也不会因行尾失败而回溯。测试对每类块级前缀和行内语法都用 20 万字符的病态输入校验耗时。
