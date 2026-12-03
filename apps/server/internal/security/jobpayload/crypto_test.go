package jobpayload

import (
	"bytes"
	"context"
	"testing"
)

func TestJSONObjectEnvelopeRoundTripAndAADBinding(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	registerTestJobPayloadKey(t, "v1", key)
	plain := map[string]any{"headers": map[string]any{"Authorization": "Bearer secret"}, "count": float64(2)}
	encrypted, err := EncryptJSONObject(key, "tenant_a", 42, PurposeJobHandlerParams, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(mustJSON(t, encrypted)), []byte("Bearer secret")) {
		t.Fatalf("envelope leaked plaintext: %#v", encrypted)
	}
	decrypted, wasEncrypted, err := DecryptJSONObject(key, "tenant_a", 42, PurposeJobHandlerParams, encrypted)
	if err != nil || !wasEncrypted || mustJSON(t, decrypted) != mustJSON(t, plain) {
		t.Fatalf("round trip failed encrypted=%v value=%#v err=%v", wasEncrypted, decrypted, err)
	}
	if _, _, err = DecryptJSONObject(key, "tenant_b", 42, PurposeJobHandlerParams, encrypted); err == nil {
		t.Fatal("tenant AAD mismatch must fail")
	}
	if _, _, err = DecryptJSONObject(key, "tenant_a", 43, PurposeJobHandlerParams, encrypted); err == nil {
		t.Fatal("job AAD mismatch must fail")
	}
	if _, _, err = DecryptJSONObject(key, "tenant_a", 42, PurposeExecutionHandlerParams, encrypted); err == nil {
		t.Fatal("purpose AAD mismatch must fail")
	}
}

func TestEnsureJSONObjectEncryptedRejectsPlaintextAndIsIdempotent(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	registerTestJobPayloadKey(t, "v1", key)
	plaintext := map[string]any{"url": "https://example.com/hook"}
	if _, _, err := DecryptJSONObject(key, "tenant_a", 7, PurposeTriggerParams, plaintext); err == nil {
		t.Fatal("plaintext JSON must be rejected")
	}
	if _, _, err := EnsureJSONObjectEncrypted(key, "tenant_a", 7, PurposeTriggerParams, plaintext); err == nil {
		t.Fatal("startup rotation must not convert plaintext JSON")
	}
	first, err := EncryptJSONObject(key, "tenant_a", 7, PurposeTriggerParams, plaintext)
	if err != nil {
		t.Fatal(err)
	}
	second, changed, err := EnsureJSONObjectEncrypted(key, "tenant_a", 7, PurposeTriggerParams, first)
	if err != nil || changed || mustJSON(t, first) != mustJSON(t, second) {
		t.Fatalf("envelope must be idempotent changed=%v err=%v", changed, err)
	}
}

func TestTextEnvelopeRoundTripRejectsPlaintextAndWrongKey(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	wrongKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
	registerTestJobPayloadKey(t, "v1", key)
	registerTestJobPayloadKey(t, "v1", wrongKey)
	encrypted, err := EncryptText(key, "tenant_a", 42, PurposeAlertEventReceiver, "https://example.com/hook?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == "" || encrypted == "https://example.com/hook?token=secret" {
		t.Fatalf("receiver was not encrypted: %q", encrypted)
	}
	plain, wasEncrypted, err := DecryptText(key, "tenant_a", 42, PurposeAlertEventReceiver, encrypted)
	if err != nil || !wasEncrypted || plain != "https://example.com/hook?token=secret" {
		t.Fatalf("text round trip failed: %q %v %v", plain, wasEncrypted, err)
	}
	if _, _, err = DecryptText(wrongKey, "tenant_a", 42, PurposeAlertEventReceiver, encrypted); err == nil {
		t.Fatal("wrong key must fail closed")
	}
	if _, _, err = DecryptText(key, "tenant_a", 42, PurposeAlertEventReceiver, "plain@example.com"); err == nil {
		t.Fatal("plaintext receiver must be rejected")
	}
}

func TestEncryptionKeyRejectsInvalidLengths(t *testing.T) {
	for _, key := range [][]byte{nil, []byte("short"), make([]byte, 31)} {
		if _, err := EncryptJSONObject(key, "tenant", 1, PurposeJobHandlerParams, map[string]any{}); err == nil {
			t.Fatalf("invalid key length %d accepted", len(key))
		}
	}
}

func TestKeyPrefersExplicitEnvironmentOverride(t *testing.T) {
	want := "abcdefghijklmnopqrstuvwxyz123456"
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", want)
	key, err := Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if string(key) != want {
		t.Fatal("environment override was not used")
	}
	t.Cleanup(func() { keyrings.Delete(keyFingerprint(key)) })
}

func TestJobPayloadKeyringRotatesPreviousVersionToPrimary(t *testing.T) {
	oldKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
	newKey := []byte("654321zyxwvutsrqponmlkjihgfedcba")
	registerKeyring(Keyring{PrimaryID: "v1", Primary: oldKey, Previous: map[string][]byte{}})
	t.Cleanup(func() { keyrings.Delete(keyFingerprint(oldKey)) })
	previous, err := EncryptJSONObject(oldKey, "tenant_a", 42, PurposeJobHandlerParams, map[string]any{"token": "secret"})
	if err != nil {
		t.Fatal(err)
	}
	ring := Keyring{PrimaryID: "v2", Primary: newKey, Previous: map[string][]byte{"v1": oldKey}}
	registerKeyring(ring)
	t.Cleanup(func() { keyrings.Delete(keyFingerprint(newKey)) })
	rotated, changed, err := EnsureJSONObjectEncrypted(newKey, "tenant_a", 42, PurposeJobHandlerParams, previous)
	if err != nil || !changed {
		t.Fatalf("previous-version envelope was not rotated: %#v %v %v", rotated, changed, err)
	}
	rawEnvelope, ok := rotated[jsonEnvelopeKey].(envelope)
	if !ok || rawEnvelope.KeyID != "v2" {
		t.Fatalf("rotated envelope does not identify the primary key: %#v", rotated)
	}
	plain, encrypted, err := DecryptJSONObject(newKey, "tenant_a", 42, PurposeJobHandlerParams, rotated)
	if err != nil || !encrypted || plain["token"] != "secret" {
		t.Fatalf("rotated payload cannot be decrypted: %#v %v %v", plain, encrypted, err)
	}
}

func TestJobPayloadRejectsVersionlessEnvelope(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	registerTestJobPayloadKey(t, "v1", key)
	versionless, err := seal(key, aad("tenant_a", 42, PurposeJobHandlerParams), []byte(`{"token":"secret"}`))
	if err != nil {
		t.Fatal(err)
	}
	value := map[string]any{jsonEnvelopeKey: versionless}
	if _, _, err = EnsureJSONObjectEncrypted(key, "tenant_a", 42, PurposeJobHandlerParams, value); err == nil {
		t.Fatal("versionless job payload envelope must be rejected")
	}
}

func TestJobPayloadProductionKeyringRejectsRepositoryDefaultKey(t *testing.T) {
	ring := Keyring{PrimaryID: "v1", Primary: []byte(repositoryDefaultAESKey)}
	// GF_GMODE 写成 production 也是生产模式，不能借这种写法绕过默认密钥检查。
	for _, mode := range []string{"product", "production", "Production"} {
		if err := validateKeyringForMode(mode, ring); err == nil {
			t.Fatalf("%s mode accepted the repository default job payload key", mode)
		}
	}
}

func TestAlertReceiverFingerprintIsStableAndScoped(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	first, err := AlertReceiverFingerprint(key, "tenant-a", 17, "email", "Ops@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	canonical, _ := AlertReceiverFingerprint(key, "tenant-a", 17, "email", "ops@example.com")
	otherTenant, _ := AlertReceiverFingerprint(key, "tenant-b", 17, "email", "ops@example.com")
	otherRule, _ := AlertReceiverFingerprint(key, "tenant-a", 18, "email", "ops@example.com")
	if first != canonical || first == otherTenant || first == otherRule || len(first) != 64 {
		t.Fatalf("unexpected alert receiver fingerprints: %q %q %q %q", first, canonical, otherTenant, otherRule)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := canonicalJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func registerTestJobPayloadKey(t *testing.T, keyID string, key []byte) {
	t.Helper()
	registerKeyring(Keyring{PrimaryID: keyID, Primary: key, Previous: map[string][]byte{}})
	t.Cleanup(func() { keyrings.Delete(keyFingerprint(key)) })
}
