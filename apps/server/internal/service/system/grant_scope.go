package system

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/utility/batchids"
)

// 授权只能在操作人自己的数据范围内进行。原有授权可能由范围更大的管理员给出，
// 修改其他内容时不能因此被拒绝，所以这里只校验这次新增的部分。

// ensureRolesGrantableTx 给账号新增的角色，其数据范围和菜单权限不能超出操作人自己的范围，
// 内置管理员角色只能由内置管理员授予。
func ensureRolesGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) error {
	roleIds = batchids.UniqueInt64s(roleIds)
	if len(roleIds) == 0 {
		return nil
	}
	if err := ensureBuiltinAdminRolesManageableTx(ctx, tx, tenantId, bizctx.UserID(ctx), roleIds); err != nil {
		return err
	}
	menuIds, err := roleMenuIdsTx(ctx, tx, tenantId, roleIds)
	if err != nil {
		return err
	}
	if err := ensureMenusGrantableTx(ctx, tx, tenantId, menuIds); err != nil {
		return err
	}
	var roles []struct {
		Id               int64    `json:"id"`
		DataScope        int      `json:"data_scope"`
		FieldPermissions []string `json:"field_permissions"`
	}
	if err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId}).WhereIn("id", roleIds).
		Fields("id, data_scope, field_permissions").Scan(&roles); err != nil {
		return err
	}
	for _, role := range roles {
		if err := ensureFieldModesGrantableTx(ctx, tx, tenantId, nil, role.FieldPermissions); err != nil {
			return err
		}
		depts, err := dao.AdminRoleDept.Ctx(ctx).TX(tx).Where(do.AdminRoleDept{TenantId: tenantId, RoleId: role.Id}).Fields("dept_id").Array()
		if err != nil {
			return err
		}
		if err := EnsureRoleDataScopeAssignable(ctx, role.DataScope, gconv.Int64s(depts)); err != nil {
			return err
		}
	}
	return nil
}

// ensureUserRoleChangeGrantableTx 只校验账号这次新增的角色。
func ensureUserRoleChangeGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, next []int64) error {
	var current []int64
	if userId > 0 {
		values, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenantId, UserId: userId}).Fields("role_id").Array()
		if err != nil {
			return err
		}
		current = gconv.Int64s(values)
	}
	return ensureRolesGrantableTx(ctx, tx, tenantId, addedInt64s(next, current))
}

// ensureUserDeptScopeChangeAssignableTx 只校验账号这次新增的补充部门。
func ensureUserDeptScopeChangeAssignableTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, next []int64) error {
	var current []int64
	if userId > 0 {
		values, err := dao.AdminUserDataScope.Ctx(ctx).TX(tx).Where(do.AdminUserDataScope{TenantId: tenantId, UserId: userId}).Fields("dept_id").Array()
		if err != nil {
			return err
		}
		current = gconv.Int64s(values)
	}
	return EnsureDeptScopeGrantAssignable(ctx, addedInt64s(next, current))
}

// ensureRoleDataScopeChangeAssignable 只校验角色这次新增的数据权限：数据范围改宽，或新增的自定义部门。
func ensureRoleDataScopeChangeAssignable(ctx context.Context, before *model.RolePermissionSnapshot, dataScope int, deptIds []int64) error {
	currentScope := DataScopeSelf
	var currentDepts []int64
	if before != nil {
		currentScope = before.Role.DataScope
		currentDepts = gconv.Int64s(before.Role.DeptIds)
	}
	if dataScopeRank(dataScope) > dataScopeRank(currentScope) {
		if err := EnsureRoleDataScopeAssignable(ctx, dataScope, nil); err != nil {
			return err
		}
	}
	return EnsureDeptScopeGrantAssignable(ctx, addedInt64s(deptIds, currentDepts))
}

func addedInt64s(next, current []int64) []int64 {
	added := make([]int64, 0, len(next))
	for _, id := range batchids.UniqueInt64s(next) {
		if !slices.Contains(current, id) {
			added = append(added, id)
		}
	}
	return added
}

// roleReactivated 判断角色是否从停用或已过期变为启用。改成稍后才生效的也算：到点后同样会重新授出权限。
func roleReactivated(beforeStatus int, beforeFrom, beforeUntil *gtime.Time, status int, validFrom, validUntil *gtime.Time) bool {
	now := time.Now()
	return !activeOrPendingAt(now, beforeStatus, beforeFrom, beforeUntil) && activeOrPendingAt(now, status, validFrom, validUntil)
}

// activeOrPendingAt 角色已生效或只是还没到生效时间。
func activeOrPendingAt(now time.Time, status int, validFrom, validUntil *gtime.Time) bool {
	switch effectiveStatusAt(now, status, validFrom, validUntil) {
	case AccountEffectiveStatusActive, AccountEffectiveStatusNotStarted:
		return true
	default:
		return false
	}
}

// roleGrants 角色生效时授出的全部内容。
type roleGrants struct {
	MenuIds          []int64
	DataScope        int
	DeptIds          []int64
	FieldPermissions []string
	APIPermissions   []string
}

// ensureRoleReactivationGrantableTx 停用或过期的角色重新生效等同于重新授出它的菜单和数据范围，
// 按授予角色的规则整体检查。
func ensureRoleReactivationGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64) error {
	menuIds, err := roleMenuIdsTx(ctx, tx, tenantId, []int64{roleId})
	if err != nil {
		return err
	}
	var role struct {
		DataScope        int      `json:"data_scope"`
		FieldPermissions []string `json:"field_permissions"`
		APIPermissions   []string `json:"api_permissions"`
	}
	if err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId, Id: roleId}).Fields("data_scope, field_permissions, api_permissions").Scan(&role); err != nil {
		return err
	}
	depts, err := dao.AdminRoleDept.Ctx(ctx).TX(tx).Where(do.AdminRoleDept{TenantId: tenantId, RoleId: roleId}).Fields("dept_id").Array()
	if err != nil {
		return err
	}
	return ensureRoleGrantsWithinActorTx(ctx, tx, tenantId, roleGrants{MenuIds: menuIds, DataScope: role.DataScope, DeptIds: gconv.Int64s(depts), FieldPermissions: role.FieldPermissions, APIPermissions: role.APIPermissions})
}

// ensureRoleGrantsWithinActorTx 角色授出的菜单、字段、开放 API 和数据范围都不能超出操作人。
// 必须在写入前调用：操作人自己也可能是这个角色的成员，写入后读到的是已包含这个角色的权限。
func ensureRoleGrantsWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, grants roleGrants) error {
	if err := ensureMenusGrantableTx(ctx, tx, tenantId, grants.MenuIds); err != nil {
		return err
	}
	if err := ensureFieldModesGrantableTx(ctx, tx, tenantId, nil, grants.FieldPermissions); err != nil {
		return err
	}
	// 重新生效的角色会让绑定它的 Token 恢复开放 API 能力。
	if err := ensureOpenAPICodesGrantable(ctx, grants.APIPermissions); err != nil {
		return err
	}
	return EnsureRoleDataScopeAssignable(ctx, grants.DataScope, grants.DeptIds)
}

var fieldModeRank = map[string]int{fieldPermissionHidden: 0, fieldPermissionReadonly: 1, fieldPermissionEditable: 2}

// ensureFieldModesGrantableTx 角色字段比原来放宽的部分不能超出操作人自己的字段权限；before 为 nil 时按字段默认模式比较，
// 用于授予或重新启用整个角色。持有内置管理员角色的人是租户字段配置的最终权限人，只受租户可授权目录约束。
func ensureFieldModesGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, before, after []string) error {
	unrestricted, err := actorIsBuiltinAdminTx(ctx, tx, tenantId)
	if err != nil || unrestricted {
		return err
	}
	ceiling, err := currentFieldPermissionsTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	if err != nil {
		return err
	}
	previous, next := newFieldPermissionSet(before), newFieldPermissionSet(after)
	for _, resource := range fieldPermissionCatalog {
		for _, field := range resource.Fields {
			mode := fieldModeRank[next.Mode(resource.Code, field.Code)]
			if mode > fieldModeRank[previous.Mode(resource.Code, field.Code)] && mode > fieldModeRank[ceiling.Mode(resource.Code, field.Code)] {
				return fieldPermissionInputError("字段权限超出自己的字段权限：" + resource.Code + "." + field.Code)
			}
		}
	}
	return nil
}
