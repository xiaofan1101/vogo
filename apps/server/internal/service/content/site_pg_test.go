package content

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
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
