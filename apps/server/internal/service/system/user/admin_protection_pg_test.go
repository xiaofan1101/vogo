package user

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	systemidentity "vogo/internal/service/system/identity"
	systemrole "vogo/internal/service/system/role"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func expectNoPermission(err error, action string) error {
	if err == nil || !strings.Contains(err.Error(), "管理员") {
		return fmt.Errorf("%s must be rejected for a non-admin operator, got %v", action, err)
	}
	return nil
}

// 没有内置管理员角色的操作人，即使拥有用户管理权限和全部数据范围，也不能管理平台管理员账号或给自己授予管理员角色。
func TestNonAdminOperatorCannotManageBuiltinAdminAccountsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		adminRole, err := bizfixture.BuiltinPlatformAdminRoleID(ctx, tx)
		if err != nil {
			return err
		}
		ids, err := createBatchUsers(ctx, f, 1)
		if err != nil {
			return err
		}
		target := ids[0]
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: target, RoleId: adminRole}).Insert(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{
			"system:user:list", "system:user:edit", "system:user:resetPwd", "system:user:status", "system:user:delete",
			"system:role:edit", "security:online:kick",
		}); err != nil {
			return err
		}

		if err := expectNoPermission(Default().ResetPassword(ctx, []int64{target}, "Takeover-9274!", ""), "resetting an admin's password"); err != nil {
			return err
		}
		if err := expectNoPermission(Default().Lock(ctx, target, gtime.Now().Add(time.Hour)), "locking an admin"); err != nil {
			return err
		}
		if err := expectNoPermission(Default().Delete(ctx, []int64{target}), "deleting an admin"); err != nil {
			return err
		}
		if err := expectNoPermission(systemsession.New().Kick(ctx, []int64{target}), "kicking an admin offline"); err != nil {
			return err
		}
		if err := expectNoPermission(systemrole.New().AddMembers(ctx, adminRole, []int64{f.User}), "adding admin role members"); err != nil {
			return err
		}
		if err := expectNoPermission(systemrole.New().SetStatus(ctx, []int64{adminRole}, consts.StatusDisabled), "disabling the admin role"); err != nil {
			return err
		}
		actorRole, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		self, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username,real_name,status").One()
		if err != nil {
			return err
		}
		err = Default().Update(ctx, &model.UserUpdateInput{Id: f.Actor, UserCreateInput: model.UserCreateInput{Username: self["username"].String(), RealName: self["real_name"].String(), Status: self["status"].Int(), RoleIds: []int64{actorRole.Int64(), adminRole}}})
		return expectNoPermission(err, "granting yourself the admin role")
	})
}

// 授予角色时，角色的菜单和按钮权限不能超出操作人自己的有效权限；在自己权限之内的角色可以正常授予。
func TestRoleGrantCannotExceedTheOperatorsMenuPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ids, err := createBatchUsers(ctx, f, 1)
		if err != nil {
			return err
		}
		target := ids[0]
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:role:edit"}); err != nil {
			return err
		}
		within, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:list")
		if err != nil {
			return err
		}
		beyond, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:list", "system:role:delete")
		if err != nil {
			return err
		}

		if err := systemrole.New().AddMembers(ctx, beyond, []int64{target}); err == nil || !strings.Contains(err.Error(), "菜单或按钮权限") {
			return fmt.Errorf("granting a role with menus beyond the operator's must be rejected, got %v", err)
		}
		if err := systemrole.New().AddMembers(ctx, within, []int64{target}); err != nil {
			return fmt.Errorf("granting a role within the operator's menus must be allowed, got %v", err)
		}
		deleteMenu, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Type: 3, AuthCode: "system:role:delete"}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := systemguard.EnsureMenusGrantableTx(ctx, tx, consts.DefaultTenantId, []int64{deleteMenu.Int64()}); err == nil {
			return fmt.Errorf("adding a menu the operator lacks to a role must be rejected")
		}
		return nil
	})
}

// 在线用户踢出与账号管理一样受数据范围约束，且目标账号必须存在。
func TestOnlineKickFollowsDataScopeAndRequiresAnExistingUserPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"security:online:kick"}); err != nil {
			return err
		}
		if err := systemsession.New().Kick(ctx, []int64{f.User}); err == nil || !strings.Contains(err.Error(), "无数据权限") {
			return fmt.Errorf("kicking a user outside the data scope must be rejected, got %v", err)
		}
		if err := systemsession.New().Kick(ctx, []int64{snowflake.GenID()}); err == nil || !strings.Contains(err.Error(), "用户不存在") {
			return fmt.Errorf("kicking a missing user must be rejected, got %v", err)
		}
		return nil
	})
}

// 身份源映射的角色会在登录时授予账号：新增映射按授予角色的规则检查，已有映射不重复校验。
func TestIdentityMappingRolesFollowTheGrantCeilingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		wide, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeAll)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:identity-source:mapping"}); err != nil {
			return err
		}
		sourceID := snowflake.GenID()
		if err := systemidentity.EnsureIdentityMappingRolesGrantableTx(ctx, tx, consts.DefaultTenantId, sourceID, []model.IdentityMapping{{ExternalGroup: "ops", RoleId: wide}}, false); err == nil || !strings.Contains(err.Error(), "全部数据") {
			return fmt.Errorf("mapping a role beyond the operator's scope must be rejected, got %v", err)
		}
		if _, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, SourceId: sourceID, ExternalGroup: "ops", RoleId: wide}).Insert(); err != nil {
			return err
		}
		if err := systemidentity.EnsureIdentityMappingRolesGrantableTx(ctx, tx, consts.DefaultTenantId, sourceID, []model.IdentityMapping{{ExternalGroup: "ops", RoleId: wide}}, false); err != nil {
			return fmt.Errorf("keeping an existing mapping must be allowed, got %v", err)
		}
		// 重新启用身份源会让已有映射重新授出角色，整体按授予上限检查。
		if err := systemidentity.EnsureIdentityMappingRolesGrantableTx(ctx, tx, consts.DefaultTenantId, sourceID, []model.IdentityMapping{{ExternalGroup: "ops", RoleId: wide}}, true); err == nil || !strings.Contains(err.Error(), "全部数据") {
			return fmt.Errorf("re-enabling existing mappings beyond the operator must be rejected, got %v", err)
		}
		// 授予单元是「外部组 + 角色」：已有角色映射给新的组，等于把这个角色授予更多人，同样要检查。
		if err := systemidentity.EnsureIdentityMappingRolesGrantableTx(ctx, tx, consts.DefaultTenantId, sourceID, []model.IdentityMapping{{ExternalGroup: "ops", RoleId: wide}, {ExternalGroup: "all-staff", RoleId: wide}}, false); err == nil || !strings.Contains(err.Error(), "全部数据") {
			return fmt.Errorf("mapping an existing role to a new group must follow the grant ceiling, got %v", err)
		}
		return nil
	})
}

// 账号的补充部门同样是它的数据权限：补充部门超出操作人范围时，重置密码、锁定都会让操作人借这个账号看到范围外的数据。
func TestAccountExtraDepartmentsMustStayWithinTheOperatorsScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		outside, _, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: child}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:user:resetPwd", "system:user:lock"}); err != nil {
			return err
		}
		if err := Default().ResetPassword(ctx, []int64{f.User}, "Within-Scope-8261!", ""); err != nil {
			return fmt.Errorf("resetting an account inside the operator's scope must be allowed, got %v", err)
		}
		if err := ReplaceUserDeptScopeIdsTx(ctx, tx, consts.DefaultTenantId, f.User, []int64{outside}, f.Actor); err != nil {
			return err
		}
		if err := Default().ResetPassword(ctx, []int64{f.User}, "Takeover-Scope-8261!", ""); err == nil || !strings.Contains(err.Error(), "超出你的权限范围") {
			return fmt.Errorf("resetting an account whose extra departments exceed the operator's scope must be rejected, got %v", err)
		}
		if err := Default().Lock(ctx, f.User, gtime.Now().Add(time.Hour)); err == nil || !strings.Contains(err.Error(), "超出你的权限范围") {
			return fmt.Errorf("locking an account whose extra departments exceed the operator's scope must be rejected, got %v", err)
		}
		return nil
	})
}
