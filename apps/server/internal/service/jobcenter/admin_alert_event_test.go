package jobcenter

import (
	"context"
	"os"
	"strings"
	"testing"

	"vogo/internal/security/jobpayload"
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
	secret := `Post "https://hooks.example.com/path?token=top-secret": Authorization: Bearer abc123`
	if got := safeAlertEventError(secret); got != "告警发送失败" || strings.Contains(got, "secret") || strings.Contains(got, "abc123") {
		t.Fatalf("unsafe delivery error reached the admin response: %q", got)
	}
	if got := safeAlertEventError("告警发送进程中断，等待重试"); got != "告警发送进程中断，等待重试" {
		t.Fatalf("known safe operational error was lost: %q", got)
	}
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
