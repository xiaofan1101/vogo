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

// enterTestMaintenance 让租户进入维护（恢复数据期间只能看），测试结束后解除。
func enterTestMaintenance(t *testing.T, tenantID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, reason, task_id) VALUES ($1, 'restore', $2)`, tenantID, "1"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
	})
}

// 租户在恢复数据（维护中）时，会员门户、开放接口和后台不走请求事务的接口改数据前都要开租户事务：写请求在这里被拒（编码
// tenancy.tenant_restoring），读请求、后台任务（上下文里没有写请求标记）照常；平台租户的请求（平台管理员操作这个租户）照常；
// 别的租户不受影响。修复前没有维护状态，恢复期间这些写入会和恢复互相覆盖。
func TestTenantScopeRejectsWritesWhileTheTenantIsRestoringPostgres(t *testing.T) {
	restoring, other := pgtest.NewTenant(t), pgtest.NewTenant(t)
	enterTestMaintenance(t, restoring)
	read := context.Background()
	write := bizctx.WithValues(read, bizctx.Values{WriteRequest: true})
	platformWrite := bizctx.WithValues(write, bizctx.Values{TenantID: consts.DefaultTenantId})

	if _, err := Service().GetTenantScope(read, restoring); err != nil {
		t.Fatalf("reads and background tasks must still open the restoring tenant: %v", err)
	}
	if _, err := Service().GetTenantScope(platformWrite, restoring); err != nil {
		t.Fatalf("a platform administrator's operation on the restoring tenant must go on: %v", err)
	}
	if _, err := Service().GetTenantScope(write, other); err != nil {
		t.Fatalf("another tenant's writes must not be affected: %v", err)
	}
	entered := false
	err := Service().WithTenantContext(write, restoring, func(context.Context, gdb.TX) error {
		entered = true
		return nil
	})
	if message, _ := inputerror.Message(err); message.Key != "tenancy.tenant_restoring" || entered {
		t.Fatalf("a write to the restoring tenant must be rejected with tenancy.tenant_restoring, got %v entered=%v", err, entered)
	}
}

// 后台任务用 ListWritableTenantScopes、RestoringTenantIds、IsRestoring 跳过维护中的租户；解除维护后下一轮又能选到它。
// ListTenantScopes 不排除（接口里用它统计、核对的地方照常看到全部租户）。
func TestBackgroundTenantSelectionSkipsRestoringTenantsPostgres(t *testing.T) {
	restoring, other := pgtest.NewTenant(t), pgtest.NewTenant(t)
	ctx := context.Background()
	enterTestMaintenance(t, restoring)
	writable := scopeIds(t, true)
	if slices.Contains(writable, restoring) || !slices.Contains(writable, other) {
		t.Fatalf("background tasks must skip the restoring tenant and keep the others, got restoring=%v other=%v",
			slices.Contains(writable, restoring), slices.Contains(writable, other))
	}
	if !slices.Contains(scopeIds(t, false), restoring) {
		t.Fatal("ListTenantScopes must still list the restoring tenant")
	}
	ids, err := RestoringTenantIds(ctx)
	if err != nil || !ids[restoring] || ids[other] {
		t.Fatalf("RestoringTenantIds = %v, %v", ids, err)
	}
	if yes, err := IsRestoring(ctx, restoring); err != nil || !yes {
		t.Fatalf("IsRestoring(restoring) = %v, %v", yes, err)
	}
	state, err := Maintenance(ctx, restoring)
	if err != nil || state == nil || state.Reason != "restore" || state.TaskId != "1" {
		t.Fatalf("Maintenance(restoring) = %+v, %v", state, err)
	}
	if state, err := Maintenance(ctx, other); err != nil || state != nil {
		t.Fatalf("Maintenance(other) = %+v, %v", state, err)
	}

	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", restoring); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(scopeIds(t, true), restoring) {
		t.Fatal("the tenant must be picked again once the maintenance ends")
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
