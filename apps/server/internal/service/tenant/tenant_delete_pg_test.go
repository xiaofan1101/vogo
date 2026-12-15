package tenant

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// 删除已经删除的租户返回「租户不存在或已删除」，整批一条都不删，也不先排一份注定失败的删除前归档。
// 修复前先去归档，归档读不到租户而失败，报错在备份任务里经 errors.Join 合并后取不到编码，接口返回「系统内部错误」(500)，
// 备份列表里还多一条失败的删除前归档。
func TestDeletingAnAlreadyDeletedTenantIsAClientErrorPostgres(t *testing.T) {
	live, deleted := pgtest.NewTenant(t), pgtest.NewTenant(t)
	ctx := platformAdminContext()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id IN ($1,$2)", live, deleted); err != nil {
			t.Errorf("cleanup archive records: %v", err)
		}
	})
	softDeleteTenant(t, deleted)

	err := Tenant().Delete(ctx, []string{live, deleted})
	if e := bizfixture.ExpectClientError(err, "tenant.not_found_or_deleted"); e != nil {
		t.Fatal(e)
	}
	liveDeleted, err := g.DB().GetValue(ctx, "SELECT deleted_at IS NOT NULL FROM public.tenant WHERE id=$1", live)
	if err != nil {
		t.Fatal(err)
	}
	if liveDeleted.Bool() {
		t.Error("a batch with an already deleted tenant must not delete any tenant")
	}
	archives, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM public.tenant_backup_record WHERE tenant_id IN ($1,$2)", live, deleted)
	if err != nil {
		t.Fatal(err)
	}
	if archives.Int() != 0 {
		t.Errorf("a rejected delete must not create archive records, got %d", archives.Int())
	}
}
