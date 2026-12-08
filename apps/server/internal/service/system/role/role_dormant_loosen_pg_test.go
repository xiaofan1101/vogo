package role

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// dormantLoosenFixture 操作人看不到姓名。restriction 隐藏姓名，wide 没写字段规则（姓名默认可编辑）。操作人经服务把两个
// 角色一起授给 target：此刻合并后姓名隐藏，照常允许。
type dormantLoosenFixture struct {
	wide, restriction, target int64
}

func setupDormantLoosenFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (dormantLoosenFixture, error) {
	var df dormantLoosenFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:role:edit", "system:role:delete"}); err != nil {
		return df, err
	}
	actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
	if err != nil {
		return df, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
		return df, err
	}
	for _, id := range []*int64{&df.wide, &df.restriction} {
		if *id, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
			return df, err
		}
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, df.restriction, "system:user.realName:hidden"); err != nil {
		return df, err
	}
	if df.target, err = bizfixture.InsertGrantEffectUser(ctx, tx, 0); err != nil {
		return df, err
	}
	for _, roleId := range []int64{df.restriction, df.wide} {
		if err := Role().AddMembers(ctx, roleId, []int64{df.target}); err != nil {
			return df, fmt.Errorf("granting the wide role behind a lasting restriction must be allowed, got %w", err)
		}
	}
	return df, nil
}

// addRestriction 再建一个隐藏姓名的角色直接授给账号，untilHours 为 0 表示长期有效，否则若干小时后到期。
func addRestriction(ctx context.Context, tx gdb.TX, userId int64, untilHours int) (int64, error) {
	roleId, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
	if err != nil {
		return 0, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, roleId, "system:user.realName:hidden"); err != nil {
		return 0, err
	}
	if untilHours != 0 {
		if err := bizfixture.SetRoleValidity(ctx, tx, roleId, nil, bizfixture.HoursFromNow(untilHours)); err != nil {
			return 0, err
		}
	}
	_, err = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: userId, RoleId: roleId}).Insert()
	return roleId, err
}

// disableRoleDirectly 模拟有权限的人停用角色，不经过操作人的检查。
func disableRoleDirectly(ctx context.Context, tx gdb.TX, roleId int64) error {
	_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Id: roleId}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update()
	return err
}

// dormantRoleStates 让角色此刻和以后都不会生效的两种方式：有权限的人停用，或者有效期已过。
var dormantRoleStates = []struct {
	name  string
	apply func(context.Context, gdb.TX, int64) error
}{
	{"disabled", disableRoleDirectly},
	{"expired", func(ctx context.Context, tx gdb.TX, roleId int64) error {
		return bizfixture.SetRoleValidity(ctx, tx, roleId, nil, bizfixture.HoursFromNow(-1))
	}},
}

// 宽角色停用或过期后不在账号的字段时间线里，但以后可能被有权限的人重新启用或延长，到时账号就拿到它的全部字段。
// 放宽检查把成员剩下的已停用、已过期角色按整个角色计入，与授予按整个角色同一口径：停用、删除最后压住它的限制角色，
// 或者只在另一个限制角色到期后才失去限制，都不能让它重新生效后超出操作人。从账号侧移出或换掉限制角色时，账号持有
// 超出操作人的休眠角色，管理检查先拒绝（见 TestManagingAnAccountHoldingADormantWideRoleIsRejectedPostgres）。
// 每种组合单独一个夹具事务。
func TestLooseningAnAccountBehindADormantWideRoleIsRejectedPostgres(t *testing.T) {
	actions := []struct {
		name   string
		action func(context.Context, gdb.TX, dormantLoosenFixture) error
	}{
		{"disable the restriction", func(ctx context.Context, _ gdb.TX, df dormantLoosenFixture) error {
			return Role().SetStatus(ctx, []int64{df.restriction}, consts.StatusDisabled)
		}},
		{"delete the restriction", func(ctx context.Context, _ gdb.TX, df dormantLoosenFixture) error {
			return Role().Delete(ctx, []int64{df.restriction})
		}},
		{"disable the lasting restriction behind an expiring one", func(ctx context.Context, tx gdb.TX, df dormantLoosenFixture) error {
			if _, err := addRestriction(ctx, tx, df.target, 24); err != nil {
				return err
			}
			return Role().SetStatus(ctx, []int64{df.restriction}, consts.StatusDisabled)
		}},
	}
	for _, dormancy := range dormantRoleStates {
		for _, tc := range actions {
			t.Run(dormancy.name+"/"+tc.name, func(t *testing.T) {
				bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
					df, err := setupDormantLoosenFixture(ctx, tx, f)
					if err != nil {
						return err
					}
					if err := dormancy.apply(ctx, tx, df.wide); err != nil {
						return err
					}
					if err := tc.action(ctx, tx, df); err == nil || !strings.Contains(err.Error(), "已停用、已过期的角色重新生效后") {
						return fmt.Errorf("%s must not leave the %s wide role able to loosen the account beyond the operator, got %v", tc.name, dormancy.name, err)
					}
					return nil
				})
			})
		}
	}
}

// 账号还有别的长期限制角色，或者剩下的休眠角色本身在操作人上限内时，休眠角色重新生效也不会超出操作人，照常允许。
func TestLooseningAnAccountWithDormantRolesWithinTheOperatorIsAllowedPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, dormantLoosenFixture) error
	}{
		{"another lasting restriction stays", func(ctx context.Context, tx gdb.TX, df dormantLoosenFixture) error {
			if err := disableRoleDirectly(ctx, tx, df.wide); err != nil {
				return err
			}
			if _, err := addRestriction(ctx, tx, df.target, 0); err != nil {
				return err
			}
			return Role().SetStatus(ctx, []int64{df.restriction}, consts.StatusDisabled)
		}},
		{"the dormant role is within the operator", func(ctx context.Context, tx gdb.TX, df dormantLoosenFixture) error {
			if err := Role().RemoveMembers(ctx, df.wide, []int64{df.target}); err != nil {
				return err
			}
			dormant, err := addRestriction(ctx, tx, df.target, 0)
			if err != nil {
				return err
			}
			if err := disableRoleDirectly(ctx, tx, dormant); err != nil {
				return err
			}
			return Role().RemoveMembers(ctx, df.restriction, []int64{df.target})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				df, err := setupDormantLoosenFixture(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, df); err != nil {
					return fmt.Errorf("%s must be allowed, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
}
