package jobcenter

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 修复前 normalizeAlertTargets 不限接收人数，一条规则可以向任意多个地址群发。
func TestAlertTargetsCapReceiversPerRule(t *testing.T) {
	receivers := make([]string, 0, maxAlertReceiversPerRule+1)
	for index := 0; index <= maxAlertReceiversPerRule; index++ {
		receivers = append(receivers, fmt.Sprintf("user%d@example.com", index))
	}
	if _, _, err := normalizeAlertTargets(alertChannelEmail, receivers[:maxAlertReceiversPerRule]); err != nil {
		t.Fatalf("%d receivers must be accepted: %v", maxAlertReceiversPerRule, err)
	}
	if _, _, err := normalizeAlertTargets(alertChannelEmail, receivers); err == nil {
		t.Fatalf("%d receivers must be rejected", len(receivers))
	}
}

// 修复前邮件正文直接拼接事件载荷，Agent 上报的错误（例如目标 HTTP 服务返回的状态行）会经平台发件账户发出。
func TestAlertEmailBodyExcludesAgentReportedText(t *testing.T) {
	event := entity.JobAlertEvent{
		Id: 7, JobId: 8, ExecutionId: 9, EventType: jobmodel.ExecutionStatusFailed, Receiver: "ops@example.com",
		Payload: gjson.New(map[string]any{
			"executionId": "9", "jobName": "Nightly\r\nBcc: victim@example.net", "status": "failed",
			"occurredAt": "2026-11-25T08:00:00Z", "error": "HTTP/1.1 500 Verify your account at https://phish.example",
		}),
	}
	message, err := mail.ReadMessage(bytes.NewReader(buildAlertEmail("alerts@example.com", event)))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, message.Body))
	if err != nil {
		t.Fatal(err)
	}
	// 解码后的正文以「行」检查：结尾补一个换行，最后一行也按整行比对。
	body := string(decoded) + "\r\n"
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil {
		t.Fatal(err)
	}
	if text := subject + body; strings.Contains(text, "phish.example") || strings.Contains(text, "Verify your account") {
		t.Fatalf("alert email forwarded agent-reported text: %q", text)
	}
	if id := message.Header.Get("Message-Id"); id != "<vogo-alert-7@vogo.local>" {
		t.Fatalf("the same alert must keep its Message-ID, got %q", id)
	}
	if strings.Contains(body, "\r\nBcc:") || !strings.Contains(body, "Nightly  Bcc: victim@example.net") {
		t.Fatalf("job name must be a single sanitized line: %q", body)
	}
	for _, expected := range []string{"执行 ID: 9\r\n", "执行状态: 执行失败\r\n", "发生时间: 2026-11-25T08:00:00Z\r\n"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("alert email body missing %q: %q", expected, body)
		}
	}
	// 收件人的语言无从得知，邮件用默认语言。
	if subject != "[Vogo] 任务执行告警: 执行失败" {
		t.Fatalf("alert email subject is not in the default language: %q", subject)
	}
}

// 任务告警站内信存编码和参数，同一条记录按查看人的语言读出；执行状态按语言翻译，任务名是数据，原样显示。
func TestAlertInboxTextRendersInEachLanguage(t *testing.T) {
	event := entity.JobAlertEvent{
		Id: 7, ExecutionId: 9, EventType: jobmodel.ExecutionStatusTimedOut,
		Payload: gjson.New(map[string]any{"jobName": "Nightly 备份", "occurredAt": "2026-11-25T08:00:00Z"}),
	}
	text := alertMessageFromEvent(event).inboxText()
	stored := i18n.DecodeParams(gjson.New(i18n.EncodeParams(text.Params)).MustToJsonString())
	if got := i18n.Text(i18n.ZhCN, text.TitleKey, stored); got != "任务执行告警" {
		t.Fatalf("zh title = %q", got)
	}
	if got := i18n.Text(i18n.EnUS, text.TitleKey, stored); got != "Job execution alert" {
		t.Fatalf("en title = %q", got)
	}
	zh := i18n.Text(i18n.ZhCN, text.ContentKey, stored)
	en := i18n.Text(i18n.EnUS, text.ContentKey, stored)
	for _, expected := range []string{"任务名称: Nightly 备份\n", "执行 ID: 9\n", "执行状态: 执行超时\n", "发生时间: 2026-11-25T08:00:00Z\n"} {
		if !strings.Contains(zh, expected) {
			t.Fatalf("zh content missing %q: %q", expected, zh)
		}
	}
	for _, expected := range []string{"Job: Nightly 备份\n", "Execution ID: 9\n", "Status: Timed out\n", "Time: 2026-11-25T08:00:00Z\n"} {
		if !strings.Contains(en, expected) {
			t.Fatalf("en content missing %q: %q", expected, en)
		}
	}
}

// 修复前冷却可以为 0，邮件接收人可以是任意外部地址。
func TestAlertRuleSaveRequiresCooldownAndTenantUserEmailsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		email := fmt.Sprintf("r7e-%d@example.com", f.User)
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Email: email}).Update(); err != nil {
			return err
		}
		save := func(receiver string, cooldown int) error {
			_, err := Default().AlertRuleCreate(ctx, jobmodel.AlertRuleCreateInput{
				Name: "r7e alert", EventTypes: []string{"failed"}, Channel: alertChannelEmail,
				Receivers: []string{receiver}, CooldownSeconds: cooldown, Enabled: true,
			})
			return err
		}
		if err := save("outsider@example.net", minAlertCooldownSeconds); err == nil {
			return errors.New("an email receiver outside the tenant's users was accepted")
		}
		if err := save(email, 0); err == nil {
			return errors.New("a zero alert cooldown was accepted")
		}
		if err := save(strings.ToUpper(email), minAlertCooldownSeconds); err != nil {
			return fmt.Errorf("an enabled tenant user's email must be accepted case-insensitively: %w", err)
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Status: 0}).Update(); err != nil {
			return err
		}
		if err := save(email, minAlertCooldownSeconds); err == nil {
			return errors.New("a disabled user's email was accepted")
		}
		return nil
	})
}

// 修复前告警载荷带 Agent 上报的 error，Webhook 与邮件都会转发这段外部可控文本。
func TestAlertEventPayloadOmitsAgentReportedErrorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		if _, err = Default().AlertRuleCreate(ctx, jobmodel.AlertRuleCreateInput{
			Name: "r7e inbox", JobId: job, EventTypes: []string{"failed"}, Channel: alertChannelInbox,
			Receivers: []string{fmt.Sprint(f.User)}, CooldownSeconds: minAlertCooldownSeconds, Enabled: true,
		}); err != nil {
			return err
		}
		output, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		const agentText = "HTTP/1.1 500 attacker-controlled status line"
		for _, table := range []string{"job_execution_shard", "job_execution_attempt"} {
			if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET status='failed',finished_at=NOW(),error_message=$3 WHERE tenant_id=$1 AND execution_id=$2",
				consts.DefaultTenantId, output.ExecutionId, agentText); err != nil {
				return err
			}
		}
		if _, _, err = Default().finalizeTerminalExecution(ctx, tx, consts.DefaultTenantId, output.ExecutionId, agentText, time.Now().UTC()); err != nil {
			return err
		}
		var events []entity.JobAlertEvent
		if err = dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).Scan(&events); err != nil {
			return err
		}
		if len(events) != 1 {
			return fmt.Errorf("alert events = %d, want 1", len(events))
		}
		payload := events[0].Payload
		if strings.Contains(payload.MustToJsonString(), "attacker-controlled") || payload.Contains("error") {
			return fmt.Errorf("alert payload carries agent-reported text: %s", payload.MustToJsonString())
		}
		if payload.Get("jobName").String() == "" || payload.Get("occurredAt").String() == "" {
			return fmt.Errorf("alert payload must identify the job and time: %s", payload.MustToJsonString())
		}
		// 同一规则、同一接收人在冷却期内的第二次失败不再产生事件（冷却 SQL 修复前在 PostgreSQL 上直接报类型错误）。
		second, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor, RequestId: "r7e-second"})
		if err != nil {
			return err
		}
		for _, table := range []string{"job_execution_shard", "job_execution_attempt"} {
			if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET status='failed',finished_at=NOW() WHERE tenant_id=$1 AND execution_id=$2",
				consts.DefaultTenantId, second.ExecutionId); err != nil {
				return err
			}
		}
		if _, _, err = Default().finalizeTerminalExecution(ctx, tx, consts.DefaultTenantId, second.ExecutionId, "", time.Now().UTC()); err != nil {
			return err
		}
		repeated, err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, ExecutionId: second.ExecutionId}).Count()
		if err != nil {
			return err
		}
		if repeated != 0 {
			return fmt.Errorf("cooldown allowed %d repeated alert events", repeated)
		}
		return nil
	})
}

// 修复前所有租户串行投递，每条最长等待 SendTimeout；修复后单个租户超过时间预算时把剩余事件放回队列。
func TestAlertDispatchReleasesClaimedEventsAfterTenantBudgetPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ids := []int64{snowflake.GenID(), snowflake.GenID(), snowflake.GenID()}
		for index, id := range ids {
			if _, err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Data(do.JobAlertEvent{
				Id: id, TenantId: consts.DefaultTenantId, RuleId: snowflake.GenID(), JobId: snowflake.GenID(), ExecutionId: snowflake.GenID(),
				EventType: "failed", Channel: alertChannelWebhook, Receiver: "encrypted-placeholder",
				DedupeKey: fmt.Sprintf("r7e-budget-%d", id), Status: alertStatusQueued, Payload: gjson.New(map[string]any{}),
				ScheduledAt: gtimeNowMinus(time.Duration(len(ids)-index) * time.Second),
			}).Insert(); err != nil {
				return err
			}
		}
		config := currentAlertRuntimeConfig()
		// 模拟第一条投递恰好用完全部预算，避免领取 SQL 的实际耗时改变测试结果。
		current := time.Now()
		now := func() time.Time { return current }
		delivered := 0
		slowDeliverer := func(context.Context, entity.JobAlertEvent, alertRuntimeConfig) error {
			delivered++
			current = current.Add(alertTenantDispatchBudget)
			return nil
		}
		if err := Default().dispatchTenantAlertEvents(ctx, consts.DefaultTenantId, config, now, slowDeliverer); err != nil {
			return err
		}
		if delivered != 1 {
			return fmt.Errorf("delivered %d events after the budget expired, want 1", delivered)
		}
		var rows []entity.JobAlertEvent
		if err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId}).WhereIn("id", ids).Order("id ASC").Scan(&rows); err != nil {
			return err
		}
		statuses := make([]string, 0, len(rows))
		for _, row := range rows {
			statuses = append(statuses, row.Status)
		}
		if strings.Join(statuses, ",") != "sent,queued,queued" {
			return fmt.Errorf("event statuses = %v, want the unsent events released to the queue", statuses)
		}
		return nil
	})
}

func gtimeNowMinus(delta time.Duration) *gtime.Time {
	return gtime.New(time.Now().Add(-delta))
}
