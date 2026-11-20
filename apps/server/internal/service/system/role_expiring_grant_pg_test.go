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
)

// expiringGrantFixture 操作人看不到姓名。wide 没写字段规则，姓名按默认可编辑；lasting 长期隐藏姓名；
// expiring 同样隐藏姓名，但一天后到期。
type expiringGrantFixture struct {
	wide, lasting, expiring int64
}

func setupExpiringGrantFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (expiringGrantFixture, error) {
	var ef expiringGrantFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:list", "system:user:edit", "system:role:edit"}); err != nil {
		return ef, err
	}
	actorRole, err := actorRoleID(ctx, tx, f)
	if err != nil {
		return ef, err
	}
	if err := setRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
		return ef, err
	}
	for _, id := range []*int64{&ef.wide, &ef.lasting, &ef.expiring} {
		if *id, err = insertScopedRole(ctx, tx, DataScopeSelf); err != nil {
			return ef, err
		}
	}
	for _, id := range []int64{ef.lasting, ef.expiring} {
		if err := setRoleFieldPermissions(ctx, tx, id, "system:user.realName:hidden"); err != nil {
			return ef, err
		}
	}
	return ef, setRoleValidity(ctx, tx, ef.expiring, nil, hoursFromNow(24))
}

// 先给账号一个即将到期的限制角色，再授予字段更宽的角色：此刻合并后不超出操作人，到期后就超出了。
// 授予时把有到期时间的角色视为已失效，只用长期有效的角色合并后与操作人比较。每种操作单独一个夹具事务。
func TestGrantingRolesBehindAnExpiringRestrictionIsRejectedPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, expiringGrantFixture) error
	}{
		{"add member", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			target, err := insertGrantEffectUser(ctx, tx, 0, ef.expiring)
			if err != nil {
				return err
			}
			return Role().AddMembers(ctx, ef.wide, []int64{target})
		}},
		{"replace account roles", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			target, err := insertGrantEffectUser(ctx, tx, 0, ef.lasting)
			if err != nil {
				return err
			}
			return replaceAccountRoles(ctx, tx, target, ef.wide, ef.expiring)
		}},
		{"replace roles of an account restricted only until expiry", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			target, err := insertGrantEffectUser(ctx, tx, 0, ef.expiring)
			if err != nil {
				return err
			}
			return replaceAccountRoles(ctx, tx, target, ef.wide, ef.expiring)
		}},
		{"disable the lasting restriction", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			if _, err := insertGrantEffectUser(ctx, tx, 0, ef.wide, ef.lasting, ef.expiring); err != nil {
				return err
			}
			return Role().SetStatus(ctx, []int64{ef.lasting}, consts.StatusDisabled)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				ef, err := setupExpiringGrantFixture(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, ef); err == nil || !strings.Contains(err.Error(), "到期后") {
					return fmt.Errorf("%s must not leave the account beyond the operator once the restriction expires, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 账号有长期有效的限制角色时，授予更宽的角色或再加一个会到期的限制角色都不会超出操作人，照常允许。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ef, err := setupExpiringGrantFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		target, err := insertGrantEffectUser(ctx, tx, 0, ef.lasting)
		if err != nil {
			return err
		}
		if err := Role().AddMembers(ctx, ef.wide, []int64{target}); err != nil {
			return fmt.Errorf("granting a wider role behind a lasting restriction must be allowed, got %v", err)
		}
		if err := Role().AddMembers(ctx, ef.expiring, []int64{target}); err != nil {
			return fmt.Errorf("granting an expiring restriction must be allowed, got %v", err)
		}
		// 账号只有会到期的角色时，到期后没有任何角色和权限；再加一个会到期的角色不算放宽。
		temporary, err := insertGrantEffectUser(ctx, tx, 0, ef.expiring)
		if err != nil {
			return err
		}
		another, err := insertScopedRole(ctx, tx, DataScopeSelf)
		if err != nil {
			return err
		}
		if err := setRoleFieldPermissions(ctx, tx, another, "system:user.realName:hidden"); err != nil {
			return err
		}
		if err := setRoleValidity(ctx, tx, another, nil, hoursFromNow(48)); err != nil {
			return err
		}
		if err := Role().AddMembers(ctx, another, []int64{temporary}); err != nil {
			return fmt.Errorf("granting another expiring role to a temporary account must be allowed, got %v", err)
		}
		return nil
	})
}

// replaceAccountRoles 编辑账号时只替换角色，其余资料按原样提交。
func replaceAccountRoles(ctx context.Context, tx gdb.TX, userId int64, roleIds ...int64) error {
	account, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: userId}).Fields("username,real_name,status").One()
	if err != nil {
		return err
	}
	return User().Edit(ctx, &model.UserEditInput{Id: userId, Username: account["username"].String(), RealName: account["real_name"].String(),
		Status: account["status"].Int(), RoleIds: roleIds})
}

// 更高权限的管理员给账号配了“长期宽角色 + 有期限的限制角色”：此刻合并后不宽于受限操作人，限制角色到期后就宽了。
// 管理这个账号（例如重置密码后登录）同样要按到期后的字段下限判断，否则到期后操作人借这个账号看到自己看不到的字段。
func TestManagingAnAccountHeldBackOnlyByAnExpiringRestrictionIsRejectedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ef, err := setupExpiringGrantFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:list", "system:user:edit", "system:user:resetPwd"}); err != nil {
			return err
		}
		actorRole, err := actorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := setRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
			return err
		}
		heldBack, err := insertGrantEffectUser(ctx, tx, 0, ef.wide, ef.expiring)
		if err != nil {
			return err
		}
		if err := User().ResetPassword(ctx, []int64{heldBack}, "Reset-Pass-8462!"); err == nil || !strings.Contains(err.Error(), "超出你的权限范围") {
			return fmt.Errorf("an account whose only lasting role is wider than the operator must not be manageable, got %v", err)
		}
		lasting, err := insertGrantEffectUser(ctx, tx, 0, ef.wide, ef.lasting)
		if err != nil {
			return err
		}
		if err := User().ResetPassword(ctx, []int64{lasting}, "Reset-Pass-8462!"); err != nil {
			return fmt.Errorf("an account restricted by a lasting role stays manageable, got %v", err)
		}
		return nil
	})
}
