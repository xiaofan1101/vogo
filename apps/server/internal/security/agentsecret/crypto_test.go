package agentsecret

import (
	"bytes"
	"testing"
)

func TestCAPrivateKeyEnvelopeRoundTripAndAADBinding(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	ring := Keyring{PrimaryID: "v1", Primary: key, Previous: map[string][]byte{}}
	privateKey := []byte("-----BEGIN PRIVATE KEY-----\nsecret\n-----END PRIVATE KEY-----")
	envelope, err := EncryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(envelope.Ciphertext), []byte("secret")) {
		t.Fatal("ciphertext leaked the CA private key")
	}
	plaintext, _, err := DecryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, envelope)
	if err != nil || !bytes.Equal(plaintext, privateKey) {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, _, err = DecryptWithKeyring(ring, "tenant-b", 42, PurposeCAPrivateKey, envelope); err == nil {
		t.Fatal("tenant AAD mismatch must fail")
	}
}

func TestKeyringDecryptsPreviousVersionAndMarksItForRotation(t *testing.T) {
	oldKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
	newKey := []byte("654321zyxwvutsrqponmlkjihgfedcba")
	oldRing := Keyring{PrimaryID: "v1", Primary: oldKey, Previous: map[string][]byte{}}
	ring := Keyring{PrimaryID: "v2", Primary: newKey, Previous: map[string][]byte{"v1": oldKey}}
	previous, err := EncryptWithKeyring(oldRing, "tenant-a", 42, PurposeCAPrivateKey, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	plain, rotate, err := DecryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, previous)
	if err != nil || !rotate || string(plain) != "secret" {
		t.Fatalf("previous ciphertext was not recovered for rotation: %q %v %v", plain, rotate, err)
	}
	current, err := EncryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, plain)
	if err != nil || current.KeyID != "v2" {
		t.Fatalf("new ciphertext must carry the primary key version: %#v %v", current, err)
	}
	plain, rotate, err = DecryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, current)
	if err != nil || rotate || string(plain) != "secret" {
		t.Fatalf("current ciphertext unexpectedly needs rotation: %q %v %v", plain, rotate, err)
	}
}

func TestKeyringRejectsVersionlessEnvelope(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	ring := Keyring{PrimaryID: "v1", Primary: key, Previous: map[string][]byte{}}
	versionless, err := encrypt(key, "", "tenant-a", 42, PurposeCAPrivateKey, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = DecryptWithKeyring(ring, "tenant-a", 42, PurposeCAPrivateKey, versionless); err == nil {
		t.Fatal("versionless Agent secret envelope must be rejected")
	}
}

func TestProductionKeyringRejectsRepositoryDefaultKey(t *testing.T) {
	ring := Keyring{PrimaryID: "v1", Primary: []byte(repositoryDefaultAESKey)}
	// GF_GMODE 写成 production 也是生产模式，不能借这种写法绕过默认密钥检查。
	for _, mode := range []string{"product", "production", "Production"} {
		if err := validateKeyringForMode(mode, ring); err == nil {
			t.Fatalf("%s mode accepted the repository default AES key", mode)
		}
	}
	if err := validateKeyringForMode("develop", ring); err != nil {
		t.Fatalf("development mode should retain local compatibility: %v", err)
	}
}
