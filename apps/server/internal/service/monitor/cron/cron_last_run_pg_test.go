package cron

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	"vogo/internal/service/monitor/cron/logquery"
)

// 任务列表直接显示最近一次执行的结果，不用逐个打开日志。
func TestCronListShowsTheLatestRunPostgres(t *testing.T) {
	ctx, tenant, taskID, handler := newCronQueueFixture(t)
	insertCronLogFixture(t, ctx, tenant, taskID, handler, cronFailed)
	insertCronLogFixture(t, ctx, tenant, taskID, handler, cronSucceeded)

	var output *model.CronListOutput
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = NewCronService().List(ctx, &model.CronListInput{Page: 1, PageSize: 10})
		return err
	})
	if len(output.Items) != 1 {
		t.Fatalf("fixture tenant must have one task, got %+v", output.Items)
	}
	item := output.Items[0]
	if item.LastRunStatus == nil || *item.LastRunStatus != cronSucceeded || item.LastRunAt == nil {
		t.Fatalf("the latest run must be shown, got status=%v at=%v", item.LastRunStatus, item.LastRunAt)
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
			output, err = logquery.List(ctx, &input)
			return err
		})
		if output.Total != 2 {
			t.Fatalf("filter %+v must find both runs of the deleted task, got %d", input, output.Total)
		}
	}
}

func cronLogStatus(t *testing.T, ctx context.Context, tenant string, id int64) int {
	t.Helper()
	var status int
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.GetValue("SELECT status FROM sys_cron_log WHERE tenant_id=$1 AND id=$2", tenant, id)
		status = value.Int()
		return err
	})
	return status
}

// 只改名称、分组、排序、备注时不打断排队或运行中的执行；调度相关的内容变化才取消并重新计划。
func TestCronEditOnlyCancelsRunsWhenTheScheduleChangesPostgres(t *testing.T) {
	ctx, tenant, taskID, handler := newCronQueueFixture(t)
	queued := insertCronLogFixture(t, ctx, tenant, taskID, handler, cronQueued)
	edit := &model.CronUpdateInput{Id: taskID, CronCreateInput: model.CronCreateInput{Name: "改名", GroupName: "其他", InvokeTarget: handler, CronExpression: "* * * * * *", MisfirePolicy: 1, Concurrent: false, Status: 1, Remark: "只改备注"}}
	if err := NewCronService().Update(ctx, edit); err != nil {
		t.Fatal(err)
	}
	if status := cronLogStatus(t, ctx, tenant, queued); status != cronQueued {
		t.Fatalf("a display-only edit must keep queued runs, got status %d", status)
	}
	edit.CronExpression = "0 * * * * *"
	if err := NewCronService().Update(ctx, edit); err != nil {
		t.Fatal(err)
	}
	if status := cronLogStatus(t, ctx, tenant, queued); status != cronCancelled {
		t.Fatalf("changing the schedule must cancel queued runs, got status %d", status)
	}
}
