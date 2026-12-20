package user

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemidentity "vogo/internal/service/system/identity"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 重置密码、锁定、删除、踢下线、编辑一个权限比自己大的账号，等于拿到超出自己的权限，必须拒绝；
// 目标账号的权限在自己范围内时照常管理。
func TestOperatorCannotManageAccountsWithBroaderPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ids, err := createBatchUsers(ctx, f, 1)
		if err != nil {
			return err
		}
		target := ids[0]
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{
			"system:user:list", "system:user:edit", "system:user:resetPwd", "system:user:delete", "security:online:kick",
		}); err != nil {
			return err
		}
		broader, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:list", "system:role:delete")
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: target, RoleId: broader}).Insert(); err != nil {
			return err
		}
		expectScopeError := func(err error, action string) error {
			if err == nil || !strings.Contains(err.Error(), "权限范围") {
				return fmt.Errorf("%s must be rejected for an account with broader permissions, got %v", action, err)
			}
			return nil
		}
		if err := expectScopeError(Default().ResetPassword(ctx, []int64{target}, "Takeover-9274!", ""), "resetting the password"); err != nil {
			return err
		}
		if err := expectScopeError(Default().Lock(ctx, target, gtime.Now().Add(time.Hour)), "locking"); err != nil {
			return err
		}
		if err := expectScopeError(Default().Delete(ctx, []int64{target}), "deleting"); err != nil {
			return err
		}
		if err := expectScopeError(systemsession.New().Kick(ctx, []int64{target}), "kicking offline"); err != nil {
			return err
		}
		row, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: target}).Fields("username,real_name,status").One()
		if err != nil {
			return err
		}
		edit := &model.UserUpdateInput{Id: target, UserCreateInput: model.UserCreateInput{Username: row["username"].String(), RealName: "改名", Status: row["status"].Int(), RoleIds: []int64{broader}}}
		if err := expectScopeError(Default().Update(ctx, edit), "editing"); err != nil {
			return err
		}

		within, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:list")
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: target}).Delete(); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: target, RoleId: within}).Insert(); err != nil {
			return err
		}
		return Default().ResetPassword(ctx, []int64{target}, "Within-9274-Scope!", "")
	})
}

// 撤销身份源绑定和绑定一样，只能处理自己数据范围内的账号。
func TestIdentityRevokeRequiresDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:identity-source:bind"}); err != nil {
			return err
		}
		sourceID, identityID := snowflake.GenID(), snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Name: "目录", Kind: "ldap", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "outside", Username: "outside", UserId: f.User, Status: "active"}).Insert()); err != nil {
			return err
		}
		if err := systemidentity.New().Revoke(ctx, identityID); err == nil {
			return fmt.Errorf("revoking the binding of an account outside the data scope must be rejected")
		}
		status, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: identityID}).Fields("status").Value()
		if err != nil {
			return err
		}
		if status.String() != "active" {
			return fmt.Errorf("a rejected revocation must not change the binding, status=%s", status.String())
		}
		return nil
	})
}
