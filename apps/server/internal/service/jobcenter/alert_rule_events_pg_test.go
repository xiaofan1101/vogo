package jobcenter

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// inboxRuleWithEventsTx 建一条关联任务的站内信规则（接收人为 fixture 的两个用户），让任务失败一次产生两条待投递事件。
func inboxRuleWithEventsTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (jobmodel.AlertRuleSaveInput, []entity.JobAlertEvent, error) {
	environment, err := insertTaskEnvironmentTx(ctx, tx, false)
	if err != nil {
		return jobmodel.AlertRuleSaveInput{}, nil, err
	}
	job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
	if err != nil {
		return jobmodel.AlertRuleSaveInput{}, nil, err
	}
	input := jobmodel.AlertRuleSaveInput{Name: "r18 rule", JobId: job, EventTypes: []string{"failed"}, Channel: alertChannelInbox,
		Receivers: []string{fmt.Sprint(f.User), fmt.Sprint(f.Actor)}, CooldownSeconds: minAlertCooldownSeconds, Enabled: true}
	if input.Id, err = JobCenter().AlertRuleSave(ctx, input); err != nil {
		return input, nil, err
	}
	output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
	if err != nil {
		return input, nil, err
	}
	if err = failExecutionTx(ctx, tx, output.ExecutionId); err != nil {
		return input, nil, err
	}
	var events []entity.JobAlertEvent
	err = dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, RuleId: input.Id}).Order("id").Scan(&events)
	if err == nil && len(events) != 2 {
		err = fmt.Errorf("setup: %d events, want 2", len(events))
	}
	return input, events, err
}

func eventForReceiverTx(ctx context.Context, events []entity.JobAlertEvent, ruleID int64, receiver string) (int64, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, err
	}
	want := alertReceiverFingerprint(key, consts.DefaultTenantId, ruleID, alertChannelInbox, receiver)
	for _, event := range events {
		if gjson.New(event.Payload).Get("receiverFingerprint").String() == want {
			return event.Id, nil
		}
	}
	return 0, fmt.Errorf("no event for receiver %s", receiver)
}

func setAlertEventStatusTx(ctx context.Context, tx gdb.TX, id int64, status string) error {
	_, err := tx.ExecContext(ctx, "UPDATE job_alert_event SET status=$3,retry_count=1 WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, id, status)
	return err
}

// 修复前删除或停用规则后，排队中和等待重试的旧事件照样发往规则里的地址（包括已经泄露、刚被管理员撤掉的地址）。
func TestDeletingAnAlertRuleCancelsItsPendingEventsPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rule, events, err := inboxRuleWithEventsTx(ctx, tx, f)
		if err != nil {
			return err
		}
		if err = setAlertEventStatusTx(ctx, tx, events[1].Id, alertStatusFailed); err != nil {
			return err
		}
		if err = JobCenter().AlertRuleDelete(ctx, []int64{rule.Id}); err != nil {
			return err
		}
		for _, event := range events {
			current, err := alertEventStatusTx(ctx, tx, event.Id)
			if err != nil {
				return err
			}
			if current.Status != alertStatusCancelled {
				return fmt.Errorf("event %d of a deleted rule is %s, want cancelled", event.Id, current.Status)
			}
		}
		return nil
	})
}

// 修复前从规则里去掉接收人、或停用规则后，旧事件仍可被手动重试，重试次数还会清零。
func TestRetryRequiresAnEnabledRuleThatStillHasTheReceiverPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rule, events, err := inboxRuleWithEventsTx(ctx, tx, f)
		if err != nil {
			return err
		}
		kept, err := eventForReceiverTx(ctx, events, rule.Id, fmt.Sprint(f.User))
		if err != nil {
			return err
		}
		removed, err := eventForReceiverTx(ctx, events, rule.Id, fmt.Sprint(f.Actor))
		if err != nil {
			return err
		}
		rule.Receivers = []string{fmt.Sprint(f.User)}
		if _, err = JobCenter().AlertRuleSave(ctx, rule); err != nil {
			return err
		}
		current, err := alertEventStatusTx(ctx, tx, removed)
		if err != nil {
			return err
		}
		if current.Status != alertStatusCancelled {
			return fmt.Errorf("the event of a removed receiver is %s, want cancelled", current.Status)
		}
		if err = setAlertEventStatusTx(ctx, tx, removed, alertStatusFailed); err != nil {
			return err
		}
		if err = JobCenter().AlertEventRetry(ctx, removed); err == nil {
			return fmt.Errorf("an event for a receiver removed from the rule must not be retried")
		}
		if err = setAlertEventStatusTx(ctx, tx, kept, alertStatusFailed); err != nil {
			return err
		}
		if err = JobCenter().AlertEventRetry(ctx, kept); err != nil {
			return fmt.Errorf("a failed event of an enabled rule must still be retryable: %w", err)
		}
		if err = JobCenter().AlertRuleStatus(ctx, []int64{rule.Id}, false); err != nil {
			return err
		}
		if current, err = alertEventStatusTx(ctx, tx, kept); err != nil {
			return err
		}
		if current.Status != alertStatusCancelled {
			return fmt.Errorf("disabling the rule must cancel its pending events, got %s", current.Status)
		}
		if err = setAlertEventStatusTx(ctx, tx, kept, alertStatusFailed); err != nil {
			return err
		}
		if err = JobCenter().AlertEventRetry(ctx, kept); err == nil {
			return fmt.Errorf("an event of a disabled rule must not be retried")
		}
		return nil
	})
}

// 修复前有管理权限的人能在规则列表里读到 Webhook 的完整地址，里面通常带机器人令牌。现在一律只显示掩码，
// 编辑时原样提交掩码就保留原地址。
func TestWebhookReceiversAreMaskedAndKeptOnSavePostgres(t *testing.T) {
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
		key, err := jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		const secretURL = "https://1.1.1.1/robot/send?access_token=secret-token"
		ruleID := utility.GenID()
		encrypted, err := jobpayload.EncryptText(key, consts.DefaultTenantId, ruleID, jobpayload.PurposeAlertRuleReceiver, secretURL)
		if err != nil {
			return err
		}
		if _, err = dao.JobAlertRule.Ctx(ctx).TX(tx).Data(do.JobAlertRule{Id: ruleID, TenantId: consts.DefaultTenantId, JobId: job, Name: "webhook",
			EventTypes: gjson.New([]string{"failed"}), Channel: alertChannelWebhook, Receivers: gjson.New([]string{encrypted}),
			CooldownSeconds: minAlertCooldownSeconds, Status: jobmodel.StatusEnabled}).Insert(); err != nil {
			return err
		}
		list, err := JobCenter().AlertRuleList(ctx, jobmodel.AlertRuleListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 20}, JobId: job})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || len(list.Items[0].Receivers) != 1 {
			return fmt.Errorf("setup: list = %+v", list.Items)
		}
		masked := list.Items[0].Receivers[0]
		if strings.Contains(masked, "secret-token") || !strings.HasPrefix(masked, "https://1.1.1.1/***") {
			return fmt.Errorf("even a manager must only see the masked webhook, got %q", masked)
		}
		if _, err = JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{Id: ruleID, Name: "renamed", JobId: job, EventTypes: []string{"failed"},
			Channel: alertChannelWebhook, Receivers: []string{masked}, CooldownSeconds: minAlertCooldownSeconds, Enabled: true}); err != nil {
			return fmt.Errorf("saving the unchanged masked receiver must keep it: %w", err)
		}
		var stored entity.JobAlertRule
		if err = dao.JobAlertRule.Ctx(ctx).TX(tx).Where(do.JobAlertRule{TenantId: consts.DefaultTenantId, Id: ruleID}).Scan(&stored); err != nil {
			return err
		}
		receiver, _, err := jobpayload.DecryptText(key, consts.DefaultTenantId, ruleID, jobpayload.PurposeAlertRuleReceiver, jsonStringArray(stored.Receivers)[0])
		if err != nil {
			return err
		}
		if receiver != secretURL {
			return fmt.Errorf("the original webhook must be kept, got %q", receiver)
		}
		return nil
	})
}
