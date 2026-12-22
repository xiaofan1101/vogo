package jobcenter

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

func TestOverviewAgentAndFailureCountsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		before, err := Default().Overview(ctx)
		if err != nil {
			return err
		}
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		for _, age := range []time.Duration{0, 48 * time.Hour} {
			if _, err = insertTaskAgentTx(ctx, tx, env, []string{"http"}, time.Now().Add(-age)); err != nil {
				return err
			}
		}
		for _, status := range []string{"failed", "timed_out"} {
			job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http"})
			if err != nil {
				return err
			}
			if err = insertActiveExecutionsTx(ctx, tx, job, env, 1, 0); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE job_execution SET status=$1 WHERE tenant_id='default' AND job_id=$2", status, job); err != nil {
				return err
			}
		}
		after, err := Default().Overview(ctx)
		if err != nil {
			return err
		}
		if after.AgentCount-before.AgentCount != 2 || after.OnlineAgentCount-before.OnlineAgentCount != 1 {
			t.Errorf("同环境按心跳统计一次: %+v -> %+v", before, after)
		}
		if after.TodayTimedOutCount-before.TodayTimedOutCount != 1 || len(after.FailureRanking) != 2 {
			t.Errorf("异常排行缺少超时或失败: %+v", after.FailureRanking)
		}
		page := jobmodel.PageInput{Page: 1, PageSize: 20}
		input := jobmodel.ExecutionListInput{PageInput: page, Status: "abnormal", CreatedFrom: after.TodayFrom, CreatedTo: after.TodayTo}
		records, err := Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if records.Total != 2 {
			t.Fatalf("概览与列表数量不符: %d", records.Total)
		}
		input.ExecutionId = records.Items[0].Id
		one, err := Default().ExecutionList(ctx, input)
		if err != nil {
			return err
		}
		if one.Total != 1 || one.Items[0].Id != input.ExecutionId || !one.Items[0].CanRetry {
			t.Fatalf("精确搜索或重试条件不正确: %+v", one)
		}
		if after.TodayFailedCount-before.TodayFailedCount != 1 {
			t.Errorf("失败不应包含超时: %+v -> %+v", before, after)
		}
		return nil
	})
}

func TestJobHistoryRequiresExecutionListPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http"})
		if err != nil {
			return err
		}
		if err = insertActiveExecutionsTx(ctx, tx, job, env, 2, 0); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution SET status=CASE WHEN id=(SELECT MIN(id) FROM job_execution WHERE tenant_id='default' AND job_id=$1) THEN 'succeeded' ELSE 'failed' END, finished_at=NOW() WHERE tenant_id='default' AND job_id=$1`, job); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET schedule_issue='quota',schedule_issue_at=NOW() WHERE tenant_id='default' AND id=$1`, job); err != nil {
			return err
		}
		input := jobmodel.JobListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 20}, EnvironmentId: env}
		rows, err := Default().JobList(ctx, input)
		if err != nil {
			return err
		}
		if len(rows.Items) != 1 || rows.Items[0].LastExecutionStatus != "failed" || rows.Items[0].LastSuccessAt == nil || rows.Items[0].ScheduleIssue != "quota" || rows.Items[0].ScheduleIssueAt == nil {
			t.Fatalf("最新结果与最近成功时间应分别读取: %+v", rows.Items)
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"job-center:job:list", "job-center:overview:view"}); err != nil {
			return err
		}
		rows, err = Default().JobList(ctx, input)
		if err != nil {
			return err
		}
		overview, err := Default().Overview(ctx)
		if err != nil {
			return err
		}
		if len(rows.Items) != 1 || rows.Items[0].LastExecutionStatus != "" || rows.Items[0].LastSuccessAt != nil || rows.Items[0].ScheduleIssue != "" || rows.Items[0].ScheduleIssueAt != nil || len(overview.FailureRanking) != 0 {
			t.Fatal("没有执行权限的账号不应收到按任务的执行记录")
		}
		return nil
	})
}

func TestOverviewOnlyCountsAgentsInVisibleEnvironmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"job-center:overview:view"}); err != nil {
			return err
		}
		for i, dept := range []int64{other, own} {
			env, err := insertTaskEnvironmentTx(ctx, tx)
			if err != nil {
				return err
			}
			if _, err = insertTaskAgentTx(ctx, tx, env, []string{"http"}, time.Now()); err != nil {
				return err
			}
			if _, err = insertTestJobTx(ctx, tx, testJob{DeptID: dept, EnvironmentID: env, HandlerType: "http"}); err != nil {
				return err
			}
			got, err := Default().Overview(ctx)
			if err != nil {
				return err
			}
			if got.AgentCount != i || got.OnlineAgentCount != i || got.JobCount != i {
				t.Fatalf("部门范围内应有 %d 个任务和节点，实际 %+v", i, got)
			}
		}
		return nil
	})
}
