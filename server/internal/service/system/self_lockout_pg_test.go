package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemmenu "vogo/internal/service/system/menu"
	systemrole "vogo/internal/service/system/role"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 管理员不能删除或停用自己正在使用的账号，否则可能没有人能再登录管理。
func TestAdministratorCannotDeleteOrDisableTheirOwnAccountPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		for name, attempt := range map[string]func() error{
			"delete": func() error { return systemuser.Default().Delete(ctx, []int64{f.Actor, f.User}) },
			"disable": func() error {
				return systemuser.Default().SetStatus(ctx, []int64{f.User, f.Actor}, consts.StatusDisabled)
			},
			"edit": func() error {
				var actor struct {
					Username string `json:"username"`
					RealName string `json:"real_name"`
				}
				if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username,real_name").Scan(&actor); err != nil {
					return err
				}
				return systemuser.Default().Update(ctx, &model.UserUpdateInput{Id: f.Actor, UserCreateInput: model.UserCreateInput{Username: actor.Username, RealName: actor.RealName, Status: consts.StatusDisabled}})
			},
		} {
			if err := attempt(); err == nil || !strings.Contains(err.Error(), "当前登录账号") {
				return fmt.Errorf("%s of the signed-in account must be rejected, got %v", name, err)
			}
		}
		status, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User}).Fields("status").Value()
		if err != nil || status.Int() != consts.StatusEnabled {
			return fmt.Errorf("a rejected batch must not change other accounts, got %v %v", status, err)
		}
		return nil
	})
}

// 租户里没有平台超级管理员兜底：自己移除最后一个内置管理员角色、削减租户管理员角色、
// 范围受限时改自己的部门，都可能让自己再也改不回来。
func TestAdministratorsCannotLockThemselvesOutPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:edit", "system:role:edit", "system:user:dept"}); err != nil {
			return err
		}
		ownRole, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		adminRole, err := bizfixture.BuiltinPlatformAdminRoleID(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: adminRole}).Insert(); err != nil {
			return err
		}
		self, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username,real_name,status").One()
		if err != nil {
			return err
		}
		edit := model.UserUpdateInput{Id: f.Actor, UserCreateInput: model.UserCreateInput{Username: self["username"].String(), RealName: self["real_name"].String(), Status: self["status"].Int(), RoleIds: []int64{ownRole.Int64()}}}
		if err := systemuser.Default().Update(ctx, &edit); err == nil || !strings.Contains(err.Error(), "自己的管理员角色") {
			return fmt.Errorf("dropping your last administrator role must be rejected, got %v", err)
		}
		if err := systemrole.New().RemoveMembers(ctx, adminRole, []int64{f.Actor}); err == nil || !strings.Contains(err.Error(), "自己的管理员角色") {
			return fmt.Errorf("leaving your last administrator role must be rejected, got %v", err)
		}

		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: adminRole}).Delete(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: ownRole.Int64(), TenantId: consts.DefaultTenantId}).Data(do.AdminRole{DataScope: systemaccess.DataScopeDeptAndChildren}).Update(); err != nil {
			return err
		}
		if err := systemuser.Default().SetDept(ctx, []int64{f.Actor}, child); err == nil || !strings.Contains(err.Error(), "自己的部门") {
			return fmt.Errorf("a scoped operator moving their own department must be rejected, got %v", err)
		}

		// 租户管理员角色只存在于普通租户。
		tenant, tenantActor, tenantAdmin, menu := fmt.Sprintf("lock_%d", snowflake.GenID()%1e9), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if err := pgtest.CreateTenantTx(ctx, tx, tenant); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant, UserID: tenantActor})
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: tenantActor, TenantId: tenant, Username: fmt.Sprintf("lockout_%d", tenantActor), Password: "unusable-test-hash", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: tenantAdmin, TenantId: tenant, Name: "租户管理员", Code: consts.RoleCodeTenantAdmin, IsBuiltin: true, DataScope: systemaccess.DataScopeAll, Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: menu, TenantId: tenant, Name: fmt.Sprintf("Lockout%d", menu), Title: "目录", Path: fmt.Sprintf("/lockout-%d", menu), Type: systemmenu.MenuTypeDirectory, Level: 1, TreePath: "0/", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: tenant, UserId: tenantActor, RoleId: tenantAdmin}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenant, RoleId: tenantAdmin, MenuId: menu}).Insert(); err != nil {
			return err
		}
		role := model.RoleUpdateInput{Id: tenantAdmin, RoleCreateInput: model.RoleCreateInput{Name: "租户管理员", Code: consts.RoleCodeTenantAdmin, DataScope: systemaccess.DataScopeSelf, Status: 1}}
		if err := systemrole.New().Update(ctx, &role); err == nil || !strings.Contains(err.Error(), "租户管理员角色") {
			return fmt.Errorf("narrowing the tenant administrator's data scope must be rejected, got %v", err)
		}
		role.DataScope, role.MenuIds = systemaccess.DataScopeAll, []int64{}
		if err := systemrole.New().Update(ctx, &role); err == nil || !strings.Contains(err.Error(), "租户管理员角色") {
			return fmt.Errorf("removing the tenant administrator's menus must be rejected, got %v", err)
		}
		return nil
	})
}
