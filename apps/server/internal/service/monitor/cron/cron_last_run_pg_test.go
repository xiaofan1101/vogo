package cron

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
)

// 任务列表直接显示最近一次执行的结果，不用逐个打开日志。
func TestCronListShowsTheLatestRunPostgres(t *testing.T) {
	ctx, tenant, taskID, handler := newCronQueueFixture(t)
	insertCronLogFixture(t, ctx, tenant, taskID, handler, cronFailed)
	insertCronLogFixture(t, ctx, tenant, taskID, handler, cronSucceeded)

	var output *model.CronListOutput
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = Cron().List(ctx, &model.CronListInput{Page: 1, PageSize: 10})
		return err
	})
	if len(output.Items) != 1 {
		t.Fatalf("fixture tenant must have one task, got %+v", output.Items)
	}
	item := output.Items[0]
	if item.LastRunStatus == nil || *item.LastRunStatus != cronSucceeded || item.LastRunAt == "" {
		t.Fatalf("the latest run must be shown, got status=%v at=%q", item.LastRunStatus, item.LastRunAt)
	}
}

// 全部执行记录按任务名称关键字和调用目标筛选，已删除任务的日志同样能查到。
func TestCronLogsFilterByTaskNameAndInvokeTargetPostgres(t *testing.T) {
	ctx, tenant, taskID, handler := newCronQueueFixture(t)
	insertCronLogFixture(t, ctx, tenant, taskID, handler, cronFailed)
	insertCronLogFixture(t, ctx, tenant, taskID, handler, cronSucceeded)
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `UPDATE sys_cron SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2`, tenant, taskID)
		return err
	})

	for _, input := range []model.CronLogListInput{
		{TaskName: "调度", InvokeTarget: handler},
		{TaskName: "调度"},
		{InvokeTarget: handler},
	} {
		input.Page, input.PageSize, input.Status = 1, 10, -1
		var output *model.CronLogListOutput
		cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			var err error
			output, err = Cron().LogList(ctx, &input)
			return err
		})
		if output.Total != 2 {
			t.Fatalf("filter %+v must find both runs of the deleted task, got %d", input, output.Total)
		}
	}
}
