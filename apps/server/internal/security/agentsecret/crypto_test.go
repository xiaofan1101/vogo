package agentsecret

import (
	"bytes"
	"testing"
)

func TestCAPrivateKeyEnvelopeRoundTripAndAADBinding(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	privateKey := []byte("-----BEGIN PRIVATE KEY-----\nsecret\n-----END PRIVATE KEY-----")
	envelope, err := Encrypt(key, "tenant-a", 42, PurposeCAPrivateKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(envelope.Ciphertext), []byte("secret")) {
		t.Fatal("ciphertext leaked the CA private key")
	}
	plaintext, err := Decrypt(key, "tenant-a", 42, PurposeCAPrivateKey, envelope)
	if err != nil || !bytes.Equal(plaintext, privateKey) {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, err = Decrypt(key, "tenant-b", 42, PurposeCAPrivateKey, envelope); err == nil {
		t.Fatal("tenant AAD mismatch must fail")
	}
}

func TestKeyringDecryptsLegacyCiphertextAndMarksItForRotation(t *testing.T) {
	oldKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
	newKey := []byte("654321zyxwvutsrqponmlkjihgfedcba")
	ring := Keyring{PrimaryID: "v2", Primary: newKey, Previous: map[string][]byte{"v1": oldKey}}
	legacy, err := Encrypt(oldKey, "tenant-a", 42, PurposeCAPrivateKey, []byte("legacy-secret"))
	if err != nil {
		t.Fatal(err)
	}
	plain, rotate, err := DecryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, legacy)
	if err != nil || !rotate || string(plain) != "legacy-secret" {
		t.Fatalf("legacy ciphertext was not recovered for rotation: %q %v %v", plain, rotate, err)
	}
	current, err := EncryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, plain)
	if err != nil || current.KeyID != "v2" {
		t.Fatalf("new ciphertext must carry the primary key version: %#v %v", current, err)
	}
	plain, rotate, err = DecryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, current)
	if err != nil || rotate || string(plain) != "legacy-secret" {
		t.Fatalf("current ciphertext unexpectedly needs rotation: %q %v %v", plain, rotate, err)
	}
}

func TestProductionKeyringRejectsRepositoryDefaultKey(t *testing.T) {
	ring := Keyring{PrimaryID: "v1", Primary: []byte(repositoryDefaultAESKey)}
	if err := validateKeyringForMode("product", ring); err == nil {
		t.Fatal("product mode accepted the repository default AES key")
	}
	if err := validateKeyringForMode("develop", ring); err != nil {
		t.Fatalf("development mode should retain local compatibility: %v", err)
	}
}
