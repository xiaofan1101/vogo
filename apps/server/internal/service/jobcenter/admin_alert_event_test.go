package jobcenter

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/safelog"
)

func TestAlertEventReceiverIsDecryptedWithEventAADAndMasked(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", "12345678901234567890123456789012")
	t.Setenv("VOGO_JOB_CENTER_AES_KEY_ID", "v1")
	key, err := jobpayload.Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	email, err := jobpayload.EncryptText(key, "tenant_a", 42, jobpayload.PurposeAlertEventReceiver, "operator@example.com")
	if err != nil {
		t.Fatal(err)
	}
	masked, err := displayAlertEventReceiver(key, "tenant_a", 42, "email", email)
	if err != nil {
		t.Fatal(err)
	}
	if masked != "o***@example.com" || strings.Contains(masked, "operator") {
		t.Fatalf("email receiver was not safely masked: %q", masked)
	}

	webhook, err := jobpayload.EncryptText(key, "tenant_a", 43, jobpayload.PurposeAlertEventReceiver, "https://hooks.example.com/team/secret-token?key=top-secret")
	if err != nil {
		t.Fatal(err)
	}
	masked, err = displayAlertEventReceiver(key, "tenant_a", 43, "webhook", webhook)
	if err != nil {
		t.Fatal(err)
	}
	if masked != "https://hooks.example.com/***" || strings.Contains(masked, "secret-token") || strings.Contains(masked, "top-secret") {
		t.Fatalf("webhook receiver leaked its path or token: %q", masked)
	}
	if _, err = displayAlertEventReceiver(key, "tenant_a", 44, "webhook", webhook); err == nil {
		t.Fatal("event receiver decryption must bind the event ID as AAD")
	}
}

func TestAlertEventErrorDisplayNeverReturnsTransportSecrets(t *testing.T) {
	zh, en := context.Background(), englishContext()
	secret := `Post "https://hooks.example.com/path?token=top-secret": Authorization: Bearer abc123`
	if got := alertEventErrorText(zh, secret, ""); got != "告警发送失败" || strings.Contains(got, "secret") || strings.Contains(got, "abc123") {
		t.Fatalf("unsafe delivery error reached the admin response: %q", got)
	}
	// 第三方原文存在 common.text 的参数里，嵌套在按编码创建的报错里也要检查。
	stored := storedAlertError(t, safelog.PublicMessage(inputerror.Wrap(errors.New(secret), "notification.webhook_request_failed"), maxAlertErrorRunes))
	if got := alertEventErrorText(en, stored.Key, stored.Params); got != "The alert could not be sent." {
		t.Fatalf("unsafe nested delivery error reached the admin response: %q", got)
	}
	if got := alertEventErrorText(zh, alertReasonSendingInterrupted, "{}"); got != "告警发送进程中断，等待重试" {
		t.Fatalf("known safe operational error was lost: %q", got)
	}
	if got := alertEventErrorText(en, alertReasonSendingInterrupted, "{}"); got != "Sending was interrupted. The alert will be retried." {
		t.Fatalf("operational error was not rendered in English: %q", got)
	}
	// 系统原因的英文里出现 password 等字样不算泄露，只检查不翻译的原文。
	if got := alertEventErrorText(en, "job.alert_smtp_credentials_incomplete", ""); got != "The SMTP username and password must be set together." {
		t.Fatalf("registered reason was replaced: %q", got)
	}
	plain := storedAlertError(t, safelog.PublicMessage(errors.New("dial tcp: connection refused"), maxAlertErrorRunes))
	for _, ctx := range []context.Context{zh, en} {
		if got := alertEventErrorText(ctx, plain.Key, plain.Params); got != "dial tcp: connection refused" {
			t.Fatalf("safe third-party text must be shown as is: %q", got)
		}
	}
}

type storedAlertErrorRow struct{ Key, Params string }

// storedAlertError 模拟写进 error_message、text_params 两列再读出。
func storedAlertError(t *testing.T, message i18n.Message) storedAlertErrorRow {
	t.Helper()
	return storedAlertErrorRow{Key: message.Key, Params: i18n.ParamsJSON(message.Params).MustToJsonString()}
}

func englishContext() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
}

func TestAlertEventAdminServiceEnforcesJobScopeAndFailedOnlyRetry(t *testing.T) {
	raw, err := os.ReadFile("admin_alert_event.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, expected := range []string{
		`applyExecutionSnapshotDataScope(ctx, model, "e")`,
		`e.job_code,e.job_name`,
		`Where(do.JobAlertEvent{Id: id, TenantId: tenantId, Status: alertStatusFailed})`,
		`Status: alertStatusQueued`,
		`RetryCount: 0`,
		`ErrorMessage: ""`,
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("alert event admin service is missing %q", expected)
		}
	}
}
