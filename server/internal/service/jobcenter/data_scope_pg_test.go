package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

// 修复前部门范围条件是 (dept_id = 0 OR dept_id IN(...))：任何部门范围的用户都能列出、
// 查看（含解密后的 HTTP headers/body）、启停、触发和删除未归属部门的任务。
func TestDeptScopedUserCannotReachUnassignedJobPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, _, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx)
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
		history, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: unassigned, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{
			"job-center:job:list", "job-center:job:add", "job-center:job:edit", "job-center:job:trigger",
			"job-center:job:delete", "job-center:execution:list",
		}); err != nil {
			return err
		}
		if _, err = Default().JobDetail(ctx, unassigned); err == nil {
			return errors.New("a department-scoped user read the unassigned job's decrypted parameters")
		}
		list, err := Default().JobList(ctx, jobmodel.JobListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 100}})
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
		if err = Default().JobStatus(ctx, []int64{unassigned}, false); err == nil {
			return errors.New("a department-scoped user disabled the unassigned job")
		}
		if _, err = Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: unassigned, OperatorId: f.Actor}); err == nil {
			return errors.New("a department-scoped user triggered the unassigned job")
		}
		if err = Default().JobDelete(ctx, []int64{unassigned}); err == nil {
			return errors.New("a department-scoped user deleted the unassigned job")
		}
		if _, err = Default().ExecutionDetail(ctx, history.ExecutionId); err == nil {
			return errors.New("a department-scoped user read the unassigned job's execution")
		}
		parent, err := Default().JobDetail(ctx, owned)
		if err != nil {
			return fmt.Errorf("own department job must stay readable: %w", err)
		}

		// 创建子任务时每一个父任务都必须在部门范围内。去掉越权依赖后，同一任务应能创建并读回依赖。
		input := parent.JobCreateInput
		input.Code = fmt.Sprintf("dept-child-%d", owned)
		input.Name = "部门子任务"
		input.Dependencies = []jobmodel.JobDependencyInput{
			{JobId: owned, Condition: "success"},
			{JobId: unassigned, Condition: "failure"},
		}
		_, err = Default().JobCreate(ctx, input)
		if denied := expectPermissionDenied(err); denied != nil {
			return fmt.Errorf("creating a dependency outside the department: %w", denied)
		}
		input.Dependencies = input.Dependencies[:1]
		child, err := Default().JobCreate(ctx, input)
		if err != nil {
			return fmt.Errorf("creating a child of an own department job: %w", err)
		}
		detail, err := Default().JobDetail(ctx, child)
		if err != nil {
			return err
		}
		if detail.DeptId != own || !slices.Equal(detail.Dependencies, input.Dependencies) {
			return fmt.Errorf("created job department %d dependencies %+v, want %d %+v", detail.DeptId, detail.Dependencies, own, input.Dependencies)
		}
		return nil
	})
}
