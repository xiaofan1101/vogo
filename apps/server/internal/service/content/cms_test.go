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

func TestCmsStrongReferencesUseTenantTransactionsAndParentLocks(t *testing.T) {
	source, err := os.ReadFile("cms.go")
	if err != nil {
		t.Fatal(err)
	}
	categoryEdit := sourcecheck.MethodBody(t, string(source), "CategoryEdit")
	for _, expected := range []string{"WithTenantContext", "CheckCreatorDataScopeAccessTx", "validateCmsCategoryParentTx"} {
		if !strings.Contains(categoryEdit, expected) {
			t.Fatalf("category edit must validate and lock its parent in the tenant transaction; missing %q", expected)
		}
	}
	articleEdit := sourcecheck.MethodBody(t, string(source), "ArticleEdit")
	for _, expected := range []string{"WithTenantContext", "CheckCreatorDataScopeAccessTx", "lockCmsCategoryTx"} {
		if !strings.Contains(articleEdit, expected) {
			t.Fatalf("article edit must lock its category in the tenant transaction; missing %q", expected)
		}
	}
	softDelete := sourcecheck.MethodBody(t, string(source), "softDelete")
	if !strings.Contains(softDelete, "WithTenantContext") || !strings.Contains(softDelete, "deleteCmsCategoryTx") {
		t.Fatal("CMS delete must run parent checks and soft delete in one tenant transaction")
	}
	categoryDelete := sourcecheck.FunctionBody(t, string(source), "deleteCmsCategoryTx")
	for _, expected := range []string{"lockCmsCategoryTx", "CmsCategory", "CmsArticle"} {
		if !strings.Contains(categoryDelete, expected) {
			t.Fatalf("category delete must lock the parent and reject active children/articles; missing %q", expected)
		}
	}
}

func TestCmsPageOwnsBlockRelationWithoutDatabaseForeignKeys(t *testing.T) {
	source, err := os.ReadFile("cms.go")
	if err != nil {
		t.Fatal(err)
	}
	pageEdit := sourcecheck.MethodBody(t, string(source), "PageEdit")
	for _, expected := range []string{"WithTenantContext", "lockCmsPageTx", "CmsBlock"} {
		if !strings.Contains(pageEdit, expected) {
			t.Fatalf("page edit must lock the page and move its blocks in one tenant transaction; missing %q", expected)
		}
	}
	pageDelete := sourcecheck.MethodBody(t, string(source), "PageDelete")
	for _, expected := range []string{"WithTenantContext", "deleteCmsPageTx"} {
		if !strings.Contains(pageDelete, expected) {
			t.Fatalf("page delete must reject referenced pages in one tenant transaction; missing %q", expected)
		}
	}
	blockEdit := sourcecheck.MethodBody(t, string(source), "BlockEdit")
	for _, expected := range []string{"WithTenantContext", "lockCmsPageBySlugTx", "CheckCreatorDataScopeAccessTx"} {
		if !strings.Contains(blockEdit, expected) {
			t.Fatalf("block edit must validate its page inside the tenant transaction; missing %q", expected)
		}
	}
	portalHome := sourcecheck.MethodBody(t, string(source), "PortalHome")
	for _, expected := range []string{"CmsPage", "PageSlug: \"home\"", "Status: consts.StatusEnabled", "filterPortalSiteBlocks"} {
		if !strings.Contains(portalHome, expected) {
			t.Fatalf("portal home must only expose blocks owned by the published home page; missing %q", expected)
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
		fields := cmsArticleListFields()

		t.Assert(strings.Contains(strings.ToLower(fields), "limit 1"), false)
		t.Assert(strings.Contains(fields, "a.category_id"), true)
		t.Assert(strings.Contains(fields, "category_name"), true)
	})
}
