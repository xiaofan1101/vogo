package safelog

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestDiagnosticErrorPreservesCauseAndRedactsSecrets(t *testing.T) {
	cause := errors.New(`operation error KMS: AccessDeniedException requestId=req-123 password=database-secret Authorization: Bearer bearer-secret secretAccessKey="cloud-secret" secret_hash='hash-secret' postgres://user:url-secret@db.internal/vogo`)
	got := DiagnosticError(fmt.Errorf("resolve Agent setting: %w", cause))

	for _, expected := range []string{"resolve Agent setting", "AccessDeniedException", "requestId=req-123", "db.internal"} {
		if !strings.Contains(got, expected) {
			t.Fatalf("diagnostic error lost useful cause %q: %s", expected, got)
		}
	}
	for _, secret := range []string{"database-secret", "bearer-secret", "cloud-secret", "hash-secret", "url-secret"} {
		if strings.Contains(got, secret) {
			t.Fatalf("diagnostic error leaked secret %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("diagnostic error did not mark redacted values: %s", got)
	}
}

func TestDiagnosticErrorRedactsPrivateKeyAndKeepsOriginalErrorType(t *testing.T) {
	err := errors.New("tls: load key failed\n-----BEGIN PRIVATE KEY-----\nprivate-material\n-----END PRIVATE KEY-----")
	got := DiagnosticError(err)
	if !strings.Contains(got, "tls: load key failed") || !strings.Contains(got, "[REDACTED PRIVATE KEY]") {
		t.Fatalf("private-key error lost diagnostic context: %s", got)
	}
	if strings.Contains(got, "private-material") {
		t.Fatalf("private key leaked into diagnostic error: %s", got)
	}
}

func TestDiagnosticErrorRedactsCloudCredentialAliasesAndSignedURLFields(t *testing.T) {
	err := errors.New("Tencent KMS failed AK=cloud-ak SK=cloud-sk https://kms.example/path?X-Amz-Credential=credential-value&X-Amz-Signature=signature-value")
	got := DiagnosticError(err)
	for _, secret := range []string{"cloud-ak", "cloud-sk", "credential-value", "signature-value"} {
		if strings.Contains(got, secret) {
			t.Fatalf("cloud credential alias leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "Tencent KMS failed") || !strings.Contains(got, "kms.example") {
		t.Fatalf("cloud SDK diagnostic context was lost: %s", got)
	}
}

func TestDiagnosticErrorHandlesNil(t *testing.T) {
	if got := DiagnosticError(nil); got != "" {
		t.Fatalf("nil diagnostic error = %q, want empty", got)
	}
}

// 读取对象失败时的错误会带上预签名地址，其中 STS 临时凭证的令牌也不能进日志。
func TestDiagnosticErrorRedactsPresignedURLSessionTokens(t *testing.T) {
	err := errors.New(`Get "https://bucket.s3.example.com/a.png?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Security-Token=FQoGZXIvYXdzEJr-session&X-Amz-Signature=abc123": dial tcp: timeout`)
	detail := DiagnosticError(err)
	for _, secret := range []string{"FQoGZXIvYXdzEJr-session", "abc123"} {
		if strings.Contains(detail, secret) {
			t.Fatalf("presigned URL secrets must be redacted, got %s", detail)
		}
	}
}
