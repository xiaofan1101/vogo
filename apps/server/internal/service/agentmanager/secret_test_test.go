package agentmanager

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/security/agentsecret"
)

func TestSavedSecretTestNeverReturnsPlaintextAndClassifiesKMSError(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	keyring := testSecretKeyring(key)
	stored, err := prepareSecretSettingsWithKeyring(keyring, "tenant-a", 42, secretTestInput(), nil)
	if err != nil {
		t.Fatal(err)
	}
	item := stored.Items[0]
	provider, err := testStoredSecret(context.Background(), keyringSecretCryptor(keyring), "tenant-a", 42, item,
		func(context.Context, agentsecret.KMSConfig, []byte) ([]byte, error) {
			return []byte("resolved-secret"), nil
		})
	if err != nil || provider != "aws" {
		t.Fatalf("saved KMS secret test failed: %q %v", provider, err)
	}
	if strings.Contains(provider, "resolved-secret") {
		t.Fatal("KMS test result leaked plaintext")
	}

	rawCause := errors.New("AWS KMS AccessDeniedException requestId=req-1 secretAccessKey=must-not-log")
	_, err = testStoredSecret(context.Background(), keyringSecretCryptor(keyring), "tenant-a", 42, item,
		func(context.Context, agentsecret.KMSConfig, []byte) ([]byte, error) { return nil, rawCause })
	code, message, cause := classifySecretTestError(err)
	if code != secretTestCodeKMSDecryptionFailed || !errors.Is(cause, rawCause) || strings.Contains(message, "AccessDeniedException") {
		t.Fatalf("unsafe KMS failure classification: code=%q message=%q cause=%v", code, message, cause)
	}
	if detail := agentManagerLogDetail(err); !strings.Contains(detail, "AccessDeniedException") || strings.Contains(detail, "must-not-log") {
		t.Fatalf("server diagnostic did not preserve a safely redacted SDK cause: %s", detail)
	}
}

func TestSecretTestResponseCarriesOnlySafeTraceIdentifier(t *testing.T) {
	apiSource, err := os.ReadFile("../../../api/admin/agentmanager/configuration.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(apiSource), "TraceId") || !strings.Contains(string(apiSource), `json:"traceId,omitempty"`) {
		t.Fatal("secret test response must expose a safe traceId for troubleshooting")
	}
}

func secretTestInput() []agentmodel.SecretSettingSaveInput {
	return []agentmodel.SecretSettingSaveInput{{
		Key: "databasePassword", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("kms-ciphertext")),
		KeyId: "key-a", Region: "ap-southeast-1", AuthMethod: "static",
		AuthConfig: map[string]string{"accessKeyId": "access-key", "secretAccessKey": "secret-key"},
	}}
}
