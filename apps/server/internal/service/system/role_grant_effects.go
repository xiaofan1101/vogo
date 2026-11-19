package system

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/identityaccess"
	"vogo/internal/utility/batchids"
)

// 角色是多人共享的授权单元：改角色等于同时改所有成员的权限。这里补上从角色侧绕过账号侧检查的几类情况。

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

// ensureRoleManageableTx 编辑、停用、删除角色前，角色现在授出的内容必须在操作人上限内（与授予这个角色的检查相同），
// 成员也都要在操作人的数据范围内。否则先剥掉角色超出操作人的部分，原来超出操作人的成员就变成「可管理」，
// 再重置密码就能接管。scope 必须是改动前读到的操作人数据范围。
func ensureRoleManageableTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64, scope DataScopeContext) error {
	if err := ensureRoleCurrentGrantsWithinActorTx(ctx, tx, tenantId, roleId); err != nil {
		return err
	}
	return ensureRoleMembersWithinActorScopeTx(ctx, tx, tenantId, roleId, scope)
}

// ensureRoleMembersWithinActorScopeTx 角色的成员都要在操作人的数据范围内：扩大角色的权限会同时授给所有成员，
// 「本部门」这类相对范围会让范围外的成员拿到操作人管不到的数据；收窄、停用、删除则会让范围外的成员变成可接管。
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
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "该角色有成员不在你的数据范围内，不能调整这个角色")
		}
	}
	return nil
}

// memberFieldSnapshot 记录账号变化前的有效字段权限和操作人当时的字段上限。字段权限按最严格的角色生效，
// 撤销、停用、删除角色或让角色失效都会放宽成员的字段权限。操作人的上限必须在改动前读取：
// 操作人自己也可能受这次改动影响，改动后读到的是已被放宽的上限。
type memberFieldSnapshot struct {
	ceiling fieldCeiling
	members map[int64]fieldPermissionSet
}

// snapshotRoleMemberFieldsTx 在改动角色前记录成员；操作人不受字段上限约束或角色没有成员时返回 nil。
func snapshotRoleMemberFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) (*memberFieldSnapshot, error) {
	unrestricted, err := actorIsBuiltinAdminTx(ctx, tx, tenantId)
	if err != nil || unrestricted {
		return nil, err
	}
	memberIds, err := roleMemberIdsTx(ctx, tx, tenantId, roleIds)
	if err != nil || len(memberIds) == 0 {
		return nil, err
	}
	return snapshotAccountFieldsTx(ctx, tx, tenantId, memberIds)
}

// snapshotAccountFieldsTx 在改动账号的角色前记录这些账号；操作人不受字段上限约束时返回 nil。
// 新建账号传空列表，只记录操作人的上限。
func snapshotAccountFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (*memberFieldSnapshot, error) {
	ceiling, err := actorFieldCeilingTx(ctx, tx, tenantId)
	if err != nil || ceiling.unrestricted {
		return nil, err
	}
	members, err := memberFieldPermissionsTx(ctx, tx, tenantId, userIds)
	if err != nil {
		return nil, err
	}
	return &memberFieldSnapshot{ceiling: ceiling, members: members}, nil
}

// ensureFieldLoosenWithinActorTx 改动后成员被放宽的字段不能超出操作人改动前的字段上限；
// 本来就比操作人宽的字段保持原样不算放宽。
func ensureFieldLoosenWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, before *memberFieldSnapshot) error {
	if before == nil || len(before.members) == 0 {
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
		if field := before.ceiling.loosenedField(previous, after[memberId]); field != "" {
			return fieldPermissionInputError("这次改动会让成员的字段权限超出你自己的字段权限：" + field)
		}
	}
	return nil
}

// ensureGrantedAccountFieldsTx 给账号新增角色后，账号所有生效角色合并后的字段权限不能宽于操作人改动前的字段上限。
func ensureGrantedAccountFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, before *memberFieldSnapshot, userIds []int64) error {
	if before == nil {
		return nil
	}
	return ensureAccountFieldsWithinCeilingTx(ctx, tx, tenantId, before.ceiling, userIds)
}

// ensureAccountFieldsWithinCeilingTx 账号所有生效角色（含身份源授予）合并后的字段权限不能宽于上限。按合并结果比较：
// 其他角色已经收紧的字段，不因某个角色单独更宽就判为超出；没有生效角色的账号按字段默认模式比较。
func ensureAccountFieldsWithinCeilingTx(ctx context.Context, tx gdb.TX, tenantId string, ceiling fieldCeiling, userIds []int64) error {
	if ceiling.unrestricted || len(userIds) == 0 {
		return nil
	}
	fields, err := memberFieldPermissionsTx(ctx, tx, tenantId, userIds)
	if err != nil {
		return err
	}
	for _, userId := range userIds {
		if field := ceiling.widerField(fields[userId]); field != "" {
			return fieldPermissionInputError("账号的字段权限超出自己的字段权限：" + field)
		}
	}
	return nil
}

// ensureRolesRetirementWithinActorTx 停用、删除角色，或让角色将来某时刻失效（新设或提前失效时间、推迟生效）时，
// 成员不含这些角色时的字段权限，比含这些角色时放宽的部分不能宽于操作人。还没到生效时间的角色也按含这个角色比较，
// 否则停用或推迟一个待生效的限制角色就能绕过。必须在写入前调用：操作人自己也可能是成员，
// 而且改了有效期的角色此刻可能仍然生效，写入后读不出将来的放宽。
func ensureRolesRetirementWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) error {
	roleIds = batchids.UniqueInt64s(roleIds)
	ceiling, err := actorFieldCeilingTx(ctx, tx, tenantId)
	if err != nil || ceiling.unrestricted || len(roleIds) == 0 {
		return err
	}
	retiring, err := liveRoleFieldsTx(ctx, tx, tenantId, roleIds)
	if err != nil || len(retiring) == 0 {
		return err
	}
	var grants []struct {
		UserId int64 `json:"user_id"`
		RoleId int64 `json:"role_id"`
	}
	if err := tx.Model(identityaccess.Roles+" ur").Ctx(ctx).Unscoped().Where("ur.tenant_id", tenantId).
		WhereIn("ur.role_id", roleIds).Fields("DISTINCT ur.user_id, ur.role_id").Scan(&grants); err != nil {
		return err
	}
	held := map[int64][]memberRoleFields{}
	for _, grant := range grants {
		if role, live := retiring[grant.RoleId]; live {
			held[grant.UserId] = append(held[grant.UserId], role)
		}
	}
	memberIds := make([]int64, 0, len(held))
	for memberId := range held {
		memberIds = append(memberIds, memberId)
	}
	effective, err := memberEffectiveRolesTx(ctx, tx, tenantId, memberIds)
	if err != nil {
		return err
	}
	for _, memberId := range memberIds {
		others := slices.DeleteFunc(slices.Clone(effective[memberId]), func(item memberRoleFields) bool { return slices.Contains(roleIds, item.roleId) })
		with := mergeMemberRoleFields(tenantId, append(slices.Clone(others), held[memberId]...))
		if field := ceiling.loosenedField(with, mergeMemberRoleFields(tenantId, others)); field != "" {
			return fieldPermissionInputError("这次改动会让成员的字段权限超出你自己的字段权限：" + field)
		}
	}
	return nil
}

// liveRoleFieldsTx 读取现在或以后还会生效的角色及其字段规则；已停用、已过期的角色不会再授出字段权限。
func liveRoleFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) (map[int64]memberRoleFields, error) {
	var roles []struct {
		Id               int64       `json:"id"`
		Code             string      `json:"code"`
		FieldPermissions []string    `json:"field_permissions"`
		Status           int         `json:"status"`
		ValidFrom        *gtime.Time `json:"valid_from"`
		ValidUntil       *gtime.Time `json:"valid_until"`
	}
	if err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId}).WhereIn("id", roleIds).
		Fields("id, code, field_permissions, status, valid_from, valid_until").Scan(&roles); err != nil {
		return nil, err
	}
	now := time.Now()
	live := make(map[int64]memberRoleFields, len(roles))
	for _, role := range roles {
		if !roleWindowFrom(now, role.Status, role.ValidFrom, role.ValidUntil).empty {
			live[role.Id] = memberRoleFields{roleId: role.Id, code: role.Code, fields: role.FieldPermissions}
		}
	}
	return live, nil
}

// memberRoleFields 账号的一个生效角色及其字段规则。
type memberRoleFields struct {
	roleId int64
	code   string
	fields []string
}

// memberFieldPermissionsTx 批量读取账号的有效字段权限，规则与 currentFieldPermissionsTx 一致：
// 只计生效中的角色（含身份源授予），持有平台超级管理员角色时不受限，没有角色时按字段默认值。
func memberFieldPermissionsTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (map[int64]fieldPermissionSet, error) {
	roles, err := memberEffectiveRolesTx(ctx, tx, tenantId, userIds)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]fieldPermissionSet, len(userIds))
	for _, userId := range userIds {
		result[userId] = mergeMemberRoleFields(tenantId, roles[userId])
	}
	return result, nil
}

// memberEffectiveRolesTx 批量读取账号此刻生效的角色（含身份源授予）。
func memberEffectiveRolesTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (map[int64][]memberRoleFields, error) {
	type memberRole struct {
		UserId           int64  `json:"user_id"`
		RoleId           int64  `json:"role_id"`
		Code             string `json:"code"`
		FieldPermissions string `json:"field_permissions"`
	}
	result := map[int64][]memberRoleFields{}
	for batch := range slices.Chunk(userIds, roleMemberBatchSize) {
		var rows []memberRole
		if err := dao.AdminRole.Ctx(ctx).TX(tx).As("r").Unscoped().
			InnerJoin(identityaccess.Roles+" ur", "ur.role_id = r.id AND ur.tenant_id = r.tenant_id").
			Where("r.deleted_at IS NULL").Where("r.tenant_id", tenantId).Where("ur.tenant_id", tenantId).
			WhereIn("ur.user_id", batch).Where("r.status", 1).
			Where("(r.valid_from IS NULL OR r.valid_from <= NOW())").
			Where("(r.valid_until IS NULL OR r.valid_until >= NOW())").
			Fields("ur.user_id, r.id AS role_id, r.code, COALESCE(r.field_permissions::text, '[]') AS field_permissions").Scan(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			var values []string
			if err := json.Unmarshal([]byte(row.FieldPermissions), &values); err != nil {
				return nil, err
			}
			result[row.UserId] = append(result[row.UserId], memberRoleFields{roleId: row.RoleId, code: row.Code, fields: values})
		}
	}
	return result, nil
}

// mergeMemberRoleFields 合并账号生效角色的字段权限：持有平台超级管理员角色时不受限，没有角色时按字段默认值。
func mergeMemberRoleFields(tenantId string, roles []memberRoleFields) fieldPermissionSet {
	if len(roles) == 0 {
		return fieldPermissionSet{}
	}
	codes := make([]string, 0, len(roles))
	permissions := make([][]string, 0, len(roles))
	for _, role := range roles {
		codes = append(codes, role.code)
		permissions = append(permissions, role.fields)
	}
	if hasPlatformSuperRoleCode(tenantId, codes) {
		return newFieldPermissionSet([]string{"*"})
	}
	return mergeFieldPermissionSets(permissions)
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
