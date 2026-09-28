package inbox

import (
	"context"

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
