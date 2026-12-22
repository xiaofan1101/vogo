package notification

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/notification/preference"
)

// deliveryReasonRecipientOptedOut：接收人在个人中心关闭了「系统消息」，发给本人的投递取消。
const deliveryReasonRecipientOptedOut = "notification.delivery_recipient_opted_out"

// cancelOptedOutDeliveryTx 在发送前检查接收人的「系统消息」开关：关了就把这条排队的投递改成已取消并返回 true。
// 发布时不检查，排队期间改了开关也按最新的来。发到群和 Webhook 的投递没有收件账号（user_id=0），不受影响。
func cancelOptedOutDeliveryTx(ctx context.Context, tx gdb.TX, row entity.NotificationDelivery) (entity.NotificationDelivery, bool, error) {
	if row.UserId == 0 {
		return row, false, nil
	}
	switches, err := preference.UserTx(ctx, tx, row.TenantId, row.UserId)
	if err != nil || switches.SystemMessage {
		return row, false, err
	}
	result, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).
		Where(do.NotificationDelivery{TenantId: row.TenantId, Id: row.Id, Status: "queued"}).
		Data(do.NotificationDelivery{Status: "cancelled", Error: deliveryReasonRecipientOptedOut}).Update()
	if err != nil {
		return row, false, err
	}
	row.Status = "cancelled"
	return row, true, pgmodel.RequireSingleRow(result, "notification.claim_changed")
}
