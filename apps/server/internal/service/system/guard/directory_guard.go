package guard

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func RevokeUserIdentitiesTx(ctx context.Context, tx gdb.TX, tenant string, id int64, purge bool) error {
	if _, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, UserId: id}).Delete(); err != nil {
		return err
	}
	values := do.AdminExternalIdentity{Status: "revoked", Reason: "identity.reason_local_account_deleted", ValidUntil: gtime.Now()}
	if purge {
		values.UserId = gdb.Raw("NULL")
	}
	_, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, UserId: id}).Data(values).Update()
	return err
}

// Directory-owned profile fields cannot be overwritten through ordinary user/profile endpoints.
func EnsureDirectoryProfileTx(ctx context.Context, tx gdb.TX, tenant string, userID int64, name, email, phone string, dept *int64) error {
	var row entity.AdminUser
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("id,identity_source_id,real_name,email,phone,dept_id").LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if row.Id == 0 {
		return inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	if row.IdentitySourceId != 0 && (row.RealName != name || row.Email != email || row.Phone != phone || dept != nil && row.DeptId != *dept) {
		return inputerror.Invalid("identity.profile_managed_by_source")
	}
	return nil
}

// Built-in administrators must remain local even when roles are assigned after binding.
func EnsureDirectoryRolesTx(ctx context.Context, tx gdb.TX, tenant string, userID int64, roleIDs []int64) error {
	if len(roleIDs) == 0 {
		return nil
	}
	var row entity.AdminUser
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("identity_source_id").LockUpdate().Scan(&row); err != nil {
		return err
	}
	if row.IdentitySourceId == 0 {
		return nil
	}
	count, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant}).WhereIn("id", roleIDs).Where("is_builtin", true).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("identity.enterprise_admin_role_forbidden")
	}
	return nil
}

// Directory credentials are managed at their source; ordinary password endpoints cannot create a fallback.
func EnsureLocalCredentialTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	var row entity.AdminUser
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: id}).Fields("id,identity_source_id,local_login_enabled").LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if row.Id == 0 {
		return inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	if row.IdentitySourceId != 0 || !row.LocalLoginEnabled {
		return inputerror.Invalid("identity.password_managed_by_source")
	}
	return nil
}
