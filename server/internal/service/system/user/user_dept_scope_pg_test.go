package user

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
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestUserEditKeepsDepartmentWithinDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{own, other} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("范围部门%d", id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Data(do.AdminUser{DeptId: own}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:user:list", "system:user:add", "system:user:edit"}); err != nil {
			return err
		}
		name := fmt.Sprintf("scope_user_%d", own)
		err := Default().Create(ctx, &model.UserCreateInput{Username: name + "_x", Password: "ScopeUser-9274!", RealName: "范围外", Status: 1, DeptId: other})
		if err == nil || !strings.Contains(err.Error(), "无部门数据权限") {
			t.Fatalf("a manager limited to their department must not create users elsewhere, got %v", err)
		}
		// 负数 id 不能被当成新建绕过部门范围、字段权限和密码必填检查；操作人字段全可编辑时也一样。
		if err := setActorUserFieldsEditable(ctx, tx, f.Actor); err != nil {
			return err
		}
		err = Default().Update(ctx, &model.UserUpdateInput{Id: -1, UserCreateInput: model.UserCreateInput{Username: name + "_neg", Password: "ScopeUser-9274!", RealName: "范围外", Status: 1, DeptId: other}})
		if err == nil {
			return fmt.Errorf("a negative user id must be rejected instead of creating a user outside the data scope")
		}
		if n, countErr := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name + "_neg"}).Count(); countErr != nil || n != 0 {
			return fmt.Errorf("a negative user id must not create an account, count=%d err=%v", n, countErr)
		}
		if err := Default().Create(ctx, &model.UserCreateInput{Username: name, Password: "ScopeUser-9274!", RealName: "范围内", Status: 1, DeptId: own}); err != nil {
			return err
		}
		created, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name}).Fields("id").Value()
		if err != nil {
			return err
		}
		err = Default().Update(ctx, &model.UserUpdateInput{Id: created.Int64(), UserCreateInput: model.UserCreateInput{Username: name, RealName: "范围内", Status: 1, DeptId: other}})
		if err == nil || !strings.Contains(err.Error(), "无部门数据权限") {
			t.Fatalf("a manager limited to their department must not move users elsewhere, got %v", err)
		}
		return nil
	})
}

// 所属部门为 0 表示未分配部门，不在任何部门范围里：只有全部数据范围的管理员能把账号放进去，否则账号脱离操作人
// 和上级的部门管辖；负数不是有效部门，一律拒绝。新建、编辑、批量调部门都一样。
func TestUnassignedAndNegativeDepartmentsNeedTheWholeDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own := snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: own, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("范围部门%d", own), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Data(do.AdminUser{DeptId: own}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:user:list", "system:user:add", "system:user:edit"}); err != nil {
			return err
		}
		if err := setActorUserFieldsEditable(ctx, tx, f.Actor); err != nil {
			return err
		}
		name := fmt.Sprintf("unassigned_%d", own)
		if err := Default().Create(ctx, &model.UserCreateInput{Username: name, Password: "ScopeUser-9274!", RealName: "范围内", Status: 1, DeptId: own}); err != nil {
			return err
		}
		created, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name}).Fields("id").Value()
		if err != nil {
			return err
		}
		for _, deptId := range []int64{0, -1} {
			attempts := map[string]func() error{
				"create": func() error {
					return Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("%s_%d", name, -deptId), Password: "ScopeUser-9274!", RealName: "范围外", Status: 1, DeptId: deptId})
				},
				"edit": func() error {
					return Default().Update(ctx, &model.UserUpdateInput{Id: created.Int64(), UserCreateInput: model.UserCreateInput{Username: name, RealName: "范围内", Status: 1, DeptId: deptId}})
				},
				"batch": func() error { return Default().SetDept(ctx, []int64{created.Int64()}, deptId) },
			}
			for action, attempt := range attempts {
				if err := attempt(); err == nil {
					return fmt.Errorf("%s with department %d must be rejected for a department-scoped manager", action, deptId)
				}
			}
		}
		current, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: created.Int64()}).Fields("dept_id").Value()
		if err != nil || current.Int64() != own {
			return fmt.Errorf("the account must stay in its department, dept=%v err=%v", current, err)
		}
		// 全部数据范围的管理员可以把账号设为未分配部门，负数仍然拒绝。
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:add", "system:user:edit"}); err != nil {
			return err
		}
		if err := setActorUserFieldsEditable(ctx, tx, f.Actor); err != nil {
			return err
		}
		if err := Default().SetDept(ctx, []int64{created.Int64()}, 0); err != nil {
			return fmt.Errorf("a manager with the whole data scope must unassign the department, got %v", err)
		}
		if err := Default().Create(ctx, &model.UserCreateInput{Username: name + "_all", Password: "ScopeUser-9274!", RealName: "未分配", Status: 1, DeptId: -1}); err == nil {
			return fmt.Errorf("a negative department must be rejected even with the whole data scope")
		}
		return nil
	})
}

func setActorUserFieldsEditable(ctx context.Context, tx gdb.TX, actor int64) error {
	permissions := []string{}
	for _, resource := range systemaccess.FieldPermissionResources {
		if resource.Code != "system:user" {
			continue
		}
		for _, field := range resource.Fields {
			permissions = append(permissions, resource.Code+"."+field.Code+":"+systemaccess.FieldPermissionEditable)
		}
	}
	roleIDs, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: actor}).Fields("role_id").Array()
	if err != nil {
		return err
	}
	_, err = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", roleIDs).Data(do.AdminRole{FieldPermissions: gjson.New(permissions)}).Update()
	return err
}
