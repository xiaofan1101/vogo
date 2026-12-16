package monitor

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
	"vogo/utility/tenantdispatch"
)

// reachEveryTenantInOneRound 让这个测试里的一次投递调用（ProcessAlertDeliveries，或 EvaluateAlerts 最后的那次）处理到每个
// 启用的租户。正式运行时每次最多同时投 monitorAlertDispatchConcurrency 个租户、按轮转往后排，测试库里留着别的包建的租户时
// （同一个库先跑过别的包），测试刚建的租户这一次可能轮不到，测试就随库里的租户数失败。名额和轮转由 tenantdispatch 自己的测试
// （TestStartRotatesWhenSlotsAreFull）覆盖，这里测的是投递本身。
func reachEveryTenantInOneRound(t *testing.T) {
	t.Helper()
	previous := monitorAlertDispatcher
	monitorAlertDispatcher = tenantdispatch.New("monitor alert test", math.MaxInt32)
	t.Cleanup(func() {
		monitorAlertDispatcher.Wait()
		monitorAlertDispatcher = previous
	})
}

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
	tenant := pgtest.NewTenant(t)
	alertFixtureCleanup(t, tenant)
	reachEveryTenantInOneRound(t)
	ctx := context.Background()
	stale, fresh := snowflake.GenID(), snowflake.GenID()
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
	tenant := pgtest.NewTenant(t)
	alertFixtureCleanup(t, tenant)
	reachEveryTenantInOneRound(t)
	ctx := context.Background()
	broken, healthy, delivery := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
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
