package monitor

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	"vogo/internal/service/alertmail"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

type monitorAlertTenant struct {
	id    string
	user  int64
	email string
	ctx   context.Context
}

// newMonitorAlertTenant 建一个启用的租户和一个带邮箱的启用用户，返回以该用户身份操作的上下文。
func newMonitorAlertTenant(t *testing.T) monitorAlertTenant {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	alertFixtureCleanup(t, tenant)
	user := snowflake.GenID()
	email := fmt.Sprintf("monitor-alert-%d@example.com", user)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.admin_user (id,tenant_id,username,email,status,local_login_enabled) VALUES($1,$2,$3,$4,1,FALSE)`,
		user, tenant, fmt.Sprintf("monitor_alert_%d", user), email); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, query := range []string{"DELETE FROM shared.admin_user WHERE tenant_id=$1", "DELETE FROM shared.job_alert_event WHERE tenant_id=$1"} {
			if _, err := g.DB().Exec(context.Background(), query, tenant); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	return monitorAlertTenant{id: tenant, user: user, email: email,
		ctx: bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant, UserID: user, Username: "monitor_alert"})}
}

// useUpTenantAlertEmailBudget 写入本小时已发出的任务中心告警邮件，把租户的告警邮件额度用满。
func useUpTenantAlertEmailBudget(t *testing.T, tenant string, count int) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.job_alert_event
		(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,scheduled_at,sent_at)
		SELECT $1::bigint+g,$2,1,1,1,'failed','email','sent-placeholder','monitor-budget:'||($1::bigint+g),'sent','{}'::jsonb,NOW(),NOW()
		FROM generate_series(1,$3::int) g`, snowflake.GenID()+1<<40, tenant, count); err != nil {
		t.Fatal(err)
	}
}

func monitorAlertRuleInput(name string, channel string, receivers ...string) *model.MonitorAlertRuleCreateInput {
	return &model.MonitorAlertRuleCreateInput{Name: name, Metric: "cron.failed_count", Comparator: ">", Threshold: 1000,
		WindowMinutes: 60, ConsecutiveHits: 1, CooldownSeconds: 300, Channels: []string{channel}, Receivers: receivers, Status: 1}
}

// insertQueuedMonitorEmail 写入一个告警事件和一条待发送的邮件投递。
func insertQueuedMonitorEmail(t *testing.T, tenant, receiver string) int64 {
	t.Helper()
	ctx := context.Background()
	incident, delivery := snowflake.GenID(), snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_incident (id,tenant_id,rule_id,metric,status,current_value,threshold_value,dedupe_key,summary,started_at,last_seen_at)
		VALUES($1,$2,1,'cron.failed_count','firing',5,1,$3,$4,NOW(),NOW())`, incident, tenant, fmt.Sprint(incident), "失败任务数 5 > 1"); err != nil {
		t.Fatal(err)
	}
	ciphertext, err := envelope.EncryptText(ctx, tenant, delivery, PurposeMonitorAlertDeliveryReceiver, receiver)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,receiver_ciphertext,receiver_masked,status,scheduled_at)
		VALUES($1,$2,$3,'email',$4,'m***','queued',NOW()-INTERVAL '1 minute')`, delivery, tenant, incident, ciphertext); err != nil {
		t.Fatal(err)
	}
	return delivery
}

// deliveryState 返回投递状态和按默认语言（中文）渲染的原因：error 列存编码，参数在 text_params。
func deliveryState(t *testing.T, id int64) (string, string) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), "SELECT status,error,text_params::text AS text_params FROM shared.monitor_alert_delivery WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	return row["status"].String(), i18n.Stored(context.Background(), row["error"].String(), row["text_params"].String())
}

// 修复前监控告警的邮件接收人只校验格式：规则和测试渠道都能把平台发件账户的邮件发往任意外部地址。
// 现在与任务中心一致，邮件接收人必须是本租户启用用户的邮箱。
func TestMonitorAlertEmailReceiversMustBeTenantUsersPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	if _, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput("外部邮箱", "email", "outsider@example.net")); err == nil || !strings.Contains(err.Error(), "本租户启用用户") {
		t.Fatalf("an outside email receiver must be rejected, got %v", err)
	}
	if _, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput("本租户邮箱", "email", strings.ToUpper(tenant.email))); err != nil {
		t.Fatalf("a tenant user's email must be accepted: %v", err)
	}
	if _, err := Default().AlertChannelTest(tenant.ctx, "email", "outsider@example.net"); err == nil || !strings.Contains(err.Error(), "本租户启用用户") {
		t.Fatalf("a test email to an outside address must be rejected before sending, got %v", err)
	}
}

// 修复前测试渠道不受发信上限约束：按接口限流每小时仍能发出上千封测试邮件。
// 现在测试邮件与任务中心、监控告警的邮件共用租户每小时的额度。
func TestMonitorAlertTestEmailCountsTowardTheTenantBudgetPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	useUpTenantAlertEmailBudget(t, tenant.id, 100)
	if _, err := Default().AlertChannelTest(tenant.ctx, "email", tenant.email); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("a test email after the tenant used its hourly budget must be refused, got %v", err)
	}
}

// 修复前监控告警投递不查发信额度，也不复查接收人：额度用满或接收人已不是本租户用户时照样发出。
func TestMonitorAlertEmailDeliveriesAreScreenedPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	reachEveryTenantInOneRound(t)
	outsider := insertQueuedMonitorEmail(t, tenant.id, "outsider@example.net")
	if err := Default().ProcessAlertDeliveries(context.Background()); err != nil {
		t.Fatal(err)
	}
	monitorAlertDispatcher.Wait()
	if status, reason := deliveryState(t, outsider); status != "cancelled" || !strings.Contains(reason, "本租户启用用户") {
		t.Fatalf("an email to an outside address = %s %q, want cancelled", status, reason)
	}

	useUpTenantAlertEmailBudget(t, tenant.id, 100)
	overBudget := insertQueuedMonitorEmail(t, tenant.id, tenant.email)
	if err := Default().ProcessAlertDeliveries(context.Background()); err != nil {
		t.Fatal(err)
	}
	monitorAlertDispatcher.Wait()
	if status, reason := deliveryState(t, overBudget); status != "cancelled" || !strings.Contains(reason, "上限") {
		t.Fatalf("an email over the hourly budget = %s %q, want cancelled", status, reason)
	}
}

// 修复前规则数没有上限、冷却可以为 0：一个租户能建出成千上万条每分钟都投递的规则，拖慢全平台的告警评估和投递。
func TestMonitorAlertRulesAreCappedPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	fast := monitorAlertRuleInput("无冷却", "inbox", fmt.Sprint(tenant.user))
	fast.CooldownSeconds = 0
	if _, err := Default().AlertRuleCreate(tenant.ctx, fast); err == nil {
		t.Fatal("a rule without a cooldown must be rejected")
	}
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.monitor_alert_rule (id,tenant_id,name,metric,comparator,threshold,window_minutes,consecutive_hits,cooldown_seconds,receivers,status)
		SELECT $1::bigint+g,$2,'既有规则'||g,'cron.failed_count','>',1000,60,1,300,'[]'::jsonb,2 FROM generate_series(1,100) g`, snowflake.GenID()+1<<40, tenant.id); err != nil {
		t.Fatal(err)
	}
	if _, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput("第 101 条", "inbox", fmt.Sprint(tenant.user))); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("the 101st rule must be rejected, got %v", err)
	}
}

// 新增的规则使用服务端生成的主键，负数主键的修改不能新增规则。
func TestMonitorAlertRuleRejectsNegativeUpdateIDPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	input := monitorAlertRuleInput("负数 ID", "inbox", fmt.Sprint(tenant.user))

	if _, err := Default().AlertRuleUpdate(tenant.ctx, &model.MonitorAlertRuleUpdateInput{Id: -1, MonitorAlertRuleCreateInput: *input}); err == nil {
		t.Fatal("accepted a negative rule ID")
	}
	id, err := Default().AlertRuleCreate(tenant.ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if id <= 0 {
		t.Fatalf("the rule must get a server-generated id, got %d", id)
	}
	if err = Default().AlertRuleDelete(tenant.ctx, []int64{id}); err != nil {
		t.Fatalf("the created rule must be deletable: %v", err)
	}
}

// 修复前租户停用后，规则照常评估，排队中的告警照常对外投递。
func TestDisabledTenantsAreNotEvaluatedOrDeliveredPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	reachEveryTenantInOneRound(t)
	ctx := context.Background()
	rule := snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_rule (id,tenant_id,name,metric,comparator,threshold,window_minutes,consecutive_hits,cooldown_seconds,receivers,status)
		VALUES($1,$2,'停用租户规则','cron.failed_count','>=',0,60,1,300,'[]'::jsonb,1)`, rule, tenant.id); err != nil {
		t.Fatal(err)
	}
	delivery := insertQueuedMonitorEmail(t, tenant.id, tenant.email)
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET status=2 WHERE id=$1", tenant.id); err != nil {
		t.Fatal(err)
	}
	_ = Default().EvaluateAlerts(ctx)
	monitorAlertDispatcher.Wait()
	evaluated, err := g.DB().GetValue(ctx, "SELECT last_evaluated_at FROM shared.monitor_alert_rule WHERE id=$1", rule)
	if err != nil {
		t.Fatal(err)
	}
	if !evaluated.IsNil() {
		t.Fatal("a disabled tenant's rules must not be evaluated")
	}
	if status, _ := deliveryState(t, delivery); status != "queued" {
		t.Fatalf("a disabled tenant's deliveries must stay queued, got %s", status)
	}
}

// 修复前事件详情一次读出全部投递；持续告警的事件每天新增上万条投递，详情接口会把它们整批读进内存。
func TestAlertIncidentDetailLimitsDeliveriesPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	ctx := context.Background()
	incident := snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_incident (id,tenant_id,rule_id,metric,status,current_value,threshold_value,dedupe_key,summary,started_at,last_seen_at)
		VALUES($1,$2,1,'cron.failed_count','firing',5,1,'detail-limit','x',NOW(),NOW())`, incident, tenant.id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,status,created_at)
		SELECT $1::bigint+g,$2,$3,'inbox','sent',NOW()-g*INTERVAL '1 second' FROM generate_series(1,150) g`, snowflake.GenID()+1<<40, tenant.id, incident); err != nil {
		t.Fatal(err)
	}
	item, err := Default().AlertIncidentDetail(tenant.ctx, incident)
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Deliveries) != 100 {
		t.Fatalf("the detail must show the latest 100 deliveries, got %d", len(item.Deliveries))
	}
}

// 修复前删除或停用规则不处理排队中的投递，已撤下的规则还会继续对外发送。
func TestRemovingAlertRuleCancelsQueuedDeliveriesPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	ctx := context.Background()
	for _, remove := range []string{"delete", "disable", "save-disabled"} {
		id, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput("撤下规则-"+remove, "inbox", fmt.Sprint(tenant.user)))
		if err != nil {
			t.Fatal(err)
		}
		incident, delivery := snowflake.GenID(), snowflake.GenID()
		if _, err = g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_incident (id,tenant_id,rule_id,metric,status,current_value,threshold_value,dedupe_key,summary,started_at,last_seen_at)
			VALUES($1,$2,$3,'cron.failed_count','firing',5,1,$4,'x',NOW(),NOW())`, incident, tenant.id, id, remove); err != nil {
			t.Fatal(err)
		}
		if _, err = g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,status,scheduled_at) VALUES($1,$2,$3,'inbox','queued',NOW()+INTERVAL '1 minute')`,
			delivery, tenant.id, incident); err != nil {
			t.Fatal(err)
		}
		switch remove {
		case "delete":
			err = Default().AlertRuleDelete(tenant.ctx, []int64{id})
		case "disable":
			err = Default().AlertRuleStatus(tenant.ctx, []int64{id}, 2)
		default:
			input := monitorAlertRuleInput("撤下规则-"+remove, "inbox", fmt.Sprint(tenant.user))
			input.Status = 2
			_, err = Default().AlertRuleUpdate(tenant.ctx, &model.MonitorAlertRuleUpdateInput{Id: id, MonitorAlertRuleCreateInput: *input})
		}
		if err != nil {
			t.Fatal(err)
		}
		if status, _ := deliveryState(t, delivery); status != "cancelled" {
			t.Fatalf("%s: the queued delivery must be cancelled, got %s", remove, status)
		}
	}
}

// 修复前所有租户串行投递、没有时间预算：一个租户不响应的 webhook 能拖住后面所有租户。
// 现在单个租户超过本轮时间预算后，已领取未发送的投递放回队列。
func TestMonitorAlertDispatchReleasesDeliveriesAfterTheTenantBudgetPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	ctx := context.Background()
	ids := []int64{snowflake.GenID(), snowflake.GenID(), snowflake.GenID()}
	for index, id := range ids {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,status,scheduled_at)
			VALUES($1,$2,1,'inbox','queued',NOW()-$3::int*INTERVAL '1 second')`, id, tenant.id, len(ids)-index); err != nil {
			t.Fatal(err)
		}
	}
	// 第一条投递恰好用完本轮预算，领取和写回的数据库耗时不影响断言。
	current := time.Now()
	now := func() time.Time { return current }
	delivered := 0
	slow := func(context.Context, entity.MonitorAlertDelivery) error {
		delivered++
		current = current.Add(monitorAlertTenantDispatchBudget)
		return nil
	}
	if err := processTenantAlertDeliveries(ctx, tenant.id, now, slow); err != nil {
		t.Fatal(err)
	}
	if delivered != 1 {
		t.Fatalf("delivered %d deliveries after the budget expired, want 1", delivered)
	}
	statuses := make([]string, 0, len(ids))
	for _, id := range ids {
		status, _ := deliveryState(t, id)
		statuses = append(statuses, status)
	}
	if strings.Join(statuses, ",") != "sent,queued,queued" {
		t.Fatalf("delivery statuses = %v, want the unsent deliveries released to the queue", statuses)
	}
}

// 测试邮件登记后进程中断时停在“发送中”：超时后取消，不能被当成告警投递重新领取，也不能一直占着额度。
func TestStaleTestEmailIsCancelledNotRequeuedPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	ctx := context.Background()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,status,scheduled_at,updated_at)
		VALUES($1,$2,0,'email','sending',NOW()-INTERVAL '1 hour',NOW()-INTERVAL '1 hour')`, id, tenant.id); err != nil {
		t.Fatal(err)
	}
	if err := processTenantAlertDeliveries(ctx, tenant.id, time.Now, func(context.Context, entity.MonitorAlertDelivery) error {
		t.Error("a test email must never be delivered as an alert")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if status, reason := deliveryState(t, id); status != "cancelled" || !strings.Contains(reason, "测试邮件") {
		t.Fatalf("a stale test email = %s %q, want cancelled", status, reason)
	}
}

// 测试邮件先登记成「发送中」占住本小时的额度再发送。发送失败时（测试进程没有登记平台发件账户，发送在配置检查处失败）
// 这条登记要改成已取消并写明原因：留在「发送中」会一直占着额度（直到 10 分钟后被当成中断取消），管理员也看不到失败原因。
func TestFailedMonitorTestEmailIsCancelledAndReleasesTheBudgetPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	if _, err := Default().AlertChannelTest(tenant.ctx, "email", tenant.email); err == nil {
		t.Fatal("a test email without a platform sender account must report the failure")
	}
	rows, err := g.DB().GetAll(context.Background(), "SELECT incident_id,channel,status,error FROM shared.monitor_alert_delivery WHERE tenant_id=$1", tenant.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["incident_id"].Int64() != monitorAlertTestIncidentID || rows[0]["channel"].String() != "email" {
		t.Fatalf("the test email was recorded as %v, want one email delivery outside any incident", rows)
	}
	if status, reason := rows[0]["status"].String(), rows[0]["error"].String(); status != "cancelled" || reason != "notification.smtp_config_incomplete" {
		t.Fatalf("the failed test email = %s %q, want cancelled with the sender configuration reason", status, reason)
	}
	err = tenancy.WithTenantContext(context.Background(), tenant.id, func(ctx context.Context, tx gdb.TX) error {
		used, err := alertmail.UsedTx(ctx, tx, tenant.id, time.Now())
		if err == nil && used != 0 {
			return fmt.Errorf("the failed test email still counts %d emails against the hourly budget, want 0", used)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBatchAlertRuleSilencePostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	var ids []int64
	for _, name := range []string{"批量静默一", "批量静默二"} {
		id, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput(name, "email", tenant.email))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	until := time.Now().Add(time.Hour).Format(time.RFC3339)
	if err := Default().AlertRuleSilence(tenant.ctx, []int64{ids[0], snowflake.GenID()}, until); err == nil {
		t.Fatal("accepted a missing rule")
	}
	for _, ts := range []string{until, ""} {
		if err := Default().AlertRuleSilence(tenant.ctx, ids, ts); err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			value, err := g.DB().GetValue(tenant.ctx, "SELECT silenced_until IS NOT NULL FROM shared.monitor_alert_rule WHERE id=$1", id)
			if err != nil || value.IsNil() || value.Bool() != (ts != "") {
				t.Fatalf("unexpected silence for %d: %v %v", id, value, err)
			}
		}
	}
}

// 站内信接收人要是本租户启用的用户：填了不存在（或别的租户）的用户编号，规则保存不了，免得告警站内信悄悄发不出去。
func TestMonitorAlertRuleRejectsUnknownInboxReceiversPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	if _, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput("不存在的接收人", "inbox", fmt.Sprint(snowflake.GenID()))); err == nil || !strings.Contains(err.Error(), "停用") {
		t.Fatalf("an unknown inbox receiver must be rejected, got %v", err)
	}
	if _, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput("本租户用户", "inbox", fmt.Sprint(tenant.user))); err != nil {
		t.Fatalf("a user of the tenant must be accepted: %v", err)
	}
}

// 编辑规则时列表里只有打码后的接收人：勾选沿用（不填接收人）就保留原来的接收人，不用重填。
func TestMonitorAlertRuleUpdateKeepsTheStoredReceiversPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	id, err := Default().AlertRuleCreate(tenant.ctx, monitorAlertRuleInput("沿用接收人", "inbox", fmt.Sprint(tenant.user)))
	if err != nil {
		t.Fatal(err)
	}
	fields := *monitorAlertRuleInput("沿用接收人（改名）", "inbox")
	if _, err := Default().AlertRuleUpdate(tenant.ctx, &model.MonitorAlertRuleUpdateInput{Id: id, MonitorAlertRuleCreateInput: fields, KeepReceivers: true}); err != nil {
		t.Fatalf("updating with the stored receivers: %v", err)
	}
	receivers, err := storedMonitorRuleReceivers(tenant.ctx, tenant.id, id)
	if err != nil || len(receivers) != 1 || receivers[0] != fmt.Sprint(tenant.user) {
		t.Fatalf("receivers after the update = %v (%v), want the stored one kept", receivers, err)
	}
	if _, err := Default().AlertRuleUpdate(tenant.ctx, &model.MonitorAlertRuleUpdateInput{Id: id, MonitorAlertRuleCreateInput: fields}); err == nil {
		t.Fatal("an update without receivers and without keeping them must be rejected")
	}
}
