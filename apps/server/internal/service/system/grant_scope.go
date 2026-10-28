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
		Id        int64 `json:"id"`
		DataScope int   `json:"data_scope"`
	}
	if err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId}).WhereIn("id", roleIds).
		Fields("id, data_scope").Scan(&roles); err != nil {
		return err
	}
	for _, role := range roles {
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

// roleReactivated 判断角色是否从不生效（停用、未到生效时间或已过期）变为生效。
func roleReactivated(beforeStatus int, beforeFrom, beforeUntil *gtime.Time, status int, validFrom, validUntil *gtime.Time) bool {
	now := time.Now()
	return !activeAt(now, beforeStatus, beforeFrom, beforeUntil) && activeAt(now, status, validFrom, validUntil)
}

// ensureRoleReactivationGrantableTx 停用或过期的角色重新生效等同于重新授出它的菜单和数据范围，
// 按授予角色的规则整体检查。
func ensureRoleReactivationGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64) error {
	menuIds, err := roleMenuIdsTx(ctx, tx, tenantId, []int64{roleId})
	if err != nil {
		return err
	}
	if err := ensureMenusGrantableTx(ctx, tx, tenantId, menuIds); err != nil {
		return err
	}
	role, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId, Id: roleId}).Fields("data_scope").Value()
	if err != nil {
		return err
	}
	depts, err := dao.AdminRoleDept.Ctx(ctx).TX(tx).Where(do.AdminRoleDept{TenantId: tenantId, RoleId: roleId}).Fields("dept_id").Array()
	if err != nil {
		return err
	}
	return EnsureRoleDataScopeAssignable(ctx, role.Int(), gconv.Int64s(depts))
}
