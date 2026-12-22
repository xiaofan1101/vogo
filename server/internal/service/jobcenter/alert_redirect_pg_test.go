package jobcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/notification"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
)

// 接收方要求跳转的任务告警只记一次、不再被领取；人工重新投递后恢复自动重试。
func TestRedirectedAlertEventStopsUntilItIsRetriedByHandPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		_, events, err := inboxRuleWithEventsTx(ctx, tx, f)
		if err != nil {
			return err
		}
		id := events[0].Id
		row := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, Id: id})
		if _, err = row.Clone().Data(do.JobAlertEvent{Status: alertStatusSending}).Update(); err != nil {
			return err
		}
		config := currentAlertRuntimeConfig()
		// 按一小时前失败计算，重试时间已经到了。
		state := nextAlertDeliveryState(0, notification.WebhookRedirected(302), time.Now().Add(-time.Hour), config)
		if err = Default().updateAlertDeliveryState(ctx, consts.DefaultTenantId, entity.JobAlertEvent{Id: id}, state); err != nil {
			return err
		}
		expectClaimed := func(want bool) error {
			items, err := Default().claimAlertEvents(ctx, consts.DefaultTenantId, config)
			if err != nil {
				return err
			}
			if got := slices.ContainsFunc(items, func(item entity.JobAlertEvent) bool { return item.Id == id }); got != want {
				return fmt.Errorf("event claimed = %v, want %v", got, want)
			}
			return nil
		}
		var stored entity.JobAlertEvent
		if err = row.Clone().Scan(&stored); err != nil {
			return err
		}
		if stored.Status != alertStatusFailed || stored.RetryCount != 1 || stored.SentAt != nil {
			return fmt.Errorf("stored event = %+v", stored)
		}
		if err = expectClaimed(false); err != nil {
			return err
		}
		if err = Default().AlertEventRetry(ctx, id); err != nil {
			return err
		}
		// 同一事务里 NOW() 停在事务开始时刻，把计划时间拨到它之前才算到期。
		if _, err = row.Clone().Data(do.JobAlertEvent{ScheduledAt: gtime.Now().Add(-time.Hour)}).Update(); err != nil {
			return err
		}
		return expectClaimed(true)
	})
}
