package encryption

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"vogo/internal/security/envelope"
)

func heldLocalKey(ctx context.Context, fingerprint string) (envelope.LocalKey, bool) {
	keys := envelope.ReloadLocalKeys(ctx)
	index := slices.IndexFunc(keys, func(key envelope.LocalKey) bool { return key.Fingerprint == fingerprint })
	if index < 0 {
		return envelope.LocalKey{}, false
	}
	return keys[index], true
}

// 开发环境生成的主密钥直接写进本节点的主密钥目录（文件名是指纹加生成时间，权限 600），生成后马上能选用。
func TestGeneratedLocalKeyIsSavedOutsideProduct(t *testing.T) {
	ctx := context.Background()
	before := time.Now().UTC().Truncate(time.Second)

	generated, err := generateLocalKey(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(envelope.LocalKeyDir(), generated.FileName)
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
	if !strings.HasPrefix(generated.FileName, generated.Fingerprint+"-") || !strings.HasSuffix(generated.FileName, "Z.key") {
		t.Fatalf("the key file name must carry the fingerprint and the generation time, got %q", generated.FileName)
	}
	held, ok := heldLocalKey(ctx, generated.Fingerprint)
	if !ok {
		t.Fatal("this node must hold the generated key right away")
	}
	if held.GeneratedAt.Before(before) || held.GeneratedAt.After(time.Now()) {
		t.Fatalf("the generation time must come from the file name, got %v (generated after %v)", held.GeneratedAt, before)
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
	if !strings.HasPrefix(generated.FileName, generated.Fingerprint+"-") {
		t.Fatalf("operators must be told a file name carrying the generation time, got %q", generated.FileName)
	}
	if _, err := os.Stat(filepath.Join(generated.Dir, generated.FileName)); !os.IsNotExist(err) {
		t.Fatalf("a key generated in production must not be written to disk, stat err=%v", err)
	}
	if _, held := heldLocalKey(ctx, generated.Fingerprint); held {
		t.Fatal("this node must not hold a key generated in production until operators place it")
	}
}
