package inbox

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

// 公告接收范围：全部启用的账号、指定账号、指定部门（含全部下级部门）、指定角色。
const (
	TargetAll   = "all"
	TargetUsers = "users"
	TargetDepts = "depts"
	TargetRoles = "roles"
)

// recipientInsertBatch 是一条语句新增的收件记录数，避免单条语句过长、执行过久。
const recipientInsertBatch = 20_000

// SyncNoticeRecipients 把接收范围展开成账号并同步收件记录，返回全部接收人。指定的账号里有不存在或已停用的就拒绝。
func SyncNoticeRecipients(ctx context.Context, tx gdb.TX, tenantId string, noticeId int64, targetType string, targetIds []int64) ([]int64, error) {
	users, err := ResolveNoticeUsers(ctx, tx, tenantId, targetType, targetIds)
	if err != nil {
		return nil, err
	}
	if targetType == TargetUsers && len(users) != len(batchids.UniqueInt64s(targetIds)) {
		return nil, inputerror.Invalid("notification.recipient_unavailable")
	}
	return users, ReplaceNoticeRecipients(ctx, tx, tenantId, noticeId, users)
}

// ResolveNoticeUsers 把接收范围展开成此刻启用的账号编号。部门按账号的所属部门算，包含全部下级部门；
// 角色只算启用且在有效期内的角色此刻生效的成员。已删除的部门、角色和已停用的账号不产生接收人。
func ResolveNoticeUsers(ctx context.Context, tx gdb.TX, tenantId, targetType string, targetIds []int64) ([]int64, error) {
	users := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id").Where(do.AdminUser{TenantId: tenantId, Status: consts.StatusEnabled})
	switch targetType {
	case TargetAll:
	case TargetUsers:
		users = users.WhereIn("id", batchids.UniqueInt64s(targetIds))
	case TargetDepts:
		users = users.Where("dept_id IN (?)", deptTreeQuery(ctx, tx, tenantId, targetIds))
	case TargetRoles:
		users = users.Where("id IN (?)", roleMemberQuery(ctx, tx, tenantId, targetIds))
	default:
		return nil, inputerror.Invalid("notification.target_type_invalid")
	}
	values, err := users.Order("id").Array()
	if err != nil {
		return nil, err
	}
	return gconv.Int64s(values), nil
}

// deptTreeQuery 查给定部门和它们的全部下级。tree_path 形如 0/12/34/，按 / 切开就是全部上级。
func deptTreeQuery(ctx context.Context, tx gdb.TX, tenantId string, deptIds []int64) *gdb.Model {
	return dao.AdminDept.Ctx(ctx).TX(tx).Fields("id").Where(do.AdminDept{TenantId: tenantId}).
		Where("(id = ANY(?::bigint[]) OR string_to_array(tree_path, '/') && ?::text[])", pgmodel.Int64ArrayLiteral(deptIds), pgmodel.Int64ArrayLiteral(deptIds))
}

// roleMemberQuery 查给定角色此刻生效的成员；角色停用、过期或已删除时没有成员。
func roleMemberQuery(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) *gdb.Model {
	return tx.Model(consts.EffectiveUserRolesSQL+" ur").Ctx(ctx).Unscoped().Fields("ur.user_id").
		InnerJoin("admin_role r", "r.id=ur.role_id AND r.tenant_id=ur.tenant_id AND r.deleted_at IS NULL AND r.status=1 AND (r.valid_from IS NULL OR r.valid_from<=NOW()) AND (r.valid_until IS NULL OR r.valid_until>=NOW())").
		Where("ur.tenant_id", tenantId).Where("ur.role_id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(roleIds))
}

// ReplaceNoticeRecipients 让一条公告的收件记录与 users 一致：删掉已不在名单里的，补上新的，其余保留已读等状态。
// 只写有变化的行，并且分批写：全员公告的名单可能有十几万人。
func ReplaceNoticeRecipients(ctx context.Context, tx gdb.TX, tenantId string, noticeId int64, users []int64) error {
	values, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Fields("user_id").
		Where(do.AdminNoticeRecipient{TenantId: tenantId, NoticeId: noticeId}).Array()
	if err != nil {
		return err
	}
	existing, wanted := int64Set(gconv.Int64s(values)), int64Set(users)
	if stale := missingFrom(gconv.Int64s(values), wanted); len(stale) > 0 {
		if _, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenantId, NoticeId: noticeId}).
			Where("user_id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(stale)).Delete(); err != nil {
			return err
		}
	}
	for added := range slices.Chunk(missingFrom(users, existing), recipientInsertBatch) {
		if err := insertNoticeRecipientsTx(ctx, tx, tenantId, noticeId, added); err != nil {
			return err
		}
	}
	return nil
}

// insertNoticeRecipientsTx 用一条语句新增一批收件记录。编号和账号各作为一个数组参数传入：全员公告有十几万人，
// 逐行绑定参数要多花一倍以上的时间。
func insertNoticeRecipientsTx(ctx context.Context, tx gdb.TX, tenantId string, noticeId int64, users []int64) error {
	ids := make([]int64, len(users))
	for index := range ids {
		ids[index] = snowflake.GenID()
	}
	_, err := tx.Ctx(ctx).Exec(`INSERT INTO admin_notice_recipient (id, tenant_id, notice_id, user_id)
		SELECT r.id, ?, ?, r.user_id FROM unnest(?::bigint[], ?::bigint[]) AS r(id, user_id) ON CONFLICT DO NOTHING`,
		tenantId, noticeId, pgmodel.Int64ArrayLiteral(ids), pgmodel.Int64ArrayLiteral(users))
	return err
}

func int64Set(ids []int64) map[int64]struct{} {
	set := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

// missingFrom 返回 ids 里不在 set 中的，保持顺序。
func missingFrom(ids []int64, set map[int64]struct{}) []int64 {
	missing := make([]int64, 0)
	for _, id := range ids {
		if _, ok := set[id]; !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

func Int64sFromJSON(value *gjson.Json) []int64 {
	if value == nil {
		return []int64{}
	}
	result := make([]int64, 0)
	for _, item := range value.Array() {
		if id := gconv.Int64(item); id > 0 {
			result = append(result, id)
		}
	}
	return batchids.UniqueInt64s(result)
}

// ActiveBuiltinRoleUsers 返回租户内持有指定内置角色、当前有效的启用用户查询（表别名 u），调用方自行选择字段。
// 用户和角色的启用状态、有效期都在 now 时刻判断；用于系统给租户管理员或平台管理员发通知时确定接收人。
func ActiveBuiltinRoleUsers(ctx context.Context, tx gdb.TX, tenantId string, roleCodes []string, now time.Time) *gdb.Model {
	return dao.AdminUser.Ctx(ctx).TX(tx).As("u").Distinct().
		InnerJoin("admin_user_role ur", "ur.tenant_id=u.tenant_id AND ur.user_id=u.id AND ur.deleted_at IS NULL").
		InnerJoin("admin_role r", "r.tenant_id=ur.tenant_id AND r.id=ur.role_id AND r.deleted_at IS NULL").
		Where("u.tenant_id", tenantId).Where("u.status", 1).Where("r.status", 1).Where("r.is_builtin", true).WhereIn("r.code", roleCodes).
		Where("(u.valid_from IS NULL OR u.valid_from <= ?)", now).Where("(u.valid_until IS NULL OR u.valid_until > ?)", now).
		Where("(r.valid_from IS NULL OR r.valid_from <= ?)", now).Where("(r.valid_until IS NULL OR r.valid_until > ?)", now).
		Order("u.id")
}
