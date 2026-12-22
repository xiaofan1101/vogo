package content

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// branchVisibility 是门户对一枝分类里两篇文档的所见：按别名打开、搜索、按分类取、首页的 hasDocs、站点地图和目录。
type branchVisibility struct {
	detail, search, list, hasDocs, sitemap, tree bool
}

// portalBranchVisibility 从门户的各个入口看 child、grandchild 两个分类里的文档（各一篇已发布文档，租户里没有别的文档）
// 和 root 下面的子分类：每一项要两篇都看得到才算 true，两篇都看不到才算 false，只看到一篇时测试失败。
func portalBranchVisibility(t *testing.T, tenantID, host string, root, child, grandchild int64, slugs []string) branchVisibility {
	t.Helper()
	ctx := context.Background()
	both := func(name string, seen []bool) bool {
		t.Helper()
		if seen[0] != seen[1] {
			t.Fatalf("%s sees %v of %v, want both or neither", name, seen, slugs)
		}
		return seen[0]
	}
	var detail, search, list, sitemap []bool
	for i, slug := range slugs {
		_, err := New().PublicDocumentDetail(ctx, &model.CmsDocumentDetailInput{TenantId: tenantID, Slug: slug})
		if err != nil && !isInputKey(err, "content.document_not_found") {
			t.Fatal(err)
		}
		detail = append(detail, err == nil)
		found, err := New().PublicDocumentSearch(ctx, &model.CmsDocumentSearchInput{TenantId: tenantID, Keyword: slug, Page: 1, PageSize: 20})
		if err != nil {
			t.Fatal(err)
		}
		search = append(search, slices.Contains(documentSlugs(found.Items), slug))
		listed, err := New().PublicDocumentList(ctx, &model.CmsDocumentListInput{TenantId: tenantID, CategoryId: []int64{child, grandchild}[i], Page: 1, PageSize: 20})
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, slices.Contains(documentSlugs(listed.Items), slug))
		entries, err := New().PortalSitemap(ctx, host)
		if err != nil {
			t.Fatal(err)
		}
		sitemap = append(sitemap, slices.ContainsFunc(entries.Entries, func(entry model.PortalSitemapEntry) bool {
			return strings.HasSuffix(entry.Path, "/docs/"+slug)
		}))
	}
	home, err := New().PortalHome(ctx, &model.CmsPortalHomeInput{TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	tree := []bool{
		slices.Contains(categoryIDs(publicTreeLevel(t, tenantID, root, 1, 50).Items), child),
		slices.Contains(categoryIDs(publicTreeLevel(t, tenantID, child, 1, 50).Items), grandchild),
	}
	return branchVisibility{
		detail: both("detail", detail), search: both("search", search), list: both("category list", list),
		hasDocs: home.HasDocs, sitemap: both("sitemap", sitemap), tree: both("tree", tree),
	}
}

// 门户只公开自己和全部上级分类都启用的分类里的文档：停用上级分类后，子分类、孙分类里的文档按别名打不开（文档不存在）、
// 搜不到、按分类取不到、首页 hasDocs 和站点地图都不算，目录里这一枝也不出现；重新启用后又都能看到。
// 把一枝挪到停用的分类下面同样看不到，挪回来恢复；后台按分类列文档不受影响。
func TestDisabledCategoryHidesItsWholeBranchFromThePortalPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	tenantID := ct.ID
	host := strings.ReplaceAll(tenantID, "_", "-") + ".branch.example.test"
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET domain=$1 WHERE id=$2", host, tenantID); err != nil {
		t.Fatal(err)
	}
	root := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 1)
	child := insertPublicCategory(t, tenantID, root, consts.StatusEnabled, 1)
	grandchild := insertPublicCategory(t, tenantID, child, consts.StatusEnabled, 1)
	elsewhere := insertPublicCategory(t, tenantID, 0, consts.StatusEnabled, 2)
	slugs := []string{fmt.Sprintf("branch-child-%d", child), fmt.Sprintf("branch-grandchild-%d", grandchild)}
	insertPublicDocument(t, tenantID, child, slugs[0], consts.StatusEnabled, 0, time.Now())
	insertPublicDocument(t, tenantID, grandchild, slugs[1], consts.StatusEnabled, 0, time.Now())

	visible := branchVisibility{detail: true, search: true, list: true, hasDocs: true, sitemap: true, tree: true}
	expect := func(step string, want branchVisibility) {
		t.Helper()
		if got := portalBranchVisibility(t, tenantID, host, root, child, grandchild, slugs); got != want {
			t.Fatalf("%s: the portal sees %+v, want %+v", step, got, want)
		}
	}
	setStatus := func(id int64, status int) {
		t.Helper()
		if err := New().DocumentCategoryStatus(ct.ActorContext(), []int64{id}, status); err != nil {
			t.Fatal(err)
		}
	}
	moveChild := func(pid int64) {
		t.Helper()
		if err := New().DocumentCategoryUpdate(ct.ActorContext(), &model.CmsCategoryUpdateInput{Id: child, CmsCategoryCreateInput: model.CmsCategoryCreateInput{Pid: pid, Name: fmt.Sprintf("分类%d", child), Slug: fmt.Sprintf("public-category-%d", child), Status: consts.StatusEnabled, Sort: new(1)}}); err != nil {
			t.Fatal(err)
		}
	}

	expect("all enabled", visible)
	setStatus(root, consts.StatusDisabled)
	expect("root disabled", branchVisibility{})
	admin, err := New().DocumentList(ct.ActorContext(), &model.CmsArticleListInput{CategoryId: grandchild, Status: -1, Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if got := documentSlugs(admin.Items); !slices.Equal(got, slugs[1:]) {
		t.Fatalf("the admin document list of a hidden category = %v, want %v", got, slugs[1:])
	}
	setStatus(root, consts.StatusEnabled)
	expect("root enabled again", visible)

	setStatus(elsewhere, consts.StatusDisabled)
	moveChild(elsewhere)
	// 目录按 root 取下一层时 child 已经挪走，不在 root 下面。
	expect("moved under a disabled category", branchVisibility{})
	moveChild(root)
	expect("moved back", visible)
}

// 停用上级的事务还没提交时启用它下面停用的子分类：启用要等停用提交后再按上级的新状态算，子分类的有效状态是停用。
// 不串行的话启用读到的是上级提交前的启用状态，子分类会按启用公开，留在已停用的上级下面。
func TestEnablingAChildWaitsForAnInFlightParentDisablePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	root := insertPublicCategory(t, ct.ID, 0, consts.StatusEnabled, 1)
	child := insertPublicCategory(t, ct.ID, root, consts.StatusDisabled, 1)
	ctx := ct.ActorContext()

	enableErr, err := pgtest.ContendWithHeldLocks(ctx, func(txCtx context.Context, _ gdb.TX) error {
		return New().DocumentCategoryStatus(txCtx, []int64{root}, consts.StatusDisabled)
	}, func() error {
		return New().DocumentCategoryStatus(ctx, []int64{child}, consts.StatusEnabled)
	})
	if err != nil || enableErr != nil {
		t.Fatalf("disable the parent err = %v, enable the child err = %v", err, enableErr)
	}
	row, err := g.DB().GetOne(context.Background(), "SELECT status, path_status FROM shared.cms_category WHERE tenant_id=$1 AND id=$2", ct.ID, child)
	if err != nil {
		t.Fatal(err)
	}
	if row["status"].Int() != consts.StatusEnabled || row["path_status"].Int() != consts.StatusDisabled {
		t.Fatalf("the child enabled while its parent was being disabled has status %d and pathStatus status %d, want enabled and not public",
			row["status"].Int(), row["path_status"].Int())
	}
}
