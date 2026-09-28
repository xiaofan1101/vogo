package notification

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/utility"
)

// RecordSystemInbox is used by trusted system producers. sourceKey is a stable
// producer event key; receivers are explicitly checked in the same tenant.
func (s *sNotice) RecordSystemInbox(ctx context.Context, tenant, category, sourceKey string, userID int64, title, content string) error {
	if category != "system" && category != "task" {
		return inputerror.Invalid("通知来源无效")
	}
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		user, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID, Status: 1}).Fields("id").Lock(gdb.LockForShare).One()
		if err != nil {
			return err
		}
		if user.IsEmpty() {
			return inputerror.Invalid("接收用户不存在或已停用")
		}
		id := utility.GenID()
		result, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: id, TenantId: tenant, SourceKind: category, SourceKey: sourceKey, Title: title, Content: content, Type: 1, Status: 1, TargetType: "users", TargetIds: gjson.New([]int64{userID}), PublishedAt: gtime.Now()}).InsertIgnore()
		if err != nil {
			return err
		}
		added, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if added == 0 {
			return nil
		}
		_, err = dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(do.AdminNoticeRecipient{Id: utility.GenID(), TenantId: tenant, NoticeId: id, UserId: userID, IsRead: false}).Insert()
		return err
	})
}
