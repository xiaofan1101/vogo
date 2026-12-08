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
	systemaccess "vogo/internal/service/system/access"
)

func LockPlatformSuperAdminRoleTx(ctx context.Context, tx gdb.TX, tenantId string) (int64, error) {
	return systemaccess.PlatformSuperAdminRoleIdTx(ctx, tx, tenantId, true)
}

func ValidatePlatformSuperAdminMutationActor(ctx context.Context, tenantId string, actorUserId, superRoleId int64, protected bool) error {
	return validatePlatformSuperAdminMutationActorTx(ctx, nil, tenantId, actorUserId, superRoleId, protected)
}

func countEffectivePlatformSuperAdmins(ctx context.Context, tenantId string, superRoleId, excludeUserId int64) (int, error) {
	if superRoleId == 0 {
		return 0, nil
	}
	model := effectivePlatformSuperAdminModel(ctx, tenantId, superRoleId)
	if excludeUserId > 0 {
		model = model.Where("u.id <> ?", excludeUserId)
	}
	return model.Count()
}

func CountPermanentPlatformSuperAdmins(ctx context.Context, tenantId string, superRoleId, excludeUserId int64) (int, error) {
	if superRoleId == 0 {
		return 0, nil
	}
	model := platformSuperAdminUserModel(ctx, tenantId, superRoleId).
		Where("u.status", consts.StatusEnabled).
		WhereNull("u.valid_from").
		WhereNull("u.valid_until")
	if excludeUserId > 0 {
		model = model.Where("u.id <> ?", excludeUserId)
	}
	return model.Count()
}

func effectivePlatformSuperAdminModel(ctx context.Context, tenantId string, superRoleId int64) *gdb.Model {
	return platformSuperAdminUserModel(ctx, tenantId, superRoleId).
		Where("u.status", consts.StatusEnabled).
		Where("(u.valid_from IS NULL OR u.valid_from <= NOW())").
		Where("(u.valid_until IS NULL OR u.valid_until >= NOW())")
}

func IsPermanentPlatformSuperAdminAccount(status int, validFrom, validUntil *gtime.Time) bool {
	return status == consts.StatusEnabled && validFrom == nil && validUntil == nil
}

func LoadUserProtectionState(ctx context.Context, tenantId string, userId int64, lock bool) (UserProtectionState, error) {
	var state UserProtectionState
	model := dao.AdminUser.Ctx(ctx).
		Fields("id, status, valid_from, valid_until").
		Where(do.AdminUser{Id: userId, TenantId: tenantId})
	if lock {
		model = model.LockUpdate()
	}
	if err := model.Scan(&state); err != nil && !pgmodel.IsNoRows(err) {
		return UserProtectionState{}, err
	}
	if state.Id == 0 {
		return UserProtectionState{}, inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	return state, nil
}

func LockPlatformSuperAdminRole(ctx context.Context, tenantId string) (int64, error) {
	return systemaccess.PlatformSuperAdminRoleId(ctx, tenantId, true)
}

func platformSuperAdminUserModel(ctx context.Context, tenantId string, superRoleId int64) *gdb.Model {
	return dao.AdminUser.Ctx(ctx).
		As("u").
		InnerJoin("admin_user_role ur", "ur.user_id = u.id AND ur.tenant_id = u.tenant_id AND ur.deleted_at IS NULL").
		Where("u.tenant_id", tenantId).
		Where("ur.role_id", superRoleId)
}

func userIsEffectivePlatformSuperAdmin(ctx context.Context, tenantId string, userId, superRoleId int64) (bool, error) {
	return userIsEffectivePlatformSuperAdminTx(ctx, nil, tenantId, userId, superRoleId)
}

func userIsEffectivePlatformSuperAdminTx(ctx context.Context, tx gdb.TX, tenantId string, userId, superRoleId int64) (bool, error) {
	if superRoleId == 0 {
		return false, nil
	}
	count, err := systemaccess.BindDataScopeTransaction(effectivePlatformSuperAdminModel(ctx, tenantId, superRoleId), tx).
		Where("u.id", userId).
		Count()
	return count > 0, err
}

type UserProtectionState struct {
	Id         int64       `json:"id"`
	Status     int         `json:"status"`
	ValidFrom  *gtime.Time `json:"valid_from"`
	ValidUntil *gtime.Time `json:"valid_until"`
}

func ValidateLastPlatformSuperAdmin(currentPermanent, nextPermanent bool, otherPermanentCount int) error {
	if currentPermanent && !nextPermanent && otherPermanentCount == 0 {
		return inputerror.New(consts.CodeNoPermission, "user.super_admin_keep_one")
	}
	return nil
}

func validatePlatformSuperAdminMutationActorTx(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	actorUserId int64,
	superRoleId int64,
	protected bool,
) error {
	if !protected {
		return nil
	}
	allowed, err := userIsEffectivePlatformSuperAdminTx(ctx, tx, tenantId, actorUserId, superRoleId)
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, "user.super_admin_manage_only")
	}
	return nil
}
