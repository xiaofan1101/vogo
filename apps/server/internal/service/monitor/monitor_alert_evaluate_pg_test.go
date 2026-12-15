package monitor

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// evaluateRuleOnce 按定时评估的做法读出规则当前的状态，在租户事务里评估一次。
func evaluateRuleOnce(t *testing.T, tenant string, ruleID int64) {
	t.Helper()
	err := tenancy.Service().WithTenantContext(context.Background(), tenant, func(ctx context.Context, tx gdb.TX) error {
		var rule entity.MonitorAlertRule
		if err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: tenant, Id: ruleID}).Scan(&rule); err != nil {
			return err
		}
		return evaluateMonitorAlertRuleTx(ctx, tx, rule)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// ruleIncident 返回规则唯一一个告警事件的编号、状态和命中次数；规则有不止一个事件时测试失败。
func ruleIncident(t *testing.T, tenant string, ruleID int64) (id int64, status string, occurrences int) {
	t.Helper()
	rows, err := g.DB().GetAll(context.Background(), "SELECT id,status,occurrence_count FROM shared.monitor_alert_incident WHERE tenant_id=$1 AND rule_id=$2", tenant, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("the rule has %d incidents, want exactly one", len(rows))
	}
	return rows[0]["id"].Int64(), rows[0]["status"].String(), rows[0]["occurrence_count"].Int()
}

// 一条一定命中的站内信规则走完整条告警链：第一次评估建事件、给接收人排一条站内信投递并记下通知时间；
// 投递任务把站内信发到接收人的收件箱；事件被确认后规则仍然命中，再次评估把事件改回告警中、命中次数加一，
// 但还在冷却期内，不再重复通知。任何一环断掉，告警要么发不出去，要么每分钟重复轰炸接收人。
func TestFiringAlertRuleCreatesDeliversAndRepeatsPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	input := monitorAlertRuleInput("一定命中", "inbox", fmt.Sprint(tenant.user))
	// 窗口内失败的系统任务数 >= 0：总能取到值，并且一定成立。
	input.Comparator, input.Threshold = ">=", 0
	ruleID, err := Monitor().AlertRuleSave(tenant.ctx, input)
	if err != nil {
		t.Fatal(err)
	}

	evaluateRuleOnce(t, tenant.id, ruleID)
	incidentID, status, occurrences := ruleIncident(t, tenant.id, ruleID)
	if status != "firing" || occurrences != 1 {
		t.Fatalf("the first hit opened an incident %s with %d occurrences, want firing with 1", status, occurrences)
	}
	notified, err := g.DB().GetValue(context.Background(), "SELECT last_notified_at FROM shared.monitor_alert_rule WHERE id=$1", ruleID)
	if err != nil {
		t.Fatal(err)
	}
	if notified.IsNil() {
		t.Fatal("a new incident must record when the rule last notified, or the cooldown never starts")
	}
	deliveries, err := g.DB().GetAll(context.Background(), "SELECT id,channel,status FROM shared.monitor_alert_delivery WHERE tenant_id=$1 AND incident_id=$2", tenant.id, incidentID)
	if err != nil {
		t.Fatal(err)
	}
	if len(deliveries) != 1 || deliveries[0]["channel"].String() != "inbox" || deliveries[0]["status"].String() != "queued" {
		t.Fatalf("the new incident queued %v, want one queued inbox delivery", deliveries)
	}
	delivery := deliveries[0]["id"].Int64()

	if err = processTenantAlertDeliveries(context.Background(), tenant.id, time.Now().Add(time.Minute), deliverMonitorAlert); err != nil {
		t.Fatal(err)
	}
	if status, reason := deliveryState(t, delivery); status != "sent" {
		t.Fatalf("the inbox delivery = %s %q, want sent", status, reason)
	}
	received, err := g.DB().GetValue(context.Background(), `SELECT count(*) FROM shared.admin_notice_recipient r
		JOIN shared.admin_notice n ON n.tenant_id=r.tenant_id AND n.id=r.notice_id
		WHERE r.tenant_id=$1 AND r.user_id=$2 AND n.title=$3`, tenant.id, tenant.user, monitorAlertTitleKey)
	if err != nil {
		t.Fatal(err)
	}
	if received.Int() != 1 {
		t.Fatalf("the receiver has %d alert messages in the inbox, want 1", received.Int())
	}

	if err = Monitor().AlertIncidentAcknowledge(tenant.ctx, incidentID); err != nil {
		t.Fatal(err)
	}
	evaluateRuleOnce(t, tenant.id, ruleID)
	repeatedID, status, occurrences := ruleIncident(t, tenant.id, ruleID)
	if repeatedID != incidentID || status != "firing" || occurrences != 2 {
		t.Fatalf("the repeated hit left incident %d %s with %d occurrences, want incident %d back to firing with 2", repeatedID, status, occurrences, incidentID)
	}
	queued, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.monitor_alert_delivery WHERE tenant_id=$1", tenant.id)
	if err != nil {
		t.Fatal(err)
	}
	if queued.Int() != 1 {
		t.Fatalf("the repeated hit inside the cooldown queued more deliveries (%d in total), want none", queued.Int())
	}
}

// 没有流量的租户取不到请求错误率：这一次评估只记下评估时间，不算命中，也不算恢复。
// 连续命中次数和进行中的事件都保持原样，否则一段空闲就会把还没处理的告警自动标成已解决。
func TestAlertRuleWithoutMetricDataOnlyMarksEvaluatedPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	ctx := context.Background()
	rule, incident := snowflake.GenID(), snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_rule (id,tenant_id,name,metric,comparator,threshold,window_minutes,consecutive_hits,current_hits,cooldown_seconds,receivers,status,sort)
		VALUES($1,$2,'空闲租户','request.error_rate','>=',0,5,3,2,300,'[]'::jsonb,1,0)`, rule, tenant.id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_incident (id,tenant_id,rule_id,metric,status,current_value,threshold_value,dedupe_key,summary,started_at,last_seen_at)
		VALUES($1,$2,$3,'request.error_rate','firing',60,0,$4,'x',NOW(),NOW())`, incident, tenant.id, rule, fmt.Sprintf("%d:request.error_rate", rule)); err != nil {
		t.Fatal(err)
	}

	evaluateRuleOnce(t, tenant.id, rule)

	state, err := g.DB().GetOne(ctx, "SELECT current_hits,last_evaluated_at,last_notified_at FROM shared.monitor_alert_rule WHERE id=$1", rule)
	if err != nil {
		t.Fatal(err)
	}
	if state["last_evaluated_at"].IsNil() {
		t.Fatal("an evaluation without data must still record when it ran")
	}
	if state["current_hits"].Int() != 2 || !state["last_notified_at"].IsNil() {
		t.Fatalf("an evaluation without data changed the rule: hits=%d notified=%v, want hits kept at 2 and no notification", state["current_hits"].Int(), state["last_notified_at"])
	}
	if id, status, occurrences := ruleIncident(t, tenant.id, rule); id != incident || status != "firing" || occurrences != 1 {
		t.Fatalf("an evaluation without data left the incident %d %s with %d occurrences, want it untouched", id, status, occurrences)
	}
	deliveries, err := g.DB().GetValue(ctx, "SELECT count(*) FROM shared.monitor_alert_delivery WHERE tenant_id=$1", tenant.id)
	if err != nil {
		t.Fatal(err)
	}
	if deliveries.Int() != 0 {
		t.Fatalf("an evaluation without data queued %d deliveries, want none", deliveries.Int())
	}
}
