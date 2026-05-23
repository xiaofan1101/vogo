package service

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

func TestBuildPortalArticleDetailQueryDoesNotEmbedLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		fields := cmsArticleListFields()

		t.Assert(strings.Contains(strings.ToLower(fields), "limit 1"), false)
		t.Assert(strings.Contains(fields, "a.category_id"), true)
		t.Assert(strings.Contains(fields, "category_name"), true)
	})
}
