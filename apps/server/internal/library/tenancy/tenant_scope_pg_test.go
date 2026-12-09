package tenancy

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
)

// 软删除的租户（在回收站里、还没彻底清除）不能再被定位：按 ID 取租户范围、开租户事务都要报租户不存在
// （编码 tenant.not_found，接口按请求语言显示，不是通用的「系统内部错误」），列出租户范围（后台任务按它逐个租户处理）时也不能列出它。否则已删除租户的数据仍会被请求和后台任务读写。
func TestTenantScopeLocatorsExcludeSoftDeletedTenantsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := Service().GetTenantScope(ctx, tenantID); err != nil {
		t.Fatalf("an active tenant must be located: %v", err)
	}
	if !listsTenantScope(t, tenantID, false) {
		t.Fatal("an active tenant must be listed")
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET deleted_at = NOW() WHERE id = $1", tenantID); err != nil {
		t.Fatal(err)
	}

	if _, err := Service().GetTenantScope(ctx, tenantID); err == nil {
		t.Error("GetTenantScope located a soft-deleted tenant")
	} else if message, _ := inputerror.Message(err); message.Key != "tenant.not_found" {
		t.Errorf("a missing tenant must be reported as tenant.not_found, got %v", err)
	}
	entered := false
	err := Service().WithTenantContext(ctx, tenantID, func(context.Context, gdb.TX) error {
		entered = true
		return nil
	})
	if err == nil || entered {
		t.Errorf("WithTenantContext opened a transaction for a soft-deleted tenant: err=%v entered=%v", err, entered)
	}
	for _, enabledOnly := range []bool{false, true} {
		if listsTenantScope(t, tenantID, enabledOnly) {
			t.Errorf("ListTenantScopes(enabledOnly=%v) listed a soft-deleted tenant", enabledOnly)
		}
	}
}

func listsTenantScope(t *testing.T, tenantID string, enabledOnly bool) bool {
	t.Helper()
	scopes, err := Service().ListTenantScopes(context.Background(), enabledOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range scopes {
		if scope.Id == tenantID {
			return true
		}
	}
	return false
}
