package role

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func findPermissionDept(depts []model.RolePermissionDept, id int64) *model.RolePermissionDept {
	for i := range depts {
		if depts[i].Id == strconv.FormatInt(id, 10) {
			return &depts[i]
		}
	}
	return nil
}

// 角色授权的部门按上级分批取，只给操作人数据范围内的部门：受限的管理员从自己的范围开始展开，范围外部门的名称和层级不外泄；
// 部门连同全部下级都在范围内才能授出，与保存时的校验一致。
func TestRolePermissionDepartmentsFollowTheOperatorsScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		grandchild := snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: grandchild, TenantId: consts.DefaultTenantId, Pid: child, Level: 3, TreePath: fmt.Sprintf("0/%d/%d/", parent, child), Name: fmt.Sprintf("授权孙部门%d", grandchild), Status: 1}).Insert(); err != nil {
			return err
		}
		outside, outsideChild, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, child); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:role:edit"}); err != nil {
			return err
		}
		// 「本部门」只含 child 自己：child 当作顶层，它的下级不在范围内，所以 child 不能授出、也没有可见下级。
		roots, err := New().PermissionDepartments(ctx, model.DeptListInput{})
		if err != nil {
			return err
		}
		own := findPermissionDept(roots.Items, child)
		if own == nil || own.Assignable || own.HasChildren || findPermissionDept(roots.Items, parent) != nil {
			return fmt.Errorf("a department-only operator must see only its own department as an unassignable root, got %+v", roots.Items)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:role:edit"}); err != nil {
			return err
		}
		roots, err = New().PermissionDepartments(ctx, model.DeptListInput{})
		if err != nil {
			return err
		}
		own = findPermissionDept(roots.Items, child)
		if own == nil || !own.Assignable || !own.HasChildren || len(roots.Items) != 1 {
			return fmt.Errorf("the scope root must be the only assignable root with children, got %+v", roots.Items)
		}
		children, err := New().PermissionDepartments(ctx, model.DeptListInput{Pid: child})
		if err != nil {
			return err
		}
		if dept := findPermissionDept(children.Items, grandchild); dept == nil || !dept.Assignable || children.Total != 1 {
			return fmt.Errorf("expanding the scope root must list its child, got %+v", children)
		}
		echoed, err := New().PermissionDepartments(ctx, model.DeptListInput{Ids: []int64{grandchild, outside, outsideChild, parent}})
		if err != nil {
			return err
		}
		if len(echoed.Items) != 1 || len(echoed.Items[0].TreePath) != 1 || echoed.Items[0].TreePath[0].Id != strconv.FormatInt(child, 10) {
			return fmt.Errorf("echoing must return only visible departments with their visible ancestors, got %+v", echoed.Items)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit"}); err != nil {
			return err
		}
		found, err := New().PermissionDepartments(ctx, model.DeptListInput{Keyword: fmt.Sprintf("授权孙部门%d", grandchild)})
		if err != nil {
			return err
		}
		if dept := findPermissionDept(found.Items, grandchild); dept == nil || !dept.Assignable || len(dept.TreePath) != 2 || dept.TreePath[0].Id != strconv.FormatInt(parent, 10) {
			return fmt.Errorf("an operator with all data must find the department with its full path, got %+v", found.Items)
		}
		return nil
	})
}
