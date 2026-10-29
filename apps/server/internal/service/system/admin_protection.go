package system

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/utility/batchids"
)

// 平台管理员、租户管理员的账号和角色只能由持有内置管理员角色的人管理；平台超级管理员另由
// validatePlatformSuperAdminMutationActorTx 做更严格的保护。授予角色或给角色添加菜单时，
// 新增的菜单和按钮权限不能超出操作人自己的有效权限。

var builtinAdminRoleCodes = []string{consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin, consts.RoleCodeTenantAdmin}

var protectedAdminRoleCodes = []string{consts.RoleCodePlatformAdmin, consts.RoleCodeTenantAdmin}

func builtinRoleIdsByCodeTx(ctx context.Context, tx gdb.TX, tenantId string, codes []string) ([]int64, error) {
	values, err := dao.AdminRole.Ctx(ctx).TX(tx).
		Where(do.AdminRole{TenantId: tenantId}).
		Where("is_builtin", true).
		WhereIn("code", codes).
		Fields("id").
		Array()
	if err != nil {
		return nil, err
	}
	return gconv.Int64s(values), nil
}

func intersectsInt64s(values, targets []int64) bool {
	for _, value := range values {
		if containsInt64(targets, value) {
			return true
		}
	}
	return false
}

// ensureBuiltinAdminRolesManageableTx 涉及平台管理员或租户管理员角色时，操作人必须持有生效的内置管理员角色。
func ensureBuiltinAdminRolesManageableTx(ctx context.Context, tx gdb.TX, tenantId string, actorId int64, roleIds []int64) error {
	if len(roleIds) == 0 {
		return nil
	}
	protected, err := builtinRoleIdsByCodeTx(ctx, tx, tenantId, protectedAdminRoleCodes)
	if err != nil {
		return err
	}
	if !intersectsInt64s(roleIds, protected) {
		return nil
	}
	actorRoles, err := RoleIdsForUserTx(ctx, tx, tenantId, actorId)
	if err != nil {
		return err
	}
	adminRoles, err := builtinRoleIdsByCodeTx(ctx, tx, tenantId, builtinAdminRoleCodes)
	if err != nil {
		return err
	}
	if intersectsInt64s(actorRoles, adminRoles) {
		return nil
	}
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有内置管理员可以管理管理员账号或管理员角色")
}

// ensureAccountManageableTx 管理已有账号前检查目标不是操作人无权管理的内置管理员；数据范围由调用方检查。
// 返回目标是否持有平台超级管理员角色，供调用方继续做最后一个超级管理员的保护。
func ensureAccountManageableTx(ctx context.Context, tx gdb.TX, tenantId string, actorId, superRoleId, targetId int64) (bool, error) {
	hasSuperRole, err := userHasPlatformSuperAdminRoleTx(ctx, tx, tenantId, targetId, superRoleId)
	if err != nil {
		return false, err
	}
	if err = validatePlatformSuperAdminMutationActorTx(ctx, tx, tenantId, actorId, superRoleId, hasSuperRole); err != nil {
		return false, err
	}
	return hasSuperRole, ensureAccountWithinActorScopeTx(ctx, tx, tenantId, targetId)
}

// ensureAccountWithinActorScopeTx 目标账号的角色必须是操作人能授予的：内置管理员角色只能由内置管理员管理，
// 菜单和数据范围不能超出操作人。否则重置密码、编辑或锁定后登录这个账号，就能拿到超出自己的权限。
func ensureAccountWithinActorScopeTx(ctx context.Context, tx gdb.TX, tenantId string, targetId int64) error {
	roleIds, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenantId, UserId: targetId}).Fields("role_id").Array()
	if err != nil {
		return err
	}
	if err = ensureRolesGrantableTx(ctx, tx, tenantId, gconv.Int64s(roleIds)); err == nil || gerror.Code(err).Code() != consts.CodeNoPermission {
		return err
	}
	if strings.Contains(err.Error(), "管理员") {
		return err
	}
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "该账号的权限超出你的权限范围，不能管理")
}

// ensureUserExistsTx 只确认账号在当前租户存在，不暴露其他信息。
func ensureUserExistsTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) error {
	value, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId, Id: userId}).Fields("id").Value()
	if err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if value.Int64() == 0 {
		return gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}
	return nil
}

// actorGrantableMenusTx 返回操作人可以授出的菜单：自己有效角色拥有的菜单。unrestricted 表示平台超级管理员，不受限。
func actorGrantableMenusTx(ctx context.Context, tx gdb.TX, tenantId string) (owned map[int64]bool, unrestricted bool, err error) {
	actorRoles, err := RoleIdsForUserTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	if err != nil {
		return nil, false, err
	}
	codes, err := roleCodesForIdsTx(ctx, tx, tenantId, actorRoles)
	if err != nil {
		return nil, false, err
	}
	if hasPlatformSuperRoleCode(tenantId, codes) {
		return nil, true, nil
	}
	menuIds, err := roleMenuIdsTx(ctx, tx, tenantId, actorRoles)
	if err != nil {
		return nil, false, err
	}
	owned = make(map[int64]bool, len(menuIds))
	for _, id := range menuIds {
		owned[id] = true
	}
	return owned, false, nil
}

// ensureMenusGrantableTx 新授出的菜单和按钮必须在操作人自己的有效权限之内；平台超级管理员不受限。
func ensureMenusGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) error {
	menuIds = batchids.UniqueInt64s(menuIds)
	if len(menuIds) == 0 {
		return nil
	}
	owned, unrestricted, err := actorGrantableMenusTx(ctx, tx, tenantId)
	if err != nil || unrestricted {
		return err
	}
	for _, menuId := range menuIds {
		if !owned[menuId] {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "不能授予自己没有的菜单或按钮权限")
		}
	}
	return nil
}

// roleMenuIdsTx 读取角色当前的菜单。
func roleMenuIdsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) ([]int64, error) {
	if len(roleIds) == 0 {
		return nil, nil
	}
	values, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).
		Where(do.AdminRoleMenu{TenantId: tenantId}).
		WhereIn("role_id", roleIds).
		Fields("menu_id").
		Array()
	if err != nil {
		return nil, err
	}
	return gconv.Int64s(values), nil
}

// ValidateRoleGrantRestoreTx 回收站恢复账号与角色的关联等同于重新授予角色，按授予角色的规则检查。
func ValidateRoleGrantRestoreTx(ctx context.Context, tx gdb.TX, roleId int64) error {
	tenantId := bizctx.TenantID(ctx)
	superRoleId, err := LockPlatformSuperAdminRoleTx(ctx, tx, tenantId)
	if err != nil {
		return err
	}
	if err = validatePlatformSuperAdminMutationActorTx(ctx, tx, tenantId, bizctx.UserID(ctx), superRoleId, roleId == superRoleId && superRoleId > 0); err != nil {
		return err
	}
	return ensureRolesGrantableTx(ctx, tx, tenantId, []int64{roleId})
}

// ValidateMenuGrantRestoreTx 回收站恢复角色的菜单等同于重新给角色添加菜单。
func ValidateMenuGrantRestoreTx(ctx context.Context, tx gdb.TX, menuIds []int64) error {
	return ensureMenusGrantableTx(ctx, tx, bizctx.TenantID(ctx), menuIds)
}
