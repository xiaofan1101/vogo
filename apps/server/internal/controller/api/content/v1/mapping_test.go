package v1

import (
	"encoding/json"
	"strings"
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

// 官网接口匿名可达：不能返回后台管理员的用户 ID、姓名和登录名（后台登录正好只需要租户和用户名），
// 也不返回状态、排序、备注这类后台管理字段。
func TestPortalResponsesOmitManagementFields(t *testing.T) {
	audit := model.AuditInfo{CreatedBy: 7, CreatedByName: "张三 (admin)", CreatedAt: "2026-11-01", UpdatedBy: 8, UpdatedByName: "李四 (editor)", UpdatedAt: "2026-11-02"}
	article := model.CmsArticleItem{AuditInfo: audit, Id: 2, Title: "Article", Slug: "article", Type: "article", Status: 1, Sort: 3}
	responses := map[string]any{
		"home": mapPortalHomeOutput(&model.CmsPortalHomeOutput{
			Page:     model.CmsPageItem{AuditInfo: audit, Id: 3, Title: "Home", Slug: "home", Status: 1, Sort: 1, Remark: "内部备注"},
			Blocks:   []model.CmsBlockItem{{AuditInfo: audit, Id: 1, Code: "hero", Status: 1, Sort: 1}},
			Articles: []model.CmsArticleItem{article},
		}),
		"list":   mapPortalArticleListOutput(&model.CmsArticleListOutput{Items: []model.CmsArticleItem{article}, Total: 1}),
		"detail": mapPortalArticleDetailOutput(&article),
	}
	for name, response := range responses {
		body, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"createdBy", "createdByName", "createdAt", "updatedBy", "updatedByName", "updatedAt", `"status"`, `"sort"`, `"remark"`, `"type"`, "(admin)", "内部备注"} {
			if strings.Contains(string(body), field) {
				t.Fatalf("public %s response exposes %s: %s", name, field, body)
			}
		}
	}
}

// 文章列表只返回摘要，正文只由详情返回。
func TestPortalArticleListOmitsContent(t *testing.T) {
	body, err := json.Marshal(mapPortalArticleListOutput(&model.CmsArticleListOutput{Items: []model.CmsArticleItem{{Id: 1, Summary: "摘要", Content: "正文"}}, Total: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `"content"`) || !strings.Contains(string(body), "摘要") {
		t.Fatalf("public article list = %s, want summaries without content", body)
	}
	detail, err := json.Marshal(mapPortalArticleDetailOutput(&model.CmsArticleItem{Id: 1, Content: "正文"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(detail), `"content":"正文"`) {
		t.Fatalf("public article detail = %s, want the content", detail)
	}
}
