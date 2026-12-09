package content

import (
	"context"
	"slices"
	"testing"
	"time"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
)

const (
	publishedDocumentSlug   = "published-doc"
	draftDocumentSlug       = "draft-doc"
	offlineDocumentSlug     = "offline-doc"
	otherTenantDocumentSlug = "other-tenant-doc"
	// publicDocumentKeyword 命中测试写入的全部文档：insertSitemapContents 写的正文都是「正文」。
	publicDocumentKeyword = "正文"
)

// newPublicDocumentTenants 建两个租户，各有一个启用的文档分类：本租户放一篇已发布、一篇草稿、一篇已下线的文档，
// 另一个租户放一篇已发布的文档。返回本租户 ID、本租户的分类 ID 和另一个租户 ID。
func newPublicDocumentTenants(t *testing.T) (string, int64, string) {
	t.Helper()
	tenantID, _ := newSitemapTenant(t)
	otherTenantID, _ := newSitemapTenant(t)
	categoryID := insertSitemapCategory(t, tenantID, consts.StatusEnabled)
	document := func(slug string, status int, categoryID int64) sitemapContent {
		return sitemapContent{Type: consts.CmsDocumentType, Slug: slug, Status: status, CategoryId: categoryID, UpdatedAt: time.Now()}
	}
	insertSitemapContents(t, tenantID,
		document(publishedDocumentSlug, consts.StatusEnabled, categoryID),
		document(draftDocumentSlug, 0, categoryID),
		document(offlineDocumentSlug, consts.StatusDisabled, categoryID),
	)
	otherCategoryID := insertSitemapCategory(t, otherTenantID, consts.StatusEnabled)
	insertSitemapContents(t, otherTenantID, document(otherTenantDocumentSlug, consts.StatusEnabled, otherCategoryID))
	return tenantID, categoryID, otherTenantID
}

func documentSlugs(items []model.CmsArticleItem) []string {
	slugs := make([]string, 0, len(items))
	for _, item := range items {
		slugs = append(slugs, item.Slug)
	}
	return slugs
}

// 门户文档目录只列本租户启用分类下已发布的文档：草稿、已下线的文档和别的租户的分类、文档都不能出现。
func TestPublicDocumentTreeListsOnlyPublishedDocumentsOfTheTenantPostgres(t *testing.T) {
	tenantID, categoryID, _ := newPublicDocumentTenants(t)
	tree, err := Cms().PublicDocumentTree(context.Background(), &model.CmsDocumentPublicInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if slugs := documentSlugs(tree.Documents); !slices.Equal(slugs, []string{publishedDocumentSlug}) {
		t.Fatalf("public document tree = %v, want only the published document of the tenant", slugs)
	}
	if len(tree.Categories) != 1 || tree.Categories[0].Id != categoryID {
		t.Fatalf("public document categories = %+v, want only the category of the tenant", tree.Categories)
	}
}

// 门户文档搜索只搜本租户已发布的文档：草稿、已下线的文档和别的租户的文档即使命中关键字也不返回，总数也不算它们。
func TestPublicDocumentSearchFindsOnlyPublishedDocumentsOfTheTenantPostgres(t *testing.T) {
	tenantID, _, _ := newPublicDocumentTenants(t)
	result, err := Cms().PublicDocumentSearch(context.Background(), &model.CmsDocumentSearchInput{
		TenantId: tenantID, Keyword: publicDocumentKeyword, Page: 1, PageSize: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if slugs := documentSlugs(result.Items); result.Total != 1 || !slices.Equal(slugs, []string{publishedDocumentSlug}) {
		t.Fatalf("public document search = %v (total %d), want only the published document of the tenant", slugs, result.Total)
	}
}

// 门户文档详情只能读到本租户已发布的文档：草稿、已下线的文档和别的租户的文档都按文档不存在报错。
func TestPublicDocumentDetailReadsOnlyPublishedDocumentsOfTheTenantPostgres(t *testing.T) {
	tenantID, _, otherTenantID := newPublicDocumentTenants(t)
	detail := func(tenantID, slug string) (*model.CmsArticleItem, error) {
		return Cms().PublicDocumentDetail(context.Background(), &model.CmsDocumentDetailInput{TenantId: tenantID, Slug: slug})
	}
	item, err := detail(tenantID, publishedDocumentSlug)
	if err != nil {
		t.Fatal(err)
	}
	if item.Slug != publishedDocumentSlug || item.Content == "" {
		t.Fatalf("published document detail = %+v, want the document with its content", item)
	}
	// 另一个租户的文档在它自己的门户可以读到，下面读不到才是租户条件在起作用。
	if _, err := detail(otherTenantID, otherTenantDocumentSlug); err != nil {
		t.Fatalf("the other tenant cannot read its own published document: %v", err)
	}
	for _, slug := range []string{draftDocumentSlug, offlineDocumentSlug, otherTenantDocumentSlug} {
		_, err := detail(tenantID, slug)
		if message, ok := inputerror.Message(err); !ok || message.Key != "content.document_not_found" {
			t.Errorf("document %s detail err = %v, want content.document_not_found", slug, err)
		}
	}
}
