package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	jobmodel "vogo/internal/model/jobcenter"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
)

// 修复前部门范围条件是 (dept_id = 0 OR dept_id IN(...))：任何部门范围的用户都能列出、
// 查看（含解密后的 HTTP headers/body）、启停、触发和删除未归属部门的任务。
func TestDeptScopedUserCannotReachUnassignedJobPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, _, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		unassigned, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, DeptID: 0, HandlerType: "http"})
		if err != nil {
			return err
		}
		owned, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, DeptID: own, HandlerType: "http"})
		if err != nil {
			return err
		}
		// 超级管理员先触发一次，留下未归属任务的历史执行。
		history, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: unassigned, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeDept, []string{
			"job-center:job:list", "job-center:job:edit", "job-center:job:status", "job-center:job:trigger",
			"job-center:job:delete", "job-center:execution:list",
		}); err != nil {
			return err
		}
		if _, err = JobCenter().JobDetail(ctx, unassigned); err == nil {
			return errors.New("a department-scoped user read the unassigned job's decrypted parameters")
		}
		list, err := JobCenter().JobList(ctx, jobmodel.JobListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 100}})
		if err != nil {
			return err
		}
		foundOwned := false
		for _, item := range list.Items {
			if item.Id == unassigned {
				return errors.New("job list exposed the unassigned job")
			}
			foundOwned = foundOwned || item.Id == owned
		}
		if !foundOwned {
			return errors.New("job list must still include the user's own department job")
		}
		if err = JobCenter().JobStatus(ctx, []int64{unassigned}, false); err == nil {
			return errors.New("a department-scoped user disabled the unassigned job")
		}
		if _, err = JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: unassigned, OperatorId: f.Actor}); err == nil {
			return errors.New("a department-scoped user triggered the unassigned job")
		}
		if err = JobCenter().JobDelete(ctx, []int64{unassigned}); err == nil {
			return errors.New("a department-scoped user deleted the unassigned job")
		}
		if _, err = JobCenter().ExecutionDetail(ctx, history.ExecutionId); err == nil {
			return errors.New("a department-scoped user read the unassigned job's execution")
		}
		if _, err = JobCenter().JobDetail(ctx, owned); err != nil {
			return fmt.Errorf("own department job must stay readable: %w", err)
		}
		return nil
	})
}
