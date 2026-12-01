package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	"vogo/internal/service/alertmail"
	recycleservice "vogo/internal/service/system/recycle"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// failExecutionTx 把一次执行的分片和尝试置为失败，再结算执行，触发告警匹配。
func failExecutionTx(ctx context.Context, tx gdb.TX, executionID int64) error {
	for _, table := range []string{"job_execution_shard", "job_execution_attempt"} {
		if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET status='failed',finished_at=NOW() WHERE tenant_id=$1 AND execution_id=$2",
			consts.DefaultTenantId, executionID); err != nil {
			return err
		}
	}
	_, _, err := JobCenter().finalizeTerminalExecution(ctx, tx, consts.DefaultTenantId, executionID, "", time.Now().UTC())
	return err
}

// insertQueuedAlertEventTx 写入一条待投递的告警事件，接收人按真实格式加密。
func insertQueuedAlertEventTx(ctx context.Context, tx gdb.TX, channel, receiver string) (int64, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, err
	}
	id := utility.GenID()
	encrypted, err := jobpayload.EncryptText(key, consts.DefaultTenantId, id, jobpayload.PurposeAlertEventReceiver, receiver)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO job_alert_event
		(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,scheduled_at)
		VALUES($1,'default',$2,$3,$4,'failed',$5,$6,$7,'queued','{}'::jsonb,NOW()-INTERVAL '1 second')`,
		id, utility.GenID(), utility.GenID(), utility.GenID(), channel, encrypted, fmt.Sprintf("r9b-queued:%d", id))
	return id, err
}

func alertEventStatusTx(ctx context.Context, tx gdb.TX, id int64) (entity.JobAlertEvent, error) {
	var event entity.JobAlertEvent
	err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, Id: id}).
		Fields("id,status,error_message").Scan(&event)
	return event, err
}

func setUserEmailTx(ctx context.Context, tx gdb.TX, userID int64) (string, error) {
	email := fmt.Sprintf("r9b-%d@example.com", userID)
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: userID}).Data(do.AdminUser{Email: email}).Update()
	return email, err
}

// 修复前全局规则写入 job_id=0，生成事件时只匹配 job_id IS NULL OR job_id=?，全局失败告警一封也不发。
func TestGlobalAlertRuleMatchesEveryJobPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		rule, err := JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{
			Name: "r9b global", EventTypes: []string{"failed"}, Channel: alertChannelInbox,
			Receivers: []string{fmt.Sprint(f.User)}, CooldownSeconds: minAlertCooldownSeconds, Enabled: true,
		})
		if err != nil {
			return err
		}
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		if err = failExecutionTx(ctx, tx, output.ExecutionId); err != nil {
			return err
		}
		count, err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, RuleId: rule, ExecutionId: output.ExecutionId}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("global alert rule produced %d events for a failed job, want 1", count)
		}
		return nil
	})
}

// 修复前告警规则条数没有上限：配合每条 20 个接收人，单次失败产生的外发量可以无限放大；回收站恢复也不计数。
func TestAlertRuleCountIsCappedPerTenantPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		existing, err := dao.JobAlertRule.Ctx(ctx).TX(tx).Where(do.JobAlertRule{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if existing >= maxTenantAlertRules {
			return fmt.Errorf("test database already holds %d alert rules", existing)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO job_alert_rule (id,tenant_id,job_id,name,event_types,channel,receivers,cooldown_seconds,status)
			SELECT $1::bigint+g,'default',0,'r9b-cap','["failed"]','inbox','[]',60,'disabled' FROM generate_series(1,$2::int) g`,
			utility.GenID()+1<<40, maxTenantAlertRules-existing-1); err != nil {
			return err
		}
		save := func(name string) (int64, error) {
			return JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{
				Name: name, EventTypes: []string{"failed"}, Channel: alertChannelInbox,
				Receivers: []string{fmt.Sprint(f.User)}, CooldownSeconds: minAlertCooldownSeconds, Enabled: true,
			})
		}
		last, err := save("r9b last")
		if err != nil {
			return fmt.Errorf("the rule that reaches the cap must be accepted: %w", err)
		}
		if _, err = save("r9b over"); err == nil {
			return fmt.Errorf("a tenant created more than %d alert rules", maxTenantAlertRules)
		}
		if err = JobCenter().AlertRuleDelete(ctx, []int64{last}); err != nil {
			return err
		}
		if _, err = save("r9b replacement"); err != nil {
			return fmt.Errorf("deleting a rule must free one slot: %w", err)
		}
		if err = recycleservice.DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "job-center:alert", Ids: []int64{last}}); err == nil {
			return errors.New("restoring a deleted alert rule bypassed the tenant rule cap")
		}
		return nil
	})
}

// 修复前告警邮件没有发送量上限：自建用户填外部邮箱、再建多条规则，平台 SMTP 会持续向这些地址发信。
func TestAlertEmailsAreCappedPerTenantPerHourPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		email, err := setUserEmailTx(ctx, tx, f.User)
		if err != nil {
			return err
		}
		used, err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, Channel: alertChannelEmail}).
			Where("(status=? AND scheduled_at >= NOW()-INTERVAL '1 hour') OR status=?", alertStatusSent, alertStatusSending).Count()
		if err != nil {
			return err
		}
		if used >= alertmail.MaxTenantEmailsPerHour {
			return fmt.Errorf("test database already sent %d alert emails this hour", used)
		}
		// 本小时已经发出的邮件把额度用满。
		if _, err = tx.ExecContext(ctx, `INSERT INTO job_alert_event
			(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,scheduled_at,sent_at)
			SELECT $1::bigint+g,'default',$2,$3,$4,'failed','email','sent-placeholder','r9b-sent:'||($1::bigint+g),'sent','{}'::jsonb,NOW(),NOW()
			FROM generate_series(1,$5::int) g`,
			utility.GenID()+1<<40, utility.GenID(), utility.GenID(), utility.GenID(), alertmail.MaxTenantEmailsPerHour-used); err != nil {
			return err
		}
		overBudget, err := insertQueuedAlertEventTx(ctx, tx, alertChannelEmail, email)
		if err != nil {
			return err
		}
		inbox, err := insertQueuedAlertEventTx(ctx, tx, alertChannelInbox, fmt.Sprint(f.User))
		if err != nil {
			return err
		}
		delivered := map[int64]bool{}
		deliverer := func(_ context.Context, event entity.JobAlertEvent, _ alertRuntimeConfig) error {
			delivered[event.Id] = true
			return nil
		}
		if err = JobCenter().dispatchTenantAlertEvents(ctx, consts.DefaultTenantId, defaultAlertRuntimeConfig(), time.Now().Add(time.Minute), deliverer); err != nil {
			return err
		}
		if delivered[overBudget] {
			return fmt.Errorf("an alert email was sent after the tenant used %d emails this hour", alertmail.MaxTenantEmailsPerHour)
		}
		if !delivered[inbox] {
			return errors.New("the email budget must not hold back inbox alerts")
		}
		event, err := alertEventStatusTx(ctx, tx, overBudget)
		if err != nil {
			return err
		}
		if event.Status != alertStatusCancelled || event.ErrorMessage != alertmail.BudgetExceededReason {
			return fmt.Errorf("over-budget email event = %s %q, want cancelled with the budget reason", event.Status, event.ErrorMessage)
		}
		return nil
	})
}

// 修复前邮件接收人只在生成事件时过滤：事件排队或重试期间用户被停用、改了邮箱，旧地址仍会收到告警。
func TestAlertEmailDispatchSkipsReceiversNoLongerTenantUsersPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		email, err := setUserEmailTx(ctx, tx, f.User)
		if err != nil {
			return err
		}
		kept, err := insertQueuedAlertEventTx(ctx, tx, alertChannelEmail, email)
		if err != nil {
			return err
		}
		stale, err := insertQueuedAlertEventTx(ctx, tx, alertChannelEmail, "r9b-left-"+strconv.FormatInt(f.User, 10)+"@example.com")
		if err != nil {
			return err
		}
		delivered := map[int64]bool{}
		deliverer := func(_ context.Context, event entity.JobAlertEvent, _ alertRuntimeConfig) error {
			delivered[event.Id] = true
			return nil
		}
		if err = JobCenter().dispatchTenantAlertEvents(ctx, consts.DefaultTenantId, defaultAlertRuntimeConfig(), time.Now().Add(time.Minute), deliverer); err != nil {
			return err
		}
		if delivered[stale] || !delivered[kept] {
			return fmt.Errorf("delivered = %v, want only the event addressed to an enabled tenant user's email", delivered)
		}
		event, err := alertEventStatusTx(ctx, tx, stale)
		if err != nil {
			return err
		}
		if event.Status != alertStatusCancelled || event.ErrorMessage != alertmail.ReceiverInvalidReason {
			return fmt.Errorf("stale receiver event = %s %q, want cancelled with the receiver reason", event.Status, event.ErrorMessage)
		}
		return nil
	})
}

// 任务中心告警和系统监控告警经同一个平台发件账户发信，每小时额度按租户合计：监控告警已经用满额度时，任务中心的告警邮件也不再发送。
func TestAlertEmailBudgetIsSharedWithMonitorAlertsPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		email, err := setUserEmailTx(ctx, tx, f.User)
		if err != nil {
			return err
		}
		used, err := alertmail.UsedTx(ctx, tx, consts.DefaultTenantId, time.Now())
		if err != nil {
			return err
		}
		if used < alertmail.MaxTenantEmailsPerHour {
			if _, err = tx.ExecContext(ctx, `INSERT INTO monitor_alert_delivery (id,tenant_id,incident_id,channel,status,scheduled_at,sent_at)
				SELECT $1::bigint+g,'default',1,'email','sent',NOW(),NOW() FROM generate_series(1,$2::int) g`,
				utility.GenID()+1<<40, alertmail.MaxTenantEmailsPerHour-used); err != nil {
				return err
			}
		}
		overBudget, err := insertQueuedAlertEventTx(ctx, tx, alertChannelEmail, email)
		if err != nil {
			return err
		}
		deliverer := func(_ context.Context, event entity.JobAlertEvent, _ alertRuntimeConfig) error {
			if event.Id == overBudget {
				return errors.New("an alert email was sent after monitor alerts used the tenant's hourly budget")
			}
			return nil
		}
		if err = JobCenter().dispatchTenantAlertEvents(ctx, consts.DefaultTenantId, defaultAlertRuntimeConfig(), time.Now().Add(time.Minute), deliverer); err != nil {
			return err
		}
		event, err := alertEventStatusTx(ctx, tx, overBudget)
		if err != nil {
			return err
		}
		if event.Status != alertStatusCancelled || event.ErrorMessage != alertmail.BudgetExceededReason {
			return fmt.Errorf("over-budget email event = %s %q, want cancelled with the budget reason", event.Status, event.ErrorMessage)
		}
		return nil
	})
}
