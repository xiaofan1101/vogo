package monitor

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/notification"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 接收方要求跳转时，系统监控告警记为失败并写明原因，第一次就停下：改地址之前再发也没有用。
func TestRedirectedMonitorAlertIsNotRetriedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		id := snowflake.GenID()
		delivery := do.MonitorAlertDelivery{Id: id, TenantId: consts.DefaultTenantId, IncidentId: id, Channel: "webhook", ReceiverCiphertext: "fixture", ReceiverMasked: "https://receiver.example", Status: "sending", ScheduledAt: gtime.Now()}
		if _, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Data(delivery).Insert(); err != nil {
			return err
		}
		if err := updateMonitorAlertDelivery(ctx, consts.DefaultTenantId, entity.MonitorAlertDelivery{Id: id}, notification.WebhookRedirected(301)); err != nil {
			return err
		}
		var stored entity.MonitorAlertDelivery
		if err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: consts.DefaultTenantId, Id: id}).Scan(&stored); err != nil {
			return err
		}
		if stored.Status != "failed" || stored.RetryCount != monitorAlertMaxAttempts || stored.Error != "notification.webhook_redirected" {
			return gerror.Newf("stored delivery = %+v", stored)
		}
		return nil
	})
}
