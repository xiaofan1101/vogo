package system

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
)

func findWorkspaceDept(depts []model.RolePermissionDept, id int64) *model.RolePermissionDept {
	for i := range depts {
		if depts[i].Id == strconv.FormatInt(id, 10) {
			return &depts[i]
		}
	}
	return nil
}

// 角色权限工作区只返回操作人数据范围内的部门，与部门列表一致；范围外部门的名称和层级不外泄。
func TestRoleWorkspaceListsOnlyDepartmentsInTheOperatorsScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		outside, outsideChild, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:role:edit"}); err != nil {
			return err
		}
		workspace, err := Role().PermissionWorkspace(ctx, 0)
		if err != nil {
			return err
		}
		for _, id := range []int64{parent, child} {
			dept := findWorkspaceDept(workspace.Departments, id)
			if dept == nil || !dept.Assignable {
				return fmt.Errorf("department %d in the operator's scope must be listed as assignable, got %+v", id, dept)
			}
		}
		for _, id := range []int64{outside, outsideChild} {
			if dept := findWorkspaceDept(workspace.Departments, id); dept != nil {
				return fmt.Errorf("department %d outside the operator's scope must not be listed, got %+v", id, dept)
			}
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit"}); err != nil {
			return err
		}
		workspace, err = Role().PermissionWorkspace(ctx, 0)
		if err != nil {
			return err
		}
		for _, id := range []int64{parent, child, outside, outsideChild} {
			if findWorkspaceDept(workspace.Departments, id) == nil {
				return fmt.Errorf("an operator with all data must see department %d", id)
			}
		}
		return nil
	})
}
