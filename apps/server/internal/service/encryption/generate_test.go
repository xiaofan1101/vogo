package encryption

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vogo/internal/security/envelope"
)

func holdsLocalKey(ctx context.Context, fingerprint string) bool {
	return slices.ContainsFunc(envelope.ReloadLocalKeys(ctx), func(key envelope.LocalKey) bool {
		return key.Fingerprint == fingerprint
	})
}

// 开发环境生成的主密钥直接写进本节点的主密钥目录（文件名是指纹，权限 600），生成后马上能选用。
func TestGeneratedLocalKeyIsSavedOutsideProduct(t *testing.T) {
	ctx := context.Background()

	generated, err := generateLocalKey(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(envelope.LocalKeyDir(), generated.Fingerprint+".key")
	t.Cleanup(func() {
		_ = os.Remove(path)
		envelope.ReloadLocalKeys(ctx)
	})

	if !generated.Saved || generated.Dir != envelope.LocalKeyDir() || generated.Key == "" {
		t.Fatalf("a key generated outside production must be saved into this node's key directory, got %+v", generated)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the key file must be readable only by the service account, got %o", info.Mode().Perm())
	}
	content, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(content)) != generated.Key {
		t.Fatalf("the key file must hold the generated key, err=%v", err)
	}
	if !holdsLocalKey(ctx, generated.Fingerprint) {
		t.Fatal("this node must hold the generated key right away")
	}
}

// 生产环境生成的主密钥只返回一次，由运维放到每台服务器，不写进本节点的目录。
func TestGeneratedLocalKeyIsOnlyReturnedInProduct(t *testing.T) {
	ctx := context.Background()

	generated, err := generateLocalKey(ctx, true)
	if err != nil {
		t.Fatal(err)
	}

	if generated.Saved || generated.Key == "" || generated.Dir != envelope.LocalKeyDir() {
		t.Fatalf("a key generated in production must only be returned, got saved=%v dir=%q", generated.Saved, generated.Dir)
	}
	if _, err := os.Stat(filepath.Join(generated.Dir, generated.Fingerprint+".key")); !os.IsNotExist(err) {
		t.Fatalf("a key generated in production must not be written to disk, stat err=%v", err)
	}
	if holdsLocalKey(ctx, generated.Fingerprint) {
		t.Fatal("this node must not hold a key generated in production until operators place it")
	}
}
