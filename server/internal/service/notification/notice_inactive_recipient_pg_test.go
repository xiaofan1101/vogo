package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 发布通知时解析出的收件人在投递前被停用（并发停用、删除），排队投递要提示「收件用户已失效」，
// 不能把数据库的「没有行」交给接口报 500。
func TestNoticeDeliveryReportsInactiveRecipientPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		email := model.NotificationChannelInput{Channel: "email", Status: consts.StatusEnabled, Host: "smtp.example.invalid", Port: 587, From: "notice@example.invalid", TLSMode: "starttls", Username: "fixture", Password: "fixture-secret"}
		if err := NewNotificationCenterService().UpdateChannel(ctx, email); err != nil {
			return err
		}
		noticeID := snowflake.GenID()
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{
			Id: noticeID, TenantId: consts.DefaultTenantId, SourceKind: noticeSourceAnnouncement, Title: fmt.Sprintf("Inactive-%d", noticeID),
			DeliverySettings: gjson.New(model.NoticeDeliverySettings{Channels: []string{"inbox", "email"}}), Status: consts.StatusDisabled,
		}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		notice, err := lockNoticeTx(ctx, tx, consts.DefaultTenantId, noticeID)
		if err != nil {
			return err
		}
		err = enqueueNoticeDeliveriesTx(ctx, tx, consts.DefaultTenantId, notice, []int64{f.User})
		return bizfixture.ExpectClientError(err, "notification.recipient_inactive")
	})
}
