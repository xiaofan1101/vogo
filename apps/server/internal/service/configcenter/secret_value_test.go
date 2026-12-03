package configcenter

import (
	"testing"
)

// 敏感配置的密文绑定租户和配置键：复制到其他租户或其他配置键的密文无法解密。
func TestConfigCenterSecretIsBoundToTenantAndKey(t *testing.T) {
	key := []byte("abcdefghijklmnopqrstuvwxyz012345")
	encrypted, err := sealConfigCenterValue(key, "tenant-a", "db.password", "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := openConfigCenterValue(key, "tenant-a", "db.password", encrypted)
	if err != nil || plain != "s3cret" {
		t.Fatalf("round trip failed: %q %v", plain, err)
	}
	if _, err := openConfigCenterValue(key, "tenant-b", "db.password", encrypted); err == nil {
		t.Fatal("a ciphertext copied to another tenant must not decrypt")
	}
	if _, err := openConfigCenterValue(key, "tenant-a", "api.token", encrypted); err == nil {
		t.Fatal("a ciphertext copied to another key must not decrypt")
	}
}

// 生产环境不能使用仓库配置文件里的默认密钥。
func TestConfigCenterKeyRejectsTheRepositoryDefaultInProduction(t *testing.T) {
	// GF_GMODE 写成 production 也是生产模式，不能借这种写法绕过默认密钥检查。
	for _, mode := range []string{"product", "production", "Production"} {
		if _, err := configCenterKeyForMode(mode, "12345678901234567890123456789012"); err == nil {
			t.Fatalf("the repository default key must be rejected in %s mode", mode)
		}
	}
	if _, err := configCenterKeyForMode("product", "abcdefghijklmnopqrstuvwxyz012345"); err != nil {
		t.Fatalf("a configured key must be accepted, got %v", err)
	}
	if _, err := configCenterKeyForMode("develop", "12345678901234567890123456789012"); err != nil {
		t.Fatalf("development may use the repository key, got %v", err)
	}
	if _, err := configCenterKeyForMode("develop", "short"); err == nil {
		t.Fatal("keys must be 16, 24 or 32 bytes")
	}
}
