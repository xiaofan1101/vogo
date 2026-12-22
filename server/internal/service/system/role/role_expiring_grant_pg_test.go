package role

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
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// expiringGrantFixture 操作人看不到姓名。wide 没写字段规则，姓名按默认可编辑；lasting 长期隐藏姓名；
// expiring 同样隐藏姓名，但一天后到期。
type expiringGrantFixture struct {
	wide, lasting, expiring int64
}

func setupExpiringGrantFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (expiringGrantFixture, error) {
	var ef expiringGrantFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:role:edit"}); err != nil {
		return ef, err
	}
	actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
	if err != nil {
		return ef, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
		return ef, err
	}
	for _, id := range []*int64{&ef.wide, &ef.lasting, &ef.expiring} {
		if *id, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
			return ef, err
		}
	}
	for _, id := range []int64{ef.lasting, ef.expiring} {
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, id, "system:user.realName:hidden"); err != nil {
			return ef, err
		}
	}
	return ef, bizfixture.SetRoleValidity(ctx, tx, ef.expiring, nil, bizfixture.HoursFromNow(24))
}

// 先给账号一个即将到期的限制角色，再授予字段更宽的角色：此刻合并后不超出操作人，到期后就超出了。
// 授予时按账号的字段时间线逐个时刻与操作人比较，限制角色到期后的时段同样不能超出。每种操作单独一个夹具事务。
func TestGrantingRolesBehindAnExpiringRestrictionIsRejectedPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, expiringGrantFixture) error
	}{
		{"add member", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.expiring)
			if err != nil {
				return err
			}
			return New().AddMembers(ctx, ef.wide, []int64{target})
		}},
		{"replace account roles", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.lasting)
			if err != nil {
				return err
			}
			return replaceAccountRoles(ctx, tx, target, ef.wide, ef.expiring)
		}},
		{"replace roles of an account restricted only until expiry", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.expiring)
			if err != nil {
				return err
			}
			return replaceAccountRoles(ctx, tx, target, ef.wide, ef.expiring)
		}},
		{"disable the lasting restriction", func(ctx context.Context, tx gdb.TX, ef expiringGrantFixture) error {
			if _, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.wide, ef.lasting, ef.expiring); err != nil {
				return err
			}
			return New().SetStatus(ctx, []int64{ef.lasting}, consts.StatusDisabled)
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
		target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.lasting)
		if err != nil {
			return err
		}
		if err := New().AddMembers(ctx, ef.wide, []int64{target}); err != nil {
			return fmt.Errorf("granting a wider role behind a lasting restriction must be allowed, got %v", err)
		}
		if err := New().AddMembers(ctx, ef.expiring, []int64{target}); err != nil {
			return fmt.Errorf("granting an expiring restriction must be allowed, got %v", err)
		}
		// 账号只有会到期的角色时，到期后没有任何角色和权限；再加一个会到期的角色不算放宽。
		temporary, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.expiring)
		if err != nil {
			return err
		}
		another, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, another, "system:user.realName:hidden"); err != nil {
			return err
		}
		if err := bizfixture.SetRoleValidity(ctx, tx, another, nil, bizfixture.HoursFromNow(48)); err != nil {
			return err
		}
		if err := New().AddMembers(ctx, another, []int64{temporary}); err != nil {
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
	return systemuser.Default().Update(ctx, &model.UserUpdateInput{Id: userId, UserCreateInput: model.UserCreateInput{Username: account["username"].String(), RealName: account["real_name"].String(), Status: account["status"].Int(), RoleIds: roleIds}})
}

// 更高权限的管理员给账号配了“长期宽角色 + 有期限的限制角色”：此刻合并后不宽于受限操作人，限制角色到期后就宽了。
// 管理这个账号（例如重置密码后登录）同样要按限制角色到期后的时段判断，否则到期后操作人借这个账号看到自己看不到的字段。
func TestManagingAnAccountHeldBackOnlyByAnExpiringRestrictionIsRejectedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ef, err := setupExpiringGrantFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:user:resetPwd"}); err != nil {
			return err
		}
		actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
			return err
		}
		heldBack, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.wide, ef.expiring)
		if err != nil {
			return err
		}
		if err := systemuser.Default().ResetPassword(ctx, []int64{heldBack}, "Reset-Pass-8462!", ""); err == nil || !strings.Contains(err.Error(), "超出你的权限范围") {
			return fmt.Errorf("an account whose only lasting role is wider than the operator must not be manageable, got %v", err)
		}
		lasting, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, ef.wide, ef.lasting)
		if err != nil {
			return err
		}
		if err := systemuser.Default().ResetPassword(ctx, []int64{lasting}, "Reset-Pass-8462!", ""); err != nil {
			return fmt.Errorf("an account restricted by a lasting role stays manageable, got %v", err)
		}
		return nil
	})
}

// staggeredExpiryFixture 操作人看不到姓名。restriction 照抄操作人的限制，wide 没写字段规则（姓名默认可编辑），
// 两个角色都有到期时间。
type staggeredExpiryFixture struct {
	restriction, wide int64
}

func setupStaggeredExpiryFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, restrictionLife, wideLife time.Duration) (staggeredExpiryFixture, error) {
	var sf staggeredExpiryFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:user:resetPwd", "system:role:edit"}); err != nil {
		return sf, err
	}
	actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
	if err != nil {
		return sf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
		return sf, err
	}
	if sf.restriction, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return sf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, sf.restriction, "system:user.realName:hidden"); err != nil {
		return sf, err
	}
	if err := bizfixture.SetRoleValidity(ctx, tx, sf.restriction, nil, gtime.New(time.Now().Add(restrictionLife))); err != nil {
		return sf, err
	}
	if sf.wide, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return sf, err
	}
	return sf, bizfixture.SetRoleValidity(ctx, tx, sf.wide, nil, gtime.New(time.Now().Add(wideLife)))
}

// 限制角色 2 分钟后到期、字段更宽的角色 1 天后到期：此刻合并后不超出操作人，但所有角色都有到期时间时不能当作
// 「到期后没有权限」放行，中间那段时间账号只剩宽角色。授予和管理都按每个时段判断。每种操作单独一个夹具事务。
func TestGrantingRolesThatOutliveTheirRestrictionIsRejectedPostgres(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		action func(context.Context, gdb.TX, staggeredExpiryFixture) error
	}{
		{"create an account with both roles", "到期后", func(ctx context.Context, _ gdb.TX, sf staggeredExpiryFixture) error {
			return systemuser.Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("staggered_%d", snowflake.GenID()), Password: "Staggered-Grant-8462!",
				Status: 1, RoleIds: []int64{sf.restriction, sf.wide}})
		}},
		{"add the wide role behind the restriction", "到期后", func(ctx context.Context, tx gdb.TX, sf staggeredExpiryFixture) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, sf.restriction)
			if err != nil {
				return err
			}
			return New().AddMembers(ctx, sf.wide, []int64{target})
		}},
		{"reset the password of an account held back until the restriction expires", "超出你的权限范围", func(ctx context.Context, tx gdb.TX, sf staggeredExpiryFixture) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, sf.restriction, sf.wide)
			if err != nil {
				return err
			}
			return systemuser.Default().ResetPassword(ctx, []int64{target}, "Staggered-Grant-8462!", "")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				sf, err := setupStaggeredExpiryFixture(ctx, tx, f, 2*time.Minute, 24*time.Hour)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, sf); err == nil || !strings.Contains(err.Error(), tc.reason) {
					return fmt.Errorf("%s must be rejected once the restriction expires before the wide role, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 限制角色比宽角色到期得晚时，每个时段账号都受限制角色约束，照常允许。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		sf, err := setupStaggeredExpiryFixture(ctx, tx, f, 24*time.Hour, 2*time.Minute)
		if err != nil {
			return err
		}
		if err := systemuser.Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("staggered_%d", snowflake.GenID()), Password: "Staggered-Grant-8462!",
			Status: 1, RoleIds: []int64{sf.restriction, sf.wide}}); err != nil {
			return fmt.Errorf("a restriction that outlives the wide role must keep the grant allowed, got %v", err)
		}
		return nil
	})
}

// pendingGrantFixture 操作人的角色没写字段规则，手机号按默认隐藏；pending 一小时后才生效，生效后手机号可编辑；
// restriction 长期隐藏手机号。
type pendingGrantFixture struct {
	pending, restriction int64
}

func setupPendingGrantFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (pendingGrantFixture, error) {
	var pf pendingGrantFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:user:resetPwd", "system:role:edit"}); err != nil {
		return pf, err
	}
	var err error
	if pf.pending, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return pf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, pf.pending, "system:user.phone:editable"); err != nil {
		return pf, err
	}
	if err := bizfixture.SetRoleValidity(ctx, tx, pf.pending, bizfixture.HoursFromNow(1), nil); err != nil {
		return pf, err
	}
	if pf.restriction, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return pf, err
	}
	return pf, bizfixture.SetRoleFieldPermissions(ctx, tx, pf.restriction, "system:user.phone:hidden")
}

// 待生效的角色到点后会授出它的字段：账号那时没有别的角色压住时，字段只由这个角色决定。授予和管理都要把它生效后的
// 时段算进去，否则先授一个待生效的宽角色，到点后账号就宽于操作人。每种操作单独一个夹具事务。
func TestGrantingAPendingRoleIsCheckedFromItsStartPostgres(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		action func(context.Context, gdb.TX, pendingGrantFixture) error
	}{
		{"create an account with the pending role", "超出自己的字段权限", func(ctx context.Context, _ gdb.TX, pf pendingGrantFixture) error {
			return systemuser.Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("pending_%d", snowflake.GenID()), Password: "Pending-Grant-8462!",
				Status: 1, RoleIds: []int64{pf.pending}})
		}},
		{"add the pending role to an account without roles", "超出自己的字段权限", func(ctx context.Context, tx gdb.TX, pf pendingGrantFixture) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0)
			if err != nil {
				return err
			}
			return New().AddMembers(ctx, pf.pending, []int64{target})
		}},
		{"reset the password of an account holding only the pending role", "超出你的权限范围", func(ctx context.Context, tx gdb.TX, pf pendingGrantFixture) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, pf.pending)
			if err != nil {
				return err
			}
			return systemuser.Default().ResetPassword(ctx, []int64{target}, "Pending-Grant-8462!", "")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				pf, err := setupPendingGrantFixture(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, pf); err == nil || !strings.Contains(err.Error(), tc.reason) {
					return fmt.Errorf("%s must be rejected once the pending role starts, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 账号有长期的限制角色时，待生效的角色生效后只会让字段更严，照常允许。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		pf, err := setupPendingGrantFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, pf.restriction)
		if err != nil {
			return err
		}
		if err := New().AddMembers(ctx, pf.pending, []int64{target}); err != nil {
			return fmt.Errorf("a pending role behind a lasting restriction must be grantable, got %v", err)
		}
		return nil
	})
}
