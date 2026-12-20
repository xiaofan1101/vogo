package role

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	"vogo/utility/batchids"
)

// 身份源映射会在登录和同步时把角色授给该源所有匹配的账号。成员范围检查（ensureRoleMembersWithinActorScopeTx）
// 只数得到此刻经映射生效的成员，数不到已过期、以后才登录或以后才命中的账号；扩大被映射的角色等于把新内容授给这些
// 操作人看不到的账号，与新增映射一样（见 EnsureIdentityMappingRolesGrantableTx）要求全部数据范围。

// ensureMappedRolesExpandableTx 角色被任何身份源映射引用时，扩大它授出的内容或让它重新生效要求操作人的数据范围是全部。
// scope 必须是改动前读到的操作人数据范围。
func ensureMappedRolesExpandableTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64, scope systemaccess.DataScopeContext) error {
	roleIds = batchids.UniqueInt64s(roleIds)
	if scope.Scope == systemaccess.DataScopeAll || len(roleIds) == 0 {
		return nil
	}
	mapped, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Where(do.AdminIdentityMapping{TenantId: tenantId}).
		WhereIn("role_id", roleIds).Fields("id").Limit(1).Value()
	if err != nil {
		return err
	}
	if mapped.Int64() == 0 {
		return nil
	}
	return inputerror.New(consts.CodeNoPermission, "role.identity_mapping_requires_all")
}

// EnsureMappedRolesExpandableTx 回收站恢复角色或角色的菜单、部门关联同样会扩大角色，按当前操作人的数据范围检查。
func EnsureMappedRolesExpandableTx(ctx context.Context, tx gdb.TX, roleIds []int64) error {
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	return ensureMappedRolesExpandableTx(ctx, tx, bizctx.TenantID(ctx), roleIds, scope)
}

// roleEditExpandsGrants 这次编辑是否扩大角色授出的内容：新增菜单、数据范围改宽或新增自定义部门、新增开放 API、
// 放宽字段，或让角色在以后某段时间重新生效（重新启用、延长有效期、提前生效）。MenuIds 需要是补齐上级目录后的结果。
func roleEditExpandsGrants(before *model.RolePermissionSnapshot, req *model.RoleUpdateInput) bool {
	if before == nil {
		return false
	}
	role := before.Role
	switch {
	case systemguard.RoleGainsEffectiveTime(role.Status, role.ValidFrom, role.ValidUntil, req.Status, req.ValidFrom, req.ValidUntil):
		return true
	case req.MenuIds != nil && len(systemguard.AddedInt64s(req.MenuIds, gconv.Int64s(before.MenuIds))) > 0:
		return true
	case systemaccess.DataScopeRank(req.DataScope) > systemaccess.DataScopeRank(role.DataScope):
		return true
	case req.DeptIds != nil && len(systemguard.AddedInt64s(req.DeptIds, gconv.Int64s(role.DeptIds))) > 0:
		return true
	case req.APIPermissions != nil && slices.ContainsFunc(req.APIPermissions, func(code string) bool { return !slices.Contains(role.APIPermissions, code) }):
		return true
	default:
		return req.FieldPermissions != nil && systemguard.FieldModesLoosened(role.FieldPermissions, req.FieldPermissions)
	}
}
