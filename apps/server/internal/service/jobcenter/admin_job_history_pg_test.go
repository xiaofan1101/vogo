package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 任务列表的最近状态取最后创建的那次，最近成功时间取成功记录里最晚结束的那次（先创建的可能后结束）；两者都只看当前账号按执行快照
// 能看到的记录，不能因为任务本身可见就带出别的部门的执行结果。
func TestJobListHistoryUsesVisibleExecutionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, DeptID: own, HandlerType: "http"})
		if err != nil {
			return err
		}
		idle, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, DeptID: own, HandlerType: "http"})
		if err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Second)
		for _, run := range []struct {
			created, finished time.Duration
			status            string
			dept              int64
		}{
			{-5 * time.Hour, -time.Hour, "succeeded", own}, // 先创建、后结束
			{-4 * time.Hour, -3 * time.Hour, "succeeded", own},
			{-2 * time.Hour, -90 * time.Minute, "failed", own},
			{-30 * time.Minute, -10 * time.Minute, "succeeded", other},
		} {
			id := snowflake.GenID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO job_execution
				(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,definition_snapshot,created_at,finished_at)
				VALUES ($1,'default',$2,$3,'history','history','manual',$4,$5,jsonb_build_object('deptId',$6::text),$7,$8)`,
				id, job, env, fmt.Sprintf("history:%d", id), run.status, fmt.Sprint(run.dept), now.Add(run.created), now.Add(run.finished)); err != nil {
				return err
			}
		}
		check := func(scope int, status string, success time.Duration) error {
			if err := bizfixture.SetActorPermissions(ctx, tx, f, scope, []string{"job-center:job:list", "job-center:execution:list"}); err != nil {
				return err
			}
			list, err := Default().JobList(ctx, jobmodel.JobListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 20}, EnvironmentId: env})
			if err != nil {
				return err
			}
			if len(list.Items) != 2 {
				return fmt.Errorf("scope %d: listed %d jobs, want 2", scope, len(list.Items))
			}
			for _, item := range list.Items {
				if item.Id == idle {
					if item.LastExecutionStatus != "" || item.LastSuccessAt != nil {
						return fmt.Errorf("scope %d: a job that never ran shows %q, %v", scope, item.LastExecutionStatus, item.LastSuccessAt)
					}
					continue
				}
				if item.LastExecutionStatus != status || item.LastSuccessAt == nil || !item.LastSuccessAt.Time.Equal(now.Add(success)) {
					return fmt.Errorf("scope %d: last status %q, last success %v; want %q, %v", scope, item.LastExecutionStatus, item.LastSuccessAt, status, now.Add(success))
				}
			}
			return nil
		}
		if err := check(systemaccess.DataScopeAll, "succeeded", -10*time.Minute); err != nil {
			return err
		}
		return check(systemaccess.DataScopeDept, "failed", -time.Hour)
	})
}
