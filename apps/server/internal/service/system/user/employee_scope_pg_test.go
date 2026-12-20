package user

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// “仅本人”范围的人员列表同样包含补充部门的人员，与用户列表和部门树一致。
func TestSelfScopedEmployeeListIncludesExtraDepartmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, _, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:dept:members"}); err != nil {
			return err
		}
		if _, err := dao.AdminUserDataScope.Ctx(ctx).TX(tx).Data(do.AdminUserDataScope{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, DeptId: parent}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User}).Data(do.AdminUser{DeptId: parent}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: consts.DefaultTenantId, UserId: f.User}).Data(do.AdminEmployee{PrimaryDeptId: parent, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		items, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{DeptId: parent, Keyword: f.Username})
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.Username == f.Username {
				return nil
			}
		}
		return fmt.Errorf("an employee in the actor's extra department must be listed, got %+v", items)
	})
}

// 修改用户名撞到已有账号时提示具体原因，不能写库失败返回系统内部错误。
func TestRenamingAUserToAnExistingUsernameIsReportedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		roles, err := systemaccess.RoleIdsForUserTx(ctx, tx, consts.DefaultTenantId, f.User)
		if err != nil {
			return err
		}
		err = Default().Update(ctx, &model.UserUpdateInput{Id: f.User, UserCreateInput: model.UserCreateInput{Username: f.Username + "_actor", RealName: "改名", Status: consts.StatusEnabled, RoleIds: roles}})
		if err == nil || !strings.Contains(err.Error(), "用户名已存在") {
			return fmt.Errorf("renaming to an existing username must be reported, got %v", err)
		}
		return nil
	})
}
