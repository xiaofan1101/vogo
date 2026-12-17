package cron

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/service/monitor/cron/logquery"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestCronLogListScopesToSelectedTaskPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	now := time.Now()
	for _, item := range []struct {
		id           int64
		taskName     string
		invokeTarget string
	}{
		{snowflake.GenID(), "数据清理", "cleanup_primary"},
		{snowflake.GenID(), "数据清理归档", "cleanup_archive"},
		{snowflake.GenID(), "数据清理", "cleanup_secondary"},
	} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_cron_log
			(id, tenant_id, task_name, invoke_target, status, started_at, task_id, definition_version, trigger_kind, request_id)
			VALUES ($1, $2, $3, $4, 1, $5, $1, 1, 'manual', $6)`, item.id, tenantID, item.taskName, item.invokeTarget, now, fmt.Sprint(item.id)); err != nil {
			t.Fatal(err)
		}
	}

	var output *model.CronLogListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = logquery.List(ctx, &model.CronLogListInput{
			Page: 1, PageSize: 10, Status: -1, TaskName: "数据清理", InvokeTarget: "cleanup_primary",
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if output.Total != 1 || len(output.Items) != 1 || output.Items[0].InvokeTarget != "cleanup_primary" {
		t.Fatalf("selected task logs = %+v, total=%d; want only cleanup_primary", output.Items, output.Total)
	}
}
