package guard

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

func TestPrivilegedAccountSetAndSeedPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const tenant = consts.DefaultTenantId
		codes, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Type: 3}).Fields("auth_code").Array()
		if err != nil {
			return err
		}
		present := map[string]bool{}
		for _, v := range codes {
			present[v.String()] = true
		}
		for _, code := range privilegedAccessCodes {
			if !present[code] {
				return fmt.Errorf("missing seeded button %s", code)
			}
		}
		read, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, "system:user:list", "system:user:security")
		if err != nil {
			return err
		}
		write, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, "system:user:resetPwd")
		if err != nil {
			return err
		}
		admin, err := bizfixture.BuiltinPlatformAdminRoleID(ctx, tx)
		if err != nil {
			return err
		}
		inactive, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, "system:role:edit")
		if err != nil {
			return err
		}
		if err = bizfixture.SetRoleValidity(ctx, tx, inactive, nil, bizfixture.HoursFromNow(-1)); err != nil {
			return err
		}
		expected := map[int64]bool{}
		for _, tc := range []struct {
			roles []int64
			want  bool
		}{
			{nil, false}, {[]int64{read}, false}, {[]int64{read, write}, true}, {[]int64{inactive}, false}, {[]int64{admin}, true}, {[]int64{write, admin}, true},
		} {
			id, e := bizfixture.InsertGrantEffectUser(ctx, tx, 0, tc.roles...)
			if e != nil {
				return e
			}
			expected[id] = tc.want
		}
		ids, err := PrivilegedAccountIdsTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		for id, want := range expected {
			one, e := IsPrivilegedAccountTx(ctx, tx, tenant, id)
			if e != nil {
				return e
			}
			if one != want || slices.Contains(ids, id) != want {
				return fmt.Errorf("user %d privilege: single=%v bulk=%v want=%v", id, one, slices.Contains(ids, id), want)
			}
		}
		return nil
	})
}
