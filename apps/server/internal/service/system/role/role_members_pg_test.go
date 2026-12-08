package role

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemguard "vogo/internal/service/system/guard"
	"vogo/utility/batchids"

	"github.com/gogf/gf/v2/os/gtime"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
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
		roles, err := systemguard.LoadUserRoleIds(ctx, consts.DefaultTenantId, f.User)
		if err != nil {
			return err
		}
		if countInt64(roles, f.Role) != 1 {
			t.Fatalf("user must hold the role exactly once, got %v", roles)
		}

		if err := Role().RemoveMembers(ctx, f.Role, []int64{f.User}); err != nil {
			return err
		}
		if roles, err = systemguard.LoadUserRoleIds(ctx, consts.DefaultTenantId, f.User); err != nil {
			return err
		}
		if batchids.Contains(roles, f.Role) {
			t.Fatalf("removed member still holds the role: %v", roles)
		}

		err = Role().AddMembers(ctx, snowflake.GenID(), []int64{f.User})
		if err == nil || !strings.Contains(err.Error(), "不可分配的角色") {
			t.Fatalf("a role outside the tenant must be rejected, got %v", err)
		}
		err = Role().AddMembers(ctx, f.Role, []int64{snowflake.GenID()})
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

func TestRoleMembersRejectRemovingDirectoryGrantedRolePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		sourceID, identityID, mappingID, roleID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		tenant := consts.DefaultTenantId
		steps := []func() error{
			func() error {
				_, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roleID, TenantId: tenant, Name: "目录角色", Code: fmt.Sprintf("directory_%d", roleID), DataScope: 4, Status: 1}).Insert()
				return err
			},
			func() error {
				_, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Name: "测试目录", Kind: "ldap", Status: 1, Version: 1}).Insert()
				return err
			},
			func() error {
				_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User}).Data(do.AdminUser{IdentitySourceId: sourceID}).Update()
				return err
			},
			func() error {
				_, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "ext-1", UserId: f.User, Username: f.Username, Status: "active", SourceVersion: 1, ValidUntil: gtime.NewFromTime(time.Now().Add(time.Hour))}).Insert()
				return err
			},
			func() error {
				_, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: mappingID, TenantId: tenant, SourceId: sourceID, ExternalGroup: "group", RoleId: roleID}).Insert()
				return err
			},
			func() error {
				_, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Data(do.AdminIdentityRoleGrant{Id: snowflake.GenID(), TenantId: tenant, SourceId: sourceID, IdentityId: identityID, MappingId: mappingID, UserId: f.User, RoleId: roleID}).Insert()
				return err
			},
		}
		for _, step := range steps {
			if err := step(); err != nil {
				return err
			}
		}
		err := Role().RemoveMembers(ctx, roleID, []int64{f.User})
		if err == nil || !strings.Contains(err.Error(), "身份源") {
			t.Fatalf("removing a role granted by an identity source must say where to change it, got %v", err)
		}
		return nil
	})
}
