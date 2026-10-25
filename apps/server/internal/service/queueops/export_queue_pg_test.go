package queueops

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func TestExportQueueShowsOnlyOwnTasksPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	owner, other := utility.GenID(), utility.GenID()
	for _, createdBy := range []int64{owner, other} {
		id := utility.GenID()
		if _, err := g.DB().Exec(context.Background(),
			`INSERT INTO shared.sys_export_task (id, tenant_id, export_type, status, created_by) VALUES ($1, $2, 'user', 'failed', $3)`,
			id, tenantID, createdBy); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE id=$1", id) })
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: owner})

	list, err := QueueOps().List(ctx, &model.QueueListInput{Queue: QueueExport, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("export queue must list only the current user's tasks, got total=%d items=%d", list.Total, len(list.Items))
	}
	stats, err := QueueOps().queueStats(ctx, QueueExport)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Total != 1 || stats.Failed != 1 {
		t.Fatalf("export queue overview must count only the current user's tasks, got %+v", stats)
	}
}
