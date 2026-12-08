package identity

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/base/pgmodel"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 把自己的企业身份绑到别人的账号上，再走企业登录就能以对方身份登录：与重置密码一样，目标权限不能超出操作人。
func TestIdentityBindCannotTakeOverAccountsAboveTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		sourceID, identityID := snowflake.GenID(), snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "oidc", Name: "接管回归", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "attacker", Username: "attacker", Status: "active"}).Insert()); err != nil {
			return err
		}
		strong, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:delete")
		if err != nil {
			return err
		}
		target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, strong)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:identity-source:bind"}); err != nil {
			return err
		}
		if err := IdentitySource().Bind(ctx, identityID, target); err == nil || !strings.Contains(err.Error(), "超出") {
			return fmt.Errorf("binding an identity to an account above the operator must be rejected, got %v", err)
		}
		bound, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{Id: identityID}).Fields("user_id").Value()
		if err != nil || bound.Int64() != 0 {
			return fmt.Errorf("the identity must stay unbound, user=%v err=%v", bound, err)
		}
		return nil
	})
}

// 停用的身份源重新启用后，已有映射会在登录时重新授出角色，操作人授不出的角色不能借此恢复。
func TestIdentitySourceReenableChecksExistingMappingsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		sourceID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "ldap", Name: "重新启用回归", Status: consts.StatusDisabled, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		wide, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeAll)
		if err != nil {
			return err
		}
		if _, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: tenant, SourceId: sourceID, ExternalGroup: "ops", RoleId: wide}).Insert(); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:identity-source:manage"}); err != nil {
			return err
		}
		if err := IdentitySource().SetStatus(ctx, sourceID, 1, consts.StatusEnabled); err == nil || !strings.Contains(err.Error(), "全部数据") {
			return fmt.Errorf("re-enabling a source whose mappings exceed the operator must be rejected, got %v", err)
		}
		return nil
	})
}
