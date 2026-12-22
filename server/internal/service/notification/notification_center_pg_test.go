package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationinbox "vogo/internal/service/notification/inbox"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestNotificationPublicationIsolationAndCancellationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		config := model.NotificationChannelInput{Channel: "email", Status: 1, Host: "smtp.example.invalid", Port: 587, From: "notice@example.invalid", TLSMode: "starttls", Username: "fixture", Password: "fixture-secret-never-return"}
		if err := NewNotificationCenterService().UpdateChannel(ctx, config); err != nil {
			return err
		}
		channels, err := NewNotificationCenterService().Channels(ctx)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(channels)
		if strings.Contains(string(raw), config.Password) {
			return errors.New("channel query disclosed password")
		}
		stored, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: consts.DefaultTenantId, Channel: "email"}).Fields("settings").Value()
		if err != nil {
			return err
		}
		if strings.Contains(stored.String(), config.Password) {
			return errors.New("channel secret stored in plaintext")
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Email: "recipient@example.invalid"}).Update(); err != nil {
			return err
		}
		title := fmt.Sprintf("Notification-%d", f.User)
		input := &model.NoticeCreateInput{Title: title, Content: "精确搜索回归内容", Type: 2, Status: 1, TargetType: "users", TargetIds: []int64{f.User}, DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "email"}}}
		if err := NewNoticeService().Create(ctx, input); err != nil {
			return err
		}
		notice, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Title: title}).Fields("id").Value()
		if err != nil {
			return err
		}
		updated := &model.NoticeUpdateInput{Id: notice.Int64(), NoticeCreateInput: *input}
		deliveries, total, _, err := NewNotificationCenterService().Deliveries(ctx, model.NotificationDeliveryInput{Page: 1, PageSize: 20, NoticeId: updated.Id})
		if err != nil {
			return err
		}
		if total != 1 || deliveries[0].Status != "queued" {
			return errors.New("first publication did not enqueue exactly once")
		}
		if err := NewNoticeService().Update(ctx, updated); err != nil {
			return err
		}
		count, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, NoticeId: updated.Id}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("editing resent the announcement")
		}
		recipientCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		inbox, err := NewNoticeService().InboxList(recipientCtx, model.NoticeInboxListInput{Page: 1, PageSize: 20, Keyword: "精确搜索回归", Category: "announcement"})
		if err != nil {
			return err
		}
		if inbox.Total != 1 || inbox.Items[0].NoticeId != updated.Id {
			return errors.New("recipient/category/content search failed")
		}
		recipientID := inbox.Items[0].Id
		if _, err := NewNoticeService().InboxDetail(ctx, recipientID); err == nil {
			return errors.New("another account read private notification")
		}
		if err := NewNoticeService().MarkInboxReadBatch(ctx, []int64{recipientID}); err == nil {
			return errors.New("another account marked notification read")
		}
		if err := NewNoticeService().MarkInboxReadBatch(recipientCtx, []int64{recipientID}); err != nil {
			return err
		}
		detail, err := NewNoticeService().InboxDetail(recipientCtx, recipientID)
		if err != nil || !detail.IsRead {
			return errors.New("batch read did not persist")
		}
		list, err := NewNoticeService().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 20, Title: title})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || len(list.Items[0].DeliverySettings.Channels) != 2 {
			return errors.New("delivery settings did not round trip")
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{updated.Id}, 2); err != nil {
			return err
		}
		status, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, NoticeId: updated.Id}).Fields("status").Value()
		if err != nil {
			return err
		}
		if status.String() != "cancelled" {
			return errors.New("unpublished message still queued")
		}
		if err := NewNotificationCenterService().Retry(ctx, deliveries[0].Id); err == nil {
			return errors.New("cancelled message could be resent")
		}
		return nil
	})
}

func TestNotificationTaskSourceDedupeAndPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		key := fmt.Sprintf("task-fixture:%d", f.User)
		for range 2 {
			if err := NewNoticeService().RecordSystemInbox(ctx, consts.DefaultTenantId, "task", key, f.User, notificationinbox.SystemText{TitleKey: "inbox.password_reset_title", ContentKey: "inbox.password_reset_content"}); err != nil {
				return err
			}
		}
		q := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, SourceKind: "task", SourceKey: key})
		count, err := q.Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("task retry duplicated notification")
		}
		userCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if _, err := NewNotificationCenterService().Channels(userCtx); err == nil {
			return errors.New("unprivileged user accessed channel configuration")
		}
		if _, _, _, err := NewNotificationCenterService().Deliveries(userCtx, model.NotificationDeliveryInput{}); err == nil {
			return errors.New("unprivileged user accessed tenant delivery history")
		}
		return nil
	})
}

func TestNotificationMissingAddressRetryAndUnknownOutcomePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "email", Status: 1, Host: "smtp.example.invalid", Port: 587, From: "notice@example.invalid", TLSMode: "starttls"}); err != nil {
			return err
		}
		input := &model.NoticeCreateInput{Title: fmt.Sprintf("Missing-%d", f.User), Content: "回归", Type: 1, Status: 1, TargetType: "users", TargetIds: []int64{f.User}, DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"email"}}}
		if err := NewNoticeService().Create(ctx, input); err != nil {
			return err
		}
		var row entity.NotificationDelivery
		if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, UserId: f.User}).Scan(&row); err != nil {
			return err
		}
		if row.Status != "failed" || row.Attempts != 0 {
			return errors.New("missing address should be a preflight failure")
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Email: "fixed@example.invalid"}).Update(); err != nil {
			return err
		}
		if err := NewNotificationCenterService().Retry(ctx, row.Id); err != nil {
			return err
		}
		claimed, err := claimNotificationDeliveryTx(ctx, tx, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		if claimed.Id != row.Id || claimed.Attempts != 1 {
			return errors.New("corrected address was not claimable")
		}
		if _, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Id: row.Id}).Data(do.NotificationDelivery{Status: "unknown"}).Update(); err != nil {
			return err
		}
		if err := NewNotificationCenterService().Retry(ctx, row.Id); err == nil {
			return errors.New("unknown outcome was blindly retried")
		}
		return nil
	})
}

func TestNotificationQueueRLSAndConcurrentClaimPostgres(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("requires PostgreSQL")
	}
	tenant := fmt.Sprintf("nt_%d", snowflake.GenID())
	ids := []int64{snowflake.GenID(), snowflake.GenID()}
	// The fixture tenant needs a row and partitions to hold rows, but it is marked
	// deleted right away: live workers only list existing tenants, so they cannot
	// discover these history rows, and no outbound transport is invoked.
	pgtest.UseTenant(t, tenant)
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET deleted_at = NOW() WHERE id = $1", tenant); err != nil {
		t.Fatal(err)
	}
	setup := func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Data(do.NotificationDelivery{Id: id, TenantId: tenant, NoticeId: id, UserId: id, Title: "claim fixture", Channel: "email", Payload: gjson.New(map[string]any{}), Status: "queued"}).Insert(); err != nil {
				return err
			}
		}
		return nil
	}
	if err := g.DB().Transaction(context.Background(), setup); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
			if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
				return err
			}
			_, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant}).WhereIn("id", ids).Delete()
			return err
		}); err != nil {
			t.Error(err)
		}
	}()
	first := make(chan int64, 1)
	release := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		finished <- g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
			if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
				return err
			}
			row, err := nextNotificationDeliveryTx(ctx, tx, tenant)
			if err != nil {
				first <- 0
				return err
			}
			first <- row.Id
			<-release
			return nil
		})
	}()
	var releaseOnce sync.Once
	releaseFirst := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseFirst()
	var firstID int64
	select {
	case firstID = <-first:
	case err := <-finished:
		t.Fatalf("first claim failed: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("first claim timed out")
	}
	err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
			return err
		}
		row, err := nextNotificationDeliveryTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if row.Id == 0 || row.Id == firstID {
			return errors.New("concurrent claims returned the same row")
		}
		return nil
	})
	releaseFirst()
	firstErr := <-finished
	if err != nil {
		t.Fatal(err)
	}
	if firstErr != nil {
		t.Fatal(firstErr)
	}
	if err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, "default"); err != nil {
			return err
		}
		count, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).WhereIn("id", ids).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("RLS leaked another tenant's delivery")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationWorkerRejectsAmbientTransactionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		called := false
		_, err := NewNotificationCenterService().processOne(ctx, consts.DefaultTenantId, func(context.Context, entity.NotificationDelivery, model.NotificationChannelInput, map[string]any) (string, error) {
			called = true
			return "sent", nil
		})
		if err == nil || called {
			return errors.New("worker permitted transport inside a transaction")
		}
		return nil
	})
}

func TestNotificationPublicationRollbackPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "email", Status: 1, Host: "smtp.example.invalid", Port: 587, From: "notice@example.invalid", TLSMode: "starttls"}); err != nil {
			return err
		}
		sentinel := errors.New("rollback notification publication")
		title := fmt.Sprintf("Atomic-%d", f.User)
		err := tx.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
			if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: title, Content: "事务原子性", Type: 1, Status: 1, TargetType: "users", TargetIds: []int64{f.User}, DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"email"}}}); err != nil {
				return err
			}
			return sentinel
		})
		if !errors.Is(err, sentinel) {
			return fmt.Errorf("publication did not reach rollback: %w", err)
		}
		count, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Title: title}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("rolled back publication still exists")
		}
		count, err = dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Title: title}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("rolled back delivery still queued")
		}
		return nil
	})
}

func TestNotificationLeaseRetentionAndQueryPlansPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		if _, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Data(do.NotificationDelivery{Id: id, TenantId: consts.DefaultTenantId, NoticeId: id, UserId: f.User, Title: "lease fixture", Channel: "email", Payload: gjson.New(map[string]any{}), Status: "sending", LeaseUntil: gtime.New(time.Now().Add(-time.Minute))}).Insert(); err != nil {
			return err
		}
		if _, err := claimNotificationDeliveryTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		status, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Id: id}).Fields("status").Value()
		if err != nil {
			return err
		}
		if status.String() != "unknown" {
			return errors.New("stale sending lease was not marked unknown")
		}
		if _, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Id: id}).Data(do.NotificationDelivery{CreatedAt: gtime.New(time.Now().AddDate(0, 0, -91))}).Update(); err != nil {
			return err
		}
		// Small rollback fixtures do not model production cardinality. Disabling
		// sequential scans here verifies index eligibility, not production latency.
		if _, err := tx.ExecContext(ctx, "SET LOCAL enable_seqscan=off"); err != nil {
			return err
		}
		for _, query := range []struct{ sql, index string }{
			{"SELECT id FROM notification_delivery WHERE tenant_id=? AND status='queued' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED", "notification_delivery_claim_idx"},
			{"SELECT id FROM notification_delivery WHERE tenant_id=? AND status IN ('sent','failed','unknown','cancelled') AND created_at<now()-interval '90 days' ORDER BY created_at,id LIMIT 250", "idx_notification_delivery_created"},
			{"SELECT id FROM notification_delivery WHERE tenant_id=? AND status='sending' AND lease_until<now() ORDER BY lease_until,id LIMIT 100", "notification_delivery_lease_idx"},
			{"SELECT notice_id,status,COUNT(*) FROM notification_delivery WHERE tenant_id=? AND notice_id IN (1,2) GROUP BY notice_id,status", "idx_notification_delivery_notice"},
		} {
			plan, err := tx.GetAll("EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+query.sql, consts.DefaultTenantId)
			if err != nil {
				return err
			}
			raw, _ := json.Marshal(plan.List())
			if !strings.Contains(string(raw), query.index) {
				return fmt.Errorf("query does not use expected index %s", query.index)
			}
		}
		if err := cleanupNotificationDeliveriesTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		count, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Id: id}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("old terminal delivery was not removed")
		}
		return nil
	})
}
