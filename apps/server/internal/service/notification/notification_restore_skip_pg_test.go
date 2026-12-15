package notification

import (
	"context"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

// 租户在恢复数据（维护中）时通知投递跳过它（投递要写投递记录、发到系统外），解除维护后下一轮自动继续。
func TestNotificationDeliverySkipsRestoringTenantsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, reason, task_id) VALUES ($1, 'restore', '1')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
	})
	tenants, err := activeNotificationTenants(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tenants, tenantID) {
		t.Fatal("notification delivery must skip the restoring tenant")
	}
	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	if tenants, err = activeNotificationTenants(ctx); err != nil || !slices.Contains(tenants, tenantID) {
		t.Fatalf("notification delivery must pick the tenant again once the maintenance ends, got %v err=%v", slices.Contains(tenants, tenantID), err)
	}
}
