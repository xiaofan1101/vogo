package content

import (
	"testing"

	"vogo/internal/model"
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
