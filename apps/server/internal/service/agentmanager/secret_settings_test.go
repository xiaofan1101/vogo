package agentmanager

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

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
	stored, err := prepareSecretSettings(masterKey, "tenant-a", 42, input, nil)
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

	settings, err := resolveSecretSettings(context.Background(), masterKey, "tenant-a", 42, stored,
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
	stored, err := prepareSecretSettings(masterKey, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{
			Key: "databasePassword", Provider: "aws", Ciphertext: base64.StdEncoding.EncodeToString([]byte("kms-ciphertext")),
			KeyId: "key-a", Region: "ap-southeast-1", AuthMethod: "static",
			AuthConfig: map[string]string{"accessKeyId": "access-key", "secretAccessKey": "secret-key"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolveSecretSettings(context.Background(), masterKey, "tenant-a", 42, stored,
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
	initial, err := prepareSecretSettings(masterKey, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext", Value: "keep-me"},
		{Key: "cloud", Provider: "gcp", Ciphertext: base64.StdEncoding.EncodeToString([]byte("cipher")), KeyId: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json", AuthConfig: map[string]string{"credentialsJson": `{"type":"service_account"}`}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	preserved, err := prepareSecretSettings(masterKey, "tenant-a", 42, []agentmodel.SecretSettingSaveInput{
		{Key: "token", Provider: "plaintext"},
		{Key: "cloud", Provider: "gcp", KeyId: "projects/p/locations/l/keyRings/r/cryptoKeys/k", AuthMethod: "credentials_json"},
	}, initial)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveSecretSettings(context.Background(), masterKey, "tenant-a", 42, preserved,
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

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
