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

func insertGrantEffectUser(ctx context.Context, tx gdb.TX, deptId int64, roleIds ...int64) (int64, error) {
	id := utility.GenID()
	if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("grant_effect_%d", id), Password: "unusable-test-hash", RealName: "授权影响", Status: 1, DeptId: deptId}).Insert(); err != nil {
		return 0, err
	}
	for _, roleId := range roleIds {
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: id, RoleId: roleId}).Insert(); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func actorRoleID(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (int64, error) {
	value, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
	return value.Int64(), err
}

type loosenFixture struct {
	readonly, hidden, target int64
}

// setupLoosenFixture 操作人看不到手机号；目标账号同时有「手机号只读」和「手机号隐藏」两个角色，所以也看不到。
func setupLoosenFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (loosenFixture, error) {
	var lf loosenFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:list", "system:role:edit", "system:role:delete"}); err != nil {
		return lf, err
	}
	actorRole, err := actorRoleID(ctx, tx, f)
	if err != nil {
		return lf, err
	}
	if err := setRoleFieldPermissions(ctx, tx, actorRole, "system:user.phone:hidden"); err != nil {
		return lf, err
	}
	if lf.readonly, err = insertScopedRole(ctx, tx, DataScopeSelf); err != nil {
		return lf, err
	}
	if lf.hidden, err = insertScopedRole(ctx, tx, DataScopeSelf); err != nil {
		return lf, err
	}
	if err := setRoleFieldPermissions(ctx, tx, lf.readonly, "system:user.phone:readonly"); err != nil {
		return lf, err
	}
	if err := setRoleFieldPermissions(ctx, tx, lf.hidden, "system:user.phone:hidden"); err != nil {
		return lf, err
	}
	lf.target, err = insertGrantEffectUser(ctx, tx, 0, lf.readonly, lf.hidden)
	return lf, err
}

// 字段权限按最严格的角色生效：撤销、停用、删除角色都会放宽成员的字段，放宽后不能超出操作人自己的字段权限。
// 被拒绝的操作在请求事务里整体回滚，所以每种操作单独一个夹具事务。
func TestRevokingRolesCannotLoosenFieldsBeyondTheOperatorPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, loosenFixture) error
		reason string
	}{
		{"disable", func(ctx context.Context, lf loosenFixture) error {
			return Role().SetStatus(ctx, []int64{lf.hidden}, consts.StatusDisabled)
		}, "字段权限"},
		{"delete", func(ctx context.Context, lf loosenFixture) error { return Role().Delete(ctx, []int64{lf.hidden}) }, "字段权限"},
		{"remove member", func(ctx context.Context, lf loosenFixture) error {
			return Role().RemoveMembers(ctx, lf.hidden, []int64{lf.target})
		}, "超出"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				lf, err := setupLoosenFixture(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, lf); err == nil || !strings.Contains(err.Error(), tc.reason) {
					return fmt.Errorf("%s of the restrictive role must not loosen fields beyond the operator, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 操作人自己也是这个受限角色的成员时，上限按改动前计算，不能借停用把自己和其他成员一起放宽。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		lf, err := setupLoosenFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		actorRole, err := actorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := setRoleFieldPermissions(ctx, tx, actorRole, "system:user.phone:readonly"); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: lf.hidden}).Insert(); err != nil {
			return err
		}
		if err := Role().SetStatus(ctx, []int64{lf.hidden}, consts.StatusDisabled); err == nil || !strings.Contains(err.Error(), "字段权限") {
			return fmt.Errorf("an operator holding the restrictive role must not loosen fields by disabling it, got %v", err)
		}
		return nil
	})
	// 撤销后不会放宽到超出操作人的角色可以正常停用。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		lf, err := setupLoosenFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := Role().SetStatus(ctx, []int64{lf.readonly}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("disabling a role that does not loosen fields must be allowed, got %v", err)
		}
		return nil
	})
}

// 先移出账号的高权限角色再重置密码，等于接管一个权限超出自己的账号：移出成员与编辑账号一样检查目标的权限上限。
func TestRemovingMembersRequiresTheAccountWithinTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		dept := utility.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: dept, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("接管部门%d", dept), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Data(do.AdminUser{DeptId: dept}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDept, []string{"system:user:list", "system:role:edit", "system:user:resetPwd"}); err != nil {
			return err
		}
		wide, err := insertScopedRole(ctx, tx, DataScopeAll)
		if err != nil {
			return err
		}
		target, err := insertGrantEffectUser(ctx, tx, dept, wide)
		if err != nil {
			return err
		}
		if err := Role().RemoveMembers(ctx, wide, []int64{target}); err == nil || !strings.Contains(err.Error(), "超出") {
			return fmt.Errorf("stripping a role the operator could not grant must be rejected, got %v", err)
		}
		n, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: target, RoleId: wide}).Count()
		if err != nil || n != 1 {
			return fmt.Errorf("the role must stay assigned, count=%d err=%v", n, err)
		}
		return nil
	})
}

// 扩大角色的数据范围会同时授给所有成员，成员不在操作人数据范围内时拒绝；重新启用角色同样如此。
func TestWideningARoleRequiresMembersWithinTheOperatorsScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other := utility.GenID(), utility.GenID()
		for _, id := range []int64{own, other} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("授权部门%d", id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Data(do.AdminUser{DeptId: own}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDept, []string{"system:role:edit"}); err != nil {
			return err
		}
		role, err := insertScopedRole(ctx, tx, DataScopeSelf)
		if err != nil {
			return err
		}
		if _, err := insertGrantEffectUser(ctx, tx, other, role); err != nil {
			return err
		}
		snapshot, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Fields("name,code").One()
		if err != nil {
			return err
		}
		edit := &model.RoleEditInput{Id: role, Name: snapshot["name"].String(), Code: snapshot["code"].String(), DataScope: DataScopeDept, Status: 1}
		if err := Role().Edit(ctx, edit); err == nil || !strings.Contains(err.Error(), "数据范围内") {
			return fmt.Errorf("widening a role with members outside the operator's scope must be rejected, got %v", err)
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if err := Role().SetStatus(ctx, []int64{role}, consts.StatusEnabled); err == nil || !strings.Contains(err.Error(), "数据范围内") {
			return fmt.Errorf("re-enabling a role with members outside the operator's scope must be rejected, got %v", err)
		}
		// 不扩大权限的修改（例如改名）不受影响。
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Data(do.AdminRole{Status: consts.StatusEnabled}).Update(); err != nil {
			return err
		}
		edit.DataScope, edit.Name = DataScopeSelf, "改名后的角色"
		if err := Role().Edit(ctx, edit); err != nil {
			return fmt.Errorf("renaming a role must stay allowed, got %v", err)
		}
		return nil
	})
}

// 操作人自己是一个已停用角色的成员时，不能借编辑把它重新启用来拿回自己没有的权限：上限按写入前计算。
func TestReenablingOwnRoleByEditUsesTheCeilingBeforeTheChangePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:role:edit"}); err != nil {
			return err
		}
		role, err := insertRoleWithMenus(ctx, tx, "system:user:delete")
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: role}).Insert(); err != nil {
			return err
		}
		snapshot, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Fields("name,code").One()
		if err != nil {
			return err
		}
		edit := &model.RoleEditInput{Id: role, Name: snapshot["name"].String(), Code: snapshot["code"].String(), DataScope: DataScopeSelf, Status: consts.StatusEnabled}
		if err := Role().Edit(ctx, edit); err == nil {
			return fmt.Errorf("re-enabling one's own disabled role with menus beyond the operator must be rejected")
		}
		return nil
	})
}
