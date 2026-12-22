package flowcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 流程巡检每分钟从游标之后取一批启用的租户逐个巡检（这里看保留期清理：二十年前结束的流程实例被删掉），停用的租户
// 跳过，返回这批最后一个租户作为下一次的游标；游标之后没有租户时返回空游标，下一轮从头开始。防的是游标不前进
// （总巡检同一批租户）、走到末尾不回头（之后再也不巡检），或巡检了停用的租户。
func TestFlowMaintenanceWalksEnabledTenantsInBatchesPostgres(t *testing.T) {
	first, second, disabled := pgtest.NewTenant(t), pgtest.NewTenant(t), pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET status=2 WHERE id=$1", disabled); err != nil {
		t.Fatal(err)
	}
	expired := map[string]int64{}
	for _, tenant := range []string{first, second, disabled} {
		id := snowflake.GenID()
		expired[tenant] = id
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.flow_instance (id, tenant_id, definition_id, version_id, version, flow_name, number, title,
			initiator_id, initiator_name, request_key, request_hash, status, form_data, config_snapshot, ended_at)
			VALUES ($1, $2, 1, 1, 1, '巡检', $3, '已结束的流程', 1, '发起人', $3, 'hash', 'approved', '{}', '{}', NOW() - INTERVAL '20 years')`,
			id, tenant, fmt.Sprintf("FLOW-%d", id)); err != nil {
			t.Fatal(err)
		}
	}
	// 紧挨在 first 前面的游标：first 的最后一位减一，两者之间放不下任何合法的租户号。
	cursor := first[:len(first)-1] + string(first[len(first)-1]-1)
	next := maintainNextTenants(ctx, cursor)
	if next < second {
		t.Fatalf("the next cursor %q must be the last tenant of the batch, at or after %q", next, second)
	}
	for tenant, id := range expired {
		remaining, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.flow_instance WHERE tenant_id=$1 AND id=$2", tenant, id)
		if err != nil {
			t.Fatal(err)
		}
		if wantKept := tenant == disabled; (remaining.Int() == 1) != wantKept {
			t.Fatalf("tenant %s kept=%v the expired instance after one round, want kept=%v", tenant, remaining.Int() == 1, wantKept)
		}
	}

	last, err := g.DB().GetValue(ctx, "SELECT MAX(id) FROM public.tenant WHERE status=1")
	if err != nil {
		t.Fatal(err)
	}
	if wrapped := maintainNextTenants(ctx, last.String()); wrapped != "" {
		t.Fatalf("after the last tenant the cursor must wrap to the start, got %q", wrapped)
	}
}

// 每天的流程历史清理和每分钟的巡检一样跳过维护中的租户：租户恢复数据期间不能删它的流程记录。
func TestFlowHistoryCleanupSkipsTenantsInMaintenancePostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.flow_instance (id, tenant_id, definition_id, version_id, version, flow_name, number, title,
		initiator_id, initiator_name, request_key, request_hash, status, form_data, config_snapshot, ended_at)
		VALUES ($1, $2, 1, 1, 1, '巡检', $3, '已结束的流程', 1, '发起人', $3, 'hash', 'approved', '{}', '{}', NOW() - INTERVAL '20 years')`,
		id, tenant, fmt.Sprintf("FLOW-%d", id)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, tenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), `DELETE FROM public.tenant_maintenance WHERE tenant_id=$1`, tenant); err != nil {
			t.Error(err)
		}
	})
	var run func(context.Context) error
	for _, cleanup := range cleanupcatalog.All() {
		if cleanup.Name == "flow:history" {
			run = cleanup.Run
		}
	}
	if run == nil {
		t.Fatal("flow:history cleanup is not registered")
	}
	if err := run(ctx); err != nil {
		t.Fatal(err)
	}
	remaining, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.flow_instance WHERE tenant_id=$1 AND id=$2", tenant, id)
	if err != nil {
		t.Fatal(err)
	}
	if remaining.Int() != 1 {
		t.Fatal("the cleanup deleted a flow instance of a tenant in maintenance")
	}
}
