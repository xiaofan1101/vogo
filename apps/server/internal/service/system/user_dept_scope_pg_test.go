package system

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
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func TestUserEditKeepsDepartmentWithinDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other := utility.GenID(), utility.GenID()
		for _, id := range []int64{own, other} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("范围部门%d", id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Data(do.AdminUser{DeptId: own}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDept, []string{"system:user:list", "system:user:add", "system:user:edit"}); err != nil {
			return err
		}
		name := fmt.Sprintf("scope_user_%d", own)
		err := User().Edit(ctx, &model.UserEditInput{Username: name + "_x", Password: "ScopeUser-9274!", RealName: "范围外", Status: 1, DeptId: other})
		if err == nil || !strings.Contains(err.Error(), "无部门数据权限") {
			t.Fatalf("a manager limited to their department must not create users elsewhere, got %v", err)
		}
		if err := User().Edit(ctx, &model.UserEditInput{Username: name, Password: "ScopeUser-9274!", RealName: "范围内", Status: 1, DeptId: own}); err != nil {
			return err
		}
		created, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name}).Fields("id").Value()
		if err != nil {
			return err
		}
		err = User().Edit(ctx, &model.UserEditInput{Id: created.Int64(), Username: name, RealName: "范围内", Status: 1, DeptId: other})
		if err == nil || !strings.Contains(err.Error(), "无部门数据权限") {
			t.Fatalf("a manager limited to their department must not move users elsewhere, got %v", err)
		}
		return nil
	})
}
