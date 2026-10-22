package content

import (
	"strings"
	"testing"

	"vogo/internal/model"
	"vogo/internal/testutil/sourcecheck"
)

func TestFilterPortalSiteBlocks(t *testing.T) {
	blocks := []model.CmsBlockItem{
		{Code: "footer", Status: 1},
		{Code: "hero", Status: 1, Title: "首页"},
		{Code: "banner", Status: 1, Title: "未知"},
		{Code: "features", Status: 1, Extra: map[string]interface{}{"items": []interface{}{}}},
	}
	filtered := filterPortalSiteBlocks(blocks)
	if len(filtered) != 2 || filtered[0].Code != "hero" || filtered[1].Code != "footer" {
		t.Fatalf("filtered blocks = %+v", filtered)
	}
	if blocks[0].Code != "footer" {
		t.Fatal("input order mutated")
	}
}

func TestPublicArticleQueriesExcludeDocuments(t *testing.T) {
	source := sourcecheck.Read(t, "cms.go")
	for name, body := range map[string]string{
		"articleListForTenant": sourcecheck.MethodBody(t, source, "articleListForTenant"),
		"PortalArticleDetail":  sourcecheck.MethodBody(t, source, "PortalArticleDetail"),
	} {
		if !strings.Contains(body, "excludePublicDocuments") {
			t.Fatalf("%s must exclude published documents from public article results", name)
		}
	}
}
