package content

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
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

func TestAdminDocumentListIncludesDescendantCategoriesPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	root := insertPublicCategory(t, ct.ID, 0, consts.StatusEnabled, 1)
	child := insertPublicCategory(t, ct.ID, root, consts.StatusEnabled, 1)
	grandchild := insertPublicCategory(t, ct.ID, child, consts.StatusDisabled, 1)
	sibling := insertPublicCategory(t, ct.ID, root, consts.StatusEnabled, 2)
	other := insertPublicCategory(t, ct.ID, 0, consts.StatusEnabled, 2)
	now := time.Now()
	insertPublicDocument(t, ct.ID, root, "root", 1, 1, now)
	insertPublicDocument(t, ct.ID, child, "child", 1, 2, now)
	insertPublicDocument(t, ct.ID, grandchild, "match-grandchild", 1, 3, now)
	insertPublicDocument(t, ct.ID, sibling, "match-draft", 0, 4, now)
	insertPublicDocument(t, ct.ID, other, "match-other", 1, 5, now)

	for _, tc := range []struct {
		name       string
		categoryID int64
		page       int
		keyword    string
		status     int
		total      int
		slugs      []string
	}{
		{"first page", root, 1, "", -1, 4, []string{"root", "child"}},
		{"second page", root, 2, "", -1, 4, []string{"match-grandchild", "match-draft"}},
		{"child branch", child, 1, "", -1, 2, []string{"child", "match-grandchild"}},
		{"disabled leaf", grandchild, 1, "", -1, 1, []string{"match-grandchild"}},
		{"keyword and status", root, 1, "match", 1, 1, []string{"match-grandchild"}},
		{"all categories", 0, 1, "match", 1, 2, []string{"match-grandchild", "match-other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := New().DocumentList(ct.ActorContext(), &model.CmsArticleListInput{
				CategoryId: tc.categoryID, Page: tc.page, PageSize: 2, Keyword: tc.keyword, Status: tc.status,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := documentSlugs(result.Items); result.Total != tc.total || !slices.Equal(got, tc.slugs) {
				t.Fatalf("documents = %v (total %d), want %v (total %d)", got, result.Total, tc.slugs, tc.total)
			}
		})
	}
}

// 门户文档搜索只搜本租户已发布的文档：草稿、已下线的文档和别的租户的文档即使命中关键字也不返回，总数也不算它们。
func TestPublicDocumentSearchFindsOnlyPublishedDocumentsOfTheTenantPostgres(t *testing.T) {
	tenantID, _, _ := newPublicDocumentTenants(t)
	result, err := New().PublicDocumentSearch(context.Background(), &model.CmsDocumentSearchInput{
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
	detail := func(tenantID, slug string) (*model.CmsDocumentDetailOutput, error) {
		return New().PublicDocumentDetail(context.Background(), &model.CmsDocumentDetailInput{TenantId: tenantID, Slug: slug})
	}
	output, err := detail(tenantID, publishedDocumentSlug)
	if err != nil {
		t.Fatal(err)
	}
	if output.Item.Slug != publishedDocumentSlug || output.Item.Content == "" {
		t.Fatalf("published document detail = %+v, want the document with its content", output.Item)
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

// 删除文档分类与往分类里保存文档互斥：删除先拿分类行的排他锁再统计下面的文档和子分类。保存已经校验过分类、写入了文档
// 但还没提交时发起删除，删除要等保存提交后再统计，看到新文档后拒绝（分类不为空），分类和文档都留着。
// 先统计后加锁的话，删除读不到未提交的文档，会删掉分类，留下一篇指向已删除分类的文档。
func TestDocumentCategoryDeleteWaitsForAnInFlightDocumentSavePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	t.Cleanup(func() {
		for _, table := range []string{"shared.cms_article", "shared.cms_category"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", ct.ID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	categoryID := snowflake.GenID()
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{Id: categoryID, TenantId: ct.ID, Name: "并发删除分类",
			Slug: fmt.Sprintf("delete-race-%d", categoryID), Type: consts.CmsDocumentType, Status: consts.StatusEnabled, CreatedBy: ct.Actor}).Insert()
		return err
	})
	ctx := ct.ActorContext()
	document := &model.CmsArticleCreateInput{CategoryId: categoryID, Title: "并发保存的文档", Slug: fmt.Sprintf("in-flight-%d", categoryID)}

	deleteErr, err := pgtest.ContendWithHeldLocks(ctx, func(txCtx context.Context, _ gdb.TX) error {
		return New().DocumentCreate(txCtx, document)
	}, func() error {
		return New().DocumentCategoryDelete(ctx, []int64{categoryID})
	})
	if err != nil {
		t.Fatalf("save a document into the category: %v", err)
	}
	if message, ok := inputerror.Message(deleteErr); !ok || message.Key != "content.category_not_empty" {
		t.Errorf("deleting the category during a document save got %v, want content.category_not_empty", deleteErr)
	}
	categories, err := g.DB().GetCount(context.Background(), "SELECT 1 FROM shared.cms_category WHERE id=$1 AND deleted_at IS NULL", categoryID)
	if err != nil || categories != 1 {
		t.Errorf("the category must survive the rejected delete: count=%d err=%v", categories, err)
	}
	documents, err := g.DB().GetCount(context.Background(), "SELECT 1 FROM shared.cms_article WHERE tenant_id=$1 AND category_id=$2 AND deleted_at IS NULL", ct.ID, categoryID)
	if err != nil || documents != 1 {
		t.Errorf("the saved document must stay in the category: count=%d err=%v", documents, err)
	}
}
