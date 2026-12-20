package notification

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	notificationinbox "vogo/internal/service/notification/inbox"
)

// RecordSystemInbox is used by trusted system producers. sourceKey is a stable
// producer event key; receivers are explicitly checked in the same tenant.
func (s *NoticeService) RecordSystemInbox(ctx context.Context, tenant, category, sourceKey string, userID int64, text notificationinbox.SystemText) error {
	_, err := s.RecordSystemInboxOnce(ctx, tenant, category, sourceKey, userID, text)
	return err
}

// RecordSystemInboxOnce 与 RecordSystemInbox 相同，另外返回这次是否新写入：同一 sourceKey 已经写过时返回 false。
// 调用方据此只在事件第一次出现时做邮件、短信等站外投递，重试不重复发送。
func (s *NoticeService) RecordSystemInboxOnce(ctx context.Context, tenant, category, sourceKey string, userID int64, text notificationinbox.SystemText) (bool, error) {
	if category != "system" && category != "task" {
		return false, inputerror.Invalid("notification.source_invalid")
	}
	created := false
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		user, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID, Status: 1}).Fields("id").Lock(gdb.LockForShare).One()
		if err != nil {
			return err
		}
		if user.IsEmpty() {
			return inputerror.Invalid("notification.recipient_not_found")
		}
		added, err := notificationinbox.RecordSystemOnceTx(ctx, tx, tenant, category, sourceKey, userID, text)
		created = added
		return err
	})
	if err != nil {
		return false, err
	}
	return created, nil
}
