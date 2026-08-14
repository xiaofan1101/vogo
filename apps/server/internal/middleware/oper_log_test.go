package middleware

import (
	"os"
	"strings"
	"testing"
)

func TestTaskCenterAuditIsEnabledByDefault(t *testing.T) {
	source, err := os.ReadFile("oper_log.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "config-center,job-center,agent-manager,attachment") {
		t.Fatal("task-center and Agent Manager operations must be included in the default audit module list")
	}
}

func TestSanitizeOperationBodyRedactsAgentManagerPrivateKeysAndSettings(t *testing.T) {
	body := `{
		"environmentId":"42",
		"certificatePem":"public-ca-certificate",
		"privateKeyPem":"-----BEGIN PRIVATE KEY----- secret -----END PRIVATE KEY-----",
		"settings":{"endpoint":"https://example.test","accessKey":"agent-setting-secret"},
		"secretSettings":[{"key":"runtime.token","provider":"gcp","value":"runtime-secret","ciphertext":"safe-kms-ciphertext","authConfig":{"credentialsJson":"cloud-credential-json","accessKeyId":"cloud-access-id"}}]
	}`
	got := sanitizeOperationBody("/api/v1/admin/agent-manager/certificate-authorities/save", body)
	for _, secret := range []string{"BEGIN PRIVATE KEY", "agent-setting-secret", "runtime-secret", "cloud-credential-json", "cloud-access-id"} {
		if strings.Contains(got, secret) {
			t.Fatalf("Agent Manager operation log leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "public-ca-certificate") || !strings.Contains(got, `"environmentId":"42"`) {
		t.Fatalf("non-secret Agent Manager metadata should remain auditable: %s", got)
	}
	if !strings.Contains(got, `"secretSettings":"***"`) {
		t.Fatalf("Agent sensitive settings must be redacted as one write-only unit: %s", got)
	}
}

func TestSanitizeOperationBodyFailsClosedForMalformedAgentManagerPayload(t *testing.T) {
	body := `{"privateKeyPem":"-----BEGIN PRIVATE KEY----- secret"`
	if got := sanitizeOperationBody("/api/v1/admin/agent-manager/certificate-authorities/save", body); got != "***" {
		t.Fatalf("malformed Agent Manager body must fail closed, got %q", got)
	}
}

func TestSanitizeOperationBodyRedactsOneTimeAgentEnrollmentTicket(t *testing.T) {
	body := `{"code":0,"data":{"token":"vge_one-time-secret","expiresAt":"2026-08-14T12:00:00Z"}}`
	got := sanitizeOperationBody("/api/v1/admin/agent-manager/configurations/enrollment-ticket", body)
	if strings.Contains(got, "vge_one-time-secret") || !strings.Contains(got, `"expiresAt":"2026-08-14T12:00:00Z"`) {
		t.Fatalf("Agent enrollment ticket sanitization=%s", got)
	}
}

func TestSanitizeOperationBodyRedactsNestedConfigValuesAndTokens(t *testing.T) {
	body := `{"items":[{"key":"db.password","value":"plain-text"}],"token":"vcfg_secret","grayRule":{"labels":{"region":["sg"]}}}`
	got := sanitizeOperationBody("/api/v1/admin/config-center/items/import", body)
	if strings.Contains(got, "plain-text") || strings.Contains(got, "vcfg_secret") {
		t.Fatalf("sensitive data leaked: %s", got)
	}
	if !strings.Contains(got, "region") {
		t.Fatalf("non-sensitive metadata should remain auditable: %s", got)
	}
}

func TestSanitizeOperationBodyKeepsOrdinaryValueFieldsOutsideConfigCenter(t *testing.T) {
	body := `{"value":"visible","password":"hidden"}`
	got := sanitizeOperationBody("/api/v1/admin/example/edit", body)
	if !strings.Contains(got, "visible") || strings.Contains(got, "hidden") {
		t.Fatalf("unexpected sanitization result: %s", got)
	}
}

func TestSanitizeOperationBodyRedactsJobCenterExecutableAndResultPayloads(t *testing.T) {
	body := `{
		"id":"42",
		"handlerParams":{"headers":{"Authorization":"Bearer secret"},"script":"echo secret"},
		"definitionSnapshot":{"handlerParams":{"env":{"API_KEY":"secret-key"}}},
		"triggerParams":{"customerSecret":"trigger-secret"},
		"result":{"output":"command output","error":"private failure"},
		"content":"raw execution log",
		"status":"failed"
	}`
	got := sanitizeOperationBody("/api/v1/admin/job-center/executions/detail", body)
	for _, secret := range []string{"Bearer secret", "echo secret", "secret-key", "trigger-secret", "command output", "private failure", "raw execution log"} {
		if strings.Contains(got, secret) {
			t.Fatalf("job-center operation log leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, `"id":"42"`) || !strings.Contains(got, `"status":"failed"`) {
		t.Fatalf("non-sensitive job-center audit metadata should remain: %s", got)
	}
}

func TestSanitizeOperationBodyDoesNotLogMalformedJobCenterPayload(t *testing.T) {
	body := `{"handlerParams":{"Authorization":"Bearer secret"}`
	if got := sanitizeOperationBody("/api/v1/admin/job-center/jobs/save", body); got != "***" {
		t.Fatalf("malformed job-center body must fail closed, got %q", got)
	}
}

func TestSanitizeOperationBodyRedactsAlertReceivers(t *testing.T) {
	body := `{"data":{"items":[{"receiver":"https://example.com/hook?token=secret","receivers":["ops@example.com"]}]}}`
	got := sanitizeOperationBody("/api/v1/admin/job-center/alert-rules", body)
	for _, secret := range []string{"token=secret", "ops@example.com"} {
		if strings.Contains(got, secret) {
			t.Fatalf("operation log leaked alert receiver %q: %s", secret, got)
		}
	}
}
