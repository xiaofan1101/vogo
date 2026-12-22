package role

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
	systemaccess "vogo/internal/service/system/access"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// dormantGrantFixture 操作人看不到姓名。wide 没写字段规则（姓名默认可编辑），restriction 隐藏姓名；两个角色都由 dormant
// 改成此刻和以后都不会生效的状态。
type dormantGrantFixture struct {
	wide, restriction int64
}

func setupDormantGrantFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, dormant func(context.Context, gdb.TX, int64) error) (dormantGrantFixture, error) {
	var df dormantGrantFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit", "system:role:edit"}); err != nil {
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
		if err := dormant(ctx, tx, *id); err != nil {
			return df, err
		}
	}
	return df, bizfixture.SetRoleFieldPermissions(ctx, tx, df.restriction, "system:user.realName:hidden")
}

// 已停用、已过期的角色此刻不生效，不在账号的字段时间线里；但以后可能被别人重新启用或延长有效期，到时账号就拿到
// 这个角色的全部字段。授予上限按整个角色计算，与菜单、数据范围不看角色状态的做法一致。每种组合单独一个夹具事务。
func TestGrantingADormantRoleIsCheckedAsTheWholeRolePostgres(t *testing.T) {
	dormancies := []struct {
		name  string
		apply func(context.Context, gdb.TX, int64) error
	}{
		{"disabled", func(ctx context.Context, tx gdb.TX, roleId int64) error {
			_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Id: roleId}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update()
			return err
		}},
		{"expired", func(ctx context.Context, tx gdb.TX, roleId int64) error {
			return bizfixture.SetRoleValidity(ctx, tx, roleId, nil, bizfixture.HoursFromNow(-1))
		}},
	}
	grants := []struct {
		name  string
		grant func(context.Context, gdb.TX, int64) error
	}{
		{"create an account", func(ctx context.Context, _ gdb.TX, roleId int64) error {
			return systemuser.Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("dormant_%d", snowflake.GenID()), Password: "Dormant-Grant-8462!",
				Status: 1, RoleIds: []int64{roleId}})
		}},
		{"replace account roles", func(ctx context.Context, tx gdb.TX, roleId int64) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0)
			if err != nil {
				return err
			}
			return replaceAccountRoles(ctx, tx, target, roleId)
		}},
		{"add a member", func(ctx context.Context, tx gdb.TX, roleId int64) error {
			target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0)
			if err != nil {
				return err
			}
			return New().AddMembers(ctx, roleId, []int64{target})
		}},
	}
	for _, dormancy := range dormancies {
		for _, grant := range grants {
			t.Run(dormancy.name+"/"+grant.name, func(t *testing.T) {
				bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
					df, err := setupDormantGrantFixture(ctx, tx, f, dormancy.apply)
					if err != nil {
						return err
					}
					if err := grant.grant(ctx, tx, df.wide); err == nil || !strings.Contains(err.Error(), "超出自己的字段权限") {
						return fmt.Errorf("granting a %s role wider than the operator must be rejected, got %v", dormancy.name, err)
					}
					return nil
				})
			})
		}
	}
	// 整个角色都在操作人上限内时照常授予。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		df, err := setupDormantGrantFixture(ctx, tx, f, dormancies[0].apply)
		if err != nil {
			return err
		}
		for _, grant := range grants {
			if err := grant.grant(ctx, tx, df.restriction); err != nil {
				return fmt.Errorf("%s with a disabled role within the operator must be allowed, got %v", grant.name, err)
			}
		}
		return nil
	})
}
