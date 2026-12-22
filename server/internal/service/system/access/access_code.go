package access

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

const (
	MenuTypeButton = 3
)

// GetAccessCodes 获取用户权限码（按钮权限）
func GetAccessCodes(ctx context.Context, userId int64) ([]string, error) {
	tenantId := bizctx.TenantID(ctx)

	// 获取用户角色ID
	roleIds, err := RoleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}
	if len(roleIds) == 0 {
		return []string{}, nil
	}

	roleCodes, err := RoleCodesForIds(ctx, tenantId, roleIds)
	if err != nil {
		return nil, err
	}
	menus := effectiveRoleMenuModel(dao.AdminMenu.Ctx(ctx), tenantId, roleIds)
	if HasPlatformSuperRoleCode(tenantId, roleCodes) {
		menus = effectiveMenuModel(dao.AdminMenu.Ctx(ctx), tenantId)
	}
	codeVals, err := effectiveButtonCodesModel(menus).Array()
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(codeVals))
	for _, v := range codeVals {
		codes = append(codes, v.String())
	}
	return codes, nil
}

// HasAnyAccessCode 判断用户是否真正拥有任一权限码（见 menu_effective.go）。
func HasAnyAccessCode(ctx context.Context, userId int64, requiredCodes []string) (bool, error) {
	if len(requiredCodes) == 0 {
		return true, nil
	}

	tenantId := bizctx.TenantID(ctx)
	allowed := false
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		allowed, err = UserHasAnyAccessCodeTx(ctx, tx, tenantId, userId, requiredCodes)
		return err
	})
	return allowed, err
}

// RequireAccessCode 要求当前操作人持有 code，否则返回提示编码为 key 的无权限错误。保存接口能顺带改变发布、启停状态时，
// 用它补上状态接口单独要求的权限码，不能让只有新增或编辑权限的账号借保存绕过。
func RequireAccessCode(ctx context.Context, code, key string) error {
	allowed, err := HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, key)
	}
	return nil
}

func RoleIdsForUserTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) ([]int64, error) {
	return roleIdsForUserModel(dao.AdminRole.Ctx(ctx).TX(tx), tenantId, userId)
}

// CurrentPlatformAdminTx 只认可平台租户里当前生效的内置超级管理员、管理员角色。
// 系统配置的编辑权限也能授给普通角色，不能用它判断管理员身份。
func CurrentPlatformAdminTx(ctx context.Context, tx gdb.TX) (bool, error) {
	tenantID, userID := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	if tenantID != consts.DefaultTenantId || userID <= 0 {
		return false, nil
	}
	count, err := effectiveUserRoleModel(dao.AdminRole.Ctx(ctx).TX(tx), tenantID).
		Where("ur.user_id", userID).
		Where("r.is_builtin", true).
		WhereIn("r.code", []string{consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin}).
		Count()
	return count > 0, err
}

func HasPlatformSuperRoleCode(tenantId string, roleCodes []string) bool {
	if tenantId != consts.DefaultTenantId {
		return false
	}
	for _, code := range roleCodes {
		if code == consts.RoleCodePlatformSuperAdmin {
			return true
		}
	}
	return false
}

func RoleCodesForIds(ctx context.Context, tenantId string, roleIds []int64) ([]string, error) {
	return roleCodesForIdsModel(dao.AdminRole.Ctx(ctx), tenantId, roleIds)
}

func roleCodesForIdsModel(roleModel *gdb.Model, tenantId string, roleIds []int64) ([]string, error) {
	if len(roleIds) == 0 {
		return []string{}, nil
	}
	vals, err := roleModel.
		Fields("code").
		Where(do.AdminRole{TenantId: tenantId, Status: 1}).
		WhereIn("id", roleIds).
		Array()
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(vals))
	for _, v := range vals {
		codes = append(codes, v.String())
	}
	return codes, nil
}

func RoleCodesForIdsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) ([]string, error) {
	return roleCodesForIdsModel(dao.AdminRole.Ctx(ctx).TX(tx), tenantId, roleIds)
}

func RoleIdsForUser(ctx context.Context, tenantId string, userId int64) ([]int64, error) {
	return roleIdsForUserModel(dao.AdminRole.Ctx(ctx), tenantId, userId)
}

func roleIdsForUserModel(roleModel *gdb.Model, tenantId string, userId int64) ([]int64, error) {
	roleVals, err := effectiveUserRoleModel(roleModel, tenantId).Where("ur.user_id", userId).Fields("r.id").Array()
	if err != nil {
		return nil, err
	}
	roleIds := make([]int64, 0, len(roleVals))
	for _, v := range roleVals {
		roleIds = append(roleIds, v.Int64())
	}
	return roleIds, nil
}

func PlatformSuperAdminRoleId(ctx context.Context, tenantId string, lock bool) (int64, error) {
	return PlatformSuperAdminRoleIdTx(ctx, nil, tenantId, lock)
}

func PlatformSuperAdminRoleIdTx(ctx context.Context, tx gdb.TX, tenantId string, lock bool) (int64, error) {
	if tenantId != consts.DefaultTenantId {
		return 0, nil
	}
	var row struct {
		Id int64 `json:"id"`
	}
	model := BindDataScopeTransaction(dao.AdminRole.Ctx(ctx), tx).
		Fields("id").
		Where(do.AdminRole{TenantId: tenantId, Code: consts.RoleCodePlatformSuperAdmin}).
		Where("is_builtin", true)
	if lock {
		model = model.LockUpdate()
	}
	if err := model.Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return 0, err
	}
	if row.Id == 0 {
		return 0, inputerror.New(consts.CodeError, "role.super_admin_missing")
	}
	return row.Id, nil
}

func UserHasPlatformSuperAdminRoleTx(ctx context.Context, tx gdb.TX, tenantId string, userId, superRoleId int64) (bool, error) {
	if superRoleId == 0 {
		return false, nil
	}
	count, err := BindDataScopeTransaction(dao.AdminUserRole.Ctx(ctx), tx).
		Where(do.AdminUserRole{TenantId: tenantId, UserId: userId, RoleId: superRoleId}).
		Count()
	return count > 0, err
}

func effectiveUserRoleModel(roleModel *gdb.Model, tenantId string) *gdb.Model {
	return roleModel.
		As("r").
		Unscoped().InnerJoin(consts.EffectiveUserRolesSQL+" ur", "ur.role_id = r.id AND ur.tenant_id = r.tenant_id").Where("r.deleted_at IS NULL").
		Where("ur.tenant_id", tenantId).
		Where("r.tenant_id", tenantId).
		Where("r.status", 1).
		Where("(r.valid_from IS NULL OR r.valid_from <= NOW())").
		Where("(r.valid_until IS NULL OR r.valid_until >= NOW())")
}
