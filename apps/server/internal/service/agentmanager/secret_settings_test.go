package agentmanager

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/security/agentsecret"
)

func TestSecretSettingsAreEncryptedAtRestMaskedForAdminAndResolvedForAgent(t *testing.T) {
	masterKey := []byte("12345678901234567890123456789012")
	input := []agentmodel.SecretSettingSaveInput{
		{Key: "localAesKey", Provider: "plaintext", Value: "local-secret-value"},
		{
			Key: "databasePassword", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("kms-ciphertext")),
			KeyId: "key-a", Region: "ap-southeast-1", AuthMethod: "static",
			AuthConfig: map[string]string{"accessKeyId": "access-key", "secretAccessKey": "secret-key"},
		},
	}
	keyring := testSecretKeyring(masterKey)
	stored, err := prepareSecretSettingsWithKeyring(keyring, "tenant-a", 42, input, nil)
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

	settings, err := resolveSecretSettingsWithKeyring(context.Background(), keyring, "tenant-a", 42, stored,
		func(_ context.Context, config agentsecret.KMSConfig, ciphertext []byte) ([]byte, error) {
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

func TestKMSSDKFailureKeepsOriginalCauseForSanitizedServerLog(t *testing.T) {
	masterKey := []byte("12345678901234567890123456789012")
	keyring := testSecretKeyring(masterKey)
	stored, err := prepareSecretSettingsWithKeyring(keyring, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{
			Key: "databasePassword", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("kms-ciphertext")),
			KeyId: "key-a", Region: "ap-southeast-1", AuthMethod: "static",
			AuthConfig: map[string]string{"accessKeyId": "access-key", "secretAccessKey": "secret-key"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolveSecretSettingsWithKeyring(context.Background(), keyring, "tenant-a", 42, stored,
		func(context.Context, agentsecret.KMSConfig, []byte) ([]byte, error) {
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
	masterKey := []byte("12345678901234567890123456789012")
	keyring := testSecretKeyring(masterKey)
	initial, err := prepareSecretSettingsWithKeyring(keyring, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext", Value: "keep-me"},
		{Key: "cloud", Provider: "gcp", Ciphertext: base64.StdEncoding.EncodeToString([]byte("cipher")), KeyId: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json", AuthConfig: map[string]string{"credentialsJson": testGCPServiceAccountCredentials()}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	preserved, err := prepareSecretSettingsWithKeyring(keyring, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext"},
		{Key: "cloud", Provider: "gcp", KeyId: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json"},
	}, initial)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveSecretSettingsWithKeyring(context.Background(), keyring, "tenant-a", 42, preserved,
		func(_ context.Context, config agentsecret.KMSConfig, _ []byte) ([]byte, error) {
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
	masterKey := []byte("12345678901234567890123456789012")
	keyring := testSecretKeyring(masterKey)
	initial, err := prepareSecretSettingsWithKeyring(keyring, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext", Value: "keep-me"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	initialJSON := mustJSON(t, initial)

	for _, mode := range []string{"", "preserve"} {
		preserved, err := applySecretSettingsModeWithKeyring(keyring, "tenant-a", 42, mode, []agentmodel.SecretSettingSaveInput{}, initial)
		if err != nil || mustJSON(t, preserved) != initialJSON {
			t.Fatalf("mode %q must preserve an existing write-only secret: %#v %v", mode, preserved, err)
		}
	}
	if _, err = applySecretSettingsModeWithKeyring(keyring, "tenant-a", 42, "preserve", []agentmodel.SecretSettingSaveInput{{Key: "new", Provider: "plaintext", Value: "value"}}, initial); err == nil {
		t.Fatal("preserve with non-empty secretSettings must require explicit replace")
	}
	if _, err = applySecretSettingsModeWithKeyring(keyring, "tenant-a", 42, "replace", nil, initial); err == nil {
		t.Fatal("replace with an empty array must not silently clear secrets")
	}
	replaced, err := applySecretSettingsModeWithKeyring(keyring, "tenant-a", 42, "replace", []agentmodel.SecretSettingSaveInput{
		{Key: "replacement", Provider: "plaintext", Value: "new-value"},
	}, initial)
	if err != nil || len(replaced.Items) != 1 || replaced.Items[0].Key != "replacement" {
		t.Fatalf("explicit replace did not replace the set: %#v %v", replaced, err)
	}
	cleared, err := applySecretSettingsModeWithKeyring(keyring, "tenant-a", 42, "clear", nil, initial)
	if err != nil || cleared != nil {
		t.Fatalf("explicit clear must remove the stored set: %#v %v", cleared, err)
	}
	if _, err = applySecretSettingsModeWithKeyring(keyring, "tenant-a", 42, "clear", []agentmodel.SecretSettingSaveInput{{Key: "unexpected"}}, initial); err == nil {
		t.Fatal("clear with entries must be rejected as ambiguous")
	}
}

func TestConfigurationDeliveryRotatesStoredSecretsToPrimaryKey(t *testing.T) {
	tenantID := "tenant-rotation"
	configurationID := int64(17)
	oldKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
	newKey := []byte("12345678901234567890123456789012")
	oldRing := agentsecret.Keyring{PrimaryID: "v1", Primary: oldKey, Previous: map[string][]byte{}}
	stored, err := prepareSecretSettingsWithKeyring(oldRing, tenantID, configurationID, []agentmodel.SecretSettingSaveInput{{
		Key: "API_TOKEN", Provider: "plaintext", Value: "secret-value",
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings := storeSecretSettings(map[string]any{"diagnosticIntervalSeconds": 30}, stored)
	newRing := agentsecret.Keyring{PrimaryID: "v2", Primary: newKey, Previous: map[string][]byte{"v1": oldKey}}

	rotatedSettings, changed, err := rotateConfigurationSecretSettings(newRing, tenantID, configurationID, settings)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("configuration delivery did not report an old secret envelope rotation")
	}
	if rotatedSettings["diagnosticIntervalSeconds"] != 30 {
		t.Fatal("configuration delivery lost public settings while rotating secrets")
	}
	rotated, err := parseStoredSecretSettings(rotatedSettings)
	if err != nil {
		t.Fatal(err)
	}
	if rotated == nil || len(rotated.Items) != 1 || rotated.Items[0].ValueEnvelope == nil || rotated.Items[0].ValueEnvelope.KeyID != "v2" {
		t.Fatal("configuration delivery did not reseal the secret with the primary key")
	}
	if _, _, err = agentsecret.DecryptWithKeyring(newRing, tenantID, configurationID, secretValuePurpose("API_TOKEN"), *rotated.Items[0].ValueEnvelope); err != nil {
		t.Fatalf("rotated secret cannot be decrypted by the primary keyring: %v", err)
	}
}

func TestAgentConfigurationRotatesSecretsInsideTenantTransaction(t *testing.T) {
	source, err := os.ReadFile("admin_diagnostic.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	rotation := strings.Index(text, "rotateConfigurationSecretSettings(")
	acknowledgement := strings.Index(text, "request.KnownRevision == row.Revision")
	if rotation < 0 || acknowledgement < 0 || rotation > acknowledgement {
		t.Fatal("AgentConfiguration must rotate and persist secret envelopes in its tenant transaction before the unchanged-revision acknowledgement")
	}
}

func TestUnsafeKMSAuthenticationFailsClosedForSaveTestAndDelivery(t *testing.T) {
	keyring := agentsecret.Keyring{
		PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{},
	}
	input := []agentmodel.SecretSettingSaveInput{{
		Key: "cloud", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("ciphertext")),
		Region: "ap-southeast-1", AuthMethod: "default",
	}}
	if _, err := prepareSecretSettingsWithKeyring(keyring, "tenant-a", 42, input, nil); err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("save did not reject ambient KMS authentication with a stable parameter code: %v", err)
	}

	stored := &storedSecretSettings{Version: 1, Items: []storedSecretSetting{{
		Key: "cloud", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("ciphertext")),
		Region: "ap-southeast-1", AuthMethod: "default",
	}}}
	if _, err := applySecretSettingsModeWithKeyring(keyring, "tenant-a", 42, "preserve", nil, stored); err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("preserve mode retained an unsafe ambient KMS configuration: %v", err)
	}
	decryptCalled := false
	decrypt := func(context.Context, agentsecret.KMSConfig, []byte) ([]byte, error) {
		decryptCalled = true
		return []byte("must-not-resolve"), nil
	}
	if _, err := resolveSecretSettingsWithKeyring(context.Background(), keyring, "tenant-a", 42, stored, decrypt); err == nil {
		t.Fatal("config.get delivery accepted ambient KMS authentication")
	}
	_, testErr := testStoredSecret(context.Background(), keyringSecretCryptor(keyring), "tenant-a", 42, stored.Items[0], decrypt)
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

func testSecretKeyring(key []byte) agentsecret.Keyring {
	return agentsecret.Keyring{PrimaryID: "v1", Primary: key, Previous: map[string][]byte{}}
}

func testGCPServiceAccountCredentials() string {
	return `{"type":"service_account","client_email":"kms@example.iam.gserviceaccount.com","private_key":"pem","token_uri":"https://oauth2.googleapis.com/token"}`
}
