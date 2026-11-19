package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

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
		// 负数 id 不能被当成新建绕过部门范围、字段权限和密码必填检查；操作人字段全可编辑时也一样。
		if err := setActorUserFieldsEditable(ctx, tx, f.Actor); err != nil {
			return err
		}
		err = User().Edit(ctx, &model.UserEditInput{Id: -1, Username: name + "_neg", Password: "ScopeUser-9274!", RealName: "范围外", Status: 1, DeptId: other})
		if err == nil {
			return fmt.Errorf("a negative user id must be rejected instead of creating a user outside the data scope")
		}
		if n, countErr := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name + "_neg"}).Count(); countErr != nil || n != 0 {
			return fmt.Errorf("a negative user id must not create an account, count=%d err=%v", n, countErr)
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

func setActorUserFieldsEditable(ctx context.Context, tx gdb.TX, actor int64) error {
	permissions := []string{}
	for _, resource := range fieldPermissionCatalog {
		if resource.Code != "system:user" {
			continue
		}
		for _, field := range resource.Fields {
			permissions = append(permissions, resource.Code+"."+field.Code+":"+fieldPermissionEditable)
		}
	}
	roleIDs, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: actor}).Fields("role_id").Array()
	if err != nil {
		return err
	}
	_, err = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", roleIDs).Data(do.AdminRole{FieldPermissions: gjson.New(permissions)}).Update()
	return err
}
