package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func alertFixtureCleanup(t *testing.T, tenant string) {
	t.Cleanup(func() {
		ctx := context.Background()
		for _, table := range []string{"shared.monitor_alert_delivery", "shared.monitor_alert_incident", "shared.monitor_alert_rule", "shared.sys_cron_log"} {
			if _, err := g.DB().Exec(ctx, "DELETE FROM "+table+" WHERE tenant_id=$1", tenant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
}

func deliveryStatus(t *testing.T, id int64) string {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT status FROM shared.monitor_alert_delivery WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	return value.String()
}

// 进程在发送途中重启后，停在「发送中」的投递超时后要重新排队，不能永远不发。
func TestStaleSendingAlertDeliveriesAreRequeuedPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", "0123456789abcdef0123456789abcdef")
	tenant := pgtest.NewTenant(t)
	alertFixtureCleanup(t, tenant)
	ctx := context.Background()
	stale, fresh := utility.GenID(), utility.GenID()
	for id, updated := range map[int64]time.Time{stale: time.Now().Add(-time.Hour), fresh: time.Now()} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,status,scheduled_at,updated_at) VALUES($1,$2,1,'inbox','sending',$3,$4)`,
			id, tenant, time.Now().Add(-time.Hour), updated); err != nil {
			t.Fatal(err)
		}
	}
	if err := Monitor().ProcessAlertDeliveries(ctx); err != nil {
		t.Fatal(err)
	}
	monitorAlertDispatcher.Wait()
	if status := deliveryStatus(t, stale); status == "sending" {
		t.Fatal("a delivery stuck in sending must be requeued after the timeout")
	}
	if status := deliveryStatus(t, fresh); status != "sending" {
		t.Fatalf("a delivery that is still being sent must be left alone, got %s", status)
	}
}

// 一条规则评估出错时，同租户的其他规则、其他租户和告警投递照常进行，最后再汇总报错。
func TestOneFailingAlertRuleDoesNotStopTheOthersPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", "0123456789abcdef0123456789abcdef")
	tenant := pgtest.NewTenant(t)
	alertFixtureCleanup(t, tenant)
	ctx := context.Background()
	broken, healthy, delivery := utility.GenID(), utility.GenID(), utility.GenID()
	// 立即触发但接收人密文损坏：创建告警事件时解密失败。
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_rule (id,tenant_id,name,metric,comparator,threshold,window_minutes,consecutive_hits,cooldown_seconds,receivers,status,sort)
		VALUES($1,$2,'损坏规则','cron.failed_count','>=',0,60,1,60,'{"broken":true}'::jsonb,1,0),
		      ($3,$2,'正常规则','cron.failed_count','>',1000,60,1,60,'[]'::jsonb,1,1)`, broken, tenant, healthy); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,status,scheduled_at) VALUES($1,$2,1,'inbox','queued',$3)`,
		delivery, tenant, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := Monitor().EvaluateAlerts(ctx); err == nil {
		t.Fatal("the broken rule must still be reported")
	}
	monitorAlertDispatcher.Wait()
	evaluated, err := g.DB().GetValue(ctx, "SELECT last_evaluated_at FROM shared.monitor_alert_rule WHERE id=$1", healthy)
	if err != nil || evaluated.IsNil() {
		t.Fatalf("the healthy rule must still be evaluated, got %v %v", evaluated, err)
	}
	if status := deliveryStatus(t, delivery); status == "queued" {
		t.Fatal("queued deliveries must still be processed when a rule fails")
	}
}
