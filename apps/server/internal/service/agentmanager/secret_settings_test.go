package agentmanager

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/security/envelope"
	"vogo/internal/security/kms"
)

func TestSecretSettingsAreEncryptedAtRestMaskedForAdminAndResolvedForAgent(t *testing.T) {
	ctx := context.Background()
	input := []agentmodel.SecretSettingSaveInput{
		{Key: "localAesKey", Provider: "plaintext", Value: "local-secret-value"},
		{
			Key: "databasePassword", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("kms-ciphertext")),
			KeyId: "key-a", Region: "ap-southeast-1", AuthMethod: "static",
			AuthConfig: map[string]string{"accessKeyId": "access-key", "secretAccessKey": "secret-key"},
		},
	}
	stored, err := prepareSecretSettings(ctx, "tenant-a", 42, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw := mustJSON(t, stored)
	for _, secret := range []string{"local-secret-value", "access-key", "secret-key"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("stored Agent configuration leaked %q: %s", secret, raw)
		}
	}

	summaries := summarizeSecretSettings(stored)
	summaryByKey := make(map[string]agentmodel.SecretSettingItem, len(summaries))
	for _, summary := range summaries {
		summaryByKey[summary.Key] = summary
	}
	if len(summaries) != 2 || !summaryByKey["localAesKey"].Configured || summaryByKey["localAesKey"].Value != "" ||
		!summaryByKey["databasePassword"].Configured || !summaryByKey["databasePassword"].AuthConfigured || len(summaryByKey["databasePassword"].AuthConfig) != 0 {
		t.Fatalf("admin response did not mask write-only values: %#v", summaries)
	}

	settings, err := resolveSecretSettings(ctx, "tenant-a", 42, stored,
		func(_ context.Context, config kms.Config, ciphertext []byte) ([]byte, error) {
			if config.Provider != "aws" || config.AuthMethod != "static" || config.Auth["accessKeyId"] != "access-key" ||
				config.Auth["secretAccessKey"] != "secret-key" || string(ciphertext) != "kms-ciphertext" {
				t.Fatalf("KMS request was not rebuilt from encrypted Agent configuration: %#v %q", config, ciphertext)
			}
			return []byte("cloud-secret-value"), nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if settings["localAesKey"] != "local-secret-value" || settings["databasePassword"] != "cloud-secret-value" {
		t.Fatalf("resolved settings = %#v", settings)
	}
}

// 敏感配置的信封绑定租户和 Agent 配置编号：搬到别的配置或别的租户解不开。
func TestSecretSettingsCannotBeResolvedForAnotherConfiguration(t *testing.T) {
	ctx := context.Background()
	stored, err := prepareSecretSettings(ctx, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext", Value: "secret-value"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !envelope.IsEnvelope(stored.Items[0].ValueEnvelope) {
		t.Fatalf("secret value must be stored as an envelope, got %q", stored.Items[0].ValueEnvelope)
	}
	unused := func(context.Context, kms.Config, []byte) ([]byte, error) { return nil, errors.New("unused") }
	if _, err = resolveSecretSettings(ctx, "tenant-a", 43, stored, unused); err == nil {
		t.Fatal("a secret copied to another configuration must not decrypt")
	}
	if _, err = resolveSecretSettings(ctx, "tenant-b", 42, stored, unused); err == nil {
		t.Fatal("a secret copied to another tenant must not decrypt")
	}
}

// 没有配置加密主密钥时不能保存需要加密的敏感配置，原样返回「未配置主密钥」。
func TestSecretSettingsSaveRequiresMasterKey(t *testing.T) {
	withoutMasterKey(t)
	_, err := prepareSecretSettings(context.Background(), "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext", Value: "secret-value"},
	}, nil)
	if !errors.Is(err, envelope.ErrMasterKeyMissing) {
		t.Fatalf("saving a secret without a master key = %v, want ErrMasterKeyMissing", err)
	}
}

func TestKMSSDKFailureKeepsOriginalCauseForSanitizedServerLog(t *testing.T) {
	ctx := context.Background()
	stored, err := prepareSecretSettings(ctx, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{
			Key: "databasePassword", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("kms-ciphertext")),
			KeyId: "key-a", Region: "ap-southeast-1", AuthMethod: "static",
			AuthConfig: map[string]string{"accessKeyId": "access-key", "secretAccessKey": "secret-key"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolveSecretSettings(ctx, "tenant-a", 42, stored,
		func(context.Context, kms.Config, []byte) ([]byte, error) {
			return nil, errors.New("AWS KMS AccessDeniedException requestId=req-789 secretAccessKey=must-not-log")
		})
	if err == nil {
		t.Fatal("KMS SDK failure was ignored")
	}
	detail := agentManagerLogDetail(err)
	for _, expected := range []string{"databasePassword", "AWS KMS AccessDeniedException", "requestId=req-789"} {
		if !strings.Contains(detail, expected) {
			t.Fatalf("KMS diagnostic chain lost %q: %s", expected, detail)
		}
	}
	if strings.Contains(detail, "must-not-log") {
		t.Fatalf("KMS diagnostic log leaked cloud credential: %s", detail)
	}
}

func TestSecretSettingsPreserveWriteOnlyValuesAndRejectPublicCollisions(t *testing.T) {
	ctx := context.Background()
	initial, err := prepareSecretSettings(ctx, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext", Value: "keep-me"},
		{Key: "cloud", Provider: "gcp", Ciphertext: base64.StdEncoding.EncodeToString([]byte("cipher")), KeyId: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json", AuthConfig: map[string]string{"credentialsJson": testGCPServiceAccountCredentials()}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	preserved, err := prepareSecretSettings(ctx, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext"},
		{Key: "cloud", Provider: "gcp", KeyId: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json"},
	}, initial)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveSecretSettings(ctx, "tenant-a", 42, preserved,
		func(_ context.Context, config kms.Config, _ []byte) ([]byte, error) {
			if config.Auth["credentialsJson"] == "" {
				t.Fatal("encrypted cloud authentication was not preserved")
			}
			return []byte("cloud-value"), nil
		})
	if err != nil || resolved["token"] != "keep-me" {
		t.Fatalf("write-only value was not preserved: %#v %v", resolved, err)
	}
	if err = validateSecretSettingCollisions(map[string]any{"token": "public"}, summarizeSecretSettings(preserved)); err == nil {
		t.Fatal("public settings must not shadow a decrypted secret setting")
	}
}

func TestConfigurationSecretSettingsRequireExplicitReplaceOrClear(t *testing.T) {
	ctx := context.Background()
	initial, err := prepareSecretSettings(ctx, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext", Value: "keep-me"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	initialJSON := mustJSON(t, initial)

	for _, mode := range []string{"", "preserve"} {
		preserved, err := applySecretSettingsMode(ctx, "tenant-a", 42, mode, []agentmodel.SecretSettingSaveInput{}, initial)
		if err != nil || mustJSON(t, preserved) != initialJSON {
			t.Fatalf("mode %q must preserve an existing write-only secret: %#v %v", mode, preserved, err)
		}
	}
	if _, err = applySecretSettingsMode(ctx, "tenant-a", 42, "preserve", []agentmodel.SecretSettingSaveInput{{Key: "new", Provider: "plaintext", Value: "value"}}, initial); err == nil {
		t.Fatal("preserve with non-empty secretSettings must require explicit replace")
	}
	if _, err = applySecretSettingsMode(ctx, "tenant-a", 42, "replace", nil, initial); err == nil {
		t.Fatal("replace with an empty array must not silently clear secrets")
	}
	replaced, err := applySecretSettingsMode(ctx, "tenant-a", 42, "replace", []agentmodel.SecretSettingSaveInput{
		{Key: "replacement", Provider: "plaintext", Value: "new-value"},
	}, initial)
	if err != nil || len(replaced.Items) != 1 || replaced.Items[0].Key != "replacement" {
		t.Fatalf("explicit replace did not replace the set: %#v %v", replaced, err)
	}
	cleared, err := applySecretSettingsMode(ctx, "tenant-a", 42, "clear", nil, initial)
	if err != nil || cleared != nil {
		t.Fatalf("explicit clear must remove the stored set: %#v %v", cleared, err)
	}
	if _, err = applySecretSettingsMode(ctx, "tenant-a", 42, "clear", []agentmodel.SecretSettingSaveInput{{Key: "unexpected"}}, initial); err == nil {
		t.Fatal("clear with entries must be rejected as ambiguous")
	}
}

func TestUnsafeKMSAuthenticationFailsClosedForSaveTestAndDelivery(t *testing.T) {
	ctx := context.Background()
	input := []agentmodel.SecretSettingSaveInput{{
		Key: "cloud", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("ciphertext")),
		Region: "ap-southeast-1", AuthMethod: "default",
	}}
	if _, err := prepareSecretSettings(ctx, "tenant-a", 42, input, nil); err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("save did not reject ambient KMS authentication with a stable parameter code: %v", err)
	}

	stored := &storedSecretSettings{Version: 1, Items: []storedSecretSetting{{
		Key: "cloud", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("ciphertext")),
		Region: "ap-southeast-1", AuthMethod: "default",
	}}}
	if _, err := applySecretSettingsMode(ctx, "tenant-a", 42, "preserve", nil, stored); err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("preserve mode retained an unsafe ambient KMS configuration: %v", err)
	}
	decryptCalled := false
	decrypt := func(context.Context, kms.Config, []byte) ([]byte, error) {
		decryptCalled = true
		return []byte("must-not-resolve"), nil
	}
	if _, err := resolveSecretSettings(ctx, "tenant-a", 42, stored, decrypt); err == nil {
		t.Fatal("config.get delivery accepted ambient KMS authentication")
	}
	_, testErr := testStoredSecret(ctx, "tenant-a", 42, stored.Items[0], decrypt)
	code, _, _ := classifySecretTestError(testErr)
	if testErr == nil || code != secretTestCodeKMSAuthenticationFailed {
		t.Fatalf("saved-secret test did not return the stable authentication failure code: code=%q err=%v", code, testErr)
	}
	if decryptCalled {
		t.Fatal("unsafe KMS configuration reached the provider SDK")
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func testGCPServiceAccountCredentials() string {
	return `{"type":"service_account","client_email":"kms@example.iam.gserviceaccount.com","private_key":"pem","token_uri":"https://oauth2.googleapis.com/token"}`
}
