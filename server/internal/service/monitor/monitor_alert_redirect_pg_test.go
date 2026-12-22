package monitor

import (
	"context"
	"errors"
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

// 接收方要求跳转时，系统监控告警第一次就停下：改地址之前再发也没有用；其他失败照常重试。
// 两种都如实记次数，也都不写发送时间：内容没有送达。
func TestRedirectedMonitorAlertIsNotRetriedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		for _, tc := range []struct {
			name    string
			err     error
			claimed bool
		}{
			{"redirected", notification.WebhookRedirected(301), false},
			{"ordinary failure", errors.New("connection reset"), true},
		} {
			id := snowflake.GenID()
			delivery := do.MonitorAlertDelivery{Id: id, TenantId: consts.DefaultTenantId, IncidentId: id, Channel: "webhook", ReceiverCiphertext: "fixture", ReceiverMasked: "https://receiver.example", Status: "sending", ScheduledAt: gtime.Now()}
			if _, err := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Data(delivery).Insert(); err != nil {
				return err
			}
			if err := updateMonitorAlertDelivery(ctx, consts.DefaultTenantId, entity.MonitorAlertDelivery{Id: id}, tc.err); err != nil {
				return err
			}
			row := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: consts.DefaultTenantId, Id: id})
			var stored entity.MonitorAlertDelivery
			if err := row.Clone().Scan(&stored); err != nil {
				return err
			}
			if stored.Status != "failed" || stored.RetryCount != 1 || stored.SentAt != nil {
				return gerror.Newf("%s: stored delivery = %+v", tc.name, stored)
			}
			if _, err := row.Clone().Data(do.MonitorAlertDelivery{ScheduledAt: gtime.Now().Add(-gtime.M)}).Update(); err != nil {
				return err
			}
			deliveries, err := claimMonitorAlertDeliveries(ctx, consts.DefaultTenantId)
			if err != nil {
				return err
			}
			claimed := false
			for _, item := range deliveries {
				claimed = claimed || item.Id == id
			}
			if claimed != tc.claimed {
				return gerror.Newf("%s: claimed again = %v, want %v", tc.name, claimed, tc.claimed)
			}
		}
		return nil
	})
}
