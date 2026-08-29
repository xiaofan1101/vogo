package jobpayload

import (
	"bytes"
	"context"
	"testing"
)

func TestJSONObjectEnvelopeRoundTripAndAADBinding(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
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

func TestEnsureJSONObjectEncryptedIsIdempotentAndSupportsLegacyPlaintext(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	legacy := map[string]any{"url": "https://example.com/hook"}
	plain, encrypted, err := DecryptJSONObject(key, "tenant_a", 7, PurposeTriggerParams, legacy)
	if err != nil || encrypted || mustJSON(t, plain) != mustJSON(t, legacy) {
		t.Fatalf("legacy plaintext compatibility failed: %#v %v %v", plain, encrypted, err)
	}
	first, changed, err := EnsureJSONObjectEncrypted(key, "tenant_a", 7, PurposeTriggerParams, legacy)
	if err != nil || !changed {
		t.Fatalf("legacy encryption failed changed=%v err=%v", changed, err)
	}
	second, changed, err := EnsureJSONObjectEncrypted(key, "tenant_a", 7, PurposeTriggerParams, first)
	if err != nil || changed || mustJSON(t, first) != mustJSON(t, second) {
		t.Fatalf("envelope must be idempotent changed=%v err=%v", changed, err)
	}
}

func TestTextEnvelopeRoundTripLegacyAndWrongKey(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	wrongKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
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
	plain, wasEncrypted, err = DecryptText(key, "tenant_a", 42, PurposeAlertEventReceiver, "legacy@example.com")
	if err != nil || wasEncrypted || plain != "legacy@example.com" {
		t.Fatalf("legacy text compatibility failed: %q %v %v", plain, wasEncrypted, err)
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
}

func TestJobPayloadKeyringRotatesLegacyEnvelopeToVersionedPrimary(t *testing.T) {
	oldKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
	newKey := []byte("654321zyxwvutsrqponmlkjihgfedcba")
	legacy, err := EncryptJSONObject(oldKey, "tenant_a", 42, PurposeJobHandlerParams, map[string]any{"token": "legacy"})
	if err != nil {
		t.Fatal(err)
	}
	ring := Keyring{PrimaryID: "v2", Primary: newKey, Previous: map[string][]byte{"v1": oldKey}}
	registerKeyring(ring)
	rotated, changed, err := EnsureJSONObjectEncrypted(newKey, "tenant_a", 42, PurposeJobHandlerParams, legacy)
	if err != nil || !changed {
		t.Fatalf("legacy envelope was not rotated: %#v %v %v", rotated, changed, err)
	}
	rawEnvelope, ok := rotated[jsonEnvelopeKey].(envelope)
	if !ok || rawEnvelope.KeyID != "v2" {
		t.Fatalf("rotated envelope does not identify the primary key: %#v", rotated)
	}
	plain, encrypted, err := DecryptJSONObject(newKey, "tenant_a", 42, PurposeJobHandlerParams, rotated)
	if err != nil || !encrypted || plain["token"] != "legacy" {
		t.Fatalf("rotated payload cannot be decrypted: %#v %v %v", plain, encrypted, err)
	}
}

func TestJobPayloadProductionKeyringRejectsRepositoryDefaultKey(t *testing.T) {
	ring := Keyring{PrimaryID: "v1", Primary: []byte(repositoryDefaultAESKey)}
	if err := validateKeyringForMode("product", ring); err == nil {
		t.Fatal("product mode accepted the repository default job payload key")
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
