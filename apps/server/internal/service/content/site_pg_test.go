package content

import (
	"context"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func newSiteTestTenant(t *testing.T) (string, context.Context) {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, table := range []string{"shared.sys_config"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", tenantID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	return tenantID, bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
}

func siteSection(t *testing.T, output *model.CmsSiteOutput, code string) model.CmsSiteSectionItem {
	t.Helper()
	for _, section := range output.Sections {
		if section.Code == code {
			return section
		}
	}
	t.Fatalf("section %s missing", code)
	return model.CmsSiteSectionItem{}
}

// 首页板块存在本租户的系统配置里，每个板块一个键。
func TestSiteSectionSaveStoresTheSectionInSystemConfigPostgres(t *testing.T) {
	tenantID, ctx := newSiteTestTenant(t)
	if err := Cms().SiteSectionSave(ctx, validSiteSection("features")); err != nil {
		t.Fatal(err)
	}
	count, err := g.DB().GetCount(ctx, "SELECT 1 FROM shared.sys_config WHERE tenant_id=$1 AND key='site.section.features' AND deleted_at IS NULL", tenantID)
	if err != nil || count != 1 {
		t.Fatalf("features config rows = %d, err = %v", count, err)
	}
	output, err := Cms().SiteGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if section := siteSection(t, output, "features"); !section.Configured || !section.Visible {
		t.Fatalf("features section = %+v", section)
	}
}

func TestSiteSectionSaveUpsertsByCodePostgres(t *testing.T) {
	tenantID, ctx := newSiteTestTenant(t)
	first := validSiteSection("hero")
	first.Title = "第一次"
	second := validSiteSection("hero")
	second.Title = "第二次"
	for _, in := range []*model.CmsSiteSectionInput{first, second} {
		if err := Cms().SiteSectionSave(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	count, err := g.DB().GetCount(ctx, "SELECT 1 FROM shared.sys_config WHERE tenant_id=$1 AND key='site.section.hero' AND deleted_at IS NULL", tenantID)
	if err != nil || count != 1 {
		t.Fatalf("hero rows = %d, err = %v", count, err)
	}
	output, err := Cms().SiteGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if section := siteSection(t, output, "hero"); section.Title != "第二次" {
		t.Fatalf("hero title = %q", section.Title)
	}
}

func TestSiteIsolatedBetweenTenantsPostgres(t *testing.T) {
	_, ctxA := newSiteTestTenant(t)
	_, ctxB := newSiteTestTenant(t)
	if err := Cms().SiteSectionSave(ctxA, validSiteSection("hero")); err != nil {
		t.Fatal(err)
	}
	if err := Cms().SiteAppearanceSave(ctxA, &model.CmsSiteAppearanceInput{Template: "midnight"}); err != nil {
		t.Fatal(err)
	}
	output, err := Cms().SiteGet(ctxB)
	if err != nil {
		t.Fatal(err)
	}
	if siteSection(t, output, "hero").Configured || output.Template != "clean" {
		t.Fatalf("tenant B sees tenant A site: %+v", output)
	}
}

func TestSiteAppearanceRejectsInvalidTemplatePostgres(t *testing.T) {
	tenantID, ctx := newSiteTestTenant(t)
	if err := Cms().SiteAppearanceSave(ctx, &model.CmsSiteAppearanceInput{Template: "dark"}); err == nil {
		t.Fatal("invalid template accepted")
	}
	count, err := g.DB().GetCount(ctx, "SELECT 1 FROM shared.sys_config WHERE tenant_id=$1 AND key='site.template'", tenantID)
	if err != nil || count != 0 {
		t.Fatalf("invalid template stored: count=%d err=%v", count, err)
	}
	if err := Cms().SiteAppearanceSave(ctx, &model.CmsSiteAppearanceInput{Template: "gradient"}); err != nil {
		t.Fatal(err)
	}
	output, err := Cms().SiteGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if output.Template != "gradient" {
		t.Fatalf("appearance template = %q", output.Template)
	}
}

func TestSiteGetListsAllSectionsInOrderPostgres(t *testing.T) {
	_, ctx := newSiteTestTenant(t)
	output, err := Cms().SiteGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Sections) != len(SiteSectionCodes) {
		t.Fatalf("sections = %d", len(output.Sections))
	}
	for i, section := range output.Sections {
		if section.Code != SiteSectionCodes[i] || section.Configured || section.Visible || section.Status != 1 {
			t.Fatalf("section %d = %+v", i, section)
		}
	}
}

func TestSiteSeoSaveUpdatesHomePagePostgres(t *testing.T) {
	_, ctx := newSiteTestTenant(t)
	if err := Cms().SiteSeoSave(ctx, &model.CmsSiteSeoInput{SeoTitle: "Nova 教育", SeoDescription: "官网"}); err != nil {
		t.Fatal(err)
	}
	output, err := Cms().SiteGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if output.Seo.SeoTitle != "Nova 教育" || output.Seo.SeoDescription != "官网" {
		t.Fatalf("seo = %+v", output.Seo)
	}
}

// 文章和文档同表：官网文章列表、首页文章和文章详情只读文章，文档由文档中心接口单独提供。
func TestPortalArticlesExcludeDocumentsPostgres(t *testing.T) {
	tenantID, ctx := newSiteTestTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.cms_article WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup cms_article: %v", err)
		}
	})
	for _, item := range []struct{ slug, kind string }{{"news", "article"}, {"guide", "doc"}} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.cms_article (id, tenant_id, title, slug, type, status, published_at)
			VALUES ($1, $2, $3, $3, $4, 1, NOW())`, snowflake.GenID(), tenantID, item.slug, item.kind); err != nil {
			t.Fatal(err)
		}
	}
	list, err := Cms().PortalArticleList(ctx, &model.CmsPortalArticleListInput{TenantId: tenantID, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Slug != "news" {
		t.Fatalf("public articles = %+v", list.Items)
	}
	home, err := Cms().PortalHome(ctx, &model.CmsPortalHomeInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if len(home.Articles) != 1 || home.Articles[0].Slug != "news" {
		t.Fatalf("portal home articles = %+v, want the article without the document", home.Articles)
	}
	if _, err := Cms().PortalArticleDetail(ctx, &model.CmsPortalArticleDetailInput{TenantId: tenantID, Slug: "guide"}); err == nil {
		t.Fatal("document must not be readable through the article detail API")
	}
}

// 官网列表页和首页只显示摘要：公开列表和首页不查询、不返回正文（正文最多 20 万字符，逐篇带回会让匿名请求放大成几十 MB），
// 只有文章详情返回正文。
func TestPortalArticleListsOmitContentPostgres(t *testing.T) {
	tenantID, ctx := newSiteTestTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.cms_article WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup cms_article: %v", err)
		}
	})
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.cms_article (id, tenant_id, title, slug, summary, content, type, status, published_at)
		VALUES ($1, $2, 'news', 'news', '摘要', '正文', 'article', 1, NOW())`, snowflake.GenID(), tenantID); err != nil {
		t.Fatal(err)
	}
	list, err := Cms().PortalArticleList(ctx, &model.CmsPortalArticleListInput{TenantId: tenantID, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	home, err := Cms().PortalHome(ctx, &model.CmsPortalHomeInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	for name, items := range map[string][]model.CmsArticleItem{"list": list.Items, "home": home.Articles} {
		if len(items) != 1 || items[0].Summary != "摘要" || items[0].Content != "" {
			t.Fatalf("public %s articles = %+v, want the summary without content", name, items)
		}
	}
	detail, err := Cms().PortalArticleDetail(ctx, &model.CmsPortalArticleDetailInput{TenantId: tenantID, Slug: "news"})
	if err != nil || detail.Content != "正文" {
		t.Fatalf("article detail = %+v, err = %v, want the content", detail, err)
	}
}

// 官网设置保存模板只改模板值：这条配置的分组、名称和顺序与初始化 SQL 中的种子行一致，保存前后不变。
func TestSiteAppearanceSaveKeepsTheTemplateConfigMetadataPostgres(t *testing.T) {
	tenantID, ctx := newSiteTestTenant(t)
	for _, template := range []string{"gradient", "midnight"} {
		if err := Cms().SiteAppearanceSave(ctx, &model.CmsSiteAppearanceInput{Template: template}); err != nil {
			t.Fatal(err)
		}
	}
	seed, err := g.DB().GetOne(ctx, "SELECT group_name,name,sort FROM shared.sys_config WHERE tenant_id='default' AND key='site.template' AND deleted_at IS NULL")
	if err != nil || seed.IsEmpty() {
		t.Fatalf("seed site.template row missing: %v", err)
	}
	saved, err := g.DB().GetOne(ctx, "SELECT group_name,name,sort,value FROM shared.sys_config WHERE tenant_id=$1 AND key='site.template' AND deleted_at IS NULL", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if saved["value"].String() != "midnight" || saved["group_name"].String() != seed["group_name"].String() ||
		saved["name"].String() != seed["name"].String() || saved["sort"].Int() != seed["sort"].Int() {
		t.Fatalf("saved template config = %v, seed = %v", saved.Map(), seed.Map())
	}
}

func blockCodes(blocks []model.CmsBlockItem) []string {
	codes := make([]string, 0, len(blocks))
	for _, block := range blocks {
		codes = append(codes, block.Code)
	}
	return codes
}

// 官网首页返回本租户保存的 SEO；板块只含已配置、启用且有内容的板块，按 SiteSectionCodes 的固定顺序排列，
// 停用的、没有内容的和没配置过的板块都不返回。
func TestPortalHomeReturnsSavedSeoAndVisibleBlocksInOrderPostgres(t *testing.T) {
	tenantID, ctx := newSiteTestTenant(t)
	if err := Cms().SiteSeoSave(ctx, &model.CmsSiteSeoInput{SeoTitle: " Nova 官网 ", SeoKeywords: "教育,培训", SeoDescription: "首页描述"}); err != nil {
		t.Fatal(err)
	}
	hero := validSiteSection("hero")
	hero.Title = "首页主视觉"
	disabledCta := validSiteSection("cta")
	disabledCta.Status = consts.StatusDisabled
	untitledAnnouncement := validSiteSection("announcement")
	untitledAnnouncement.Title = ""
	// 故意不按板块顺序保存，返回顺序必须是板块的固定顺序。
	for _, section := range []*model.CmsSiteSectionInput{validSiteSection("footer"), disabledCta, validSiteSection("features"), untitledAnnouncement, hero} {
		if err := Cms().SiteSectionSave(ctx, section); err != nil {
			t.Fatal(err)
		}
	}
	home, err := Cms().PortalHome(ctx, &model.CmsPortalHomeInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if want := (model.CmsSiteSeoInput{SeoTitle: "Nova 官网", SeoKeywords: "教育,培训", SeoDescription: "首页描述"}); home.Seo != want {
		t.Fatalf("portal home seo = %+v, want %+v", home.Seo, want)
	}
	if codes := blockCodes(home.Blocks); !slices.Equal(codes, []string{"hero", "features", "footer"}) {
		t.Fatalf("portal home blocks = %v, want the visible sections hero, features, footer in order", codes)
	}
	features, _ := home.Blocks[1].Extra["items"].([]interface{})
	if home.Blocks[0].Title != "首页主视觉" || len(features) != 1 || home.Blocks[2].Content != "简介" {
		t.Fatalf("portal home blocks = %+v, want the saved section contents", home.Blocks)
	}
}

// 官网是租户单例，只按 cms:site 权限控制，不按创建人数据范围过滤：只能看本人数据的操作人也能读到、改掉别人保存的
// 首页板块、SEO 和模板。防的是给官网设置套上创建人数据范围后，换了维护人的租户看不到也改不了官网。
func TestSiteSettingsIgnoreCreatorDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		creatorCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		saveSite(t, creatorCtx, "创建人保存", "midnight")
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, nil); err != nil {
			return err
		}

		assertSite(t, ctx, "创建人保存", "midnight")
		saveSite(t, ctx, "本人修改", "gradient")
		assertSite(t, creatorCtx, "本人修改", "gradient")
		return nil
	})
}

// saveSite 以 ctx 的操作人保存首页主视觉板块标题、SEO 标题和模板。
func saveSite(t *testing.T, ctx context.Context, title, template string) {
	t.Helper()
	hero := validSiteSection("hero")
	hero.Title = title
	if err := Cms().SiteSectionSave(ctx, hero); err != nil {
		t.Errorf("save the hero section as user %d: %v", bizctx.UserID(ctx), err)
	}
	if err := Cms().SiteSeoSave(ctx, &model.CmsSiteSeoInput{SeoTitle: title}); err != nil {
		t.Errorf("save the SEO as user %d: %v", bizctx.UserID(ctx), err)
	}
	if err := Cms().SiteAppearanceSave(ctx, &model.CmsSiteAppearanceInput{Template: template}); err != nil {
		t.Errorf("save the template as user %d: %v", bizctx.UserID(ctx), err)
	}
}

// assertSite 以 ctx 的操作人读官网设置，断言首页主视觉板块标题、SEO 标题和模板。
func assertSite(t *testing.T, ctx context.Context, title, template string) {
	t.Helper()
	output, err := Cms().SiteGet(ctx)
	if err != nil {
		t.Errorf("read the site as user %d: %v", bizctx.UserID(ctx), err)
		return
	}
	// 不用 siteSection：它找不到板块时 t.Fatalf，在夹具事务的回调里会把事务提交。
	hero := ""
	for _, section := range output.Sections {
		if section.Code == "hero" {
			hero = section.Title
		}
	}
	if hero != title || output.Seo.SeoTitle != title || output.Template != template {
		t.Errorf("user %d reads hero=%q seo=%q template=%q, want %q, %q, %q", bizctx.UserID(ctx), hero, output.Seo.SeoTitle, output.Template, title, title, template)
	}
}
