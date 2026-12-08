package guard

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/identityaccess"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

// 角色是多人共享的授权单元：改角色等于同时改所有成员的权限。这里补上从角色侧绕过账号侧检查的几类情况。

// ActorIsBuiltinAdminTx 操作人是否持有内置管理员角色。内置管理员不受字段授予上限约束。
func ActorIsBuiltinAdminTx(ctx context.Context, tx gdb.TX, tenantId string) (bool, error) {
	actorRoles, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	if err != nil {
		return false, err
	}
	adminRoles, err := BuiltinRoleIdsByCodeTx(ctx, tx, tenantId, builtinAdminRoleCodes)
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

// EnsureRoleManageableTx 编辑、停用、删除角色前，角色现在授出的内容必须在操作人上限内（与授予这个角色的检查相同），
// 成员也都要在操作人的数据范围内。否则先剥掉角色超出操作人的部分，原来超出操作人的成员就变成「可管理」，
// 再重置密码就能接管。scope 必须是改动前读到的操作人数据范围。
func EnsureRoleManageableTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64, scope systemaccess.DataScopeContext) error {
	if err := ensureRoleCurrentGrantsWithinActorTx(ctx, tx, tenantId, roleId); err != nil {
		return err
	}
	return ensureRoleMembersWithinActorScopeTx(ctx, tx, tenantId, roleId, scope)
}

// ensureRoleMembersWithinActorScopeTx 角色的成员都要在操作人的数据范围内：扩大角色的权限会同时授给所有成员，
// 「本部门」这类相对范围会让范围外的成员拿到操作人管不到的数据；收窄、停用、删除则会让范围外的成员变成可接管。
// scope 必须是改动前读到的操作人数据范围：操作人自己也可能是这个角色的成员。
func ensureRoleMembersWithinActorScopeTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64, scope systemaccess.DataScopeContext) error {
	if scope.Scope == systemaccess.DataScopeAll {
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
		model := systemaccess.BindDataScopeTransaction(dao.AdminUser.Ctx(ctx), tx).As("u").Where("u.tenant_id", tenantId).WhereIn("u.id", batch)
		visible, err := systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{Alias: "u", UserIdColumn: "id", DeptIdColumn: "dept_id"}, scope).Count()
		if err != nil {
			return err
		}
		if visible < existing {
			return inputerror.New(consts.CodeNoPermission, "role.members_outside_scope")
		}
	}
	return nil
}

// MemberFieldSnapshot 记录账号变化前的字段时间线和操作人当时的字段上限。字段权限按最严格的角色生效，
// 撤销、停用、删除角色或让角色失效都会放宽成员的字段权限。操作人的上限必须在改动前读取：
// 操作人自己也可能受这次改动影响，改动后读到的是已被放宽的上限。
type MemberFieldSnapshot struct {
	ceiling fieldCeiling
	members map[int64]accountFieldTimeline
}

// SnapshotRoleMemberFieldsTx 在改动角色前记录成员；操作人不受字段上限约束或角色没有成员时返回 nil。
func SnapshotRoleMemberFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) (*MemberFieldSnapshot, error) {
	unrestricted, err := ActorIsBuiltinAdminTx(ctx, tx, tenantId)
	if err != nil || unrestricted {
		return nil, err
	}
	memberIds, err := roleMemberIdsTx(ctx, tx, tenantId, roleIds)
	if err != nil || len(memberIds) == 0 {
		return nil, err
	}
	return SnapshotAccountFieldsTx(ctx, tx, tenantId, memberIds)
}

// SnapshotAccountFieldsTx 在改动账号的角色前记录这些账号；操作人不受字段上限约束时返回 nil。
// 新建账号传空列表，只记录操作人的上限。
func SnapshotAccountFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (*MemberFieldSnapshot, error) {
	ceiling, err := actorFieldCeilingTx(ctx, tx, tenantId)
	if err != nil || ceiling.unrestricted {
		return nil, err
	}
	members, err := memberFieldTimelinesTx(ctx, tx, tenantId, userIds)
	if err != nil {
		return nil, err
	}
	return &MemberFieldSnapshot{ceiling: ceiling, members: members}, nil
}

// revivedFieldMessage 改动后剩下的已停用、已过期角色重新生效时放宽的提示编码，不区分发生的时刻。
const revivedFieldMessage = "role.field_excess_on_revival"

// dormantWiderFieldMessage 账号持有的已停用、已过期角色按整个角色宽于上限的提示编码。
const dormantWiderFieldMessage = "role.field_excess_dormant"

// 放宽检查和授予、管理检查的提示编码。
var (
	loosenedFieldMessages = fieldExcessMessages{
		now:         "role.field_excess_loosened_now",
		afterExpiry: "role.field_excess_loosened_after_expiry",
		afterStart:  "role.field_excess_loosened_after_start",
	}
	revivedFieldMessages = fieldExcessMessages{
		now:         revivedFieldMessage,
		afterExpiry: revivedFieldMessage,
		afterStart:  revivedFieldMessage,
	}
	widerFieldMessages = fieldExcessMessages{
		now:         "role.field_excess_account_now",
		afterExpiry: "role.field_excess_account_after_expiry",
		afterStart:  "role.field_excess_account_after_start",
	}
)

// EnsureFieldLoosenWithinActorTx 改动后成员被放宽的字段不能超出操作人改动前的字段上限；本来就比操作人宽的字段
// 保持原样不算放宽。改动前后的字段时间线逐个时刻比较：否则保留一个即将到期的限制角色、同时去掉更持久的限制角色，
// 此刻看不出放宽，到期后就超出了操作人。成员剩下的已停用、已过期角色按整个角色计入：否则去掉压住一个休眠宽角色的
// 限制角色，此刻看不出放宽，别人重新启用或延长它后成员就超出了操作人。
func EnsureFieldLoosenWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, before *MemberFieldSnapshot) error {
	if before == nil || len(before.members) == 0 {
		return nil
	}
	memberIds := make([]int64, 0, len(before.members))
	for memberId := range before.members {
		memberIds = append(memberIds, memberId)
	}
	after, err := memberFieldTimelinesTx(ctx, tx, tenantId, memberIds)
	if err != nil {
		return err
	}
	dormant, err := memberDormantRolesTx(ctx, tx, tenantId, memberIds)
	if err != nil {
		return err
	}
	for memberId, previous := range before.members {
		if err := before.ceiling.ensureLoosenWithin(previous, after[memberId], dormant[memberId]); err != nil {
			return err
		}
	}
	return nil
}

// ensureLoosenWithin next 比 previous 放宽的字段在每个时刻都不能宽于上限；dormant 是改动后账号剩下的已停用、
// 已过期角色，按它们重新生效计入。
func (c fieldCeiling) ensureLoosenWithin(previous, next accountFieldTimeline, dormant []memberRoleFields) error {
	if err := c.loosenedFieldOverTime(previous, next).asError(loosenedFieldMessages); err != nil {
		return err
	}
	return c.loosenedFieldOnRevival(previous, next, dormant).asError(revivedFieldMessages)
}

// EnsureGrantedAccountFieldsTx 给账号新增角色后，账号的字段时间线在每个时刻都不能宽于操作人改动前的字段上限：
// 否则先授一个很快到期的限制角色、再授字段更宽但更晚到期的角色，或者授一个待生效的宽角色，到时账号就超出了操作人。
func EnsureGrantedAccountFieldsTx(ctx context.Context, tx gdb.TX, tenantId string, before *MemberFieldSnapshot, userIds []int64) error {
	if before == nil {
		return nil
	}
	return ensureAccountFieldsWithinCeilingTx(ctx, tx, tenantId, before.ceiling, userIds)
}

// ensureAccountFieldsWithinCeilingTx 账号的字段时间线（生效和待生效的角色含身份源授予，按时刻合并）在每个时刻都不能
// 宽于上限。按合并结果比较：其他角色已经收紧的字段，不因某个角色单独更宽就判为超出；没有任何角色的时刻账号没有权限，
// 不比较。账号只靠一个即将到期的限制角色压住，或者到点会生效一个宽角色时，管理它（重置密码后登录等）等于到时拿到更宽的字段。
func ensureAccountFieldsWithinCeilingTx(ctx context.Context, tx gdb.TX, tenantId string, ceiling fieldCeiling, userIds []int64) error {
	if ceiling.unrestricted || len(userIds) == 0 {
		return nil
	}
	timelines, err := memberFieldTimelinesTx(ctx, tx, tenantId, userIds)
	if err != nil {
		return err
	}
	for _, userId := range userIds {
		if err := ceiling.widerFieldOverTime(timelines[userId]).asError(widerFieldMessages); err != nil {
			return err
		}
	}
	return nil
}

// ensureManagedAccountFieldsWithinCeilingTx 管理账号前，账号的字段时间线在每个时刻都不能宽于上限（见
// ensureAccountFieldsWithinCeilingTx）；账号持有的已停用、已过期角色（含身份源授予）按整个角色也不能宽于上限，不看其他角色
// 是否压住：别人以后重新启用或延长它时账号就拿到它的全部字段，与授予休眠角色、菜单和数据范围按整个角色检查同一口径。
func ensureManagedAccountFieldsWithinCeilingTx(ctx context.Context, tx gdb.TX, tenantId string, ceiling fieldCeiling, userIds []int64) error {
	if err := ensureAccountFieldsWithinCeilingTx(ctx, tx, tenantId, ceiling, userIds); err != nil || ceiling.unrestricted || len(userIds) == 0 {
		return err
	}
	dormant, err := memberDormantRolesTx(ctx, tx, tenantId, userIds)
	if err != nil {
		return err
	}
	for _, userId := range userIds {
		for _, role := range dormant[userId] {
			if field := ceiling.widerField(mergeMemberRoleFields(tenantId, []memberRoleFields{role})); field != "" {
				return systemaccess.FieldPermissionInputError(dormantWiderFieldMessage, i18n.Params{"field": field})
			}
		}
	}
	return nil
}

// EnsureRolesRetirementWithinActorTx 停用、删除角色，或让角色将来某时刻失效（新设或提前失效时间、推迟生效）时，
// 成员不含这些角色时的字段时间线，比含这些角色时放宽的部分在每个时刻都不能宽于操作人。还没到生效时间的角色按它的
// 生效时间计入，否则停用或推迟一个待生效的限制角色就能绕过。成员其他已停用、已过期的角色按整个角色计入，与
// EnsureFieldLoosenWithinActorTx 相同。必须在写入前调用：操作人自己也可能是成员，而且改了有效期的角色此刻可能仍然生效，
// 写入后读不出将来的放宽。
func EnsureRolesRetirementWithinActorTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) error {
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
	live, err := memberLiveRolesTx(ctx, tx, tenantId, memberIds)
	if err != nil {
		return err
	}
	dormant, err := memberDormantRolesTx(ctx, tx, tenantId, memberIds)
	if err != nil {
		return err
	}
	retired := func(item memberRoleFields) bool { return slices.Contains(roleIds, item.roleId) }
	for _, memberId := range memberIds {
		others := slices.DeleteFunc(slices.Clone(live[memberId]), retired)
		with := accountFieldTimeline{tenantId: tenantId, roles: append(slices.Clone(others), held[memberId]...)}
		without := accountFieldTimeline{tenantId: tenantId, roles: others}
		// 这次停用、删除的角色不计入：删除后不会再生效，停用的角色重新生效时字段与改动前相同，不会放宽。
		remaining := slices.DeleteFunc(slices.Clone(dormant[memberId]), retired)
		if err := ceiling.ensureLoosenWithin(with, without, remaining); err != nil {
			return err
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
		window := roleWindowFrom(now, role.Status, role.ValidFrom, role.ValidUntil)
		if window.empty {
			continue
		}
		item := memberRoleFields{roleId: role.Id, code: role.Code, fields: role.FieldPermissions, validUntil: timeOf(role.ValidUntil)}
		if window.start.After(now) {
			item.startsAt = &window.start
		}
		live[role.Id] = item
	}
	return live, nil
}

// memberFieldTimelinesTx 批量读取账号的字段时间线：此刻生效和待生效的角色（含身份源授予），
// 持有平台超级管理员角色的时刻不受限。
func memberFieldTimelinesTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (map[int64]accountFieldTimeline, error) {
	roles, err := memberLiveRolesTx(ctx, tx, tenantId, userIds)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]accountFieldTimeline, len(userIds))
	for _, userId := range userIds {
		result[userId] = accountFieldTimeline{tenantId: tenantId, roles: roles[userId]}
	}
	return result, nil
}

// memberRoleLiveCondition 角色此刻或以后还会生效：已启用、没有过期、有效期不为空。
const memberRoleLiveCondition = "r.status = 1 AND (r.valid_until IS NULL OR r.valid_until >= NOW()) AND " +
	"(r.valid_from IS NULL OR r.valid_until IS NULL OR r.valid_from <= r.valid_until)"

// memberLiveRolesTx 批量读取账号此刻生效和待生效的角色（含身份源授予）；已停用、已过期、有效期为空的角色不会再生效，不读取。
// 待生效角色的 startsAt 是它的生效时间。
func memberLiveRolesTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (map[int64][]memberRoleFields, error) {
	return memberRolesWhereTx(ctx, tx, tenantId, userIds, memberRoleLiveCondition)
}

// memberDormantRolesTx 批量读取账号持有、此刻和以后都不会生效的角色（含身份源授予）：已停用、已过期、有效期为空，
// 与 memberLiveRolesTx 互补。别人以后重新启用或延长它时账号就拿到它的全部字段，调用方按整个角色计入，不看有效期。
func memberDormantRolesTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64) (map[int64][]memberRoleFields, error) {
	return memberRolesWhereTx(ctx, tx, tenantId, userIds, "NOT COALESCE("+memberRoleLiveCondition+", FALSE)")
}

// memberRolesWhereTx 批量读取账号持有（含身份源授予）、未删除且满足 condition 的角色。
func memberRolesWhereTx(ctx context.Context, tx gdb.TX, tenantId string, userIds []int64, condition string) (map[int64][]memberRoleFields, error) {
	type memberRole struct {
		UserId           int64       `json:"user_id"`
		RoleId           int64       `json:"role_id"`
		Code             string      `json:"code"`
		FieldPermissions string      `json:"field_permissions"`
		StartsAt         *gtime.Time `json:"starts_at"`
		ValidUntil       *gtime.Time `json:"valid_until"`
	}
	result := map[int64][]memberRoleFields{}
	for batch := range slices.Chunk(userIds, roleMemberBatchSize) {
		var rows []memberRole
		if err := dao.AdminRole.Ctx(ctx).TX(tx).As("r").Unscoped().
			InnerJoin(identityaccess.Roles+" ur", "ur.role_id = r.id AND ur.tenant_id = r.tenant_id").
			Where("r.deleted_at IS NULL").Where("r.tenant_id", tenantId).Where("ur.tenant_id", tenantId).
			WhereIn("ur.user_id", batch).Where("(" + condition + ")").
			Fields("ur.user_id, r.id AS role_id, r.code, COALESCE(r.field_permissions::text, '[]') AS field_permissions, " +
				"CASE WHEN r.valid_from > NOW() THEN r.valid_from END AS starts_at, r.valid_until").Scan(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			var values []string
			if err := json.Unmarshal([]byte(row.FieldPermissions), &values); err != nil {
				return nil, err
			}
			result[row.UserId] = append(result[row.UserId], memberRoleFields{roleId: row.RoleId, code: row.Code, fields: values,
				startsAt: timeOf(row.StartsAt), validUntil: timeOf(row.ValidUntil)})
		}
	}
	return result, nil
}

// timeOf 把可空的数据库时间转成 time.Time 指针。
func timeOf(value *gtime.Time) *time.Time {
	if value == nil {
		return nil
	}
	at := value.Time
	return &at
}

// mergeMemberRoleFields 合并账号生效角色的字段权限：持有平台超级管理员角色时不受限，没有角色时按字段默认值。
func mergeMemberRoleFields(tenantId string, roles []memberRoleFields) systemaccess.FieldPermissionSet {
	if len(roles) == 0 {
		return systemaccess.FieldPermissionSet{}
	}
	codes := make([]string, 0, len(roles))
	permissions := make([][]string, 0, len(roles))
	for _, role := range roles {
		codes = append(codes, role.code)
		permissions = append(permissions, role.fields)
	}
	if systemaccess.HasPlatformSuperRoleCode(tenantId, codes) {
		return systemaccess.NewFieldPermissionSet([]string{"*"})
	}
	return systemaccess.MergeFieldPermissionSets(permissions)
}

// RoleEditMayLoosenMembers 这次编辑是否可能放宽成员的字段权限：角色字段放宽，或角色从生效变为不生效。
func RoleEditMayLoosenMembers(before *model.RolePermissionSnapshot, req *model.RoleEditInput) bool {
	if before == nil {
		return false
	}
	now := time.Now()
	wasEffective := systemaccess.RoleEffectiveStatusAt(now, before.Role.Status, before.Role.ValidFrom, before.Role.ValidUntil) == systemaccess.AccountEffectiveStatusActive
	if wasEffective && systemaccess.RoleEffectiveStatusAt(now, req.Status, req.ValidFrom, req.ValidUntil) != systemaccess.AccountEffectiveStatusActive {
		return true
	}
	return req.FieldPermissions != nil && FieldModesLoosened(before.Role.FieldPermissions, req.FieldPermissions)
}

// FieldModesLoosened 判断字段权限是否有任何一项变宽。
func FieldModesLoosened(before, after []string) bool {
	previous, next := systemaccess.NewFieldPermissionSet(before), systemaccess.NewFieldPermissionSet(after)
	for _, resource := range systemaccess.FieldPermissionResources {
		for _, field := range resource.Fields {
			if fieldModeRank[next.Mode(resource.Code, field.Code)] > fieldModeRank[previous.Mode(resource.Code, field.Code)] {
				return true
			}
		}
	}
	return false
}

// RoleGrantsAfterEdit 编辑保存后角色授出的内容：请求里没有提交的部分保持原样。MenuIds 需要是补齐上级目录后的结果。
func RoleGrantsAfterEdit(before *model.RolePermissionSnapshot, req *model.RoleEditInput) roleGrants {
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
