package guard

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/utility/batchids"
)

// 授权只能在操作人自己的范围内进行。账号原有的授权可能由范围更大的管理员给出，修改账号的其他内容时
// 不能因此被拒绝，所以账号侧只校验这次新增的部分；角色是多人共享的授权单元，编辑、停用、删除前
// 整个角色都要在操作人上限内（见 role_grant_effects.go）。
//
// 授予上限按整个角色、整个菜单计算，不看它们此刻的状态和有效期：停用、过期的角色和停用的菜单以后可能被别人
// 重新启用，授出去的东西不能超过操作人。操作人自己的上限来自此刻生效的角色（RoleIdsForUserTx）。

// EnsureRolesGrantableTx 把整个角色授给还不确定的账号（身份源映射、回收站恢复授权关系）：角色的菜单和数据范围
// 不能超出操作人，每个字段的有效模式（没写规则的取字段默认模式）也不能宽于操作人。
func EnsureRolesGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) error {
	roleIds = batchids.UniqueInt64s(roleIds)
	if err := ensureRoleAccessGrantableTx(ctx, tx, tenantId, roleIds); err != nil {
		return err
	}
	return ensureWholeRoleFieldsGrantableTx(ctx, tx, tenantId, roleIds, "role.field_beyond_own")
}

// EnsureAddedRolesGrantableTx 给已知账号新增角色（新建、编辑账号，加入角色成员）：菜单和数据范围按整个角色检查；
// 此刻生效和待生效的角色，字段在写入后按账号的字段时间线检查（其他角色收紧的字段照常合并）。此刻和以后都不会生效的
// 角色（已停用、已过期、有效期为空）不在时间线里，但别人以后重新启用或延长它时，账号就拿到它的全部字段，所以按整个角色检查。
func EnsureAddedRolesGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) error {
	roleIds = batchids.UniqueInt64s(roleIds)
	if err := ensureRoleAccessGrantableTx(ctx, tx, tenantId, roleIds); err != nil || len(roleIds) == 0 {
		return err
	}
	live, err := liveRoleFieldsTx(ctx, tx, tenantId, roleIds)
	if err != nil {
		return err
	}
	dormant := slices.DeleteFunc(slices.Clone(roleIds), func(id int64) bool {
		_, ok := live[id]
		return ok
	})
	return ensureWholeRoleFieldsGrantableTx(ctx, tx, tenantId, dormant, "role.field_beyond_own_after_revival")
}

// ensureWholeRoleFieldsGrantableTx 角色按整个角色授出：每个字段的有效模式（没写规则的取字段默认模式）都不能宽于操作人。
// key 是超出时的提示编码，第一个超出的字段编码作为参数 {field} 代入。
func ensureWholeRoleFieldsGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64, key string) error {
	if len(roleIds) == 0 {
		return nil
	}
	ceiling, err := actorFieldCeilingTx(ctx, tx, tenantId)
	if err != nil || ceiling.unrestricted {
		return err
	}
	var roles []struct {
		FieldPermissions []string `json:"field_permissions"`
	}
	if err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId}).WhereIn("id", roleIds).
		Fields("field_permissions").Scan(&roles); err != nil {
		return err
	}
	for _, role := range roles {
		if field := ceiling.widerField(systemaccess.NewFieldPermissionSet(role.FieldPermissions)); field != "" {
			return systemaccess.FieldPermissionInputError(key, i18n.Params{"field": field})
		}
	}
	return nil
}

// ensureRoleAccessGrantableTx 角色的数据范围和菜单权限（按整个角色，不看角色和菜单状态）不能超出操作人自己的范围，
// 内置管理员角色只能由内置管理员授予。字段权限由调用方按场景检查。
func ensureRoleAccessGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) error {
	roleIds = batchids.UniqueInt64s(roleIds)
	if len(roleIds) == 0 {
		return nil
	}
	if err := EnsureBuiltinAdminRolesManageableTx(ctx, tx, tenantId, bizctx.UserID(ctx), roleIds); err != nil {
		return err
	}
	menuIds, err := roleMenuIdsTx(ctx, tx, tenantId, roleIds)
	if err != nil {
		return err
	}
	if err := EnsureMenusGrantableTx(ctx, tx, tenantId, menuIds); err != nil {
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
		if err := systemaccess.EnsureRoleDataScopeAssignable(ctx, role.DataScope, gconv.Int64s(depts)); err != nil {
			return err
		}
	}
	return nil
}

// EnsureUserRoleChangeGrantableTx 只校验账号这次新增的角色（见 EnsureAddedRolesGrantableTx）。
func EnsureUserRoleChangeGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, next []int64) error {
	var current []int64
	if userId > 0 {
		values, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenantId, UserId: userId}).Fields("role_id").Array()
		if err != nil {
			return err
		}
		current = gconv.Int64s(values)
	}
	return EnsureAddedRolesGrantableTx(ctx, tx, tenantId, AddedInt64s(next, current))
}

// EnsureUserDeptScopeChangeAssignableTx 只校验账号这次新增的补充部门。
func EnsureUserDeptScopeChangeAssignableTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, next []int64) error {
	var current []int64
	if userId > 0 {
		values, err := dao.AdminUserDataScope.Ctx(ctx).TX(tx).Where(do.AdminUserDataScope{TenantId: tenantId, UserId: userId}).Fields("dept_id").Array()
		if err != nil {
			return err
		}
		current = gconv.Int64s(values)
	}
	return systemaccess.EnsureDeptScopeGrantAssignable(ctx, AddedInt64s(next, current))
}

// EnsureRoleDataScopeChangeAssignable 只校验角色这次新增的数据权限：数据范围改宽，或新增的自定义部门。
func EnsureRoleDataScopeChangeAssignable(ctx context.Context, before *model.RolePermissionSnapshot, dataScope int, deptIds []int64) error {
	currentScope := systemaccess.DataScopeSelf
	var currentDepts []int64
	if before != nil {
		currentScope = before.Role.DataScope
		currentDepts = gconv.Int64s(before.Role.DeptIds)
	}
	if systemaccess.DataScopeRank(dataScope) > systemaccess.DataScopeRank(currentScope) {
		if err := systemaccess.EnsureRoleDataScopeAssignable(ctx, dataScope, nil); err != nil {
			return err
		}
	}
	return systemaccess.EnsureDeptScopeGrantAssignable(ctx, AddedInt64s(deptIds, currentDepts))
}

func AddedInt64s(next, current []int64) []int64 {
	added := make([]int64, 0, len(next))
	for _, id := range batchids.UniqueInt64s(next) {
		if !slices.Contains(current, id) {
			added = append(added, id)
		}
	}
	return added
}

// roleWindow 角色从现在起会生效的时间段：empty 表示以后都不会生效，end 为 nil 表示一直有效。
type roleWindow struct {
	start time.Time
	end   *time.Time
	empty bool
}

func roleWindowFrom(now time.Time, status int, validFrom, validUntil *gtime.Time) roleWindow {
	if status != consts.StatusEnabled {
		return roleWindow{empty: true}
	}
	window := roleWindow{start: now}
	if validFrom != nil && validFrom.Time.After(now) {
		window.start = validFrom.Time
	}
	if validUntil != nil {
		if validUntil.Time.Before(window.start) {
			return roleWindow{empty: true}
		}
		end := validUntil.Time
		window.end = &end
	}
	return window
}

// covers 判断 w 是否包含 other 的全部时间。
func (w roleWindow) covers(other roleWindow) bool {
	switch {
	case other.empty:
		return true
	case w.empty, w.start.After(other.start):
		return false
	case w.end == nil:
		return true
	default:
		return other.end != nil && !other.end.After(*w.end)
	}
}

// RoleGainsEffectiveTime 改动后角色在以后某段时间会生效而改动前不会：重新启用、延长或清空失效时间、提前生效，
// 都等于重新授出它的权限。改成稍后才生效的也算：到点后同样会重新授出。
func RoleGainsEffectiveTime(beforeStatus int, beforeFrom, beforeUntil *gtime.Time, status int, validFrom, validUntil *gtime.Time) bool {
	now := time.Now()
	return !roleWindowFrom(now, beforeStatus, beforeFrom, beforeUntil).covers(roleWindowFrom(now, status, validFrom, validUntil))
}

// RoleLosesEffectiveTime 改动后角色在以后某段时间不再生效而改动前会：停用、新设或提前失效时间、推迟生效。
// 到时成员的字段权限会放宽，按停用处理。
func RoleLosesEffectiveTime(beforeStatus int, beforeFrom, beforeUntil *gtime.Time, status int, validFrom, validUntil *gtime.Time) bool {
	now := time.Now()
	return !roleWindowFrom(now, status, validFrom, validUntil).covers(roleWindowFrom(now, beforeStatus, beforeFrom, beforeUntil))
}

// roleGrants 角色生效时授出的全部内容。
type roleGrants struct {
	MenuIds          []int64
	DataScope        int
	DeptIds          []int64
	FieldPermissions []string
	APIPermissions   []string
}

// ensureRoleCurrentGrantsWithinActorTx 角色现在授出的菜单、字段、开放 API 和数据范围都不能超出操作人，与授予这个角色的检查相同。
// 重新启用角色等于重新授出这些内容；收窄、停用、删除角色前也要检查，否则先剥权再接管成员就能绕过授予上限。
func ensureRoleCurrentGrantsWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64) error {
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
	return EnsureRoleGrantsWithinActorTx(ctx, tx, tenantId, roleGrants{MenuIds: menuIds, DataScope: role.DataScope, DeptIds: gconv.Int64s(depts), FieldPermissions: role.FieldPermissions, APIPermissions: role.APIPermissions})
}

// EnsureRoleGrantsWithinActorTx 角色授出的菜单、字段、开放 API 和数据范围都不能超出操作人。
// 必须在写入前调用：操作人自己也可能是这个角色的成员，写入后读到的是已包含这个角色的权限。
func EnsureRoleGrantsWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, grants roleGrants) error {
	if err := EnsureMenusGrantableTx(ctx, tx, tenantId, grants.MenuIds); err != nil {
		return err
	}
	if err := EnsureRoleFieldsWithinActorTx(ctx, tx, tenantId, grants.FieldPermissions); err != nil {
		return err
	}
	// 重新生效的角色会让绑定它的 Token 恢复开放 API 能力。
	if err := systemopenapi.EnsureOpenAPICodesGrantable(ctx, grants.APIPermissions); err != nil {
		return err
	}
	return systemaccess.EnsureRoleDataScopeAssignable(ctx, grants.DataScope, grants.DeptIds)
}

var fieldModeRank = map[string]int{systemaccess.FieldPermissionHidden: 0, systemaccess.FieldPermissionReadonly: 1, systemaccess.FieldPermissionEditable: 2}

// fieldCeiling 操作人能授出的字段上限。持有内置管理员角色的人是租户字段配置的最终权限人，只受租户可授权目录约束。
type fieldCeiling struct {
	modes        systemaccess.FieldPermissionSet
	unrestricted bool
}

// actorFieldCeilingTx 读取操作人的字段上限。必须在写入前调用：操作人自己也可能受这次改动影响。
func actorFieldCeilingTx(ctx context.Context, tx gdb.TX, tenantId string) (fieldCeiling, error) {
	unrestricted, err := ActorIsBuiltinAdminTx(ctx, tx, tenantId)
	if err != nil || unrestricted {
		return fieldCeiling{unrestricted: unrestricted}, err
	}
	modes, err := systemaccess.CurrentFieldPermissionsTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	return fieldCeiling{modes: modes}, err
}

// widerField 返回 modes 里宽于上限的第一个字段，没有时返回空串。
func (c fieldCeiling) widerField(modes systemaccess.FieldPermissionSet) string {
	if c.unrestricted {
		return ""
	}
	return firstField(func(resource, field string) bool {
		return fieldModeWider(modes, c.modes, resource, field)
	})
}

// loosenedField 返回 next 比 previous 放宽、且宽于上限的第一个字段；本来就比上限宽、保持原样的字段不算放宽。
func (c fieldCeiling) loosenedField(previous, next systemaccess.FieldPermissionSet) string {
	if c.unrestricted {
		return ""
	}
	return firstField(func(resource, field string) bool {
		return fieldModeWider(next, previous, resource, field) && fieldModeWider(next, c.modes, resource, field)
	})
}

// ensureRoleFields 整个角色授出时，角色每个字段的有效模式（没写规则的取字段默认模式）都不能宽于上限。
func (c fieldCeiling) ensureRoleFields(fields []string) error {
	if field := c.widerField(systemaccess.NewFieldPermissionSet(fields)); field != "" {
		return systemaccess.FieldPermissionInputError("role.field_beyond_own", i18n.Params{"field": field})
	}
	return nil
}

func fieldModeWider(left, right systemaccess.FieldPermissionSet, resource, field string) bool {
	return fieldModeRank[left.Mode(resource, field)] > fieldModeRank[right.Mode(resource, field)]
}

// firstField 按字段目录顺序返回第一个满足条件的字段。
func firstField(match func(resource, field string) bool) string {
	for _, resource := range systemaccess.FieldPermissionResources {
		for _, field := range resource.Fields {
			if match(resource.Code, field.Code) {
				return resource.Code + "." + field.Code
			}
		}
	}
	return ""
}

// EnsureRoleFieldsWithinActorTx 整个角色授出时（新建、重新启用、延长有效期、从回收站恢复），角色每个字段的有效模式
// 都不能宽于操作人：没写规则的字段按字段默认模式授出，操作人看不到的默认可见字段同样不能授出。
func EnsureRoleFieldsWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, fields []string) error {
	ceiling, err := actorFieldCeilingTx(ctx, tx, tenantId)
	if err != nil {
		return err
	}
	return ceiling.ensureRoleFields(fields)
}

// EnsureRoleFieldEditWithinActorTx 编辑角色时比原来放宽的字段不能宽于操作人。
func EnsureRoleFieldEditWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, before, after []string) error {
	ceiling, err := actorFieldCeilingTx(ctx, tx, tenantId)
	if err != nil {
		return err
	}
	if field := ceiling.loosenedField(systemaccess.NewFieldPermissionSet(before), systemaccess.NewFieldPermissionSet(after)); field != "" {
		return systemaccess.FieldPermissionInputError("role.field_beyond_own", i18n.Params{"field": field})
	}
	return nil
}
