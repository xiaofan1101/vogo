# 公开门户接口归属

公开内容契约位于 `server/api/api/content/v1`，控制器位于 `internal/controller/api/content`。站点配置、首页、文章列表和详情的 DTO 在公开 API 内明确定义，不再使用后台 CMS 类型或后台租户配置别名。

会员注册、密码登录和个人资料契约位于 `api/api/member/v1/`，由现有 `controller/api/member` 处理，与该模块中的第三方认证、短信认证及会员自助能力一致。个人资料入口复用现有会员令牌解析，后续仍由会员服务验证会话、租户和账号状态。

每个受保护的门户请求都重新检查 Redis 会话及数据库中的会话版本、账号状态、租户和安全要求。仅当这些检查通过后，同一次请求内的下游调用才可以复用租户、会员、会话号和版本均匹配的检查结果。写业务数据仍在事务内加锁复查，短信和第三方登录仍单独校验来源。撤销会话后，下一个请求会被拒绝。详见[会员门户访问检查与实测结果](../../design/2026-12-18-member-portal-access-check-cost.md)。

公开定义现位于 `api/api/content/v1/`。删除原 `api/admin/content/portal.go`、后台 Portal 控制器及聚合入口，同步路由绑定和生成 OpenAPI。源码归属变更不改变现有 `/api/v1/site/config`、`/cms/*`、`/member/register`、`/member/login`、`/member/profile` 的 HTTP 路径、参数或 JSON 字段。后台内容编辑仍由原后台模块负责。

验证：展开新旧 OpenAPI 的全部引用后，七个入口的请求与响应契约逐项一致；公开内容响应类型归属、嵌套内容映射、会员字符串 ID、未登录拒绝访问、全量 Go 测试及字段权限目录检查通过。前端 UI、共享类型、SQL 和 i18n 不受影响；服务包进一步拆分仍属于 F08。没有额外主动逻辑。

## 官网模板与首页板块

`/api/v1/site/config` 与 `/api/v1/cms/home` 的 `site` 包含 `template`（`clean` / `gradient` / `midnight`），来自租户级运行配置 `site.template`，非法或缺失时返回 `clean`。

`site` 同时返回生效的品牌和页脚信息：`logo`、`favicon`、`primaryColor`（`#RRGGBB` 或空串，空串时门户使用模板默认色）来自系统参数的品牌设置，套餐不允许自定义品牌时为平台品牌；`copyrightOwner`（未设置时为系统名称）、`icp`、`servicePhone`、`serviceEmail` 来自页脚信息，不受套餐限制。没有设置的项继承平台的值，存储值不合法时按默认值返回。备案号跟着域名走：没有绑定自有域名的租户在平台域名下访问，未填写时返回平台的备案号；绑定了自有域名的租户只返回自己填写的备案号。品牌与页脚按租户缓存在 Redis（5 分钟），保存系统参数、修改套餐、修改租户或恢复备份时清除。

`/api/v1/cms/home` 的 `blocks` 只返回应展示的官网板块：code 必须属于 `announcement`、`hero`、`features`、`showcase`、`pricing`、`cases`、`cta`、`footer`，按此顺序排列，且满足服务端 `SiteSectionVisible` 判定（停用、空列表或缺少必填标题的板块不返回）。首屏与页脚缺失时由门户使用界面文案兜底，不写入数据库。

三套模板的样式在 `web/apps/portal/src/templates/<模板>/`，取数、显隐和兜底共用 `src/site/`：

- `clean`：首屏是带品牌色光晕的深色，左边文案、右边带透视的产品图；正文分浅色、深色两种外观（`site/use-appearance.ts`），没选过时跟随系统，页头的太阳、月亮按钮切换，选择记在浏览器里。首页停在顶部时页头透明，往下滚恢复底色。产品亮点有两项以上时是页签（`clean/Showcase.vue`，支持方向键、Home、End），只有一项时不显示页签。颜色都由品牌色调出：`--brand-solid` 上放白字，`--brand-text` 用在正文底色上，品牌色过浅或过深时自动调到看得清。`gradient` 只有浅色、`midnight` 只有深色，不显示切换按钮。
- `clean`、`gradient` 的核心能力和 `clean` 的客户案例在桌面上默认三列，数量是四的倍数时四列（`templates/matrix.ts`）；`midnight` 的拼贴由最后一张卡补满最后一行。
- 首屏、产品亮点没有填图片时显示由品牌色生成的方格图形（`components/BrandArt.vue`），不出现任何文字。

导航只列页面和首页板块，会员中心从右上角的登录入口进：没登录时显示「登录」，登录后显示头像和昵称。平台官网没有上传 Logo 时用产品图标（`site/brand.ts`），租户没有上传时用站点名称的首字，不显示产品图标。

平台官网的配图是门户的静态文件，放在 `web/apps/portal/public/site/`，由初始化 SQL 里的 `site.section.hero`、`site.section.showcase` 以 `/site/<文件名>` 引用（`site_seed_test.go` 检查引用的文件都在）。图里是后台和门户的真实界面，租户、会员、任务和请求数据是虚构的。后台界面有明显变化时要重新截图替换同名文件。这些图只有平台租户的初始化内容引用，不会出现在其他租户的官网上。

## 公开内容的返回字段

官网接口匿名可达，返回结构只含展示需要的字段：

- 文章摘要（首页 `articles`、`/cms/articles`）：`id`、`title`、`slug`、`summary`、`cover`、`seoTitle`、`seoKeywords`、`seoDescription`、`publishedAt`，不含正文。官网列表页和首页只显示摘要，正文最多 20 万字符，逐篇带回会让一次匿名请求放大成几十 MB，所以服务端不查询也不返回。
- 文章详情（`/cms/article/detail`）：文章摘要的字段加正文 `content`。
- 首页页面 `page`：`id`、`title`、`slug` 和三项 SEO；板块 `blocks`：`id`、`pageSlug`、`code`、`title`、`subtitle`、`content`、`image`、`linkUrl`、`extra`。
- 不返回创建人、修改人的用户 ID 和姓名（姓名含后台登录用户名，后台登录正好只需要租户和用户名），也不返回状态、排序、备注、类型这类后台管理字段；公开列表不再查询操作人姓名。

文章和文档同存 `cms_article` 表，以 `type` 区分（`article` / `doc`）。官网文章接口只返回文章，`/cms/articles` 不再接受 `type` 参数；文档只经文档接口 `/docs/*` 公开。后台文章接口同样只处理文章：列表、编辑、启停、删除、字段权限和数据范围检查都限定 `type='article'`，不能借文档 ID 操作文档。别名只在同类内唯一（唯一索引 `(tenant_id, type, slug)`），文章与文档可以同名，同类重复时返回“别名已被占用”。

## 文档

门户只公开本租户已发布、所在分类和它的全部上级分类都启用的文档（草稿、已下线、已删除的文档，以及所在分类自己或任何一级上级停用的文档都不公开：停用一个分类，它下面整枝的分类和文档都不公开，重新启用后恢复）。目录按层取分类、分类下的文档按页取，任何一个匿名请求都不返回整个租户的分类或文档：原来目录一次返回全部分类和全部已发布文档的摘要、SEO 字段，1000 万档的大租户（7.8 万个分类、14 万篇文档）一次要 0.4–0.65 秒、响应约 70 MB，按层后一层最多 50 个分类。四个接口都不用登录，租户解析与 `/site/config` 相同（`tenantId` 参数或请求域名），限流按 portal 类计数：

- `GET /api/v1/docs/tree?pid=&page=&pageSize=`：目录的一层，返回上级分类 `pid`（不传或 0 是顶层）下公开的文档分类 `items`（自己和全部上级都启用）（`id`、`pid`、`name`、`slug`、`sort`，按排序号、编号排列），每个分类带直接挂着的已发布文档数 `documentCount`（不含子分类）和 `hasChildren`（下面有没有公开的子分类）。每页默认、最多 50 个（与门户其他匿名列表每页最多 50 条一致）；总数按大表列表的规则只数到 10000 个（超过时 `total=10000`、`totalCapped=true`），只能翻到前 10000 个，不提供精确总数（见[数据库开发规范](../../development/database.md)「索引、约束与查询」）。文档数和有没有子分类各用一条按这一页分类分组的语句数出。停用一个分类，它下面整枝都不在目录里出现，直接按停用的分类（或它下面的分类）取下一层也是空的。
- `GET /api/v1/docs/documents?categoryId=&page=&pageSize=`：按页取一个分类下已发布的文档，每页默认 20 条、最多 50 条，顺序是排序号、发布时间倒序（未发布过的排在最后）、编号倒序。每项只有 `id`、`categoryId`、`title`、`slug`、`summary`，正文和 SEO 字段由详情返回。总数封顶和翻页范围同上。分类不存在、自己或上级停用、不是文档分类或属于别的租户时返回空列表。
- `GET /api/v1/docs/search?q=`：在公开的文档的标题、摘要和正文里搜索，分页和总数封顶同上。
- `GET /api/v1/docs/detail?slug=`：文档详情 `item`（含正文和 SEO 字段），以及从顶层到文档所在分类的分类链 `categoryPath`（字段同目录的分类，用一条递归查询沿 `pid` 往上找，最多 32 层）。所在分类自己或上级停用的文档按「文档不存在」返回，与找不到文档时相同；只有分类层数超过 32 层（或数据里有环）找不到顶层时 `categoryPath` 为空，详情照常返回，门户这时不展开目录。

`GET /api/v1/cms/home` 返回 `hasDocs`：有没有公开的文档，一条找到一行就停的查询。门户导航据此显示「文档」入口，不为此取目录。

「自己和全部上级分类都启用」存成分类上的有效状态 `cms_category.path_status`（1 公开、2 不公开；表上的检查约束要求停用的分类有效状态也是 2）。门户文档的四个接口、`hasDocs` 和站点地图都只认这一列，不在请求里沿 `pid` 找上级：1000 万档的大租户（9.5 万个文档分类、18 万篇已发布文档）每次请求递归算一遍公开的分类时，`hasDocs` 约 0.17 秒、搜索 0.3–1.1 秒、站点地图约 12 秒；只看这一列和原来只看分类自己的状态一样（`hasDocs` 0.02–0.07 毫秒、搜索取页 0.3–15 毫秒、搜索数封顶总数 3–150 毫秒、站点地图 43–69 毫秒）。有效状态由后台在同一事务里维护（`internal/service/content/cms_document_category_tree.go`）：

- 新建分类、编辑分类（改状态或换上级）按上级的有效状态算它自己的；它的有效状态变了时，沿 `pid` 往下一条递归语句重算整枝，只改变了的行。大租户里停用、启用一个有 400 来个下级的顶层分类约 20–50 毫秒；整个租户 9.5 万个分类全部重写约 2.5 秒。
- 批量启用、停用逐个分类按上面的规则算，顺序不影响结果。
- 回收站恢复文档分类时按上级现在的有效状态重算它自己的（删除期间上级可能被停用过）；被删除的分类下面没有未删除的子分类，只算它一行。
- 这些操作在同一租户里用一把事务级咨询锁串行（`<租户号>:doc-category-tree`），同时停用上级和启用下级不会留下按旧状态算出的下级。
- 删除分类要求分类下没有子分类和文档，不影响别的分类的有效状态。后台的分类、文档管理（列表、编辑、预览）不看有效状态，停用分类里的文档照常能看能改。

门户文档页（`web/apps/portal/src/pages/DocsPage.vue`，组件和取数都在 `src/docs/`）左边是目录，中间是正文，右边是本页目录：

- 目录（`DocsSidebar.vue`）把分类和文档排成一棵树：展开的分类下面依次是它的文档、它的子分类。展开时才取这个分类的文档（每页 20 条）和下一层分类（每页 50 个），没取完时在末尾放「加载更多」；取过的留在页面里，收起再展开不重新取。
- 进入页面先取顶层第一页。顶层不超过 8 个分类时全部展开（每个分类一次请求），更多时只展开当前文档所在的分类。
- 地址没有指定文档（`/docs`）时，打开顶层第一个有文档的分类的第一篇；顶层都没有文档时沿第一个有子分类的分类往下找（最多 8 层）。指定了文档（`/docs/<别名>`）时先取详情，按 `categoryPath` 逐层展开到它所在的分类；分类或文档不在已取到的页里时补到末尾，目录里总能看到并高亮当前文档。
- 正文下面是上一篇、下一篇，按目录里已经列出的顺序，可以跨分类。
- 搜索（`DocsSearch.vue`）在弹窗里进行，按 ⌘K 或 Ctrl+K 打开；停止输入 250 毫秒后才发请求，方向键选择、回车打开，结果按页加载，晚到的旧结果丢掉。
- 本页目录（`DocsOutline.vue`）列出正文的二、三级标题，滚动时标出正在读的一节；窄于 1240px 时不显示。窄于 900px 时左边的目录收进抽屉。
- 代码块右上角显示语言，鼠标移上去换成复制按钮；浏览器不允许写剪贴板时（如 http 页面）改为选中代码。
- 页面标题、描述和 404 处理不变（见下文「404 页面与页面标题」）。

平台租户的初始化数据带 4 个分类、14 篇使用文档（`shared.sql` 末尾），在后台「内容管理 → 文档管理」修改；新建租户不带任何文档。`site_seed_test.go` 检查文档之间的链接都能打开。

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
- 每个路由页面调用 `usePageMeta`（`web/apps/portal/src/site/page-meta.ts`）设置 `document.title` 和 `meta description`，离开 404 视图时移除 noindex。站点名称与页头一致（品牌设置的系统名称，缺省为站点名称）。
  - 首页：后台「首页 SEO」填写了页面标题时原样使用；否则是「站点名称 - 标语」，没有标语时用站点描述。标语是首屏板块的副标题，站点描述是「首页 SEO」的页面描述。
  - 其他页面：「页面名 - 站点名称」。文章、文档的页面名优先取各自的 SEO 标题，否则取标题；文章列表、文档、协议、会员中心（未登录时是登录或注册）用页面名称。
  - 描述依次取页面自己的描述（文章、文档的 SEO 描述，否则摘要）、站点描述、标语，都为空时移除标签。
  - `index.html` 的默认标题在站点信息加载前显示，不为空。

## robots.txt 与 sitemap.xml

`GET`、`HEAD` 的 `/robots.txt` 和 `/sitemap.xml` 由 Server 按请求的 Host 动态生成（`internal/controller/api/content/content.go`，服务在 `internal/service/content/site_files.go`），不需要登录：

- 租户解析与官网公开接口相同（`PublicConfig`，域名忽略大小写和端口，匹配不到时回退平台租户）；租户不存在或已停用时返回 404（`text/plain`，`Cache-Control: no-store`）。
- 地址前缀是 `<scheme>://<Host>`。TLS 直连是 `https`；直连地址属于可信代理（后台「安全中心 → 网络安全 → 网络访问 → 可信反向代理」）时按 `X-Forwarded-Proto` 的最后一跳取值；其余一律 `http`，客户端伪造的转发头不生效。
- robots.txt（`text/plain; charset=utf-8`）：`Allow: /`，`Disallow` `/admin/`、`/api/`、`/member`（会员中心，登录和注册也在这一页）、`/auth/`（第三方登录回跳），最后一行是 `Sitemap: <前缀>/sitemap.xml`。
- sitemap.xml（`application/xml; charset=utf-8`）依次收录：首页；有公开文章时的 `/news`、有公开文档时的 `/docs`（`lastmod` 是该类内容最近的更新时间）；`/legal/terms`、`/legal/privacy`（`lastmod` 是协议版本）；然后是已发布的文章 `/news/<别名>` 和公开的文档（所在分类和全部上级都启用）`/docs/<别名>`，按更新时间倒序，`lastmod` 是更新时间（UTC）。已删除、未发布、别名为空的内容不收录。内容在租户事务里查询，RLS 和显式的 `tenant_id` 条件只放行当前租户。总数最多 50000 条（单个 sitemap 文件的上限），超出时只保留更新最新的内容。
- 两个文件都带 `Cache-Control: public, max-age=300`；全局限流按 `ratelimit` 类别表里的站点文件条目计 portal 类，与官网接口相同。路由不在 `/api` 下，不进入接口文档。

## Markdown 渲染

门户的新闻详情、文档、用户协议和隐私政策、会员通知统一使用 [SafeMarkdown](../../../../web/apps/portal/src/components/SafeMarkdown.vue)。页面通过 `content` 传入 Markdown 原文，通过默认插槽提供标题、日期或摘要。组件提供正文容器和 `markdown-body` 样式，正文由门户与后台共用的 [SafeMarkdownBody](../../../../web/packages/effects/common-ui/src/components/safe-markdown-body/safe-markdown-body.vue) 转换并渲染。只有这个正文组件使用 `v-html` 输出转换器的结果，页面不接受外部 HTML。

支持的写法：标题、段落、有序和无序列表、引用、代码块、行内代码、粗体、斜体、链接、图片、表格（含对齐，最多 30 列）、分隔线。连续的引用行合成一块；第一行写 `[!NOTE]`、`[!TIP]`、`[!IMPORTANT]`、`[!WARNING]`、`[!CAUTION]` 时是提示块，后面可以跟标题。门户的正文打开了文档排版（`document`）：标题带锚点，代码块标出语言并[着色](../../../../web/packages/utils/src/safe-markdown-highlight.ts)。图片只允许 `https:` 和以单个 `/` 开头的站内路径，其余只显示替代文字。

门户组件和后台文档预览共用 [Markdown 转换器](../../../../web/packages/utils/src/safe-markdown.ts)。原始 HTML 全部转义。链接只允许 `http(s):`、`mailto:`、`#` 和以单个 `/` 开头的站内路径（`//host`、`/\host` 会被浏览器当成外站，按纯文本输出）。链接地址只允许一层成对括号。渲染在浏览器主线程同步执行，正文上限 20 万字符的任意输入都必须线性时间完成：拆行时 Unicode 行分隔符 U+2028 / U+2029 与换行同样处理。行内链接的标签不含 `[`、地址的两种分支首字符互斥。代码块对去掉行尾空白的行匹配。标题和列表用 `[\s\S]+$` 匹配到行尾，空白与正文两段重叠也不会因行尾失败而回溯。测试对每类块级前缀和行内语法都用 20 万字符的病态输入校验耗时。
