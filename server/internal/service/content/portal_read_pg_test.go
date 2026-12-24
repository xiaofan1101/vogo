package content

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/portalread"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 官网内容查一次后留在内存里，后台保存、下线后访客立即看到新的结果，不影响别的租户。
func TestPortalContentIsCachedUntilTheTenantChangesItPostgres(t *testing.T) {
	tenant, other := bizfixture.NewCommittedTenant(t), pgtest.NewTenant(t)
	if _, ok := portalread.Version(context.Background(), tenant.ID); !ok {
		t.Skip("set VOGO_REDIS_INTEGRATION_ADDR to run the portal cache test")
	}
	tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		menu := snowflake.GenID()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: menu, TenantId: tenant.ID, Name: "DocPublish", Title: "发布文档", Type: 3, AuthCode: documentPublishPermission, Status: consts.StatusEnabled}).Insert(); err != nil {
			return err
		}
		_, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenant.ID, RoleId: tenant.AdminRole, MenuId: menu}).Insert()
		return err
	})
	s, actor := New(), tenant.ActorContext()
	category := insertPublicCategory(t, tenant.ID, 0, consts.StatusEnabled, 1)
	if err := s.DocumentCreate(actor, &model.CmsArticleCreateInput{Title: "第一版", Slug: "cached", Content: "正文", CategoryId: category, Status: consts.StatusEnabled}); err != nil {
		t.Fatal(err)
	}
	read := func(tenantID string) (*model.CmsDocumentDetailOutput, error) {
		return s.PublicDocumentDetail(context.Background(), &model.CmsDocumentDetailInput{TenantId: tenantID, Slug: "cached"})
	}
	expectTitle := func(want string) int64 {
		t.Helper()
		output, err := read(tenant.ID)
		if err != nil || output.Item.Title != want {
			t.Fatalf("document = %+v, %v, want title %q", output, err, want)
		}
		return output.Item.Id
	}
	id := expectTitle("第一版")

	// 绕过后台直接改库：还在有效期内，访客看到的是内存里的那一份，说明没有再查库。
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.cms_article SET title = '直接改库' WHERE tenant_id = $1 AND id = $2", tenant.ID, id); err != nil {
		t.Fatal(err)
	}
	expectTitle("第一版")

	if err := s.DocumentUpdate(actor, &model.CmsArticleUpdateInput{Id: id, CmsArticleCreateInput: model.CmsArticleCreateInput{Title: "第二版", Slug: "cached", Content: "正文", CategoryId: category, Status: consts.StatusEnabled}}); err != nil {
		t.Fatal(err)
	}
	expectTitle("第二版")

	if _, err := read(other); !inputerror.IsClientError(err) {
		t.Fatalf("another tenant read the document: %v", err)
	}
	if err := s.DocumentStatus(actor, []int64{id}, consts.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if output, err := read(tenant.ID); !inputerror.IsClientError(err) {
		t.Fatalf("an unpublished document is still public: %+v, %v", output, err)
	}
}
