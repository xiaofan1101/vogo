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
