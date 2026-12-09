// 回收站（recycle）引用了本包，恢复角色的测试只能放在外部测试包里。
package role_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/service/system/recycle"
	systemrole "vogo/internal/service/system/role"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertRoleButtons 在默认租户插入 count 个按钮并授给角色，返回按钮编号（升序）。
func insertRoleButtons(ctx context.Context, tx gdb.TX, roleID int64, count int) ([]int64, error) {
	ids := make([]int64, 0, count)
	for range count {
		id := snowflake.GenID()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("RoleRestore%d", id),
			Title: "角色恢复回归", Type: systemaccess.MenuTypeButton, AuthCode: fmt.Sprintf("test:role-restore:%d", id), Status: consts.StatusEnabled}).Insert(); err != nil {
			return nil, err
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RoleId: roleID, MenuId: id}).Insert(); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

// activeRoleBindings 读出角色当前生效（未删除）的菜单和补充部门绑定，均按编号升序。
func activeRoleBindings(ctx context.Context, tx gdb.TX, roleID int64) (menus, depts []int64, err error) {
	menuValues, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: consts.DefaultTenantId, RoleId: roleID}).
		Fields("menu_id").Order("menu_id ASC").Array()
	if err != nil {
		return nil, nil, err
	}
	deptValues, err := dao.AdminRoleDept.Ctx(ctx).TX(tx).Where(do.AdminRoleDept{TenantId: consts.DefaultTenantId, RoleId: roleID}).
		Fields("dept_id").Order("dept_id ASC").Array()
	if err != nil {
		return nil, nil, err
	}
	return gconv.Int64s(menuValues), gconv.Int64s(deptValues), nil
}

// 删除角色时，它的菜单授权（role_menu）和补充部门（role_dept）随角色记进同一删除批次、不再生效；
// 从回收站恢复角色后这些绑定一起回来，角色的权限与删除前一致。
func TestRestoredRoleGetsItsMenuAndDeptBindingsBackPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		roleID, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf, parent, child)
		if err != nil {
			return err
		}
		wantMenus, err := insertRoleButtons(ctx, tx, roleID, 2)
		if err != nil {
			return err
		}
		wantDepts := []int64{parent, child}
		slices.Sort(wantDepts)

		if err := systemrole.Role().Delete(ctx, []int64{roleID}); err != nil {
			return err
		}
		menus, depts, err := activeRoleBindings(ctx, tx, roleID)
		if err != nil {
			return err
		}
		if len(menus) != 0 || len(depts) != 0 {
			return fmt.Errorf("a deleted role's bindings must stop taking effect, got menus=%v depts=%v", menus, depts)
		}

		if err := recycle.DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:role", Ids: []int64{roleID}}); err != nil {
			return fmt.Errorf("restore the deleted role: %w", err)
		}
		if menus, depts, err = activeRoleBindings(ctx, tx, roleID); err != nil {
			return err
		}
		if !slices.Equal(menus, wantMenus) {
			return fmt.Errorf("the restored role must get its menus back: got %v, want %v", menus, wantMenus)
		}
		if !slices.Equal(depts, wantDepts) {
			return fmt.Errorf("the restored role must get its departments back: got %v, want %v", depts, wantDepts)
		}
		return nil
	})
}
