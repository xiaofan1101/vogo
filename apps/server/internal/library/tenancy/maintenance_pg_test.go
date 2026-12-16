package tenancy

import (
	"context"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
)

// enterTestMaintenance 让租户进入维护（维护期间只能看），测试结束后解除。
func enterTestMaintenance(t *testing.T, tenantID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
	})
}

// 租户在维护中时，会员门户、开放接口和后台不走请求事务的接口改数据前都要开租户事务：写请求在这里被拒（编码
// tenancy.tenant_in_maintenance），读请求、后台任务（上下文里没有写请求标记）照常；平台租户的请求（平台管理员操作这个租户）照常；
// 别的租户不受影响。修复前没有维护状态，恢复期间这些写入会和恢复互相覆盖。
func TestTenantScopeRejectsWritesWhileTheTenantIsInMaintenancePostgres(t *testing.T) {
	inMaintenance, other := pgtest.NewTenant(t), pgtest.NewTenant(t)
	enterTestMaintenance(t, inMaintenance)
	read := context.Background()
	write := bizctx.WithValues(read, bizctx.Values{WriteRequest: true})
	platformWrite := bizctx.WithValues(write, bizctx.Values{TenantID: consts.DefaultTenantId})

	if _, err := Service().GetTenantScope(read, inMaintenance); err != nil {
		t.Fatalf("reads and background tasks must still open the tenant in maintenance: %v", err)
	}
	if _, err := Service().GetTenantScope(platformWrite, inMaintenance); err != nil {
		t.Fatalf("a platform administrator's operation on the tenant in maintenance must go on: %v", err)
	}
	if _, err := Service().GetTenantScope(write, other); err != nil {
		t.Fatalf("another tenant's writes must not be affected: %v", err)
	}
	entered := false
	err := Service().WithTenantContext(write, inMaintenance, func(context.Context, gdb.TX) error {
		entered = true
		return nil
	})
	if message, _ := inputerror.Message(err); message.Key != "tenancy.tenant_in_maintenance" || entered {
		t.Fatalf("a write to the tenant in maintenance must be rejected with tenancy.tenant_in_maintenance, got %v entered=%v", err, entered)
	}
}

// 后台任务用 ListWritableTenantScopes、LoadMaintenanceTenants、InMaintenance 跳过维护中的租户；解除维护后下一轮又能选到它。
// ListTenantScopes 不排除（接口里用它统计、核对的地方照常看到全部租户）。
func TestBackgroundTenantSelectionSkipsTenantsInMaintenancePostgres(t *testing.T) {
	inMaintenance, other := pgtest.NewTenant(t), pgtest.NewTenant(t)
	ctx := context.Background()
	enterTestMaintenance(t, inMaintenance)
	writable := scopeIds(t, true)
	if slices.Contains(writable, inMaintenance) || !slices.Contains(writable, other) {
		t.Fatalf("background tasks must skip the tenant in maintenance and keep the others, got inMaintenance=%v other=%v",
			slices.Contains(writable, inMaintenance), slices.Contains(writable, other))
	}
	if !slices.Contains(scopeIds(t, false), inMaintenance) {
		t.Fatal("ListTenantScopes must still list the tenant in maintenance")
	}
	tenants, err := LoadMaintenanceTenants(ctx)
	if err != nil || !tenants.Has(inMaintenance) || tenants.Has(other) {
		t.Fatalf("LoadMaintenanceTenants = %+v, %v", tenants, err)
	}
	if yes, err := InMaintenance(ctx, inMaintenance); err != nil || !yes {
		t.Fatalf("InMaintenance(inMaintenance) = %v, %v", yes, err)
	}
	state, err := Maintenance(ctx, inMaintenance)
	if err != nil || state == nil || state.Platform || state.StartedByName != "admin" || state.StartedAt == nil {
		t.Fatalf("Maintenance(inMaintenance) = %+v, %v", state, err)
	}
	if state, err := Maintenance(ctx, other); err != nil || state != nil {
		t.Fatalf("Maintenance(other) = %+v, %v", state, err)
	}

	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", inMaintenance); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(scopeIds(t, true), inMaintenance) {
		t.Fatal("the tenant must be picked again once the maintenance ends")
	}
}

// 平台整体维护：平台租户以外的全部租户都算维护中（后台任务跳过、页面初始化显示平台维护），平台租户照常。
func TestPlatformMaintenanceCoversEveryTenantButThePlatformPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.platform_maintenance (id, started_by_name) VALUES (true, 'admin')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), `DELETE FROM public.platform_maintenance`); err != nil {
			t.Errorf("end platform maintenance: %v", err)
		}
	})
	tenants, err := LoadMaintenanceTenants(ctx)
	if err != nil || !tenants.Has(tenantID) || tenants.Has(consts.DefaultTenantId) {
		t.Fatalf("LoadMaintenanceTenants = %+v, %v", tenants, err)
	}
	writable := scopeIds(t, true)
	if slices.Contains(writable, tenantID) || !slices.Contains(writable, consts.DefaultTenantId) {
		t.Fatal("background tasks must skip every tenant but the platform during platform maintenance")
	}
	if state, err := Maintenance(ctx, tenantID); err != nil || state == nil || !state.Platform {
		t.Fatalf("Maintenance(tenant) = %+v, %v", state, err)
	}
	if state, err := Maintenance(ctx, consts.DefaultTenantId); err != nil || state != nil {
		t.Fatalf("the platform tenant must stay writable, got %+v, %v", state, err)
	}
}

func scopeIds(t *testing.T, writable bool) []string {
	t.Helper()
	list := Service().ListTenantScopes
	if writable {
		list = Service().ListWritableTenantScopes
	}
	scopes, err := list(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		ids = append(ids, scope.Id)
	}
	return ids
}
