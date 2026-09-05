package content

import (
	"testing"

	v1 "vogo/api/admin/content"
	"vogo/internal/model"
)

func TestCmsMappingPreservesPublicContract(t *testing.T) {
	input := mapCmsArticleListInput(&v1.CmsArticleListReq{
		Page: 2, PageSize: 30, Keyword: "release", CategoryId: 8, Type: "news", Status: 1,
	})
	if input.Page != 2 || input.PageSize != 30 || input.Keyword != "release" || input.CategoryId != 8 || input.Type != "news" || input.Status != 1 {
		t.Fatalf("article list input mapping lost fields: %+v", input)
	}

	response := mapCmsArticleListOutput(&model.CmsArticleListOutput{Items: []model.CmsArticleItem{{
		AuditInfo: model.AuditInfo{CreatedAt: "2026-08-29"},
		Id:        9, CategoryId: 8, CategoryName: "News", Title: "Release", Slug: "release",
		Summary: "summary", Content: "content", Cover: "cover.png", Type: "news", Status: 1,
		Sort: 3, SeoTitle: "SEO", SeoKeywords: "key", SeoDescription: "description",
		PublishedAt: "2026-08-30",
	}}, Total: 1})
	if response.Total != 1 || len(response.Items) != 1 {
		t.Fatalf("unexpected article response: %+v", response)
	}
	item := response.Items[0]
	if item.Id != 9 || item.CategoryId != 8 || item.CategoryName != "News" || item.SeoDescription != "description" || item.PublishedAt != "2026-08-30" {
		t.Fatalf("article output mapping lost fields: %+v", item)
	}
}

func TestPortalMappingPreservesSiteAndContent(t *testing.T) {
	response := mapPortalHomeOutput(&model.CmsPortalHomeOutput{
		Site: model.TenantPublicConfigOutput{
			TenantId: "tenant-a", Name: "Tenant A", SystemName: "Vogo", Domain: "a.example.com",
			Theme: map[string]interface{}{"primary": "blue"}, AdminEntryEnabled: true,
		},
		Page:     model.CmsPageItem{Id: 3, Title: "Home", Slug: "home", SeoTitle: "Tenant Home"},
		Blocks:   []model.CmsBlockItem{{Id: 1, PageSlug: "home", Code: "hero", Title: "Hero", Extra: map[string]interface{}{"style": "wide"}}},
		Articles: []model.CmsArticleItem{{Id: 2, Title: "Article", Slug: "article"}},
	})
	if response.Site.TenantId != "tenant-a" || response.Site.SystemName != "Vogo" || response.Page.Slug != "home" || response.Page.SeoTitle != "Tenant Home" || len(response.Blocks) != 1 || len(response.Articles) != 1 {
		t.Fatalf("portal home mapping lost fields: %+v", response)
	}
	if response.Blocks[0].Extra["style"] != "wide" || response.Articles[0].Slug != "article" {
		t.Fatalf("portal content mapping lost nested fields: %+v", response)
	}
}
