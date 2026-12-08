package role

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	systemaccess "vogo/internal/service/system/access"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/testutil/bizfixture"
)

// dormantManageFixture 操作人看不到姓名。上级直接授给账号的角色：wide 没写字段规则（姓名默认可编辑），within 隐藏姓名，
// 两者都处于此刻和以后都不会生效的状态；restriction 长期隐藏姓名。
type dormantManageFixture struct {
	wide, within, restriction int64
}

func setupDormantManageFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, dormant func(context.Context, gdb.TX, int64) error) (dormantManageFixture, error) {
	var mf dormantManageFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:user:resetPwd", "system:role:edit"}); err != nil {
		return mf, err
	}
	actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
	if err != nil {
		return mf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
		return mf, err
	}
	for _, id := range []*int64{&mf.wide, &mf.within, &mf.restriction} {
		if *id, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
			return mf, err
		}
	}
	for _, id := range []int64{mf.within, mf.restriction} {
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, id, "system:user.realName:hidden"); err != nil {
			return mf, err
		}
	}
	for _, id := range []int64{mf.wide, mf.within} {
		if err := dormant(ctx, tx, id); err != nil {
			return mf, err
		}
	}
	return mf, nil
}

// manageAction 对上级授予了 roles 的账号执行一种管理操作。
type manageAction struct {
	name   string
	roles  func(dormantManageFixture) []int64
	action func(context.Context, gdb.TX, dormantManageFixture, int64) error
}

func runManageActions(t *testing.T, actions []manageAction, check func(manageAction, string, error) error) {
	t.Helper()
	for _, dormancy := range dormantRoleStates {
		for _, tc := range actions {
			t.Run(dormancy.name+"/"+tc.name, func(t *testing.T) {
				bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
					mf, err := setupDormantManageFixture(ctx, tx, f, dormancy.apply)
					if err != nil {
						return err
					}
					target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, tc.roles(mf)...)
					if err != nil {
						return err
					}
					return check(tc, dormancy.name, tc.action(ctx, tx, mf, target))
				})
			})
		}
	}
}

func resetDormantAccountPassword(ctx context.Context, _ gdb.TX, _ dormantManageFixture, target int64) error {
	return systemuser.User().ResetPassword(ctx, []int64{target}, "Dormant-Manage-8462!")
}

// 账号持有上级授予的、已停用或已过期的宽角色时，别人以后重新启用或延长它，账号就拿到它的全部字段。受限操作人管理这个账号
// （重置密码后登录、编辑、增减角色）等于到时拿到这些字段：休眠角色按整个角色计入字段上限，与菜单、数据范围不看角色状态
// 一致，账号此刻被长期限制角色压住也一样。每种组合单独一个夹具事务。
func TestManagingAnAccountHoldingADormantWideRoleIsRejectedPostgres(t *testing.T) {
	wideOnly := func(mf dormantManageFixture) []int64 { return []int64{mf.wide} }
	wideBehindRestriction := func(mf dormantManageFixture) []int64 { return []int64{mf.wide, mf.restriction} }
	actions := []manageAction{
		{"reset the password of an account holding only the dormant role", wideOnly, resetDormantAccountPassword},
		{"reset the password of an account restricted by a lasting role", wideBehindRestriction, resetDormantAccountPassword},
		{"edit the account", wideBehindRestriction, func(ctx context.Context, tx gdb.TX, mf dormantManageFixture, target int64) error {
			return replaceAccountRoles(ctx, tx, target, mf.wide, mf.restriction)
		}},
		{"remove the restriction member", wideBehindRestriction, func(ctx context.Context, _ gdb.TX, mf dormantManageFixture, target int64) error {
			return Role().RemoveMembers(ctx, mf.restriction, []int64{target})
		}},
		{"remove the dormant wide role", wideBehindRestriction, func(ctx context.Context, _ gdb.TX, mf dormantManageFixture, target int64) error {
			return Role().RemoveMembers(ctx, mf.wide, []int64{target})
		}},
	}
	runManageActions(t, actions, func(tc manageAction, dormancy string, err error) error {
		if err == nil || !strings.Contains(err.Error(), "超出你的权限范围") {
			return fmt.Errorf("%s must be rejected while the account holds a %s role wider than the operator, got %v", tc.name, dormancy, err)
		}
		return nil
	})
}

// 账号持有的休眠角色按整个角色也在操作人上限内时，照常管理。
func TestManagingAnAccountHoldingDormantRolesWithinTheOperatorIsAllowedPostgres(t *testing.T) {
	withinOnly := func(mf dormantManageFixture) []int64 { return []int64{mf.within} }
	withinAndRestriction := func(mf dormantManageFixture) []int64 { return []int64{mf.within, mf.restriction} }
	actions := []manageAction{
		{"reset the password", withinOnly, resetDormantAccountPassword},
		{"edit the account", withinAndRestriction, func(ctx context.Context, tx gdb.TX, mf dormantManageFixture, target int64) error {
			return replaceAccountRoles(ctx, tx, target, mf.within, mf.restriction)
		}},
		{"remove the restriction member", withinAndRestriction, func(ctx context.Context, _ gdb.TX, mf dormantManageFixture, target int64) error {
			return Role().RemoveMembers(ctx, mf.restriction, []int64{target})
		}},
	}
	runManageActions(t, actions, func(tc manageAction, dormancy string, err error) error {
		if err != nil {
			return fmt.Errorf("%s must be allowed while the %s role stays within the operator, got %v", tc.name, dormancy, err)
		}
		return nil
	})
}
