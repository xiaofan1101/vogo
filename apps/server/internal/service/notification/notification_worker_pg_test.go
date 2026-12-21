package notification

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

const (
	// otherTenantDeliveryTimeout 是等另一个租户的投递完成的最长时间：调度每秒一轮，卡住的租户要等 notificationDeliveryTimeout（30 秒）才放弃。
	otherTenantDeliveryTimeout = 10 * time.Second
	// extraQueuedDeliveries 是超出一批之后多排的投递数。
	extraQueuedDeliveries = 5
	// shortTenantBudget、slowSendDuration：把租户的时间预算缩短到 50 毫秒，每条发送耗时 100 毫秒，第一条发完预算就用完了。
	shortTenantBudget = 50 * time.Millisecond
	slowSendDuration  = 100 * time.Millisecond
	// budgetQueuedDeliveries 是时间预算测试排的投递数。
	budgetQueuedDeliveries = 3
)

// cleanupNotificationRows 在测试结束时删掉租户的投递、公告、收件和渠道配置。
func cleanupNotificationRows(t *testing.T, tenant string) {
	t.Helper()
	t.Cleanup(func() {
		for _, table := range []string{"shared.notification_delivery", "shared.admin_notice_recipient", "shared.admin_notice", "shared.notification_channel"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", tenant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
}

// queueEmailDeliveries 给已提交租户的操作人排 count 条能正常领取的邮件投递（每条一个已发布的公告），返回投递编号。
// 邮件渠道指向本机地址，真正发送时会被出站地址策略拒绝、立即失败，不会连外网。
func queueEmailDeliveries(t *testing.T, ct bizfixture.CommittedTenant, count int) []int64 {
	t.Helper()
	cleanupNotificationRows(t, ct.ID)
	ids := make([]int64, 0, count)
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		channelID := snowflake.GenID()
		settings, err := envelope.EncryptJSONObject(ctx, ct.ID, channelID, notificationchannel.NotificationChannelPurpose, gconv.Map(model.NotificationChannelInput{
			Channel: "email", Status: 1, Host: "127.0.0.1", Port: 25, From: "notice@example.invalid", TLSMode: "starttls"}))
		if err != nil {
			return err
		}
		if _, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Data(do.NotificationChannel{Id: channelID, TenantId: ct.ID, Channel: "email", Status: 1, Settings: gjson.New(settings)}).Insert(); err != nil {
			return err
		}
		for range count {
			noticeID, deliveryID := snowflake.GenID(), snowflake.GenID()
			if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: noticeID, TenantId: ct.ID, Title: "批量投递", Content: "批量投递", Type: 1, Status: 1, TargetType: "users"}).Insert(); err != nil {
				return err
			}
			if _, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(do.AdminNoticeRecipient{Id: snowflake.GenID(), TenantId: ct.ID, NoticeId: noticeID, UserId: ct.Actor}).Insert(); err != nil {
				return err
			}
			payload, err := envelope.EncryptJSONObject(ctx, ct.ID, deliveryID, notificationchannel.NotificationPayloadPurpose, map[string]any{"receiver": "receiver@example.invalid", "content": "批量投递"})
			if err != nil {
				return err
			}
			if _, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Data(do.NotificationDelivery{Id: deliveryID, TenantId: ct.ID, NoticeId: noticeID, UserId: ct.Actor,
				Title: "批量投递", Channel: "email", Payload: gjson.New(payload), Status: "queued"}).Insert(); err != nil {
				return err
			}
			ids = append(ids, deliveryID)
		}
		return nil
	})
	return ids
}

func deliveryStatus(t *testing.T, id int64) string {
	t.Helper()
	status, err := g.DB().GetValue(context.Background(), "SELECT status FROM shared.notification_delivery WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	return status.String()
}

// 一个租户一次投递最多一批（notificationTenantBatch 条），剩下的留到下一轮：排着一批多 5 条时，这一轮只发一批，5 条还在排队。
// 防的是一个租户的大量待发消息一直占着投递名额，别的租户轮不到。
func TestTenantDeliveryRunStopsAfterOneBatchPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	queueEmailDeliveries(t, ct, notificationTenantBatch+extraQueuedDeliveries)
	sent := 0
	err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), ct.ID, func(context.Context, entity.NotificationDelivery, model.NotificationChannelInput, map[string]any) (string, error) {
		sent++
		return "sent", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent != notificationTenantBatch {
		t.Errorf("one delivery run sent %d messages, want one batch of %d", sent, notificationTenantBatch)
	}
	queued, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.notification_delivery WHERE tenant_id=$1 AND status='queued'", ct.ID)
	if err != nil {
		t.Fatal(err)
	}
	if queued.Int() != extraQueuedDeliveries {
		t.Errorf("%d messages are still queued after one run, want %d left for the next run", queued.Int(), extraQueuedDeliveries)
	}
}

// 一个租户一次投递用完时间预算后不再开始新的投递，剩下的留到下一轮：网关很慢时，这个租户不会一直占着投递名额把一整批发完。
func TestTenantDeliveryRunStopsWhenItsTimeBudgetIsUsedPostgres(t *testing.T) {
	previous := notificationTenantBudget
	notificationTenantBudget = shortTenantBudget
	t.Cleanup(func() { notificationTenantBudget = previous })
	ct := bizfixture.NewCommittedTenant(t)
	queueEmailDeliveries(t, ct, budgetQueuedDeliveries)
	sent := 0
	err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), ct.ID, func(context.Context, entity.NotificationDelivery, model.NotificationChannelInput, map[string]any) (string, error) {
		sent++
		time.Sleep(slowSendDuration)
		return "sent", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent != 1 {
		t.Errorf("a run whose time budget is used up must stop after the slow first send, sent %d", sent)
	}
	queued, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.notification_delivery WHERE tenant_id=$1 AND status='queued'", ct.ID)
	if err != nil {
		t.Fatal(err)
	}
	if queued.Int() != budgetQueuedDeliveries-1 {
		t.Errorf("%d messages are still queued, want %d left for the next run", queued.Int(), budgetQueuedDeliveries-1)
	}
}

// insertStaleSendingDelivery 给租户提交一条租约已过期的「发送中」投递：下次投递领取前要先把它改成结果未知。
func insertStaleSendingDelivery(t *testing.T, tenant string) int64 {
	t.Helper()
	cleanupNotificationRows(t, tenant)
	id := snowflake.GenID()
	err := tenancy.WithTenantContext(context.Background(), tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Data(do.NotificationDelivery{Id: id, TenantId: tenant, NoticeId: id, UserId: id, Title: "卡住的投递",
			Channel: "email", Payload: gjson.New(map[string]any{}), Status: "sending", Attempts: 1, LeaseUntil: gtime.New(time.Now().Add(-time.Hour))}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// 外部渠道的投递按租户调度：一个租户的投递卡住时只占住它自己的名额，其他租户照常投递，不用等它。
// 这里让排在前面的租户在领取投递时一直等另一个会话持有的行锁（相当于它的网关不响应）；逐个租户依次投递的话，
// 后面的租户要等它超时（30 秒）才轮得到。
func TestStuckTenantDoesNotHoldUpOtherTenantsDeliveriesPostgres(t *testing.T) {
	// 租户按编号排序轮转：先建的卡住租户排在后建的租户前面。
	stuck := pgtest.NewTenant(t)
	other := bizfixture.NewCommittedTenant(t)
	stale := insertStaleSendingDelivery(t, stuck)
	queued := queueEmailDeliveries(t, other, 1)[0]

	lock, err := g.DB().Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback() }()
	if _, err := lock.GetValue("SELECT id FROM shared.notification_delivery WHERE id=$1 FOR UPDATE", stale); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go NewNotificationCenterService().run(ctx)
	defer notificationDispatcher.Wait()
	defer func() { _ = lock.Rollback() }()
	defer cancel()

	status := deliveryStatus(t, queued)
	for deadline := time.Now().Add(otherTenantDeliveryTimeout); (status == "queued" || status == "sending") && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
		status = deliveryStatus(t, queued)
	}
	if status == "queued" || status == "sending" {
		t.Errorf("the other tenant's delivery is still %s while one tenant is stuck, want it delivered meanwhile", status)
	}
	if stuckStatus := deliveryStatus(t, stale); stuckStatus != "sending" {
		t.Errorf("the stuck tenant's delivery became %s; the fixture no longer holds that tenant up", stuckStatus)
	}
}

// KMS 暂时连不上（主密钥都用不了）：投递内容恢复后就能解开，不能标成失败；整轮停下，排队的投递都留着等下一轮。
func TestDeliveryWaitsWhileTheMasterKeyIsUnavailablePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	deliveries := queueEmailDeliveries(t, ct, 2)
	previous := decryptDeliveryPayload
	decryptDeliveryPayload = func(context.Context, string, int64, string, map[string]any) (map[string]any, error) {
		return nil, fmt.Errorf("%w: %w", envelope.ErrDataKeyUnavailable, errors.New("kms: connection refused"))
	}
	t.Cleanup(func() { decryptDeliveryPayload = previous })
	sent := 0
	err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), ct.ID, func(context.Context, entity.NotificationDelivery, model.NotificationChannelInput, map[string]any) (string, error) {
		sent++
		return "sent", nil
	})
	// 整轮处理的报错只带脱敏后的原因文字，不保留原错误，这里只看这一轮是否停下。
	if err == nil {
		t.Fatal("the run went on while the master key was unavailable, want it stopped")
	}
	if sent != 0 {
		t.Fatalf("sent %d deliveries whose content could not be decrypted", sent)
	}
	for _, id := range deliveries {
		if status, reason := deliveryStatusAndError(t, id); status != "queued" || reason != "" {
			t.Fatalf("delivery %d = %s (%s), want it still queued for the next run", id, status, reason)
		}
	}
}

// deliveryStatusAndError 返回投递的状态和原因编码。
func deliveryStatusAndError(t *testing.T, id int64) (string, string) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), "SELECT status,error FROM shared.notification_delivery WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	return row["status"].String(), row["error"].String()
}

// 投递排队之后接收人被停用：领取时发现接收人已失效，把投递改成已取消（接收人已失效），不能发出去。
// 公告发布时校验过接收人，但从排队到领取之间账号可能被停用、删除或移出收件人，领取时必须再查一次。
func TestQueuedDeliveryToADisabledUserIsCancelledWhenClaimedPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	delivery := queueEmailDeliveries(t, ct, 1)[0]
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.admin_user SET status=2 WHERE tenant_id=$1 AND id=$2", ct.ID, ct.Actor); err != nil {
		t.Fatal(err)
	}

	err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), ct.ID, func(context.Context, entity.NotificationDelivery, model.NotificationChannelInput, map[string]any) (string, error) {
		t.Error("a delivery to a disabled user must not be sent")
		return "sent", nil
	})

	if err != nil {
		t.Fatal(err)
	}
	if status, reason := deliveryStatusAndError(t, delivery); status != "cancelled" || reason != deliveryReasonTargetInactive {
		t.Fatalf("the delivery to a disabled user = %s %q, want cancelled with %s", status, reason, deliveryReasonTargetInactive)
	}
}

// 领取时取消一条失效的投递之后，同一轮继续投递后面的有效投递。修复前取消一条就结束这一轮（与队列空了一样），
// 失效投递和有效投递交错排队时（例如停用了某个渠道、停用了一批接收人），每秒一轮只能处理一条，有效投递被拖延很久。
func TestCancellingAnInactiveDeliveryDoesNotEndTheRunPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	deliveries := queueEmailDeliveries(t, ct, 2)
	// 投递按编号领取：把操作人移出第一条投递所属公告的收件人，第一条失效、第二条仍有效。
	if _, err := g.DB().Exec(context.Background(), `DELETE FROM shared.admin_notice_recipient WHERE tenant_id=$1 AND notice_id=
		(SELECT notice_id FROM shared.notification_delivery WHERE id=$2)`, ct.ID, deliveries[0]); err != nil {
		t.Fatal(err)
	}
	sent := []int64{}

	err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), ct.ID, func(_ context.Context, row entity.NotificationDelivery, _ model.NotificationChannelInput, _ map[string]any) (string, error) {
		sent = append(sent, row.Id)
		return "sent", nil
	})

	if err != nil {
		t.Fatal(err)
	}
	if status, _ := deliveryStatusAndError(t, deliveries[0]); status != "cancelled" {
		t.Fatalf("the delivery whose recipient was removed = %s, want cancelled", status)
	}
	if len(sent) != 1 || sent[0] != deliveries[1] || deliveryStatus(t, deliveries[1]) != "sent" {
		t.Fatalf("the run sent %v and left the valid delivery %s, want it sent in the same run", sent, deliveryStatus(t, deliveries[1]))
	}
}

// 一条投递的内容解不开（密文坏了）时标成失败、写上原因，接着发后面的投递；不能整轮回滚，让它每秒被先领到，堵住后面全部通知。
func TestUnreadableDeliveryIsFailedAndDoesNotBlockTheQueuePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	deliveries := queueEmailDeliveries(t, ct, 2)
	if _, err := g.DB().Exec(context.Background(), `UPDATE shared.notification_delivery SET payload='{"ciphertext":"broken"}'::jsonb WHERE tenant_id=$1 AND id=$2`, ct.ID, deliveries[0]); err != nil {
		t.Fatal(err)
	}
	sent := []int64{}
	err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), ct.ID, func(_ context.Context, row entity.NotificationDelivery, _ model.NotificationChannelInput, _ map[string]any) (string, error) {
		sent = append(sent, row.Id)
		return "sent", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, reason := deliveryStatusAndError(t, deliveries[0]); status != "failed" || reason != deliveryReasonPayloadUnreadable {
		t.Fatalf("the unreadable delivery = %s (%s), want failed with %s", status, reason, deliveryReasonPayloadUnreadable)
	}
	if len(sent) != 1 || sent[0] != deliveries[1] {
		t.Fatalf("the run sent %v, want the delivery behind the unreadable one sent", sent)
	}
}
