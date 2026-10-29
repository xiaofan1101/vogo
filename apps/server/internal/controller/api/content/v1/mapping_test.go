package v1

import (
	"testing"
	"vogo/internal/model"
)

func TestPortalSiteConfigMapsAppearance(t *testing.T) {
	response := mapTenantPublicConfigOutput(&model.TenantPublicConfigOutput{TenantId: "tenant-a", Template: "gradient", PrimaryColor: "#6d28d9", Favicon: "/favicon-a.ico"})
	if response.Template != "gradient" || response.PrimaryColor != "#6d28d9" || response.Favicon != "/favicon-a.ico" {
		t.Fatalf("site appearance not mapped: %+v", response)
	}
}

func TestPortalMappingPreservesSiteAndContent(t *testing.T) {
	response := mapPortalHomeOutput(&model.CmsPortalHomeOutput{
		Site: model.TenantPublicConfigOutput{
			TenantId: "tenant-a", Name: "Tenant A", SystemName: "Vogo", Domain: "a.example.com",
			PrimaryColor: "#1677ff", AdminEntryEnabled: true,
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
