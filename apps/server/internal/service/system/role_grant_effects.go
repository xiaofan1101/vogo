package system

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/identityaccess"
	"vogo/internal/utility/batchids"
)

// 角色是多人共享的授权单元：改角色等于同时改所有成员的权限。这里补上从角色侧绕过账号侧检查的两类情况。

// actorIsBuiltinAdminTx 操作人是否持有内置管理员角色。内置管理员不受字段授予上限约束。
func actorIsBuiltinAdminTx(ctx context.Context, tx gdb.TX, tenantId string) (bool, error) {
	actorRoles, err := RoleIdsForUserTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	if err != nil {
		return false, err
	}
	adminRoles, err := builtinRoleIdsByCodeTx(ctx, tx, tenantId, builtinAdminRoleCodes)
	if err != nil {
		return false, err
	}
	return intersectsInt64s(actorRoles, adminRoles), nil
}

// roleMemberIdsTx 返回角色的成员，包括身份源映射授予的成员。
func roleMemberIdsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) ([]int64, error) {
	roleIds = batchids.UniqueInt64s(roleIds)
	if len(roleIds) == 0 {
		return nil, nil
	}
	values, err := tx.Model(identityaccess.Roles+" ur").Ctx(ctx).Unscoped().
		Where("ur.tenant_id", tenantId).WhereIn("ur.role_id", roleIds).Fields("DISTINCT ur.user_id").Array()
	if err != nil {
		return nil, err
	}
	return gconv.Int64s(values), nil
}

// roleMemberBatchSize 批量查询成员时每批的账号数，避免一次绑定过多参数。
const roleMemberBatchSize = 500

// ensureRoleMembersWithinActorScopeTx 扩大角色的权限会同时授给所有成员，成员都要在操作人的数据范围内；
// 否则「本部门」这类相对范围会让范围外的成员拿到操作人管不到的数据。与给单个账号加角色的检查一致。
// scope 必须是改动前读到的操作人数据范围：操作人自己也可能是这个角色的成员。
func ensureRoleMembersWithinActorScopeTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64, scope DataScopeContext) error {
	if scope.Scope == DataScopeAll {
		return nil
	}
	members, err := roleMemberIdsTx(ctx, tx, tenantId, []int64{roleId})
	if err != nil {
		return err
	}
	for batch := range slices.Chunk(members, roleMemberBatchSize) {
		existing, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId}).WhereIn("id", batch).Count()
		if err != nil {
			return err
		}
		model := bindDataScopeTransaction(dao.AdminUser.Ctx(ctx), tx).As("u").Where("u.tenant_id", tenantId).WhereIn("u.id", batch)
		visible, err := ApplyDataScopeModelCondition(model, DataScopeColumns{Alias: "u", UserIdColumn: "id", DeptIdColumn: "dept_id"}, scope).Count()
		if err != nil {
			return err
		}
		if visible < existing {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "该角色有成员不在你的数据范围内，不能扩大或重新启用这个角色的权限")
		}
	}
	return nil
}

// memberFieldSnapshot 记录角色成员变化前的有效字段权限和操作人当时的字段权限。字段权限按最严格的角色生效，
// 撤销、停用、删除角色或让角色失效都会放宽成员的字段权限。操作人的上限必须在改动前读取：
// 操作人自己也可能是这个角色的成员，改动后读到的是已被放宽的上限。
type memberFieldSnapshot struct {
	ceiling fieldPermissionSet
	members map[int64]fieldPermissionSet
}

// snapshotRoleMemberFieldsTx 在改动角色前记录；操作人不受字段上限约束或角色没有成员时返回 nil。
func snapshotRoleMemberFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) (*memberFieldSnapshot, error) {
	unrestricted, err := actorIsBuiltinAdminTx(ctx, tx, tenantId)
	if err != nil || unrestricted {
		return nil, err
	}
	memberIds, err := roleMemberIdsTx(ctx, tx, tenantId, roleIds)
	if err != nil || len(memberIds) == 0 {
		return nil, err
	}
	ceiling, err := currentFieldPermissionsTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	if err != nil {
		return nil, err
	}
	members, err := memberFieldPermissionsTx(ctx, tx, tenantId, memberIds)
	if err != nil {
		return nil, err
	}
	return &memberFieldSnapshot{ceiling: ceiling, members: members}, nil
}

// ensureFieldLoosenWithinActorTx 改动后成员被放宽的字段不能超出操作人改动前的字段权限；
// 本来就比操作人宽的字段保持原样不算放宽。
func ensureFieldLoosenWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, before *memberFieldSnapshot) error {
	if before == nil {
		return nil
	}
	memberIds := make([]int64, 0, len(before.members))
	for memberId := range before.members {
		memberIds = append(memberIds, memberId)
	}
	after, err := memberFieldPermissionsTx(ctx, tx, tenantId, memberIds)
	if err != nil {
		return err
	}
	for memberId, previous := range before.members {
		next := after[memberId]
		for _, resource := range fieldPermissionCatalog {
			for _, field := range resource.Fields {
				mode := fieldModeRank[next.Mode(resource.Code, field.Code)]
				if mode > fieldModeRank[previous.Mode(resource.Code, field.Code)] && mode > fieldModeRank[before.ceiling.Mode(resource.Code, field.Code)] {
					return fieldPermissionInputError("这次改动会让成员的字段权限超出你自己的字段权限：" + resource.Code + "." + field.Code)
				}
			}
		}
	}
	return nil
}

// memberFieldPermissionsTx 批量读取账号的有效字段权限，规则与 currentFieldPermissionsTx 一致：
// 只计生效中的角色（含身份源授予），持有平台超级管理员角色时不受限，没有角色时按字段默认值。
func memberFieldPermissionsTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (map[int64]fieldPermissionSet, error) {
	type memberRole struct {
		UserId           int64  `json:"user_id"`
		Code             string `json:"code"`
		FieldPermissions string `json:"field_permissions"`
	}
	codes := map[int64][]string{}
	permissions := map[int64][][]string{}
	for batch := range slices.Chunk(userIds, roleMemberBatchSize) {
		var rows []memberRole
		if err := dao.AdminRole.Ctx(ctx).TX(tx).As("r").Unscoped().
			InnerJoin(identityaccess.Roles+" ur", "ur.role_id = r.id AND ur.tenant_id = r.tenant_id").
			Where("r.deleted_at IS NULL").Where("r.tenant_id", tenantId).Where("ur.tenant_id", tenantId).
			WhereIn("ur.user_id", batch).Where("r.status", 1).
			Where("(r.valid_from IS NULL OR r.valid_from <= NOW())").
			Where("(r.valid_until IS NULL OR r.valid_until >= NOW())").
			Fields("ur.user_id, r.code, COALESCE(r.field_permissions::text, '[]') AS field_permissions").Scan(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			codes[row.UserId] = append(codes[row.UserId], row.Code)
			var values []string
			if err := json.Unmarshal([]byte(row.FieldPermissions), &values); err != nil {
				return nil, err
			}
			permissions[row.UserId] = append(permissions[row.UserId], values)
		}
	}
	result := make(map[int64]fieldPermissionSet, len(userIds))
	for _, userId := range userIds {
		switch {
		case len(codes[userId]) == 0:
			result[userId] = fieldPermissionSet{}
		case hasPlatformSuperRoleCode(tenantId, codes[userId]):
			result[userId] = newFieldPermissionSet([]string{"*"})
		default:
			result[userId] = mergeFieldPermissionSets(permissions[userId])
		}
	}
	return result, nil
}

// roleEditMayLoosenMembers 这次编辑是否可能放宽成员的字段权限：角色字段放宽，或角色从生效变为不生效。
func roleEditMayLoosenMembers(before *model.RolePermissionSnapshot, req *model.RoleEditInput) bool {
	if before == nil {
		return false
	}
	now := time.Now()
	wasEffective := RoleEffectiveStatusAt(now, before.Role.Status, before.Role.ValidFrom, before.Role.ValidUntil) == AccountEffectiveStatusActive
	if wasEffective && RoleEffectiveStatusAt(now, req.Status, req.ValidFrom, req.ValidUntil) != AccountEffectiveStatusActive {
		return true
	}
	return req.FieldPermissions != nil && fieldModesLoosened(before.Role.FieldPermissions, req.FieldPermissions)
}

// fieldModesLoosened 判断字段权限是否有任何一项变宽。
func fieldModesLoosened(before, after []string) bool {
	previous, next := newFieldPermissionSet(before), newFieldPermissionSet(after)
	for _, resource := range fieldPermissionCatalog {
		for _, field := range resource.Fields {
			if fieldModeRank[next.Mode(resource.Code, field.Code)] > fieldModeRank[previous.Mode(resource.Code, field.Code)] {
				return true
			}
		}
	}
	return false
}

// roleEditWidensMembers 这次编辑是否给成员新增了权限：数据范围改宽或新增部门、新增菜单、字段放宽。
// MenuIds 需要是补齐上级目录后的结果。
func roleEditWidensMembers(before *model.RolePermissionSnapshot, req *model.RoleEditInput) bool {
	if before == nil {
		return false
	}
	if dataScopeRank(req.DataScope) > dataScopeRank(before.Role.DataScope) {
		return true
	}
	if req.DeptIds != nil && len(addedInt64s(req.DeptIds, gconv.Int64s(before.Role.DeptIds))) > 0 {
		return true
	}
	if req.MenuIds != nil && len(addedInt64s(req.MenuIds, gconv.Int64s(before.MenuIds))) > 0 {
		return true
	}
	return req.FieldPermissions != nil && fieldModesLoosened(before.Role.FieldPermissions, req.FieldPermissions)
}

// roleGrantsAfterEdit 编辑保存后角色授出的内容：请求里没有提交的部分保持原样。MenuIds 需要是补齐上级目录后的结果。
func roleGrantsAfterEdit(before *model.RolePermissionSnapshot, req *model.RoleEditInput) roleGrants {
	grants := roleGrants{
		MenuIds:          gconv.Int64s(before.MenuIds),
		DataScope:        req.DataScope,
		DeptIds:          gconv.Int64s(before.Role.DeptIds),
		FieldPermissions: before.Role.FieldPermissions,
		APIPermissions:   before.Role.APIPermissions,
	}
	if req.MenuIds != nil {
		grants.MenuIds = req.MenuIds
	}
	if req.DeptIds != nil {
		grants.DeptIds = req.DeptIds
	}
	if req.FieldPermissions != nil {
		grants.FieldPermissions = req.FieldPermissions
	}
	if req.APIPermissions != nil {
		grants.APIPermissions = req.APIPermissions
	}
	return grants
}
