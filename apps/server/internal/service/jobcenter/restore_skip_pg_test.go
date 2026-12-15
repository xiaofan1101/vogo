package jobcenter

import (
	"context"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

// 租户在恢复数据（维护中）时任务中心的调度、告警投递（activeTenantIds）和历史清理（maintenanceTenantIds）都跳过它，
// 解除维护后下一轮自动继续。
func TestJobCenterSkipsRestoringTenantsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, reason, task_id) VALUES ($1, 'member_restore', '1')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
	})
	for name, list := range map[string]func(context.Context) ([]string, error){"scheduler": activeTenantIds, "cleanup": maintenanceTenantIds} {
		tenants, err := list(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tenants, tenantID) {
			t.Errorf("the job center %s must skip the restoring tenant", name)
		}
	}
	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	if tenants, err := activeTenantIds(ctx); err != nil || !slices.Contains(tenants, tenantID) {
		t.Fatalf("the scheduler must pick the tenant again once the maintenance ends, got %v err=%v", slices.Contains(tenants, tenantID), err)
	}
}
