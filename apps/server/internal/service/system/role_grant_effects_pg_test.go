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
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemidentity "vogo/internal/service/system/identity"
	systemrole "vogo/internal/service/system/role"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

type loosenFixture struct {
	readonly, hidden, target int64
}

// setupLoosenFixture 操作人看不到手机号；目标账号同时有「手机号只读」和「手机号隐藏」两个角色，所以也看不到。
func setupLoosenFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (loosenFixture, error) {
	return setupFieldLoosenFixture(ctx, tx, f, "phone")
}

// setupFieldLoosenFixture 操作人看不到 field；目标账号同时有「field 只读」和「field 隐藏」两个角色，所以也看不到。
func setupFieldLoosenFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, field string) (loosenFixture, error) {
	var lf loosenFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:role:edit", "system:role:delete"}); err != nil {
		return lf, err
	}
	actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
	if err != nil {
		return lf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user."+field+":hidden"); err != nil {
		return lf, err
	}
	if lf.readonly, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return lf, err
	}
	if lf.hidden, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return lf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, lf.readonly, "system:user."+field+":readonly"); err != nil {
		return lf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, lf.hidden, "system:user."+field+":hidden"); err != nil {
		return lf, err
	}
	lf.target, err = bizfixture.InsertGrantEffectUser(ctx, tx, 0, lf.readonly, lf.hidden)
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
			return systemrole.New().SetStatus(ctx, []int64{lf.hidden}, consts.StatusDisabled)
		}, "字段权限"},
		{"delete", func(ctx context.Context, lf loosenFixture) error {
			return systemrole.New().Delete(ctx, []int64{lf.hidden})
		}, "字段权限"},
		{"remove member", func(ctx context.Context, lf loosenFixture) error {
			return systemrole.New().RemoveMembers(ctx, lf.hidden, []int64{lf.target})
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
		actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.phone:readonly"); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: lf.hidden}).Insert(); err != nil {
			return err
		}
		if err := systemrole.New().SetStatus(ctx, []int64{lf.hidden}, consts.StatusDisabled); err == nil || !strings.Contains(err.Error(), "字段权限") {
			return fmt.Errorf("an operator holding the restrictive role must not loosen fields by disabling it, got %v", err)
		}
		return nil
	})
	// 角色本身在操作人上限内、撤销后也不会放宽到超出操作人的，可以正常停用。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		lf, err := setupLoosenFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		another, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, another, "system:user.phone:hidden"); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: lf.target, RoleId: another}).Insert(); err != nil {
			return err
		}
		if err := systemrole.New().SetStatus(ctx, []int64{another}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("disabling a role that does not loosen fields must be allowed, got %v", err)
		}
		return nil
	})
}

// 移出成员、编辑账号的角色同样会放宽账号的字段权限。姓名默认可编辑，只看单个角色时「姓名只读」不比默认宽，
// 必须按写入前后账号合并的结果比较。被拒绝的操作在请求事务里整体回滚，所以每种操作单独一个夹具事务。
func TestRemovingRolesFromAnAccountCannotLoosenDefaultVisibleFieldsPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, loosenFixture) error
	}{
		{"remove member", func(ctx context.Context, _ gdb.TX, lf loosenFixture) error {
			return systemrole.New().RemoveMembers(ctx, lf.hidden, []int64{lf.target})
		}},
		{"replace account roles", func(ctx context.Context, tx gdb.TX, lf loosenFixture) error {
			target, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: lf.target}).Fields("username,real_name,status").One()
			if err != nil {
				return err
			}
			return systemuser.Default().Update(ctx, &model.UserUpdateInput{Id: lf.target, UserCreateInput: model.UserCreateInput{Username: target["username"].String(), RealName: target["real_name"].String(), Status: target["status"].Int(), RoleIds: []int64{lf.readonly}}})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				lf, err := setupFieldLoosenFixture(ctx, tx, f, "realName")
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, lf); err == nil || !strings.Contains(err.Error(), "字段权限") {
					return fmt.Errorf("%s must not loosen realName beyond the operator, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
}

// 角色收窄、停用或删除后，原来超出操作人的成员就变成「可管理」，再重置密码就能接管：这些改动前，
// 角色现在授出的内容必须在操作人上限内，成员也都要在操作人的数据范围内。
func TestStrippingARoleRequiresItWithinTheOperatorPostgres(t *testing.T) {
	type stripFixture struct {
		beyond, outside int64
	}
	setup := func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (stripFixture, error) {
		var sf stripFixture
		own, other := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{own, other} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("剥权部门%d", id), Status: 1}).Insert(); err != nil {
				return sf, err
			}
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, own); err != nil {
			return sf, err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:role:edit", "system:role:delete", "system:user:resetPwd"}); err != nil {
			return sf, err
		}
		var err error
		if sf.beyond, err = bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:delete"); err != nil {
			return sf, err
		}
		if _, err = bizfixture.InsertGrantEffectUser(ctx, tx, own, sf.beyond); err != nil {
			return sf, err
		}
		if sf.outside, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
			return sf, err
		}
		_, err = bizfixture.InsertGrantEffectUser(ctx, tx, other, sf.outside)
		return sf, err
	}
	edit := func(ctx context.Context, tx gdb.TX, roleId int64, change func(*model.RoleUpdateInput)) error {
		role, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId}).Fields("name,code,data_scope").One()
		if err != nil {
			return err
		}
		input := &model.RoleUpdateInput{Id: roleId, RoleCreateInput: model.RoleCreateInput{Name: role["name"].String(), Code: role["code"].String(), DataScope: role["data_scope"].Int(), Status: 1}}
		change(input)
		return systemrole.New().Update(ctx, input)
	}
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, stripFixture) error
		reason string
	}{
		{"remove the menus beyond the operator", func(ctx context.Context, tx gdb.TX, sf stripFixture) error {
			return edit(ctx, tx, sf.beyond, func(input *model.RoleUpdateInput) { input.MenuIds = []int64{} })
		}, "菜单或按钮权限"},
		{"disable a role beyond the operator", func(ctx context.Context, _ gdb.TX, sf stripFixture) error {
			return systemrole.New().SetStatus(ctx, []int64{sf.beyond}, consts.StatusDisabled)
		}, "菜单或按钮权限"},
		{"delete a role beyond the operator", func(ctx context.Context, _ gdb.TX, sf stripFixture) error {
			return systemrole.New().Delete(ctx, []int64{sf.beyond})
		}, "菜单或按钮权限"},
		{"rename a role with members outside the scope", func(ctx context.Context, tx gdb.TX, sf stripFixture) error {
			return edit(ctx, tx, sf.outside, func(input *model.RoleUpdateInput) { input.Name = "改名后的角色" })
		}, "数据范围内"},
		{"disable a role with members outside the scope", func(ctx context.Context, _ gdb.TX, sf stripFixture) error {
			return systemrole.New().SetStatus(ctx, []int64{sf.outside}, consts.StatusDisabled)
		}, "数据范围内"},
		{"delete a role with members outside the scope", func(ctx context.Context, _ gdb.TX, sf stripFixture) error {
			return systemrole.New().Delete(ctx, []int64{sf.outside})
		}, "数据范围内"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				sf, err := setup(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, sf); err == nil || !strings.Contains(err.Error(), tc.reason) {
					return fmt.Errorf("%s must be rejected, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
}

// 先移出账号的高权限角色再重置密码，等于接管一个权限超出自己的账号：移出成员与编辑账号一样检查目标的权限上限。
func TestRemovingMembersRequiresTheAccountWithinTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		dept := snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: dept, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("接管部门%d", dept), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Data(do.AdminUser{DeptId: dept}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:user:list", "system:role:edit", "system:user:resetPwd"}); err != nil {
			return err
		}
		wide, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeAll)
		if err != nil {
			return err
		}
		target, err := bizfixture.InsertGrantEffectUser(ctx, tx, dept, wide)
		if err != nil {
			return err
		}
		if err := systemrole.New().RemoveMembers(ctx, wide, []int64{target}); err == nil || !strings.Contains(err.Error(), "超出") {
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
		own, other := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{own, other} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("授权部门%d", id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Data(do.AdminUser{DeptId: own}).Update(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:role:edit"}); err != nil {
			return err
		}
		role, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		if _, err := bizfixture.InsertGrantEffectUser(ctx, tx, other, role); err != nil {
			return err
		}
		snapshot, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Fields("name,code").One()
		if err != nil {
			return err
		}
		edit := &model.RoleUpdateInput{Id: role, RoleCreateInput: model.RoleCreateInput{Name: snapshot["name"].String(), Code: snapshot["code"].String(), DataScope: systemaccess.DataScopeDept, Status: 1}}
		if err := systemrole.New().Update(ctx, edit); err == nil || !strings.Contains(err.Error(), "数据范围内") {
			return fmt.Errorf("widening a role with members outside the operator's scope must be rejected, got %v", err)
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if err := systemrole.New().SetStatus(ctx, []int64{role}, consts.StatusEnabled); err == nil || !strings.Contains(err.Error(), "数据范围内") {
			return fmt.Errorf("re-enabling a role with members outside the operator's scope must be rejected, got %v", err)
		}
		// 成员在范围外的角色，改名这类不扩大权限的修改也不允许：先收窄再接管同样要成员在范围内。
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Data(do.AdminRole{Status: consts.StatusEnabled}).Update(); err != nil {
			return err
		}
		edit.DataScope, edit.Name = systemaccess.DataScopeSelf, "改名后的角色"
		if err := systemrole.New().Update(ctx, edit); err == nil || !strings.Contains(err.Error(), "数据范围内") {
			return fmt.Errorf("editing a role with members outside the operator's scope must be rejected, got %v", err)
		}
		return nil
	})
}

// 操作人自己是一个已停用角色的成员时，不能借编辑把它重新启用来拿回自己没有的权限：上限按写入前计算。
func TestReenablingOwnRoleByEditUsesTheCeilingBeforeTheChangePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit"}); err != nil {
			return err
		}
		role, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:delete")
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: role}).Insert(); err != nil {
			return err
		}
		snapshot, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role}).Fields("name,code").One()
		if err != nil {
			return err
		}
		edit := &model.RoleUpdateInput{Id: role, RoleCreateInput: model.RoleCreateInput{Name: snapshot["name"].String(), Code: snapshot["code"].String(), DataScope: systemaccess.DataScopeSelf, Status: consts.StatusEnabled}}
		if err := systemrole.New().Update(ctx, edit); err == nil {
			return fmt.Errorf("re-enabling one's own disabled role with menus beyond the operator must be rejected")
		}
		return nil
	})
}

// 去掉身份源里限制性角色的映射，成员重新登录后不再获得这个角色、字段随之放宽，按停用该角色检查；
// 先保存为停用再重新启用也不能绕过。角色仍由其他映射授予时不算去掉。
func TestRemovingAnIdentityMappingCannotLoosenFieldsBeyondTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		lf, err := setupFieldLoosenFixture(ctx, tx, f, "realName")
		if err != nil {
			return err
		}
		sourceID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: consts.DefaultTenantId, Kind: "ldap", Name: "映射收回回归", Status: consts.StatusEnabled, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if _, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, SourceId: sourceID, ExternalGroup: "restricted", RoleId: lf.hidden}).Insert(); err != nil {
			return err
		}
		if err := systemidentity.EnsureIdentityMappingRemovalWithinActorTx(ctx, tx, consts.DefaultTenantId, sourceID, nil); err == nil || !strings.Contains(err.Error(), "字段权限") {
			return fmt.Errorf("dropping the mapping of a restrictive role must not loosen members beyond the operator, got %v", err)
		}
		regrouped := []model.IdentityMapping{{ExternalGroup: "everyone", RoleId: lf.hidden}}
		if err := systemidentity.EnsureIdentityMappingRemovalWithinActorTx(ctx, tx, consts.DefaultTenantId, sourceID, regrouped); err != nil {
			return fmt.Errorf("a role still granted by another mapping is not removed, got %v", err)
		}
		// 身份源已停用时去掉映射同样要检查，否则先停用、删映射、再启用就能绕过。
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{Id: sourceID}).Data(do.AdminIdentitySource{Status: consts.StatusDisabled}).Update()); err != nil {
			return err
		}
		if err := systemidentity.EnsureIdentityMappingRemovalWithinActorTx(ctx, tx, consts.DefaultTenantId, sourceID, nil); err == nil || !strings.Contains(err.Error(), "字段权限") {
			return fmt.Errorf("dropping the mapping while disabling the source must be checked too, got %v", err)
		}
		return nil
	})
}
