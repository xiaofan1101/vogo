package content

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestNormalizeCmsSlug(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeCmsSlug(" Product News "), "product-news")
		t.Assert(normalizeCmsSlug("产品 方案"), "产品-方案")
		t.Assert(normalizeCmsSlug(""), "")
	})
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
