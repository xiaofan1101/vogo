package jobcenter

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/inputerror"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
)

// 执行记录按开始时间筛选：格式不对的时间以前原样进了 SQL，PostgreSQL 报 invalid input syntax，接口是 500。
// 现在要在查库前报给人看的参数错误；页面送来的两端都包含的 RFC3339 时间照常能查。
func TestExecutionListRejectsUnparsableStartedRangePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		page := jobmodel.PageInput{Page: 1, PageSize: 20}

		_, err := Default().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: page, StartedFrom: "apisweep"})

		if _, ok := inputerror.Message(err); !ok {
			t.Fatalf("格式不对的开始时间应该是参数错误，实际是：%v", err)
		}
		if _, err = Default().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: page,
			StartedFrom: "2026-12-01T00:00:00.000Z", StartedTo: "2026-12-15T23:59:59.999999Z"}); err != nil {
			t.Fatalf("页面送来的时间范围应该能查：%v", err)
		}
		return nil
	})
}

func TestQueuedExecutionStartAndDetailPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http"})
		if err != nil {
			return err
		}
		if err = insertActiveExecutionsTx(ctx, tx, job, env, 1, 0); err != nil {
			return err
		}
		input := jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 20}, JobId: job}
		rows, err := Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if len(rows.Items) != 1 {
			t.Fatalf("排队记录未找到: %+v", rows)
		}
		if _, err = Default().ExecutionDetail(ctx, rows.Items[0].Id); err != nil {
			t.Errorf("查看详情不应依赖未使用的触发参数: %v", err)
		}
		input.StartedFrom = time.Now().Add(-time.Hour).Format(time.RFC3339)
		started, err := Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if started.Total != 0 {
			t.Fatalf("尚未开始的记录不应命中开始时间筛选: %+v", started)
		}
		return nil
	})
}

func TestManualRetryReturnsOneLinkedExecutionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http"})
		if err != nil {
			return err
		}
		trigger := jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor, RequestId: "same-request"}
		original, err := Default().Trigger(ctx, trigger)
		if err != nil {
			return err
		}
		repeated, err := Default().Trigger(ctx, trigger)
		if err != nil {
			return err
		}
		if original.Reused || !repeated.Reused || original.ExecutionId != repeated.ExecutionId {
			t.Fatal("同一请求应只创建一次")
		}
		input := jobmodel.ExecutionActionInput{Id: original.ExecutionId, OperatorId: f.Actor}
		if err = Default().ExecutionCancel(ctx, input); err != nil {
			return err
		}
		retry, err := Default().ExecutionRetry(ctx, input)
		if err != nil {
			return err
		}
		existing, err := Default().ExecutionRetry(ctx, input)
		if err != nil {
			return err
		}
		if retry.Reused || !existing.Reused || existing.ExecutionId != retry.ExecutionId || retry.ExecutionId == original.ExecutionId {
			t.Fatal("同一用户重试同一执行应返回同一条关联记录")
		}
		detail, err := Default().ExecutionDetail(ctx, existing.ExecutionId)
		if err != nil {
			return err
		}
		if detail.TriggerType != "retry" || detail.ParentExecutionId != original.ExecutionId {
			t.Fatal("重试记录未关联原执行")
		}
		return nil
	})
}

func TestQueuedExecutionsOldestFirstPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		id, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http"})
		if err != nil {
			return err
		}
		if err = insertActiveExecutionsTx(ctx, tx, id, env, 3, 0); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution SET created_at=NOW()-INTERVAL '2 days' WHERE tenant_id='default' AND id=(SELECT MIN(id) FROM job_execution WHERE tenant_id='default' AND job_id=$1)`, id); err != nil {
			return err
		}
		input := jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 1}, Status: "queued", JobId: id}
		rows, err := Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if len(rows.Items) != 1 || rows.Items[0].QueuedMs < 86400000 {
			t.Fatalf("排队应先显示跨日积压: %+v", rows.Items)
		}
		input.Status = ""
		newest, err := Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if len(newest.Items) != 1 || newest.Items[0].Id == rows.Items[0].Id {
			t.Fatal("未筛选的执行记录仍应按时间倒序")
		}
		return nil
	})
}

func TestExecutionMidnightFiltersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		id, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http"})
		if err != nil {
			return err
		}
		if err = insertActiveExecutionsTx(ctx, tx, id, env, 1, 0); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution SET created_at='2026-12-01 23:59:55+08',started_at='2026-12-02 00:00:05+08',status='running' WHERE tenant_id='default' AND job_id=$1`, id); err != nil {
			return err
		}
		midnight := "2026-12-02T00:00:00+08:00"
		input := jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 5}, JobId: id, CreatedTo: midnight, StartedFrom: midnight}
		result, err := Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if len(result.Items) != 1 || result.Items[0].QueuedMs != 10000 {
			t.Fatalf("午夜前创建、次日开始的执行等待应为 10 秒: %+v", result.Items)
		}
		input.CreatedFrom, input.CreatedTo = midnight, ""
		result, err = Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if result.Total != 0 {
			t.Fatal("创建时间不能按实际开始时间归入次日")
		}
		return nil
	})
}
