package content

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/testutil/sourcecheck"
)

func TestNormalizeCmsSlug(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeCmsSlug(" Product News "), "product-news")
		t.Assert(normalizeCmsSlug("产品 方案"), "产品-方案")
		t.Assert(normalizeCmsSlug(""), "")
	})
}

func TestCmsArticleDeleteRunsInTenantTransaction(t *testing.T) {
	source, err := os.ReadFile("cms.go")
	if err != nil {
		t.Fatal(err)
	}
	articleDelete := sourcecheck.MethodBody(t, string(source), "ArticleDelete")
	for _, expected := range []string{"WithTenantContext", "validateArticleRecordTx", "softDeleteCmsArticleTx"} {
		if !strings.Contains(articleDelete, expected) {
			t.Fatalf("article delete must check the article type and data scope and soft delete in one tenant transaction; missing %q", expected)
		}
	}
}

// 官网首页的 SEO 和板块从租户系统配置读取，只返回启用且有内容的已知板块。
func TestPortalHomeReadsSiteSettingsFromSystemConfig(t *testing.T) {
	source, err := os.ReadFile("cms.go")
	if err != nil {
		t.Fatal(err)
	}
	portalHome := sourcecheck.MethodBody(t, string(source), "PortalHome")
	for _, expected := range []string{"loadSiteSeoTx", "loadSiteSectionsTx", "filterPortalSiteBlocks"} {
		if !strings.Contains(portalHome, expected) {
			t.Fatalf("portal home must read the site settings and filter the sections; missing %q", expected)
		}
	}
}

func TestValidateCmsStatus(t *testing.T) {
	if err := validateCmsStatus(1, 1, 2); err != nil {
		t.Fatalf("enabled CMS status should be valid: %v", err)
	}
	if err := validateCmsStatus(0, 0, 1, 2); err != nil {
		t.Fatalf("draft CMS status should be valid for articles: %v", err)
	}
	if err := validateCmsStatus(0, 1, 2); err == nil {
		t.Fatal("draft status must be rejected for CMS categories and blocks")
	}
}

func TestBuildPortalArticleDetailQueryDoesNotEmbedLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		fields := cmsArticleListFields(true)

		t.Assert(strings.Contains(strings.ToLower(fields), "limit 1"), false)
		t.Assert(strings.Contains(fields, "a.category_id"), true)
		t.Assert(strings.Contains(fields, "category_name"), true)
	})
}
