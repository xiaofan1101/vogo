package content

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/portalread"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// sitemapContent 是测试写入的一篇文章或文档；CategoryId 为文档所在分类。
type sitemapContent struct {
	Type       string
	Slug       string
	Status     int
	CategoryId int64
	UpdatedAt  time.Time
	Deleted    bool
}

// newSitemapTenant 建一个绑定独立域名的租户，返回租户 ID 和域名；测试结束时先删内容再删租户。
func newSitemapTenant(t *testing.T) (string, string) {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	host := strings.ReplaceAll(tenantID, "_", "-") + ".sitemap.example.test"
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET domain=$1 WHERE id=$2", host, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		err := tenancy.WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).Unscoped().Where(do.CmsArticle{TenantId: tenantID}).Delete(); err != nil {
				return err
			}
			_, err := dao.CmsCategory.Ctx(ctx).TX(tx).Unscoped().Where(do.CmsCategory{TenantId: tenantID}).Delete()
			return err
		})
		if err != nil {
			t.Errorf("cleanup sitemap content: %v", err)
		}
	})
	return tenantID, host
}

func insertSitemapCategory(t *testing.T, tenantID string, status int) int64 {
	t.Helper()
	id := snowflake.GenID()
	err := tenancy.WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{
			Id: id, TenantId: tenantID, Name: "文档分类", Slug: fmt.Sprintf("sitemap-category-%d", id),
			Type: consts.CmsDocumentType, Status: status, PathStatus: documentCategoryPathStatus(status, consts.StatusEnabled),
		}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func insertSitemapContents(t *testing.T, tenantID string, items ...sitemapContent) {
	t.Helper()
	err := tenancy.WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, item := range items {
			data := do.CmsArticle{
				Id: snowflake.GenID(), TenantId: tenantID, CategoryId: item.CategoryId, Title: item.Slug, Slug: item.Slug,
				Content: "正文", Type: item.Type, Status: item.Status, UpdatedAt: gtime.New(item.UpdatedAt),
			}
			if item.Deleted {
				data.DeletedAt = gtime.Now()
			}
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	portalread.Invalidate(context.Background(), tenantID)
}

func sitemapPaths(output *model.PortalSitemapOutput) []string {
	paths := make([]string, 0, len(output.Entries))
	for _, entry := range output.Entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

func sitemapEntry(t *testing.T, output *model.PortalSitemapOutput, path string) model.PortalSitemapEntry {
	t.Helper()
	for _, entry := range output.Entries {
		if entry.Path == path {
			return entry
		}
	}
	t.Fatalf("sitemap misses %s: %v", path, sitemapPaths(output))
	return model.PortalSitemapEntry{}
}

// sitemap 按请求域名解析租户（与官网公开接口相同，域名不区分大小写、忽略端口），只收录该租户已发布的文章和
// 启用分类下已发布的文档：草稿、已下线、已删除的文章，停用分类下的文档和其他租户的内容都不出现；内容按更新时间倒序，
// lastmod 取更新时间。
func TestPortalSitemapListsOnlyPublishedContentOfTheHostTenantPostgres(t *testing.T) {
	tenantA, hostA := newSitemapTenant(t)
	tenantB, hostB := newSitemapTenant(t)
	base := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	enabled := insertSitemapCategory(t, tenantA, consts.StatusEnabled)
	disabled := insertSitemapCategory(t, tenantA, consts.StatusDisabled)
	article := consts.CmsArticleType
	document := consts.CmsDocumentType
	insertSitemapContents(t, tenantA,
		sitemapContent{Type: article, Slug: "a-news-old", Status: consts.StatusEnabled, UpdatedAt: base},
		sitemapContent{Type: article, Slug: "a-news-new", Status: consts.StatusEnabled, UpdatedAt: base.Add(2 * time.Hour)},
		sitemapContent{Type: article, Slug: "a-draft", Status: 0, UpdatedAt: base.Add(5 * time.Hour)},
		sitemapContent{Type: article, Slug: "a-offline", Status: consts.StatusDisabled, UpdatedAt: base.Add(5 * time.Hour)},
		sitemapContent{Type: article, Slug: "a-deleted", Status: consts.StatusEnabled, UpdatedAt: base.Add(5 * time.Hour), Deleted: true},
		sitemapContent{Type: document, Slug: "a-doc", Status: consts.StatusEnabled, CategoryId: enabled, UpdatedAt: base.Add(time.Hour)},
		sitemapContent{Type: document, Slug: "a-doc-draft", Status: 0, CategoryId: enabled, UpdatedAt: base.Add(5 * time.Hour)},
		sitemapContent{Type: document, Slug: "a-hidden-doc", Status: consts.StatusEnabled, CategoryId: disabled, UpdatedAt: base.Add(5 * time.Hour)},
	)
	insertSitemapContents(t, tenantB,
		sitemapContent{Type: article, Slug: "b-news", Status: consts.StatusEnabled, UpdatedAt: base.Add(3 * time.Hour)},
	)

	outputA, err := New().PortalSitemap(context.Background(), strings.ToUpper(hostA)+":8443")
	if err != nil {
		t.Fatal(err)
	}
	wantA := []string{"/", "/news", "/docs", "/legal/terms", "/legal/privacy", "/news/a-news-new", "/docs/a-doc", "/news/a-news-old"}
	if got := sitemapPaths(outputA); strings.Join(got, " ") != strings.Join(wantA, " ") {
		t.Fatalf("tenant A sitemap = %v, want %v", got, wantA)
	}
	for path, want := range map[string]time.Time{
		"/news":            base.Add(2 * time.Hour),
		"/docs":            base.Add(time.Hour),
		"/news/a-news-new": base.Add(2 * time.Hour),
		"/news/a-news-old": base,
	} {
		if got := sitemapEntry(t, outputA, path).LastMod; !got.Equal(want) {
			t.Fatalf("%s lastmod = %v, want %v", path, got, want)
		}
	}
	if sitemapEntry(t, outputA, "/").LastMod != (time.Time{}) || sitemapEntry(t, outputA, "/legal/terms").LastMod.IsZero() {
		t.Fatalf("home must omit lastmod and legal pages must carry their version: %+v", outputA.Entries)
	}

	outputB, err := New().PortalSitemap(context.Background(), hostB)
	if err != nil {
		t.Fatal(err)
	}
	wantB := []string{"/", "/news", "/legal/terms", "/legal/privacy", "/news/b-news"}
	if got := sitemapPaths(outputB); strings.Join(got, " ") != strings.Join(wantB, " ") {
		t.Fatalf("tenant B sitemap = %v, want %v", got, wantB)
	}
}

// 超过上限时固定页面全部保留，内容只保留更新时间最新的部分。
func TestPortalSitemapKeepsTheNewestContentWithinTheLimitPostgres(t *testing.T) {
	tenantID, host := newSitemapTenant(t)
	base := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	var items []sitemapContent
	for i, slug := range []string{"oldest", "older", "newer", "newest"} {
		items = append(items, sitemapContent{Type: consts.CmsArticleType, Slug: slug, Status: consts.StatusEnabled, UpdatedAt: base.Add(time.Duration(i) * time.Hour)})
	}
	insertSitemapContents(t, tenantID, items...)

	output, err := New().portalSitemap(context.Background(), host, 6)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/", "/news", "/legal/terms", "/legal/privacy", "/news/newest", "/news/newer"}
	if got := sitemapPaths(output); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("truncated sitemap = %v, want %v", got, want)
	}
}

// 租户停用时门户公开接口拒绝访问，robots.txt 和 sitemap.xml 同样按“站点不存在”返回 404。
func TestPortalSiteFilesRejectDisabledTenantsPostgres(t *testing.T) {
	tenantID, host := newSitemapTenant(t)
	insertSitemapContents(t, tenantID, sitemapContent{Type: consts.CmsArticleType, Slug: "hidden", Status: consts.StatusEnabled, UpdatedAt: time.Now()})
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET status=$1 WHERE id=$2", consts.TenantStatusDisabled, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := New().PortalSiteForHost(context.Background(), host); gerror.Code(err).Code() != gcode.CodeNotFound.Code() {
		t.Fatalf("disabled tenant robots lookup error = %v, want not found", err)
	}
	if output, err := New().PortalSitemap(context.Background(), host); gerror.Code(err).Code() != gcode.CodeNotFound.Code() {
		t.Fatalf("disabled tenant sitemap = %+v, error = %v, want not found", output, err)
	}
}
