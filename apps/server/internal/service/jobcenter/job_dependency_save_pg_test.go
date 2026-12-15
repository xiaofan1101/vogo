package jobcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
)

// 保存任务时依赖整体替换：提交的依赖按顺序写入；换一组依赖再保存，旧依赖全部移进回收站并记下删除人，只剩新的一组。
// 任务详情读出的依赖就是最后保存的那一组，编辑页再保存时不会把删掉的依赖带回来。
func TestJobSaveReplacesTheWholeDependencySetPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		var jobs [3]int64
		for index := range jobs {
			if jobs[index], err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"}); err != nil {
				return err
			}
		}
		parentA, parentB, child := jobs[0], jobs[1], jobs[2]
		save := func(dependencies []jobmodel.JobDependencyInput) error {
			detail, err := JobCenter().JobDetail(ctx, child)
			if err != nil {
				return err
			}
			input := detail.JobSaveInput
			input.Dependencies = dependencies
			_, err = JobCenter().JobSave(ctx, input)
			return err
		}
		expectDependencies := func(want []jobmodel.JobDependencyInput) error {
			var rows []entity.JobDependency
			if err := dao.JobDependency.Ctx(ctx).TX(tx).Where(do.JobDependency{TenantId: consts.DefaultTenantId, ChildJobId: child}).
				Order("sort ASC").Scan(&rows); err != nil {
				return err
			}
			got := make([]jobmodel.JobDependencyInput, 0, len(rows))
			for index, row := range rows {
				if row.Sort != index || row.Status != jobmodel.StatusEnabled || row.CreatedBy != f.Actor {
					return fmt.Errorf("dependency %d must be enabled, kept in submitted order and attributed to the editor, got %+v", index, row)
				}
				got = append(got, jobmodel.JobDependencyInput{JobId: row.ParentJobId, Condition: row.Condition})
			}
			if !slices.Equal(got, want) {
				return fmt.Errorf("stored dependencies = %+v, want %+v", got, want)
			}
			detail, err := JobCenter().JobDetail(ctx, child)
			if err != nil {
				return err
			}
			if !slices.Equal(detail.Dependencies, want) {
				return fmt.Errorf("job detail dependencies = %+v, want %+v", detail.Dependencies, want)
			}
			return nil
		}

		initial := []jobmodel.JobDependencyInput{{JobId: parentA, Condition: "success"}, {JobId: parentB, Condition: "failure"}}
		if err = save(initial); err != nil {
			return err
		}
		if err = expectDependencies(initial); err != nil {
			return err
		}
		replacement := []jobmodel.JobDependencyInput{{JobId: parentB, Condition: "completed"}}
		if err = save(replacement); err != nil {
			return err
		}
		if err = expectDependencies(replacement); err != nil {
			return err
		}
		var removed []entity.JobDependency
		if err = dao.JobDependency.Ctx(ctx).TX(tx).Unscoped().Where(do.JobDependency{TenantId: consts.DefaultTenantId, ChildJobId: child}).
			WhereNotNull("deleted_at").Scan(&removed); err != nil {
			return err
		}
		if len(removed) != len(initial) {
			return fmt.Errorf("the replaced dependencies must move to the recycle bin, got %d deleted rows", len(removed))
		}
		for _, row := range removed {
			if row.DeletedBy != f.Actor {
				return fmt.Errorf("a replaced dependency must record who removed it, got %+v", row)
			}
		}
		return nil
	})
}
