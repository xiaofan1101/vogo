package inbox

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

func SyncNoticeRecipients(ctx context.Context, tx gdb.TX, tenantId string, noticeId int64, targetType string, targetIds []int64) ([]int64, error) {
	users := dao.AdminUser.Ctx(ctx).TX(tx).
		Fields("id").
		Where(do.AdminUser{TenantId: tenantId, Status: 1})
	if targetType == "users" {
		targetIds = batchids.UniqueInt64s(targetIds)
		users = users.WhereIn("id", targetIds)
	}
	values, err := users.Array()
	if err != nil {
		return nil, err
	}
	resolved := make([]int64, 0, len(values))
	for _, value := range values {
		resolved = append(resolved, value.Int64())
	}
	if targetType == "users" && len(resolved) != len(targetIds) {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "接收用户不存在或已禁用")
	}

	existingValues, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).
		Fields("user_id").
		Where(do.AdminNoticeRecipient{TenantId: tenantId, NoticeId: noticeId}).
		Array()
	if err != nil {
		return nil, err
	}
	existing := make(map[int64]struct{}, len(existingValues))
	for _, value := range existingValues {
		existing[value.Int64()] = struct{}{}
	}

	stale := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).
		Where(do.AdminNoticeRecipient{TenantId: tenantId, NoticeId: noticeId})
	if len(resolved) == 0 {
		if _, err := stale.Delete(); err != nil {
			return nil, err
		}
	} else if _, err := stale.WhereNotIn("user_id", resolved).Delete(); err != nil {
		return nil, err
	}

	for _, userId := range resolved {
		if _, ok := existing[userId]; ok {
			continue
		}
		if _, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(do.AdminNoticeRecipient{
			Id:       utility.GenID(),
			TenantId: tenantId,
			NoticeId: noticeId,
			UserId:   userId,
			IsRead:   false,
		}).InsertIgnore(); err != nil {
			return nil, err
		}
	}
	return resolved, nil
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
