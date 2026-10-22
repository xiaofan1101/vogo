# 官网模板与官网设置 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 门户提供 `clean` / `gradient` / `midnight` 三套官网模板，平台与每个租户在后台“官网设置”中自选模板、品牌色并编辑首页板块，零内容时官网仍完整得体。

**Architecture:** 内容仍存于 `shared.cms_block`（`page_slug='home'`，固定 code，结构化字段放 `extra`）；模板与品牌色存为租户级运行配置。服务端负责结构校验与“板块是否显示”的唯一判定，`/cms/home` 只返回应显示的板块；门户按模板渲染，首屏与页脚在缺数据时用界面文案兜底。旧的通用“页面管理 / 页面区块”后台能力整体删除。

**Tech Stack:** GoFrame v2、PostgreSQL、Vue 3 + TypeScript、vue-router 5（门户）、Vben + Ant Design Vue（后台）、vitest + happy-dom。

**Spec:** `docs/superpowers/specs/2026-10-22-portal-site-templates-design.md`

## Global Constraints

- 模板标识：`clean`、`gradient`、`midnight`；缺省与非法值一律回退 `clean`。
- 模板默认品牌色：`clean` = `#1d4ed8`，`gradient` = `#6d28d9`，`midnight` = `#10b981`；`site.brandColor` 只接受空串或 `^#[0-9a-fA-F]{6}$`。
- 板块 code 及固定顺序：`announcement` → `hero` → `features` → `showcase` → `pricing` → `cases` → `cta` → `footer`（最新动态插在 `cases` 与 `cta` 之间）。
- 图标集合（16 个）：`layers`、`users`、`file-text`、`sliders`、`cpu`、`activity`、`shield`、`bell`、`git-branch`、`globe`、`database`、`lock`、`zap`、`cloud`、`bar-chart`、`message-square`。
- 链接只接受 `http://`、`https://` 或以单个 `/` 开头的站内路径；图片只接受 `https://` 或以单个 `/` 开头的站内路径；其余一律拒绝。
- 租户官网不得出现任何示例文字；兜底文案只来自门户 `copy.ts`，不入库。
- 官网设置只按 `cms:site:view` / `cms:site:edit` 与可信 `tenant_id` 控制，不走创建人数据范围。
- 不保留旧实现、兼容分支或孤儿代码；初始化 SQL 直接修改，禁止 `ON CONFLICT`、外键与破坏性语句；`dao/do/entity` 不手改。
- 门户继续手写 CSS，不引入 UI 组件库；租户内容一律按纯文本渲染，禁止 `v-html`（文档与通知的 Markdown 仍用现有 `renderSafeMarkdown`）。
- 会员第三方授权回跳路径固定为 `/auth/member/callback`（库表默认值），必须继续可用。
- 提交信息格式 `<type>(project): <中文描述>`，不加署名行。
- 视觉参照样稿（本地、已被 git 忽略）：`.superpowers/brainstorm/66141-1792631053/content/visual-style.html`（A/B/C 三版）与 `.superpowers/brainstorm/51178-1792673869/content/empty-state.html`（零内容与后台官网设置）。

## Review Focus

1. 数据范围受限的后台角色（如“仅本人”）打开官网设置：应看到并能编辑种子与他人创建的板块 → Task 4 `TestSiteSectionSaveIgnoresCreatorDataScope`。
2. 备份恢复或直接写库造成 `site.template` / `site.brandColor` 为非法值：公开配置应回退 `clean` / 空色，门户不报错 → Task 3 `TestPublicConfigNormalizesInvalidSiteValues`。
3. 板块 `extra` 里混入未知字段或超长列表（如 50 个功能项）：保存时被拒或裁剪为已知字段，绝不原样存入 → Task 2 `TestNormalizeSiteSectionDropsUnknownKeys` 与上限用例。
4. 访客访问 `/auth/member/callback?flow=..&ticket=..`：仍进入会员页完成登录，完成后地址变为 `/member` → Task 9 `routes member callback to member page`。
5. 租户站点名不是 Vogo、且没有任何板块：首页只出现租户名、欢迎语、注册/登录按钮与页脚，不出现“Vogo”字样或任何功能、价格文字 → Task 10–12 模板渲染测试 `renders only fallback hero and footer for an empty tenant`。

---

### Task 1: 运行配置校验与按键写入

**Files:**
- Create: `apps/server/internal/service/system/config/site_config.go`
- Modify: `apps/server/internal/service/system/config/config.go`（`systemRuntimeConfigKeys` 33-76；`Edit` 120-161）
- Modify: `apps/server/internal/service/system/recycle/deleted_data_business.go:133-139`
- Modify: `apps/server/manifest/sql/shared.sql`（`shared.sys_config` 种子 2249-2292）
- Test: `apps/server/internal/service/system/config/site_config_test.go`

**Interfaces:**
- Produces（包 `systemconfig`，路径 `vogo/internal/service/system/config`）：
  - `const SiteTemplateKey = "site.template"`、`const SiteBrandColorKey = "site.brandColor"`、`const DefaultSiteTemplate = "clean"`
  - `var SiteTemplates = []string{"clean", "gradient", "midnight"}`
  - `func ValidateRuntimeValue(key, value string) error` — 未登记校验的 key 返回 nil
  - `func NormalizeSiteTemplate(value string) string`、`func NormalizeSiteBrandColor(value string) string`
  - `type UpsertRuntimeValueInput struct { TenantId, Key, Value, Name, Group, Remark string; UserId int64 }`
  - `func (s *sConfig) UpsertForTenantTx(ctx context.Context, tx gdb.TX, in UpsertRuntimeValueInput) error`

- [ ] **Step 1: 写失败测试** `site_config_test.go`（纯函数）：
  - `TestValidateRuntimeValueSiteTemplate`：`clean`/`gradient`/`midnight` 通过；`""`、`Clean`、`dark` 返回错误。
  - `TestValidateRuntimeValueBrandColor`：`""`、`#1d4ed8`、`#ABCDEF` 通过；`1d4ed8`、`#fff`、`#1d4ed8;`、`red` 报错。
  - `TestValidateRuntimeValueTimezone`：`Asia/Shanghai` 通过，`Mars/Base` 报错；`upload.maxSizeMb` 任意值通过。
  - `TestNormalizeSiteValues`：`NormalizeSiteTemplate("x") == "clean"`、`NormalizeSiteTemplate(" gradient ") == "gradient"`、`NormalizeSiteBrandColor("red") == ""`、`NormalizeSiteBrandColor("#10B981") == "#10B981"`。
- [ ] **Step 2: 运行确认失败** `cd apps/server && go test ./internal/service/system/config -run 'Site|Timezone|Normalize' -count=1` → 编译失败（未定义）。
- [ ] **Step 3: 实现 `site_config.go`**：校验器用 `map[string]func(string) error`，错误用 `inputerror.Invalid`；时区校验用 `time.LoadLocation`。`UpsertForTenantTx` 先调 `ValidateRuntimeValue`，再用参数化 Raw SQL `INSERT ... ON CONFLICT (tenant_id, key) WHERE deleted_at IS NULL DO UPDATE SET value, updated_by, updated_at` 写入（参照 `commerce_payment_config.go:147-167`），新行 `id = utility.GenID()`、`type='string'`、`status=1`。
- [ ] **Step 4: 接入写入路径**：`Edit` 两个分支写库前调用 `ValidateRuntimeValue(req.Key, req.Value)`；回收站恢复 `case "sys_config"` 改为调用 `systemconfig.ValidateRuntimeValue(row["key"].String(), row["value"].String())`，删除原时区特判。`systemRuntimeConfigKeys` 增加 `"site.template": "官网模板"`、`"site.brandColor": "官网品牌色"`。
- [ ] **Step 5: 种子**：`shared.sys_config` 增加 `(120078, 'default', 'basic', '官网模板', 'site.template', 'clean', 'string', 1, 2, '官网使用的模板：clean / gradient / midnight', NULL, NULL, NULL, NOW(), NOW(), NULL)`。
- [ ] **Step 6: 运行通过** `go test ./internal/service/system/config ./internal/service/system/recycle ./internal/cmd -count=1` → PASS。
- [ ] **Step 7: 提交** `feat(project): 增加官网模板与品牌色运行配置校验`

### Task 2: 官网板块结构校验与显示判定

**Files:**
- Create: `apps/server/internal/model/content_site.go`
- Create: `apps/server/internal/service/content/site_sections.go`
- Test: `apps/server/internal/service/content/site_sections_test.go`

**Interfaces:**
- Produces（`model`）：`type CmsSiteSectionInput struct { Code, Title, Subtitle, Content, Image, LinkUrl string; Extra map[string]interface{}; Status int }`
- Produces（包 `content`）：
  - `var SiteSectionCodes = []string{"announcement", "hero", "features", "showcase", "pricing", "cases", "cta", "footer"}`
  - `var SiteIcons = []string{ /* Global Constraints 中 16 个 */ }`
  - `func NormalizeSiteSection(in *model.CmsSiteSectionInput) (*model.CmsSiteSectionInput, error)` — 返回新对象，不修改入参
  - `func SiteSectionVisible(code string, status int, title string, extra map[string]interface{}) bool`

`extra` 结构（JSON 键名固定，未知键丢弃）与上限（按 rune 计）：

| code | extra | 上限 |
| --- | --- | --- |
| announcement | 无（用 `title`、`linkUrl`） | title ≤ 80 |
| hero | `badge`、`primaryAction{text,url}`、`secondaryAction{text,url}`、`highlights[]string` | badge ≤ 30，highlights ≤ 3 条、每条 ≤ 60 |
| features | `items[]{icon,title,description,points[]string}` | items 1–12，description ≤ 120，points ≤ 6 条、每条 ≤ 60 |
| showcase | `items[]{kicker,title,description,image,points[]{title,text},link{text,url}}` | items 1–6，kicker ≤ 20，description ≤ 300，points ≤ 4 |
| pricing | `plans[]{name,note,highlighted bool}`、`rows[]{label,values[]string}` | plans 1–4，rows 1–20，`len(values)==len(plans)`，value ≤ 40（`yes`/`no` 表示支持/不支持） |
| cases | `items[]{name,logo,summary}` | items 1–12，summary ≤ 200 |
| cta | `primaryAction`、`secondaryAction` | — |
| footer | `columns[]{title,links[]{text,url}}`、`icp` | columns ≤ 4，links ≤ 8，icp ≤ 40 |

通用：`title` ≤ 80、`subtitle` ≤ 200、`content` ≤ 1000、各类 `text`（按钮/链接文字）≤ 20、URL ≤ 512；`status` 只能是 1 或 2；`code` 必须在 `SiteSectionCodes` 内；图标必须在 `SiteIcons` 内；所有字符串 `TrimSpace`。

显示判定（`status != 1` 一律 false）：announcement、cta 需 `title` 非空；features、showcase、cases 需至少 1 项；pricing 需至少 1 个方案和 1 行；hero、footer 只要启用即 true。

- [ ] **Step 1: 写失败测试** `site_sections_test.go`（表驱动）：
  - `TestNormalizeSiteSectionAcceptsEveryCode`：8 个 code 各一份最小合法输入通过。
  - `TestNormalizeSiteSectionRejectsUnsafeLinks`：`javascript:alert(1)`、`//evil.com`、`data:text/html,x`、`ftp://a` 作为 `linkUrl`/`primaryAction.url` 被拒；`/member`、`https://a.com` 通过；图片 `http://a.com/x.png` 被拒、`/site-assets/a.png` 通过。
  - `TestNormalizeSiteSectionDropsUnknownKeys`：hero extra 含 `"script":"x"` 时返回值不含该键，且入参 map 未被修改。
  - `TestNormalizeSiteSectionEnforcesLimits`：13 个 features 项、`len(values)!=len(plans)`、未知图标 `rocket`、未知 code `banner`、`status=3` 均报错。
  - `TestSiteSectionVisible`：停用→false；空 features→false；hero 启用无标题→true；cta 无标题→false。
- [ ] **Step 2: 运行确认失败** `go test ./internal/service/content -run 'SiteSection' -count=1` → 编译失败。
- [ ] **Step 3: 实现 `NormalizeSiteSection` 与 `SiteSectionVisible`**：每个 code 一个归一化函数，构造新的 `map[string]interface{}`；错误统一 `inputerror.Invalid("<字段>…")`，消息中文、不回显原值。
- [ ] **Step 4: 运行通过** 同 Step 2 → PASS。
- [ ] **Step 5: 提交** `feat(project): 增加官网板块结构校验与显示判定`

### Task 3: 公开站点配置与首页板块过滤

**Files:**
- Modify: `apps/server/internal/model/tenant.go:74-86`（`TenantPublicConfigOutput` 增加 `Template string`、`BrandColor string`）
- Modify: `apps/server/internal/service/tenant/runtime/tenant_runtime.go:271-283`
- Modify: `apps/server/api/api/content/v1/portal.go:11-23`（`PortalSiteConfigRes` 增加 `Template string json:"template"`、`BrandColor string json:"brandColor"`）
- Modify: `apps/server/internal/controller/api/content/v1/mapping.go:12-20`
- Modify: `apps/server/internal/service/content/cms.go:743-778`（`PortalHome`）
- Modify: `docs/public-portal-contracts.md`
- Test: `apps/server/internal/service/tenant/runtime/tenant_runtime_site_test.go`、`apps/server/internal/controller/api/content/v1/mapping_test.go`、`apps/server/internal/service/content/cms_test.go`

**Interfaces:**
- Consumes: Task 1 `NormalizeSiteTemplate`、`NormalizeSiteBrandColor`、key 常量；Task 2 `SiteSectionCodes`、`SiteSectionVisible`。
- Produces: `/api/v1/site/config` 与 `/api/v1/cms/home` 的 `site` 增加 `template`、`brandColor`；`/cms/home` 的 `blocks` 只含已知 code、按 `SiteSectionCodes` 顺序、且 `SiteSectionVisible` 为真。
- Produces: `func filterPortalSiteBlocks(items []model.CmsBlockItem) []model.CmsBlockItem`（`cms.go`）。

- [ ] **Step 1: 写失败测试**：
  - `TestPublicConfigNormalizesInvalidSiteValues`：抽出纯函数 `applySiteAppearance(result *model.TenantPublicConfigOutput, template, brandColor string)`，输入 `"dark"`、`"red"` 得到 `clean`、`""`；输入 `"midnight"`、`"#10b981"` 原样保留。
  - mapping 测试断言 `template`、`brandColor` 映射到 `PortalSiteConfigRes`。
  - `TestFilterPortalSiteBlocks`：输入顺序 `footer, hero, banner, features(空 items)`，输出为 `hero, footer`。
- [ ] **Step 2: 运行确认失败** `go test ./internal/service/tenant/runtime ./internal/controller/api/content/v1 ./internal/service/content -run 'Site|Portal' -count=1`。
- [ ] **Step 3: 实现**：`applyPublicSystemConfig` 读取 `site.template`（fallback `clean`）与 `site.brandColor`（fallback `""`）后调用 `applySiteAppearance`；`PortalHome` 在 `normalizeCmsBlockItems` 后调用 `filterPortalSiteBlocks`。更新 `cms_test.go:73-78` 的源码断言以覆盖过滤调用。
- [ ] **Step 4: 文档**：`docs/public-portal-contracts.md` 补充 `template`、`brandColor` 字段及首页板块过滤规则。
- [ ] **Step 5: 运行通过** 同 Step 2 → PASS。
- [ ] **Step 6: 提交** `feat(project): 公开站点配置返回官网模板并过滤首页板块`

### Task 4: 后台官网设置接口、权限与菜单

**Files:**
- Create: `apps/server/api/admin/content/site.go`
- Modify: `apps/server/internal/model/content_site.go`（追加输出/输入类型）
- Create: `apps/server/internal/service/content/site.go`
- Create: `apps/server/internal/controller/admin/content/site.go`（含映射函数）
- Modify: `apps/server/internal/cmd/cmd.go:506-532`（`/cms` 分组绑定 4 个方法）
- Modify: `apps/server/internal/middleware/permission.go`（`permissionRules`）
- Modify: `apps/server/internal/service/system/role_permissions.go`（`roleReadActions` 加 `"cms:site:view": true`）
- Modify: `apps/server/manifest/sql/shared.sql`（菜单、按钮、超管授权）
- Modify: `apps/web-antd-vogo/src/locales/langs/{zh-CN,en-US}/navigation.json`（`CmsSite`、`CmsSiteView`、`CmsSiteEdit`）
- Regenerate: `docs/generated/admin-openapi.json`、`apps/server/internal/cmd/admin-openapi.json`、`docs/generated/admin-api-contract.md`、`docs/generated/admin-permission-matrix.md`、`apps/server/internal/fieldpolicy/catalog.json`（新路由的权限码不在字段权限 TABLES 中，生成器会将其归入排除项，无需字段权限资源）
- Test: `apps/server/internal/service/content/site_pg_test.go`、`apps/server/internal/middleware/permission_test.go`、`apps/server/internal/service/tenant/backup/tenant_backup_test.go`

**Interfaces:**
- Consumes: Task 1 `UpsertForTenantTx`、`ValidateRuntimeValue`；Task 2 `NormalizeSiteSection`、`SiteSectionVisible`、`SiteSectionCodes`；现有 `lockCmsPageBySlugTx`（`cms.go:437`，保留 `cmsPageIdentity`）。
- Produces（HTTP，前缀 `/api/v1/admin/cms`）：
  - `GET /site` → `CmsSiteGetRes{Template, BrandColor string; Seo CmsSiteSeo; Sections []CmsSiteSection}`，`CmsSiteSeo{SeoTitle, SeoKeywords, SeoDescription}`，`CmsSiteSection{Code, Title, Subtitle, Content, Image, LinkUrl string; Extra map[string]interface{}; Status int; Configured, Visible bool}`；`Sections` 恒为 8 项、按 `SiteSectionCodes` 顺序，未配置项 `Configured=false`、`Status=1`。
  - `POST /site/appearance`（`CmsSiteAppearanceReq{Template, BrandColor}`）、`POST /site/seo`（`CmsSiteSeoReq{SeoTitle≤200, SeoKeywords≤255, SeoDescription≤500}`）、`POST /site/section`（`CmsSiteSectionReq` 同 `CmsSiteSectionInput` 字段）。
  - 权限：`"GET /admin/cms/site": {codes: []string{"cms:site:view"}}`，三个 POST 为 `{codes: []string{"cms:site:edit"}}`。
- Produces（service，`sCms` 方法）：`SiteGet(ctx) (*model.CmsSiteOutput, error)`、`SiteAppearanceSave(ctx, *model.CmsSiteAppearanceInput) error`、`SiteSeoSave(ctx, *model.CmsSiteSeoInput) error`、`SiteSectionSave(ctx, *model.CmsSiteSectionInput) error`；辅助 `ensureHomePageTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (cmsPageIdentity, error)`（不存在则插入 `title='首页', slug='home', status=1`）。
- Produces（菜单）：`(706, 'default', 700, 2, '0/700/', 'CmsSite', '官网设置', '/cms/site', '#/views/cms/site/index.vue', 'lucide:globe', 2, '', '', FALSE, FALSE, 1, 3, ...)`；按钮 `7060 CmsSiteView '查看官网设置' cms:site:view`、`7061 CmsSiteEdit '修改官网设置' cms:site:edit`（pid 706，tree_path `'0/700/706/'`，type 3）；在 `shared.sql:2860-2874` 的超管 `INSERT … SELECT` id 列表加入 `706, 7060, 7061`。

- [ ] **Step 1: 写失败测试**
  - `site_pg_test.go`（`pgtest.NewTenant(t)`）：
    - `TestSiteSectionSaveCreatesHomePagePostgres`：新租户保存 `features` 后存在 `slug='home'` 且启用的页面与该板块。
    - `TestSiteSectionSaveUpsertsByCodePostgres`：同一 code 保存两次只有一行，标题为第二次值。
    - `TestSiteIsolatedBetweenTenantsPostgres`：租户 A 保存的 hero 不出现在租户 B 的 `SiteGet` 中。
    - `TestSiteAppearanceRejectsInvalidTemplatePostgres`：`Template:"dark"` 返回错误且不写库；合法值后 `SiteGet().Template == "gradient"`。
    - `TestSiteGetListsAllSectionsInOrderPostgres`：新租户 8 项、全部 `Configured=false`、`Visible=false`。
  - 源码契约 `TestSiteSectionSaveIgnoresCreatorDataScope`：用 `sourcecheck.MethodBody` 断言 `SiteGet`、`SiteSectionSave`、`SiteSeoSave` 方法体不含 `DataScope`。
  - `permission_test.go`：4 条规则存在且码值如上；`cms:site:view` 在 `roleReadActions` 中。
  - `tenant_backup_test.go` 增加 `TestTenantBackupCoversSiteSettings`：用同文件 200-215 行现有用例所用的备份表清单，断言包含 `sys_config`、`cms_page`、`cms_block`。
- [ ] **Step 2: 运行确认失败** `go test ./internal/service/content ./internal/middleware -run 'Site|Permission' -count=1`（数据库用例按 `apps/server/AGENTS.md` 设置 `VOGO_RUN_DB_TESTS=1`、`VOGO_PG_INTEGRATION_DSN`、`VOGO_REDIS_INTEGRATION_ADDR` 运行；无环境时如实报告跳过）。
- [ ] **Step 3: 实现** API、model、service、controller、路由、权限规则、菜单 SQL、navigation 中英 key（`CmsSite`=“官网设置”/“Website”，`CmsSiteView`=“查看官网设置”/“View website settings”，`CmsSiteEdit`=“修改官网设置”/“Edit website settings”）。`SiteSectionSave`：`NormalizeSiteSection` → `WithTenantContext` → `ensureHomePageTx` → 按 `(tenant_id, 'home', code)` `LockUpdate` 查找，存在则更新、否则 `utility.GenID()` 插入；`SiteAppearanceSave` 调两次 `UpsertForTenantTx`。
- [ ] **Step 4: 重新生成** 依次运行 `cd apps/server && go run ./hack/gen_api_contract.go`、`go run hack/gen_permission_matrix.go`、`cd ../.. && pnpm exec oxfmt docs/generated/admin-permission-matrix.md`、`python3 apps/server/hack/field_catalog.py`，再 `python3 apps/server/hack/field_catalog.py --check` → 无输出、退出码 0。
- [ ] **Step 5: 运行通过** `cd apps/server && go test ./internal/service/content ./internal/middleware ./internal/cmd ./internal/fieldpolicy ./hack/... -count=1`；`pnpm exec vitest run --dom apps/web-antd-vogo/src/views/__tests__/navigation-locale.test.ts`（菜单总数断言 291 → 294）→ PASS。
- [ ] **Step 6: 提交** `feat(project): 增加后台官网设置接口与权限`

### Task 5: 删除通用“页面管理 / 页面区块”能力

**Files（删除）：**
- `apps/server/api/admin/content/cms.go:136-259`；`internal/controller/admin/content/cms.go:60-104`；`internal/controller/admin/content/mapping.go:61-117`
- `internal/service/content/cms.go`：`PageList`、`lockCmsPageTx`、`PageEdit`、`PageDelete`、`PageStatus`、`deleteCmsPageTx`、`BlockList`、`BlockEdit`、`BlockDelete`、`BlockStatus`、`softDelete` 的 `cms_block` 分支、`softDeleteCmsBlockTx`、死代码 `portalHostFromRequest`；随之未使用的 import
- `internal/model/content_member.go`：`CmsPageListInput/Output`、`CmsPageEditInput`、`CmsBlockListInput/Output`、`CmsBlockEditInput`（保留 `CmsPageItem`、`CmsBlockItem`）
- `apps/web-antd-vogo/src/views/cms/page/`、`src/views/cms/block/`
**Files（修改）：**
- `cmd.go` 绑定 8 行；`permission.go` 规则 8 条及 deleted-data 静态码 `cms:block:deleted:*`、`cms:page:deleted:*`；`role_permissions.go` 4 项；`recycle/catalog/deleted_data_catalog.go:118-123`；`field_permission_sources.go:73-76`；`hack/field_catalog.py`（TABLES、RESOURCE_LABELS、FILTER_OWNERS 去掉 page/block，并把 `'cms_page','cms_block'` 加入第 28 行 `INTERNAL`，满足第 70 行“每张表必须归类”的断言）；`listfilter/catalog.json`（`cmsPage`、`cmsBlock`）与 `listfilter/catalog.go:179-180`
- `shared.sql`：菜单 703、705 及按钮 7030-7033、7050-7053；超管授权 13008、13035-13038 与 `INSERT … SELECT` 列表中的 705、7050-7053；回收站 CTE 的 `cms:block`、`cms:page` 两行
- 前端：`router/routes/modules/cms.ts` 的 `CmsPage`、`CmsBlock`；`api/cms/cms.ts` 的 page/block 类型与 8 个函数；`components/deleted-data-resources.ts:16-17`；`views/system/role/field-resource-{groups,titles}.ts`；`locales/langs/{zh-CN,en-US}/{cms,navigation,deleted-data,listFilter}.json` 中仅被页面/区块使用的 key（`listFilter.fields.subtitle/image/linkUrl/extra`、`deletedData.fields.page_slug`）
- 手写文档：`docs/design/field-permissions/{inventory.md,inventory.json,permission-catalog.json}` 去掉 `cms:page`、`cms:block`
- 测试：后端 `permission_test.go:85-86,158-160`、`deleted_data_permission_test.go`、`cmd/init_sql_test.go:112,158`、`content/cms_test.go:50-79`（改为只断言门户首页读取）、`content/empty_records_pg_test.go:32-39`、`content/list_filter_catalog_pg_test.go:24`、`recycle/deleted_data_business_pg_test.go:217-257`、`api/admin/status_contract_test.go`、`api/admin/id_precision_test.go:68-69`；前端 `list-display-consistency`、`batch-operation-consistency`、`status-column-consistency`（92 行改为 `['category/status']`）、`field-resource-titles`、`field-resource-navigation`（`['cms', 4]`）、`navigation-locale`（294 → 284）
- Create: `apps/web-antd-vogo/src/views/__tests__/cms-page-block-removal.test.ts`

- [ ] **Step 1: 写失败测试** `cms-page-block-removal.test.ts`（参照 `application-management-removal.test.ts`）：断言两个视图目录不存在；`cms.ts` 路由、`api/cms/cms.ts`、`shared.sql`、`permission.go` 中不再出现 `cms:page:`、`cms:block:`、`/cms/page`、`/cms/block`、`CmsPage'`、`CmsBlock'`。
- [ ] **Step 2: 运行确认失败** `pnpm exec vitest run --dom apps/web-antd-vogo/src/views/__tests__/cms-page-block-removal.test.ts` → FAIL。
- [ ] **Step 3: 按上方清单删除与修改**，再执行 Task 4 Step 4 的四条生成命令。
- [ ] **Step 4: 全量检查** `rg -n "cms:page|cms:block|CmsPageList|CmsBlockList|cmsPage|cmsBlock|/cms/page|/cms/block" apps docs --glob '!docs/superpowers/**'` → 无结果；`cd apps/server && go build ./... && go vet ./internal/service/content/...`。
- [ ] **Step 5: 运行通过** `cd apps/server && VOGO_RUN_DB_TESTS=0 go test ./... -count=1`；`pnpm -F @vben/web-antd-vogo run typecheck`；`pnpm exec vitest run --dom apps/web-antd-vogo/src/views/__tests__` → PASS。
- [ ] **Step 6: 提交** `refactor(project): 删除通用页面管理与页面区块能力`

### Task 6: 平台官网种子内容

**Files:**
- Modify: `apps/server/manifest/sql/shared.sql:2889-2898`（`cms_block`、`cms_page` 种子）
- Test: `apps/server/internal/service/content/site_seed_pg_test.go`、`apps/server/internal/cmd/init_sql_test.go`

**Interfaces:**
- Consumes: Task 2 `NormalizeSiteSection`、`SiteSectionVisible`。
- Produces: 平台租户 `default` 的 `home` 板块 `hero`、`features`、`showcase`、`cta`、`footer`（id 720001-720005，`created_by` 为 NULL），不含 `pricing`、`cases`、`announcement`；`cms_page` 710001 的 `seo_title='Vogo SaaS 平台'`、`seo_description` 改为介绍多租户官网与运营底座的一句话。

内容要求（文案以样稿 A 为准，只写仓库中真实存在的能力）：
- hero：标题“一套系统，交付每一个租户”，副标题“租户隔离、会员、内容、配置与运维一体化的 SaaS 底座。开箱即用，按套餐授权给每个租户。”，`badge` 为空，`primaryAction{免费试用,/member}`、`secondaryAction{查看文档,/docs}`，`highlights` 三条：“数据库行级隔离”“LDAP / SAML 企业登录”“支持私有化部署”，`image` 暂为空（Task 13 补）。
- features：6 项（多租户与套餐 `layers`、统一会员体系 `users`、官网与内容 `file-text`、配置中心 `sliders`、任务与 Agent `cpu`、监控与告警 `activity`），每项 3 条要点，取自样稿 A。
- showcase：2 项（配置中心、任务中心），文案取自样稿 B，`image` 暂为空。
- cta：“准备好交付你的第一个租户了吗？”，按钮“开始使用 /member”“阅读文档 /docs”。
- footer：简介“面向多租户业务的 SaaS 运营底座。”，栏目“产品 / 资源”各 3 个站内链接。

- [ ] **Step 1: 写失败测试** `TestPlatformSiteSeedIsValidPostgres`：读取 `default` 租户 `home` 板块，逐个经 `NormalizeSiteSection` 无错误、`SiteSectionVisible` 为真，code 集合恰为 `hero, features, showcase, cta, footer`；`init_sql_test.go` 增加断言种子中不含 `'pricing'`、`'cases'` 板块。
- [ ] **Step 2: 运行确认失败**（数据库测试需按 Task 4 Step 2 的环境变量运行，测试库需用新 SQL 重新初始化）。
- [ ] **Step 3: 编写种子 SQL**（`extra` 为 JSON 字面量，`::jsonb`）。
- [ ] **Step 4: 运行通过** `go test ./internal/cmd ./internal/service/content -run 'Seed|InitSQL' -count=1` → PASS。
- [ ] **Step 5: 提交** `feat(project): 预置平台官网首页内容`

### Task 7: 后台“官网设置”页面

**Files:**
- Create: `apps/web-antd-vogo/src/api/cms/site.ts`
- Create: `apps/web-antd-vogo/src/views/cms/site/index.vue`、`section-editor.vue`、`section-schema.ts`
- Modify: `apps/web-antd-vogo/src/router/routes/modules/cms.ts`（`CmsSite` 路由，`meta.icon='lucide:globe'`，`title='navigation.CmsSite'`）
- Modify: `apps/web-antd-vogo/src/locales/langs/{zh-CN,en-US}/cms.json`（新增 `site` 子树）
- Test: `apps/web-antd-vogo/src/views/__tests__/cms-site-settings.test.ts`、`cms-site-section-schema.test.ts`

**Interfaces:**
- Consumes: Task 4 HTTP 接口。
- Produces（`#/api/cms/site`）：`namespace CmsSiteApi { SiteTemplate; Section; SiteSettings; AppearanceParams; SeoParams; SectionParams }`；`getCmsSiteApi()`、`saveCmsSiteAppearanceApi(data)`、`saveCmsSiteSeoApi(data)`、`saveCmsSiteSectionApi(data)`，路径 `/admin/cms/site`、`/admin/cms/site/appearance`、`/admin/cms/site/seo`、`/admin/cms/site/section`。
- Produces（`section-schema.ts`）：`SITE_TEMPLATES`、`SITE_ICONS`、`SITE_SECTION_CODES`（与 Global Constraints 相同）、`type SectionState = 'visible' | 'fallback' | 'disabled' | 'empty'`、`sectionState(section: CmsSiteApi.Section): SectionState`、`emptyExtra(code: string): Record<string, unknown>`。

页面结构（单页设置表单，参照 `views/tenant/payment-config/index.vue` 与 `views/member/auth/index.vue` 的 view/edit 双权限写法）：
1. 外观卡片：三张模板缩略卡（CSS 绘制，不用图片）+“预览”按钮（`window.open('/?template=<id>', '_blank')`）；品牌色输入（`a-input` + 色块预览，可清空）；保存按钮 `v-access:code="'cms:site:edit'"`。
2. 首页 SEO 卡片：三个字段 + 保存。
3. 板块列表：8 行，显示名称、状态标签（visible=显示中、fallback=使用兜底、disabled=已停用、empty=未填写·已隐藏）、启用开关、编辑按钮；“预览官网”按钮打开 `/`。
4. `section-editor.vue`：`a-modal` 内按 code 渲染表单，列表项支持新增、删除、上下移动；图标用 `a-select`（选项来自 `SITE_ICONS`）；图片字段为文本框加缩略图；保存调用 `saveCmsSiteSectionApi` 后 emit `saved`。
无 `cms:site:edit` 时整页 `a-form :disabled`。所有文案走 i18n，views 中不得出现中文字面量。

- [ ] **Step 1: 写失败测试**
  - `cms-site-section-schema.test.ts`：`sectionState` 四种结果（hero 未配置→`fallback`，features 未配置→`empty`，`status=2`→`disabled`，`visible=true`→`visible`）；`emptyExtra('pricing')` 为 `{plans: [], rows: []}`。
  - `cms-site-settings.test.ts`（参照 `member-sms-config.test.ts` 的挂载与 mock 方式）：渲染三张模板卡与 8 行板块；无 `cms:site:edit` 时保存按钮不存在、表单禁用；选择 `midnight` 并保存时 `saveCmsSiteAppearanceApi` 收到 `{template:'midnight', brandColor:''}`。
- [ ] **Step 2: 运行确认失败** `pnpm exec vitest run --dom apps/web-antd-vogo/src/views/__tests__/cms-site-*.test.ts` → FAIL。
- [ ] **Step 3: 实现** API、schema、页面、编辑弹窗、路由、i18n。
- [ ] **Step 4: 运行通过** 同 Step 2；`pnpm -F @vben/web-antd-vogo run typecheck`；`pnpm exec vitest run --dom apps/web-antd-vogo/src/views/__tests__/locale-completeness.test.ts apps/web-antd-vogo/src/views/__tests__/navigation-locale.test.ts` → PASS。
- [ ] **Step 5: 浏览器验证** `pnpm dev:antd-vogo` 打开 `/admin/cms/site`，确认三张卡、8 行状态与编辑弹窗可用（截图留存）。
- [ ] **Step 6: 提交** `feat(project): 增加后台官网设置页面`

### Task 8: 门户路由与站点数据层

**Files:**
- Modify: `apps/portal/package.json`（`"vue-router": "catalog:"`）、`apps/portal/src/main.ts`、`apps/portal/src/api.ts`、`apps/portal/src/copy.ts`
- Create: `apps/portal/src/router.ts`、`src/site/types.ts`、`src/site/templates.ts`、`src/site/content.ts`、`src/site/use-site.ts`、`src/member/use-member.ts`、`src/site/__fixtures__/home.ts`
- Replace: `apps/portal/src/App.vue`（改为外壳：按模板选择 Layout，内含 `<RouterView />`）
- Test: `apps/portal/src/site/templates.test.ts`、`src/site/content.test.ts`

**Interfaces:**
- Produces（`src/site/templates.ts`）：`type SiteTemplate = 'clean' | 'gradient' | 'midnight'`；`SITE_TEMPLATES`；`TEMPLATE_BRAND_COLORS`；`resolveTemplate(config: string | undefined, preview: string | null): SiteTemplate`（预览参数合法优先，其次配置，否则 `clean`）；`resolveBrandColor(color: string | undefined, template: SiteTemplate): string`。
- Produces（`src/site/types.ts`）：`HeroExtra`、`FeatureItem`、`ShowcaseItem`、`PricingExtra`、`CaseItem`、`FooterExtra`、`SiteAction{text,url}`，字段与 Task 2 表一致。
- Produces（`src/site/content.ts`）：`heroView(block: BlockItem | undefined, siteName: string): HeroView`（缺标题→站点名；缺副标题→`interpolate(copy.heroWelcome,{name})`；缺按钮→`{text: copy.registerMember, url: '/member'}` 与 `{text: copy.memberLogin, url: '/member'}`）；`footerView(block, siteName, year): FooterView`；`navItems(input: {sections: SectionMap; hasArticles: boolean; hasDocs: boolean; memberMenus: MemberMenuItem[]; adminEntry: boolean}): NavItem[]`；`type SectionMap = Partial<Record<string, BlockItem>>`、`toSectionMap(blocks: BlockItem[]): SectionMap`。
- Produces（`src/site/use-site.ts`）：`useSite()` → `{ state: Readonly<{ site?: SiteConfig; page?: PageItem; sections: SectionMap; articles: ArticleItem[]; hasDocs: boolean; loading: boolean; template: SiteTemplate; brandColor: string }>, load(): Promise<void> }`（模块级单例，`template` 读取 `location.search` 的 `template` 参数）；加载后设置 `document.title`。
- Produces（`src/member/use-member.ts`）：从旧 `App.vue` 迁出会员状态：`useMember()` → `{ state, load(), logout(), clear() }`，含 profile、checkin、points、balance、notices、menus。
- Produces（`api.ts`）：`SiteConfig` 增加 `template: string; brandColor: string`；`BlockItem` 增加 `extra: Record<string, unknown>`；`getArticleListApi(page = 1, pageSize = 8)`；新增 `getArticleDetailApi(slug: string)` → `/cms/article/detail?slug=`。
- `copy.ts`：新增 `navHome`、`navNews`、`navDocs`、`navMember`、`heroWelcome`（“欢迎来到 {name}” / “Welcome to {name}”）、`registerMember`、`memberLogin`、`latestNews`、`viewAll`、`readMore`、`backToList`、`supported`、`unsupported`；删除只被旧首页使用的 key（删除前用 `rg` 确认无其他引用，例如 `features*`、`featureCms*`、`featureMember*`、`featureOps*`、`solutions*`、`pricingName`、`pricingValue`、`pricingHint`、`startNow`、`viewContent`、`homeSubtitle`、`product`）。

- [ ] **Step 1: 写失败测试**
  - `templates.test.ts`：`resolveTemplate('gradient', null) === 'gradient'`；`resolveTemplate('gradient', 'midnight') === 'midnight'`；`resolveTemplate('x', 'y') === 'clean'`；`resolveBrandColor('', 'midnight') === '#10b981'`；`resolveBrandColor('#ABCDEF', 'clean') === '#ABCDEF'`；`resolveBrandColor('red', 'gradient') === '#6d28d9'`。
  - `content.test.ts`：`heroView(undefined, 'Nova 教育')` 标题为 `Nova 教育`、副标题含 `Nova 教育`、两个按钮都指向 `/member`；`footerView(undefined, 'Nova 教育', 2026).copyright === '© 2026 Nova 教育'`；`navItems` 无文章无文档时只有首页与会员，`adminEntry=true` 时末尾为 `/admin/`。
- [ ] **Step 2: 运行确认失败** `pnpm exec vitest run apps/portal/src/site` → FAIL。
- [ ] **Step 3: 实现** 上述模块；`router.ts` 暂时只注册 `/` 指向一个渲染 `useSite` 数据的占位 `HomePage`（Task 10 替换为模板首页），其余路由在 Task 9 加入。
- [ ] **Step 4: 运行通过** 同 Step 2；`pnpm -F @vben/portal run typecheck` → PASS。
- [ ] **Step 5: 提交** `refactor(project): 门户引入路由与站点数据层`

### Task 9: 门户动态、文档与会员页面

**Files:**
- Create: `apps/portal/src/pages/NewsListPage.vue`、`NewsDetailPage.vue`、`DocsPage.vue`、`MemberPage.vue`
- Modify: `apps/portal/src/router.ts`、`apps/portal/src/MemberAuthPanel.vue:134,345`（`replaceState` 目标改为 `/member`）、`apps/portal/src/styles.css`（只保留基础重置与页面共用样式，颜色全部改用 CSS 变量 `--brand`、`--surface`、`--surface-muted`、`--text`、`--text-muted`、`--border`）
- Test: `apps/portal/src/router.test.ts`

**Interfaces:**
- Consumes: Task 8 `useSite`、`useMember`、`api.ts`。
- Produces（路由名）：`home`（`/`）、`news`（`/news`）、`news-detail`（`/news/:slug`）、`docs`（`/docs`）、`docs-detail`（`/docs/:slug`）、`member`（`/member`）、`member-callback`（`/auth/member/callback`，组件同 `MemberPage`）；`export function createPortalRouter(history?: RouterHistory): Router`。
- 页面行为：`NewsListPage` 分页（每页 12，上一页/下一页）；`DocsPage` 保留目录、搜索与 Markdown 详情（`renderSafeMarkdown`）；`MemberPage` 迁入旧 App 的登录/注册表单、会员中心六个标签与 `MemberAuthPanel`，功能不变。

- [ ] **Step 1: 写失败测试** `router.test.ts`：用 `createMemoryHistory()` 创建路由；`/auth/member/callback?flow=1&ticket=t` 解析到 `member-callback` 且组件与 `member` 相同；`/news/abc` 的 `params.slug === 'abc'`；源码断言 `MemberAuthPanel.vue` 不再包含 `#member`。
- [ ] **Step 2: 运行确认失败** `pnpm exec vitest run apps/portal/src/router.test.ts` → FAIL。
- [ ] **Step 3: 实现** 四个页面与路由。
- [ ] **Step 4: 运行通过** 同 Step 2；`pnpm exec vitest run apps/portal`（含 `member-auth.test.ts`）；`pnpm -F @vben/portal run typecheck` → PASS。
- [ ] **Step 5: 提交** `refactor(project): 门户拆分动态、文档与会员页面`

### Task 10: 模板 clean（A 清爽企业风）

**Files:**
- Create: `apps/portal/src/components/SiteIcon.vue`（16 个图标的线性 SVG，`name` 不在集合内时不渲染）、`apps/portal/src/components/BrandArt.vue`（无首屏图时的品牌色抽象图形）
- Create: `apps/portal/src/templates/registry.ts`
- Create: `apps/portal/src/templates/clean/Layout.vue`、`Home.vue`、`theme.css`（板块组件可在同目录拆分）
- Create: `apps/portal/src/pages/HomePage.vue`（按 `useSite().state.template` 从 registry 取 `Home`）
- Test: `apps/portal/src/templates/templates.test.ts`

**Interfaces:**
- Consumes: Task 8 `useSite`、`heroView`、`footerView`、`navItems`、types。
- Produces（`registry.ts`）：`export const templateRegistry: Record<SiteTemplate, { Layout: Component; Home: Component }>`；Layout 根元素带 `class="tpl-<id>"` 与 `style="--brand: <resolvedBrandColor>"`，提供 `<slot />` 包裹页面；页头 Logo 在 `site.logo` 非空时显示图片，否则显示站点名首字；导航来自 `navItems`。
- 每个模板的 `Home` 必须呈现：公告条、首屏、核心能力、产品亮点、版本对比（`yes`/`no` 显示为 `copy.supported`/`copy.unsupported` 图标）、客户案例、最新动态（最多 6 篇，链接 `/news/:slug`）、行动号召；页脚由 Layout 渲染。缺失的板块不渲染任何 DOM。

clean 的呈现以样稿 A 为准：白底；首屏左文右图（有 `hero.image` 时为浏览器框截图，否则 `BrandArt`）；功能为三列卡片（图标方块 + 标题 + 要点清单）；产品亮点为左右交替图文；版本对比为表格，`highlighted` 列浅品牌色底；案例为卡片网格；行动号召为浅品牌色横幅；深色多列页脚。375px 下全部单列，导航收为菜单按钮。

- [ ] **Step 1: 写失败测试** `templates.test.ts`（对 `SITE_TEMPLATES` 参数化，本任务先只启用 `clean`，Task 11、12 各加入自己的 id）：用 `createApp` + `h` 挂载 `Layout` 包裹 `Home`，数据来自 `__fixtures__/home.ts`：
  - `renders every section for a full fixture`：存在 `[data-section="announcement|hero|features|showcase|pricing|cases|news|cta"]` 与 `[data-section="footer"]`。
  - `renders only fallback hero and footer for an empty tenant`：站点名 `Nova 教育`、无板块无文章时，只有 hero 与 footer 两个 `data-section`；全文不含 `Vogo`；hero 中两个按钮 `href="/member"`。
  - `applies brand color variable`：根节点 style 含 `--brand: #10b981`（fixture 品牌色）。
  - `ignores unknown icon names`：图标 `rocket` 不渲染 svg 且不报错。
- [ ] **Step 2: 运行确认失败** `pnpm exec vitest run apps/portal/src/templates` → FAIL。
- [ ] **Step 3: 实现** 组件、clean 模板、`HomePage`，并在 `router.ts` 中用 `HomePage` 替换占位页。
- [ ] **Step 4: 运行通过** 同 Step 2；`pnpm -F @vben/portal run typecheck`。
- [ ] **Step 5: 浏览器验证** `pnpm dev:portal`，在桌面宽度与 375px 下检查满内容与 `?template=clean` 预览（截图留存）。
- [ ] **Step 6: 提交** `feat(project): 门户新增清爽企业风官网模板`

### Task 11: 模板 gradient（B 渐变科技风）

**Files:**
- Create: `apps/portal/src/templates/gradient/Layout.vue`、`Home.vue`、`theme.css`
- Modify: `apps/portal/src/templates/registry.ts`、`apps/portal/src/templates/templates.test.ts`（参数化列表加入 `gradient`）

**Interfaces:**
- Consumes: Task 10 的 registry 契约、`SiteIcon`、`BrandArt`；Task 8 数据层。

呈现以样稿 B 为准：公告条为深色顶栏；首屏居中，由品牌色衍生的柔和渐变背景与光斑，标题后半段为渐变文字（以 `hero.title` 中第一个逗号或顿号分隔前后两段，无分隔符时整体渐变）；首屏图下方居中大图，`highlights` 前两条渲染为左右悬浮卡片；产品亮点左右交替、配图置于浅渐变面板；核心能力渲染为深色“为什么选择”板块（四列）；版本对比与案例沿用卡片化表格与网格；375px 下悬浮卡片隐藏。

- [ ] **Step 1: 在 `templates.test.ts` 的参数化列表加入 `gradient`**，并新增 `gradient splits hero title for gradient emphasis`：标题 `让每一个租户的业务，上线更快` 渲染出两个文本节点，第二段带 `data-emphasis`。
- [ ] **Step 2: 运行确认失败** `pnpm exec vitest run apps/portal/src/templates` → FAIL（gradient 未注册）。
- [ ] **Step 3: 实现** gradient 模板并注册。
- [ ] **Step 4: 运行通过** 同 Step 2；`pnpm -F @vben/portal run typecheck`。
- [ ] **Step 5: 浏览器验证** `?template=gradient`，桌面与 375px（截图留存）。
- [ ] **Step 6: 提交** `feat(project): 门户新增渐变科技风官网模板`

### Task 12: 模板 midnight（C 深色极简风）

**Files:**
- Create: `apps/portal/src/templates/midnight/Layout.vue`、`Home.vue`、`theme.css`
- Modify: `apps/portal/src/templates/registry.ts`、`apps/portal/src/templates/templates.test.ts`

**Interfaces:**
- Consumes: 同 Task 11。

呈现以样稿 C 为准：全站深色（`theme.css` 将 `--surface`、`--text` 等变量设为深色，使动态、文档、会员页同样为深色）；首屏居中，网格背景加品牌色光晕，主按钮白底；首屏图置于发光描边框内；核心能力为 bento 网格（第 1、4 项跨两列，其余单列）；产品亮点为深色卡片；版本对比为深色表格；行动号召为底部品牌色光晕横幅。

- [ ] **Step 1: 参数化列表加入 `midnight`**，并新增 `midnight uses bento spans for the first and fourth feature`：第 1、4 个功能卡带 `data-span="2"`。
- [ ] **Step 2: 运行确认失败** 同 Task 11 Step 2。
- [ ] **Step 3: 实现** midnight 模板并注册。
- [ ] **Step 4: 运行通过** 同 Task 11 Step 4。
- [ ] **Step 5: 浏览器验证** `?template=midnight` 下首页、`/news`、`/docs`、`/member` 均为深色，桌面与 375px（截图留存）。
- [ ] **Step 6: 提交** `feat(project): 门户新增深色极简风官网模板`

### Task 13: 平台截图、整站验证与收尾

**Files:**
- Create: `apps/portal/public/site-assets/vogo/dashboard.png`、`config-center.png`、`task-center.png`
- Modify: `apps/server/manifest/sql/shared.sql`（hero 与 showcase 的 `image` 改为 `/site-assets/vogo/dashboard.png`、`/site-assets/vogo/config-center.png`、`/site-assets/vogo/task-center.png`）
- Modify: `docs/superpowers/specs/2026-10-22-portal-site-templates-design.md`（状态改为“已实现”）

- [ ] **Step 1: 截图**：本地启动 Server 与后台（`pnpm run:vogo` 或分别启动），以平台超管登录，在工作台、配置中心、任务中心执行记录页各截取 1440×900 截图，裁去浏览器边框，压缩到单张 ≤ 400KB 后放入上述路径。无法得到可用截图时跳过本步与 Step 2，并在交付说明中写明。
- [ ] **Step 2: 更新种子图片路径**，运行 `go test ./internal/cmd -run InitSQL -count=1` 与 `TestPlatformSiteSeedIsValidPostgres`（需数据库）。
- [ ] **Step 3: 视觉验收矩阵**：三套模板 ×（平台满内容 / 新租户零内容）× 桌面 1440 / 手机 375，共 12 组截图；逐一核对零内容组不出现 Vogo 文案与示例价格，满内容组八类板块均正确呈现。
- [ ] **Step 4: 全量回归**：
  - `cd apps/server && VOGO_RUN_DB_TESTS=0 VOGO_PG_INTEGRATION_DSN= VOGO_PG_INTEGRATION_RESET=0 VOGO_PG_SECURITY_ASSERT_INITIALIZED=0 go test ./...`
  - 有测试库时运行 `scripts/ci/test-postgres.sh`
  - `pnpm --filter @vben/web-antd-vogo --filter @vben/portal run typecheck`
  - `pnpm test:unit`
  - `pnpm build:antd-vogo && pnpm build:portal`
  - `python3 apps/server/hack/field_catalog.py --check`；`cd apps/server && go run ./hack/gen_api_contract.go && go run hack/gen_permission_matrix.go && cd ../.. && pnpm exec oxfmt docs/generated/admin-permission-matrix.md && git diff --exit-code docs/generated apps/server/internal/cmd/admin-openapi.json`
  - `git diff --check`
- [ ] **Step 5: 提交** `feat(project): 平台官网配图与模板验收`
