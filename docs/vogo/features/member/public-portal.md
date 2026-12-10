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

## 用户协议和隐私政策

协议正文是系统参数「协议」分组的两项 Markdown 配置：`legal.userAgreement`（用户协议）和 `legal.privacyPolicy`（隐私政策），每项不超过 30000 个字符。租户没有设置时继承平台的值，平台也没有设置时使用内置的通用模板（`internal/service/system/config/legal/*.md`）。这一分组不受套餐的自定义品牌限制。

- `GET /api/v1/site/legal?kind=terms|privacy`（可带 `tenantId`、`host`，租户解析与 `/site/config` 相同）返回 `kind`、`title`、`content`、`version`。`content` 中的 `{{systemName}}` 换成品牌设置的系统名称，`{{serviceEmail}}` 换成页脚的客服邮箱；客服邮箱为空时，含该占位符的整行不返回。
- `GET /api/v1/site/legal/versions` 返回 `termsVersion`、`privacyVersion`，注册页展示同意选项时读取。
- 版本是生效正文所在配置记录的最后修改时间，UTC、RFC3339 秒级（如 `2026-12-03T08:04:05Z`）；使用内置模板时为模板的发布时间 `DefaultLegalVersion`，修改模板正文必须同步更新它和测试里固定的摘要。

门户在 `/legal/terms`、`/legal/privacy` 展示两份协议，三套模板的页脚始终显示这两个链接。所有注册入口（账号密码、短信、第三方登录、扫码）都要勾选「我已阅读并同意《用户协议》《隐私政策》」，请求带上两个版本：账号密码注册提交 `agreed`、`termsVersion`、`privacyVersion`，短信、第三方和扫码注册提交 `confirm`、`termsVersion`、`privacyVersion`。服务端在注册事务里重新读取当前版本：没有同意返回 `legal_consent_required`，版本不一致（页面打开后协议被修改）返回 `legal_version_outdated`，门户提示刷新页面重新阅读；校验通过后会员记录的 `terms_version`、`privacy_version`、`legal_accepted_at` 与会员一起写入。登录和已注册会员不经过这一步，协议修改后已注册会员不需要重新同意。后台会员详情只读显示这三项。

## 前端入口与深链接

服务端直接托管官网（根路径）和后台（`/admin`）的构建产物。没有匹配到接口和静态文件的请求由 404 处理回退：

- `/api/` 下的路径保留统一的 JSON 404。
- 带静态资源扩展名（`.js`、`.css`、`.map`、图片和字体等）的缺失文件返回 404，不回退成入口页，部署后旧页面请求已删除的分包时浏览器按加载失败处理。
- 其余路径是前端路由，返回对应入口页 `index.html`：清掉全局中间件已写入的 404 信封，按 `text/html` 返回，带 `Cache-Control: no-cache`，部署后浏览器总能拿到引用新资源的入口。
- `/robots.txt`、`/sitemap.xml` 是注册的路由（见下文），处理器返回的 404 原样保留，不回退成入口页。

## 404 页面与页面标题

- 门户路由的最后一条 `/:pathMatch(.*)*` 兜底：没有匹配的路径在当前模板（clean、gradient、midnight）的布局里显示 404 视图（`components/NotFoundView.vue`，带「返回首页」），并写入 `<meta name="robots" content="noindex">`。服务端对这些路径仍返回入口页（HTTP 200），由 noindex 阻止收录。
- 文章详情、文档详情接口回答 400（「文章不存在」「文档不存在」、别名不合法）或 404 时显示同一个 404 视图；网络错误、429 和 5xx 仍提示请求失败。
- 每个路由页面调用 `usePageMeta`（`apps/portal/src/site/page-meta.ts`）设置 `document.title` 和 `meta description`，离开 404 视图时移除 noindex。站点名称与页头一致（品牌设置的系统名称，缺省为站点名称）。
  - 首页：后台「首页 SEO」填写了页面标题时原样使用；否则是「站点名称 - 标语」，没有标语时用站点描述。标语是首屏板块的副标题，站点描述是「首页 SEO」的页面描述。
  - 其他页面：「页面名 - 站点名称」。文章、文档的页面名优先取各自的 SEO 标题，否则取标题；文章列表、文档中心、协议、会员中心（未登录时是登录或注册）用页面名称。
  - 描述依次取页面自己的描述（文章、文档的 SEO 描述，否则摘要）、站点描述、标语，都为空时移除标签。
  - `index.html` 的默认标题在站点信息加载前显示，不为空。

## robots.txt 与 sitemap.xml

`GET`、`HEAD` 的 `/robots.txt` 和 `/sitemap.xml` 由 Server 按请求的 Host 动态生成（`internal/controller/api/content/v1/site_files.go`，服务在 `internal/service/content/site_files.go`），不需要登录：

- 租户解析与官网公开接口相同（`PublicConfig`，域名忽略大小写和端口，匹配不到时回退平台租户）；租户不存在或已停用时返回 404（`text/plain`，`Cache-Control: no-store`）。
- 地址前缀是 `<scheme>://<Host>`。TLS 直连是 `https`；直连地址属于可信代理（`server.trustedProxyCidrs`）时按 `X-Forwarded-Proto` 的最后一跳取值；其余一律 `http`，客户端伪造的转发头不生效。
- robots.txt（`text/plain; charset=utf-8`）：`Allow: /`，`Disallow` `/admin/`、`/api/`、`/member`（会员中心，登录和注册也在这一页）、`/auth/`（第三方登录回跳），最后一行是 `Sitemap: <前缀>/sitemap.xml`。
- sitemap.xml（`application/xml; charset=utf-8`）依次收录：首页；有公开文章时的 `/news`、有公开文档时的 `/docs`（`lastmod` 是该类内容最近的更新时间）；`/legal/terms`、`/legal/privacy`（`lastmod` 是协议版本）；然后是已发布的文章 `/news/<别名>` 和启用分类下已发布的文档 `/docs/<别名>`，按更新时间倒序，`lastmod` 是更新时间（UTC）。已删除、未发布、别名为空的内容不收录。内容在租户事务里查询，RLS 和显式的 `tenant_id` 条件只放行当前租户。总数最多 50000 条（单个 sitemap 文件的上限），超出时只保留更新最新的内容。
- 两个文件都带 `Cache-Control: public, max-age=300`；全局限流按 `ratelimit` 类别表里的站点文件条目计 portal 类，与官网接口相同。路由不在 `/api` 下，不进入接口文档。

## Markdown 渲染

官网文章、文档、用户协议和隐私政策、会员公告和后台文档预览都用 `packages/utils/src/safe-markdown.ts` 渲染后再 `v-html`：原始 HTML 全部转义；链接只允许 `http(s):`、`mailto:`、`#` 和以单个 `/` 开头的站内路径（`//host`、`/\host` 会被浏览器当成外站，按纯文本输出）；链接地址只允许一层成对括号。渲染在浏览器主线程同步执行，正文上限 20 万字符的任意输入都必须线性时间完成：拆行时 Unicode 行分隔符 U+2028 / U+2029 与换行同样处理；行内链接的标签不含 `[`、地址的两种分支首字符互斥；代码块对去掉行尾空白的行匹配；标题和列表用 `[\s\S]+$` 匹配到行尾，空白与正文两段重叠也不会因行尾失败而回溯。测试对每类块级前缀和行内语法都用 20 万字符的病态输入校验耗时。
