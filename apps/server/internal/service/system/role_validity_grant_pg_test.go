package system

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
)

// editRoleValidity 只改角色的有效期，其余内容按原样提交。
func editRoleValidity(ctx context.Context, tx gdb.TX, roleId int64, validFrom, validUntil *gtime.Time) error {
	role, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId}).Fields("name,code,data_scope").One()
	if err != nil {
		return err
	}
	return Role().Edit(ctx, &model.RoleEditInput{Id: roleId, Name: role["name"].String(), Code: role["code"].String(),
		DataScope: role["data_scope"].Int(), Status: 1, ValidFrom: validFrom, ValidUntil: validUntil})
}

func setRoleValidity(ctx context.Context, tx gdb.TX, roleId int64, validFrom, validUntil *gtime.Time) error {
	_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId}).Data(struct {
		ValidFrom  any `orm:"valid_from"`
		ValidUntil any `orm:"valid_until"`
	}{ValidFrom: validFrom, ValidUntil: validUntil}).Update()
	return err
}

func hoursFromNow(hours int) *gtime.Time {
	return gtime.New(time.Now().Add(time.Duration(hours) * time.Hour))
}

// 缩短有效期、推迟生效会让角色在将来某时刻失效，到时成员的字段权限放宽，按停用处理。
// 被拒绝的操作在请求事务里整体回滚，所以每种操作单独一个夹具事务。
func TestShorteningARoleCannotLoosenMembersBeyondTheOperatorPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, loosenFixture) error
	}{
		{"set an expiry on a permanent role", func(ctx context.Context, tx gdb.TX, lf loosenFixture) error {
			return editRoleValidity(ctx, tx, lf.hidden, nil, hoursFromNow(24))
		}},
		{"bring the expiry forward", func(ctx context.Context, tx gdb.TX, lf loosenFixture) error {
			if err := setRoleValidity(ctx, tx, lf.hidden, nil, hoursFromNow(48)); err != nil {
				return err
			}
			return editRoleValidity(ctx, tx, lf.hidden, nil, hoursFromNow(24))
		}},
		{"postpone a pending role", func(ctx context.Context, tx gdb.TX, lf loosenFixture) error {
			if err := setRoleValidity(ctx, tx, lf.hidden, hoursFromNow(1), nil); err != nil {
				return err
			}
			return editRoleValidity(ctx, tx, lf.hidden, hoursFromNow(2), nil)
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
					return fmt.Errorf("%s must not loosen members beyond the operator, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 成员还有其他同样严格的角色时，缩短有效期不会放宽，可以正常保存。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		lf, err := setupFieldLoosenFixture(ctx, tx, f, "realName")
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
		if _, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, lf.hidden, another); err != nil {
			return err
		}
		if err := editRoleValidity(ctx, tx, another, nil, hoursFromNow(24)); err != nil {
			return fmt.Errorf("shortening a role that loosens nobody must be allowed, got %v", err)
		}
		return nil
	})
}

// 延长有效期、提前生效等于重新授出这个角色，按授予角色的规则检查。
func TestExtendingARoleIsTreatedAsGrantingItPostgres(t *testing.T) {
	cases := []struct {
		name       string
		from, till *gtime.Time
		edit       func(context.Context, gdb.TX, int64) error
	}{
		{"clear the expiry", nil, hoursFromNow(24), func(ctx context.Context, tx gdb.TX, role int64) error {
			return editRoleValidity(ctx, tx, role, nil, nil)
		}},
		{"push the expiry later", nil, hoursFromNow(24), func(ctx context.Context, tx gdb.TX, role int64) error {
			return editRoleValidity(ctx, tx, role, nil, hoursFromNow(48))
		}},
		{"start a pending role earlier", hoursFromNow(24), nil, func(ctx context.Context, tx gdb.TX, role int64) error {
			return editRoleValidity(ctx, tx, role, nil, nil)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit"}); err != nil {
					return err
				}
				role, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:delete")
				if err != nil {
					return err
				}
				if err := setRoleValidity(ctx, tx, role, tc.from, tc.till); err != nil {
					return err
				}
				if err := tc.edit(ctx, tx, role); err == nil || !strings.Contains(err.Error(), "菜单或按钮权限") {
					return fmt.Errorf("%s re-grants menus beyond the operator and must be rejected, got %v", tc.name, err)
				}
				// 角色授出的内容都在操作人上限内时，延长有效期照常允许。
				inside, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:role:edit")
				if err != nil {
					return err
				}
				if err := setRoleValidity(ctx, tx, inside, tc.from, tc.till); err != nil {
					return err
				}
				if err := tc.edit(ctx, tx, inside); err != nil {
					return fmt.Errorf("%s of a role within the operator must stay allowed, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
}

// 操作人不能改自己账号的有效期：缩短会把自己锁在外面，延长等于给自己续期。
func TestOperatorsCannotChangeTheirOwnAccountValidityPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:edit"}); err != nil {
			return err
		}
		self, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username,real_name,status").One()
		if err != nil {
			return err
		}
		err = User().Edit(ctx, &model.UserEditInput{Id: f.Actor, Username: self["username"].String(), RealName: self["real_name"].String(),
			Status: self["status"].Int(), ValidUntil: hoursFromNow(24 * 30)})
		if err == nil || !strings.Contains(err.Error(), "有效期") {
			return fmt.Errorf("changing one's own account validity must be rejected, got %v", err)
		}
		return nil
	})
}
