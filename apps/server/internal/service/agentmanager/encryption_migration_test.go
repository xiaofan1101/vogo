package agentmanager

import (
	"os"
	"strings"
	"testing"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/security/agentsecret"
)

func TestAgentManagerEncryptionMigrationPreflightDetectsEveryOldEnvelope(t *testing.T) {
	tenantID := "tenant-migration"
	configurationID := int64(41)
	authorityID := int64(42)
	oldRing := agentsecret.Keyring{
		PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{},
	}
	newRing := agentsecret.Keyring{
		PrimaryID: "v2", Primary: []byte("abcdefghijklmnopqrstuvwxyz123456"), Previous: map[string][]byte{"v1": oldRing.Primary},
	}
	caEnvelope, err := agentsecret.EncryptWithKeyring(oldRing, tenantID, authorityID, agentsecret.PurposeCAPrivateKey, []byte("private-key"))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := prepareSecretSettingsWithKeyring(oldRing, tenantID, configurationID, []agentmodel.SecretSettingSaveInput{
		{Key: "LOCAL_TOKEN", Provider: "plaintext", Value: "local-secret"},
		{
			Key: "CLOUD_TOKEN", Provider: "aws", Ciphertext: "Y2lwaGVydGV4dA==", Region: "ap-southeast-1", AuthMethod: "static",
			AuthConfig: map[string]string{"accessKeyId": "id", "secretAccessKey": "secret"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings := storeSecretSettings(map[string]any{"diagnosticIntervalSeconds": 30}, stored)

	needsRotation, err := inspectCAPrivateKeyEnvelope(newRing, tenantID, authorityID, caEnvelope)
	if err != nil || !needsRotation {
		t.Fatalf("CA preflight did not find the old key: rotate=%v err=%v", needsRotation, err)
	}
	scanned, old, err := inspectConfigurationSecretEnvelopes(newRing, tenantID, configurationID, settings)
	if err != nil || scanned != 2 || old != 2 {
		t.Fatalf("configuration preflight stats scanned=%d old=%d err=%v", scanned, old, err)
	}

	withoutPrevious := newRing
	withoutPrevious.Previous = map[string][]byte{}
	if _, err = inspectCAPrivateKeyEnvelope(withoutPrevious, tenantID, authorityID, caEnvelope); err == nil {
		t.Fatal("CA preflight accepted an envelope whose old key is unavailable")
	}
	if _, _, err = inspectConfigurationSecretEnvelopes(withoutPrevious, tenantID, configurationID, settings); err == nil {
		t.Fatal("configuration preflight accepted an envelope whose old key is unavailable")
	}
}

func TestAgentManagerStartLoadsFallbackBeforeMigratingAndStartsGatewayLast(t *testing.T) {
	serviceSource, err := os.ReadFile("service.go")
	if err != nil {
		t.Fatal(err)
	}
	start := agentManagerFunctionSource(t, string(serviceSource), "Start")
	keyring := strings.Index(start, "s.encryptionKeyring(ctx)")
	migration := strings.Index(start, "s.encryptionMigrator(ctx, keyring)")
	gateway := strings.Index(start, "s.gatewayTLSLoader(ctx, config)")
	startGateway := strings.Index(start, "s.startGateway()")
	if keyring < 0 || migration < 0 || gateway < 0 || startGateway < 0 || keyring >= gateway || gateway >= migration || migration >= startGateway {
		t.Fatal("enabled Agent Manager must load the Gateway certificate fallback before migration and must finish migration before listening")
	}

	migrationSource, err := os.ReadFile("encryption_migration.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(migrationSource)
	for _, required := range []string{
		"FROM public.tenant", "agentManagerEncryptionMigrationBatchSize",
		"LockUpdate()", "remaining_old=%d", "preflightAgentManagerEncryptionKeyring", "auditAgentManagerEncryptionKeyring",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("startup key migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{`Status: "enabled"`, `Where("status", "enabled")`} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("startup key migration excludes disabled encrypted records via %q", forbidden)
		}
	}
	if strings.Contains(text, "deleted_at IS NULL") || !strings.Contains(text, "Unscoped()") {
		t.Fatal("startup key migration must cover soft-deleted records and deleted tenants: they can be restored from the recycle bin")
	}
}
