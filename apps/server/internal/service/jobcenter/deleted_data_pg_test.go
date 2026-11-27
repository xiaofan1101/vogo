package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	recycleservice "vogo/internal/service/system/recycle"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func deletedDataIDs(ctx context.Context, resource string) (map[string]bool, error) {
	list, err := recycleservice.DeletedData().List(ctx, &model.DeletedDataListInput{Resource: resource, Page: 1, PageSize: 100})
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(list.Items))
	for _, item := range list.Items {
		ids[item.Id] = true
	}
	return ids, nil
}

// insertDeletedExecutionTx 写入一条已删除的历史执行，快照部门为 deptID。
func insertDeletedExecutionTx(ctx context.Context, tx gdb.TX, jobID, environmentID, deptID int64) (int64, error) {
	id := utility.GenID()
	_, err := tx.ExecContext(ctx, `INSERT INTO job_execution
		(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,definition_snapshot,deleted_at)
		VALUES($1,'default',$2,$3,'r9b-deleted','r9b-deleted','manual',$4,'failed',jsonb_build_object('deptId',$5::text),NOW())`,
		id, jobID, environmentID, fmt.Sprintf("r9b-deleted:%d", id), fmt.Sprint(deptID))
	return id, err
}

// 修复前回收站另写了一套任务范围：部门范围是 dept_id = 0 OR dept_id IN(...)，受限用户能列出、恢复、彻底删除
// 全部数据范围管理员建的未归属部门任务，未归属部门的历史执行也可见。
func TestDeletedJobDataFollowsOnlineJobScopePostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		jobs := map[string]int64{}
		for _, item := range []struct {
			name string
			dept int64
		}{{"unassigned", 0}, {"foreign", other}, {"owned", own}, {"ownedPurge", own}} {
			id, insertErr := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, DeptID: item.dept, HandlerType: "http"})
			if insertErr != nil {
				return insertErr
			}
			jobs[item.name] = id
		}
		if err = JobCenter().JobDelete(ctx, []int64{jobs["unassigned"], jobs["foreign"], jobs["owned"], jobs["ownedPurge"]}); err != nil {
			return err
		}
		unassignedExecution, err := insertDeletedExecutionTx(ctx, tx, jobs["unassigned"], environment, 0)
		if err != nil {
			return err
		}
		ownExecution, err := insertDeletedExecutionTx(ctx, tx, jobs["owned"], environment, own)
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeDept, []string{
			"job-center:job:deleted:list", "job-center:job:deleted:restore", "job-center:job:deleted:purge",
			"job-center:execution:deleted:list",
		}); err != nil {
			return err
		}

		visible, err := deletedDataIDs(ctx, "job-center:job")
		if err != nil {
			return err
		}
		if visible[fmt.Sprint(jobs["unassigned"])] || visible[fmt.Sprint(jobs["foreign"])] {
			return fmt.Errorf("deleted job list exposed jobs outside the department scope: %v", visible)
		}
		if !visible[fmt.Sprint(jobs["owned"])] {
			return errors.New("deleted job list must still include the user's own department job")
		}
		executions, err := deletedDataIDs(ctx, "job-center:execution")
		if err != nil {
			return err
		}
		if executions[fmt.Sprint(unassignedExecution)] || !executions[fmt.Sprint(ownExecution)] {
			return fmt.Errorf("deleted execution list must follow the snapshot department scope: %v", executions)
		}
		for _, name := range []string{"unassigned", "foreign"} {
			input := &model.DeletedDataMutationInput{Resource: "job-center:job", Ids: []int64{jobs[name]}}
			if err = recycleservice.DeletedData().Restore(ctx, input); err == nil {
				return fmt.Errorf("a department-scoped user restored the %s deleted job", name)
			}
			if err = recycleservice.DeletedData().Purge(ctx, input); err == nil {
				return fmt.Errorf("a department-scoped user purged the %s deleted job", name)
			}
		}
		if err = recycleservice.DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "job-center:job", Ids: []int64{jobs["owned"]}}); err != nil {
			return fmt.Errorf("own department deleted job must stay restorable: %w", err)
		}
		if err = recycleservice.DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: "job-center:job", Ids: []int64{jobs["ownedPurge"]}}); err != nil {
			return fmt.Errorf("own department deleted job must stay purgeable: %w", err)
		}
		return nil
	})
}

// 修复前 restoreJobDependencyTx 只检查两端数据范围和环：没有脚本任务权限的人能恢复“HTTP 父任务 → 脚本子任务”的依赖，
// 再触发父任务，让脚本任务经依赖链执行（依赖触发子任务时不复核操作人）。
func TestDeletedDependencyRestoreRequiresChildScriptPermissionPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, _, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx, true)
		if err != nil {
			return err
		}
		parent, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, DeptID: own, HandlerType: "http"})
		if err != nil {
			return err
		}
		script, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, DeptID: own, HandlerType: "shell"})
		if err != nil {
			return err
		}
		dependency := utility.GenID()
		if _, err = dao.JobDependency.Ctx(ctx).TX(tx).Data(do.JobDependency{
			Id: dependency, TenantId: consts.DefaultTenantId, ParentJobId: parent, ChildJobId: script,
			Condition: "success", Status: "enabled", CreatedBy: f.Actor,
		}).Insert(); err != nil {
			return err
		}
		// 保存任务时旧依赖行被软删除，回收站里留下历史上的“父任务 → 脚本任务”依赖。
		deleted := dao.JobDependency.Ctx(ctx).TX(tx).Where(do.JobDependency{TenantId: consts.DefaultTenantId, Id: dependency})
		if _, err = deleted.Data(do.JobDependency{DeletedBy: f.Actor}).Update(); err != nil {
			return err
		}
		if _, err = deleted.Delete(); err != nil {
			return err
		}
		codes := []string{"job-center:dependency:deleted:list", "job-center:dependency:deleted:restore", "job-center:job:list"}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeDept, codes); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "job-center:dependency", Ids: []int64{dependency}}
		if err = recycleservice.DeletedData().Restore(ctx, input); err == nil {
			return errors.New("a user without script permission restored a dependency that triggers a script job")
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeDept, append(codes, "job-center:job:script")); err != nil {
			return err
		}
		if err = recycleservice.DeletedData().Restore(ctx, input); err != nil {
			return fmt.Errorf("a user with script permission must be able to restore the dependency: %w", err)
		}
		return nil
	})
}
