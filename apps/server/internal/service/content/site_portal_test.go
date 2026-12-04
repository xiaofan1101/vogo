package content

import (
	"strings"
	"testing"

	"vogo/internal/model"
	"vogo/internal/testutil/sourcecheck"
)

func TestFilterPortalSiteBlocks(t *testing.T) {
	blocks := map[string]model.CmsBlockItem{
		"footer":   {Code: "footer", Status: 1},
		"hero":     {Code: "hero", Status: 1, Title: "首页"},
		"banner":   {Code: "banner", Status: 1, Title: "未知"},
		"features": {Code: "features", Status: 1, Extra: map[string]interface{}{"items": []interface{}{}}},
		"cta":      {Code: "cta", Status: 2, Title: "已停用"},
	}
	filtered := filterPortalSiteBlocks(blocks)
	if len(filtered) != 2 || filtered[0].Code != "hero" || filtered[1].Code != "footer" {
		t.Fatalf("filtered blocks = %+v", filtered)
	}
}

// 文章和文档同表，公开文章接口只能返回文章类型；文档由文档中心接口单独提供。
func TestPublicArticleQueriesOnlyReturnArticles(t *testing.T) {
	source := sourcecheck.Read(t, "cms.go")
	if body := sourcecheck.MethodBody(t, source, "articleListForTenant"); !strings.Contains(body, `model.Where("a.type", articleType)`) {
		t.Fatal("articleListForTenant must always filter by the requested content type")
	}
	for _, name := range []string{"PortalHome", "PortalArticleList", "PortalArticleDetail"} {
		if !strings.Contains(sourcecheck.MethodBody(t, source, name), "contentschema.ArticleType") {
			t.Fatalf("%s must only read articles", name)
		}
	}
}
