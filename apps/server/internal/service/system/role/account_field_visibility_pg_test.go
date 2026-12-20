package role

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
)

// hideActorUsername 让操作人唯一的角色隐藏账号的用户名字段。
func hideActorUsername(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, scope int, codes []string) error {
	if err := bizfixture.SetActorPermissions(ctx, tx, f, scope, codes); err != nil {
		return err
	}
	role, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
	if err != nil {
		return err
	}
	return bizfixture.SetRoleFieldPermissions(ctx, tx, role.Int64(), "system:user.username:hidden")
}

// 部门人员列表里本地人员的用户名来自账号，同样受账号用户名字段权限控制；隐藏时也不能用关键字反查。
func TestEmployeeListHidesUsernamesTheOperatorCannotViewPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, _, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := hideActorUsername(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:members"}); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User}).Data(do.AdminUser{DeptId: parent}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: consts.DefaultTenantId, UserId: f.User}).Data(do.AdminEmployee{PrimaryDeptId: parent, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		items, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{DeptId: parent})
		if err != nil {
			return err
		}
		listed := false
		for _, item := range items {
			if item.UserId != f.User {
				continue
			}
			listed = true
			if item.Username != "" {
				return fmt.Errorf("a hidden username must not be returned by the member list, got %q", item.Username)
			}
		}
		if !listed {
			return fmt.Errorf("the member must still be listed, got %+v", items)
		}
		items, _, _, err = systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{DeptId: parent, Keyword: f.Username})
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.UserId == f.User {
				return fmt.Errorf("a hidden username must not be searchable, got %+v", item)
			}
		}
		return nil
	})
}

// 角色数据范围预览返回的账号名同样受账号用户名字段权限控制。
func TestScopePreviewHidesUsernamesTheOperatorCannotViewPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := hideActorUsername(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit"}); err != nil {
			return err
		}
		preview, err := New().ScopePreview(ctx, model.RoleScopePreviewInput{UserId: f.User, DataScope: systemaccess.DataScopeSelf})
		if err != nil {
			return err
		}
		if preview.Account != "" {
			return fmt.Errorf("a hidden username must not be returned by the scope preview, got %q", preview.Account)
		}
		role, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, role.Int64()); err != nil {
			return err
		}
		preview, err = New().ScopePreview(ctx, model.RoleScopePreviewInput{UserId: f.User, DataScope: systemaccess.DataScopeSelf})
		if err != nil {
			return err
		}
		if preview.Account != f.Username {
			return fmt.Errorf("a visible username must still be returned, got %q", preview.Account)
		}
		return nil
	})
}
