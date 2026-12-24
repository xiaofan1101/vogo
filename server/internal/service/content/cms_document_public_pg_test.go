package content

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/portalread"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// insertPublicCategory 写一个文档分类，返回分类 ID；pid 为 0 时是顶层。有效状态按上级算，与后台新建分类一致。
func insertPublicCategory(t *testing.T, tenantID string, pid int64, status, sort int) int64 {
	t.Helper()
	id := snowflake.GenID()
	err := tenancy.WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		pathStatus, err := documentCategoryPathStatusTx(ctx, tx, tenantID, pid, status)
		if err != nil {
			return err
		}
		_, err = dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{
			Id: id, TenantId: tenantID, Pid: pid, Name: fmt.Sprintf("分类%d", id), Slug: fmt.Sprintf("public-category-%d", id),
			Type: consts.CmsDocumentType, Status: status, PathStatus: pathStatus, Sort: sort,
		}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	portalread.Invalidate(context.Background(), tenantID) // 直接写库不经过后台保存，要自己让官网缓存失效。
	return id
}

// publicTreeLevel 取门户目录的一层（一页）。
func publicTreeLevel(t *testing.T, tenantID string, pid int64, page, pageSize int) *model.CmsDocumentTreeOutput {
	t.Helper()
	output, err := New().PublicDocumentTree(context.Background(), &model.CmsDocumentTreeInput{
		TenantId: tenantID, Pid: pid, Page: page, PageSize: pageSize,
	})
	if err != nil {
		t.Fatal(err)
	}
	return output
}

// categoryCounts 把目录的一层变成「分类 ID → 文档数、有没有子分类」，方便比较。
func categoryCounts(items []model.CmsDocumentCategoryItem) map[int64]string {
	result := make(map[int64]string, len(items))
	for _, item := range items {
		result[item.Id] = fmt.Sprintf("%d/%v", item.DocumentCount, item.HasChildren)
	}
	return result
}

func categoryIDs(items []model.CmsDocumentCategoryItem) []int64 {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	return ids
}

// 门户目录按层取：只列这一层启用的文档分类（按排序号），每个分类带上直接挂着的已发布文档数（草稿、已下线、已删除的不算，
// 子分类里的不算）和有没有启用的子分类。停用的分类连同下面整枝都不出现（直接按停用分类取下一层也是空的），
// 别的租户的分类也不出现。
func TestPublicDocumentTreeListsOneLevelWithCountsPostgres(t *testing.T) {
	tenantID, _ := newSitemapTenant(t)
	otherTenantID, _ := newSitemapTenant(t)
	guide := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 1)
	empty := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 2)
	disabled := insertPublicCategory(t, tenantID, 0, consts.StatusDisabled, 0)
	insertPublicCategory(t, otherTenantID, 0, consts.StatusEnabled, 0)
	child := insertPublicCategory(t, tenantID, guide, consts.StatusEnabled, 1)
	insertPublicCategory(t, tenantID, guide, consts.StatusDisabled, 2)
	hiddenChild := insertPublicCategory(t, tenantID, disabled, consts.StatusEnabled, 1)
	base := time.Now().Add(-time.Hour)
	insertPublicDocument(t, tenantID, guide, "guide-published", consts.StatusEnabled, 0, base)
	insertPublicDocument(t, tenantID, guide, "guide-draft", 0, 0, base)
	insertPublicDocument(t, tenantID, guide, "guide-offline", consts.StatusDisabled, 0, base)
	insertSitemapContents(t, tenantID, sitemapContent{Type: consts.CmsDocumentType, Slug: "guide-deleted", Status: consts.StatusEnabled, CategoryId: guide, UpdatedAt: time.Now(), Deleted: true})
	insertPublicDocument(t, tenantID, child, "child-1", consts.StatusEnabled, 0, base)
	insertPublicDocument(t, tenantID, child, "child-2", consts.StatusEnabled, 0, base)
	insertPublicDocument(t, tenantID, hiddenChild, "hidden-child", consts.StatusEnabled, 0, base)

	top := publicTreeLevel(t, tenantID, 0, 1, 50)
	if got, want := categoryIDs(top.Items), []int64{guide, empty}; !slices.Equal(got, want) || top.Total != 2 || top.TotalCapped {
		t.Fatalf("top level = %v (total %d), want %v", got, top.Total, want)
	}
	if got, want := categoryCounts(top.Items), map[int64]string{guide: "1/true", empty: "0/false"}; !maps.Equal(got, want) {
		t.Fatalf("top level counts = %v, want %v", got, want)
	}
	children := publicTreeLevel(t, tenantID, guide, 1, 50)
	if got, want := categoryCounts(children.Items), map[int64]string{child: "2/false"}; !maps.Equal(got, want) {
		t.Fatalf("children of the guide = %v, want %v", got, want)
	}
	if level := publicTreeLevel(t, tenantID, child, 1, 50); len(level.Items) != 0 || level.Total != 0 {
		t.Fatalf("a category without children lists %+v", level.Items)
	}
	if level := publicTreeLevel(t, tenantID, disabled, 1, 50); len(level.Items) != 0 || level.Total != 0 {
		t.Fatalf("the children of a disabled category list %v, want none (hidden child %d)", categoryIDs(level.Items), hiddenChild)
	}
	if _, err := New().PublicDocumentTree(context.Background(), &model.CmsDocumentTreeInput{TenantId: tenantID, Pid: -1}); !isInputKey(err, "docs.parent_invalid") {
		t.Fatalf("a negative parent err = %v, want docs.parent_invalid", err)
	}
}

// 目录的一层按页取：每页最多 50 个，总数只数到 pgmodel.ListTotalCap 个（返回封顶标记），翻到上限以后的页直接拒绝。
func TestPublicDocumentTreePagesAndCapsALevelPostgres(t *testing.T) {
	tenantID, _ := newSitemapTenant(t)
	first := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 1)
	second := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 2)
	third := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 3)
	pageOne, pageTwo := publicTreeLevel(t, tenantID, 0, 1, 2), publicTreeLevel(t, tenantID, 0, 2, 2)
	if got := categoryIDs(pageOne.Items); !slices.Equal(got, []int64{first, second}) || pageOne.Total != 3 {
		t.Fatalf("first page = %v (total %d), want [%d %d] of 3", got, pageOne.Total, first, second)
	}
	if got := categoryIDs(pageTwo.Items); !slices.Equal(got, []int64{third}) {
		t.Fatalf("second page = %v, want [%d]", got, third)
	}
	if level := publicTreeLevel(t, tenantID, 0, 1, 500); len(level.Items) != 3 {
		t.Fatalf("an oversized page lists %d categories", len(level.Items))
	}

	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.cms_category (id, tenant_id, pid, name, slug, type, status, sort)
		SELECT $1::bigint + n, $2, $3::bigint, 'bulk-' || n, 'bulk-category-' || n, $4, 1, 9 FROM generate_series(1, $5::int) AS n`,
		snowflake.GenID(), tenantID, second, consts.CmsDocumentType, pgmodel.ListTotalCap+1); err != nil {
		t.Fatal(err)
	}
	portalread.Invalidate(context.Background(), tenantID)
	capped := publicTreeLevel(t, tenantID, second, 1, 50)
	if capped.Total != pgmodel.ListTotalCap || !capped.TotalCapped || len(capped.Items) != 50 {
		t.Fatalf("a crowded level total=%d capped=%v items=%d, want the capped total and a full page", capped.Total, capped.TotalCapped, len(capped.Items))
	}
	if _, err := New().PublicDocumentTree(context.Background(), &model.CmsDocumentTreeInput{
		TenantId: tenantID, Pid: second, Page: pgmodel.ListTotalCap/50 + 1, PageSize: 50,
	}); !isInputKey(err, "common.list_page_beyond_cap") {
		t.Fatalf("a level page beyond the cap err = %v, want common.list_page_beyond_cap", err)
	}
	if got := categoryCounts(publicTreeLevel(t, tenantID, 0, 1, 50).Items)[second]; got != "0/true" {
		t.Fatalf("the crowded parent = %s, want it to have children", got)
	}
}

// 文档详情带上从顶层到文档所在分类的分类链（门户按它逐层展开）；链上有停用的分类时文档不公开，详情按文档不存在报错。
func TestPublicDocumentDetailReturnsTheCategoryPathPostgres(t *testing.T) {
	tenantID, _ := newSitemapTenant(t)
	root := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 1)
	middle := insertPublicCategory(t, tenantID, root, consts.StatusEnabled, 1)
	leaf := insertPublicCategory(t, tenantID, middle, consts.StatusEnabled, 1)
	insertPublicDocument(t, tenantID, leaf, "deep-doc", consts.StatusEnabled, 0, time.Now())
	hiddenRoot := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 2)
	hiddenMiddle := insertPublicCategory(t, tenantID, hiddenRoot, consts.StatusDisabled, 1)
	hiddenLeaf := insertPublicCategory(t, tenantID, hiddenMiddle, consts.StatusEnabled, 1)
	insertPublicDocument(t, tenantID, hiddenLeaf, "hidden-doc", consts.StatusEnabled, 0, time.Now())

	detail := func(slug string) (*model.CmsDocumentDetailOutput, error) {
		return New().PublicDocumentDetail(context.Background(), &model.CmsDocumentDetailInput{TenantId: tenantID, Slug: slug})
	}
	deep, err := detail("deep-doc")
	if err != nil {
		t.Fatal(err)
	}
	if got := categoryIDs(deep.CategoryPath); !slices.Equal(got, []int64{root, middle, leaf}) {
		t.Fatalf("category path = %v, want [%d %d %d]", got, root, middle, leaf)
	}
	if got, want := categoryCounts(deep.CategoryPath), map[int64]string{root: "0/true", middle: "0/true", leaf: "1/false"}; !maps.Equal(got, want) {
		t.Fatalf("category path counts = %v, want %v", got, want)
	}
	if _, err := detail("hidden-doc"); !isInputKey(err, "content.document_not_found") {
		t.Fatalf("a document below a disabled category err = %v, want content.document_not_found", err)
	}
}

// 官网首页告诉门户有没有公开的文档（启用的文档分类下有已发布的文档），门户据此显示「文档」入口，不再为此取目录。
func TestPortalHomeTellsWhetherPublicDocumentsExistPostgres(t *testing.T) {
	tenantID, _ := newSitemapTenant(t)
	home := func() bool {
		t.Helper()
		output, err := New().PortalHome(context.Background(), &model.CmsPortalHomeInput{TenantId: tenantID})
		if err != nil {
			t.Fatal(err)
		}
		return output.HasDocs
	}
	enabled := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 1)
	disabled := insertPublicCategory(t, tenantID, 0, consts.StatusDisabled, 2)
	insertPublicDocument(t, tenantID, enabled, "draft-only", 0, 0, time.Now())
	insertPublicDocument(t, tenantID, disabled, "in-disabled-category", consts.StatusEnabled, 0, time.Now())
	if home() {
		t.Fatal("drafts and documents of disabled categories must not count as public documents")
	}
	insertPublicDocument(t, tenantID, enabled, "published", consts.StatusEnabled, 0, time.Now())
	if !home() {
		t.Fatal("a published document of an enabled category must count as a public document")
	}
}

// insertPublicDocument 在分类下写一篇文档，按给定的排序号和发布时间，返回文档 ID。
func insertPublicDocument(t *testing.T, tenantID string, categoryID int64, slug string, status, sort int, publishedAt time.Time) int64 {
	t.Helper()
	id := snowflake.GenID()
	err := tenancy.WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(do.CmsArticle{
			Id: id, TenantId: tenantID, CategoryId: categoryID, Title: slug, Slug: slug, Summary: slug + " 摘要",
			Content: "正文", Type: consts.CmsDocumentType, Status: status, Sort: sort, PublishedAt: gtime.New(publishedAt),
		}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	portalread.Invalidate(context.Background(), tenantID)
	return id
}

// 门户按分类分页取文档：只取这个分类下已发布的文档，顺序是排序号、发布时间倒序；总数只算这个分类的已发布文档。
// 别的分类、停用的分类和别的租户的分类都取不到本分类的文档，返回空列表。
func TestPublicDocumentListPagesPublishedDocumentsOfOneCategoryPostgres(t *testing.T) {
	tenantID, categoryID, otherTenantID := newPublicDocumentTenants(t)
	base := time.Now().Add(-time.Hour)
	older := insertPublicDocument(t, tenantID, categoryID, "older", consts.StatusEnabled, 1, base)
	newer := insertPublicDocument(t, tenantID, categoryID, "newer", consts.StatusEnabled, 1, base.Add(time.Minute))
	later := insertPublicDocument(t, tenantID, categoryID, "later", consts.StatusEnabled, 2, base.Add(2*time.Minute))
	first := insertPublicDocument(t, tenantID, categoryID, "first", consts.StatusEnabled, 0, base)
	insertPublicDocument(t, tenantID, categoryID, "draft-in-category", 0, 0, base)
	otherCategoryID := insertSitemapCategory(t, tenantID, consts.StatusEnabled)
	insertPublicDocument(t, tenantID, otherCategoryID, "other-category", consts.StatusEnabled, 0, base)
	disabledCategoryID := insertSitemapCategory(t, tenantID, consts.StatusDisabled)
	insertPublicDocument(t, tenantID, disabledCategoryID, "disabled-category", consts.StatusEnabled, 0, base)

	list := func(tenantID string, categoryID int64, page, pageSize int) *model.CmsArticleListOutput {
		t.Helper()
		output, err := New().PublicDocumentList(context.Background(), &model.CmsDocumentListInput{
			TenantId: tenantID, CategoryId: categoryID, Page: page, PageSize: pageSize,
		})
		if err != nil {
			t.Fatal(err)
		}
		return output
	}
	ids := func(output *model.CmsArticleListOutput) []int64 {
		result := make([]int64, 0, len(output.Items))
		for _, item := range output.Items {
			result = append(result, item.Id)
		}
		return result
	}
	// newPublicDocumentTenants 写的已发布文档没有排序号和发布时间（排序号 0，发布时间为空，排在排序号 0 的最后）。
	published := documentSlugs(list(tenantID, categoryID, 1, 50).Items)
	if want := []string{"first", publishedDocumentSlug, "newer", "older", "later"}; !slices.Equal(published, want) {
		t.Fatalf("documents of the category = %v, want %v", published, want)
	}
	pageOne, pageTwo := list(tenantID, categoryID, 1, 2), list(tenantID, categoryID, 2, 2)
	if pageOne.Total != 5 || pageOne.TotalCapped || len(pageOne.Items) != 2 || pageOne.Items[0].Id != first {
		t.Fatalf("first page = %v (total %d, capped %v), want 2 of 5 documents starting with the first one", ids(pageOne), pageOne.Total, pageOne.TotalCapped)
	}
	if got := ids(pageTwo); pageTwo.Total != 5 || !slices.Equal(got, []int64{newer, older}) {
		t.Fatalf("second page = %v (total %d), want [%d %d]", got, pageTwo.Total, newer, older)
	}
	if got := ids(list(tenantID, categoryID, 3, 2)); !slices.Equal(got, []int64{later}) {
		t.Fatalf("third page = %v, want [%d]", got, later)
	}
	if item := pageOne.Items[0]; item.CategoryId != categoryID || item.Title != "first" || item.Summary != "first 摘要" || item.Content != "" {
		t.Fatalf("list item = %+v, want the title and summary of the document without its content", item)
	}
	otherTenantCategory := firstPublicCategory(t, otherTenantID)
	for name, output := range map[string]*model.CmsArticleListOutput{
		"disabled category":            list(tenantID, disabledCategoryID, 1, 20),
		"category of another tenant":   list(tenantID, otherTenantCategory, 1, 20),
		"unknown category":             list(tenantID, snowflake.GenID(), 1, 20),
		"category with other document": list(tenantID, otherCategoryID, 1, 20),
	} {
		wantTotal := 0
		if name == "category with other document" {
			wantTotal = 1
		}
		if output.Total != wantTotal || len(output.Items) != wantTotal || slices.Contains(ids(output), first) {
			t.Errorf("%s lists %v (total %d), want %d documents and none of the category", name, ids(output), output.Total, wantTotal)
		}
	}
	if _, err := New().PublicDocumentList(context.Background(), &model.CmsDocumentListInput{TenantId: tenantID}); !isInputKey(err, "content.category_required") {
		t.Errorf("listing without a category err = %v, want content.category_required", err)
	}
}

// firstPublicCategory 取租户门户目录顶层的第一个分类。
func firstPublicCategory(t *testing.T, tenantID string) int64 {
	t.Helper()
	tree := publicTreeLevel(t, tenantID, 0, 1, 50)
	if len(tree.Items) == 0 {
		t.Fatalf("public categories of %s are empty", tenantID)
	}
	return tree.Items[0].Id
}

func isInputKey(err error, key string) bool {
	message, ok := inputerror.Message(err)
	return ok && message.Key == key
}

// 门户分类文档列表是匿名的页面列表：总数只数到 pgmodel.ListTotalCap 条（返回封顶标记），翻到上限以后的页直接拒绝。
func TestPublicDocumentListCapsTheTotalPostgres(t *testing.T) {
	tenantID, _ := newSitemapTenant(t)
	categoryID := insertSitemapCategory(t, tenantID, consts.StatusEnabled)
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, type, status, published_at)
		SELECT $1::bigint + n, $2, $3, 'bulk-' || n, 'bulk-' || n, $4, 1, now() FROM generate_series(1, $5::int) AS n`,
		snowflake.GenID(), tenantID, categoryID, consts.CmsDocumentType, pgmodel.ListTotalCap+1); err != nil {
		t.Fatal(err)
	}
	// 一次写入一万条后统计信息还是空的，不更新时翻到最后一页会选错执行计划，超过官网查库的时限。
	if _, err := g.DB().Exec(context.Background(), "ANALYZE shared.cms_article, shared.cms_category"); err != nil {
		t.Fatal(err)
	}
	list := func(page int) (*model.CmsArticleListOutput, error) {
		return New().PublicDocumentList(context.Background(), &model.CmsDocumentListInput{
			TenantId: tenantID, CategoryId: categoryID, Page: page, PageSize: 20,
		})
	}
	first, err := list(1)
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != pgmodel.ListTotalCap || !first.TotalCapped || len(first.Items) != 20 {
		t.Fatalf("first page total=%d capped=%v items=%d, want the capped total %d and 20 items", first.Total, first.TotalCapped, len(first.Items), pgmodel.ListTotalCap)
	}
	if _, err := list(pgmodel.ListTotalCap / 20); err != nil {
		t.Fatalf("the last page within the cap must load: %v", err)
	}
	if _, err := list(pgmodel.ListTotalCap/20 + 1); !isInputKey(err, "common.list_page_beyond_cap") {
		t.Fatalf("a page beyond the cap err = %v, want common.list_page_beyond_cap", err)
	}
	tree := publicTreeLevel(t, tenantID, 0, 1, 50)
	if len(tree.Items) != 1 || tree.Items[0].DocumentCount != pgmodel.ListTotalCap+1 {
		t.Fatalf("the tree counts every published document of the category, got %+v", tree.Items)
	}
}
