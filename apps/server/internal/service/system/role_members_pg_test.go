package system

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func TestRoleMembersAddAndRemoveUsersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := Role().AddMembers(ctx, f.Role, []int64{f.User}); err != nil {
			return err
		}
		// 已经是成员时再次加入不报错，也不产生重复关系。
		if err := Role().AddMembers(ctx, f.Role, []int64{f.User}); err != nil {
			return err
		}
		roles, err := loadUserRoleIds(ctx, consts.DefaultTenantId, f.User)
		if err != nil {
			return err
		}
		if countInt64(roles, f.Role) != 1 {
			t.Fatalf("user must hold the role exactly once, got %v", roles)
		}

		if err := Role().RemoveMembers(ctx, f.Role, []int64{f.User}); err != nil {
			return err
		}
		if roles, err = loadUserRoleIds(ctx, consts.DefaultTenantId, f.User); err != nil {
			return err
		}
		if containsInt64(roles, f.Role) {
			t.Fatalf("removed member still holds the role: %v", roles)
		}

		err = Role().AddMembers(ctx, utility.GenID(), []int64{f.User})
		if err == nil || !strings.Contains(err.Error(), "不可分配的角色") {
			t.Fatalf("a role outside the tenant must be rejected, got %v", err)
		}
		err = Role().AddMembers(ctx, f.Role, []int64{utility.GenID()})
		if err == nil || !strings.Contains(err.Error(), "用户不存在") {
			t.Fatalf("a user outside the tenant must be rejected, got %v", err)
		}
		return nil
	})
}

func countInt64(values []int64, target int64) int {
	count := 0
	for _, value := range values {
		if value == target {
			count++
		}
	}
	return count
}
