package configcenter

import (
	"context"
	"testing"

	"vogo/internal/security/envelope"
)

// 敏感配置的密文绑定租户和配置键：复制到其他租户或其他配置键的密文无法解密。
func TestConfigCenterSecretIsBoundToTenantAndKey(t *testing.T) {
	ctx := context.Background()
	encrypted, err := encryptConfigCenterValue(ctx, "tenant-a", "db.password", "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !envelope.IsEnvelope(encrypted) {
		t.Fatalf("a secret value must be stored as an envelope, got %q", encrypted)
	}
	plain, err := decryptConfigCenterValue(ctx, "tenant-a", "db.password", encrypted)
	if err != nil || plain != "s3cret" {
		t.Fatalf("round trip failed: %q %v", plain, err)
	}
	if _, err := decryptConfigCenterValue(ctx, "tenant-b", "db.password", encrypted); err == nil {
		t.Fatal("a ciphertext copied to another tenant must not decrypt")
	}
	if _, err := decryptConfigCenterValue(ctx, "tenant-a", "api.token", encrypted); err == nil {
		t.Fatal("a ciphertext copied to another key must not decrypt")
	}
}
