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
		query := buildPortalArticleDetailQuery("a.tenant_id=$1 AND a.id=$2")

		t.Assert(strings.Contains(strings.ToLower(query), "limit 1"), false)
		t.Assert(strings.Contains(query, "a.tenant_id=$1 AND a.id=$2"), true)
	})
}
