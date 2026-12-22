package encryption

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/envelope"
)

func heldLocalKey(ctx context.Context, fingerprint string) (envelope.LocalKey, bool) {
	keys := envelope.ReloadLocalKeys(ctx)
	index := slices.IndexFunc(keys, func(key envelope.LocalKey) bool { return key.Fingerprint == fingerprint })
	if index < 0 {
		return envelope.LocalKey{}, false
	}
	return keys[index], true
}

// 生成的主密钥只写进处理请求的节点的主密钥目录（文件名是指纹加生成时间，权限 600），并登记指纹，别的节点才肯接收同步；
// 主密钥内容不返回给页面（GeneratedLocalKey 里没有这一项）。
func TestGeneratedLocalKeyStaysOnThisNodePostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	before := time.Now().UTC().Truncate(time.Second)
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", localKeysKey)
	})

	generated, err := GenerateLocalKey(ctx)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(envelope.LocalKeyDir(), generated.FileName)
	t.Cleanup(func() {
		_ = os.Remove(path)
		envelope.ReloadLocalKeys(context.Background())
	})

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 || generated.Dir != envelope.LocalKeyDir() {
		t.Fatalf("the key file must be in this node's key directory and readable only by the service account, got %o in %s", info.Mode().Perm(), generated.Dir)
	}
	if !strings.HasPrefix(generated.FileName, generated.Fingerprint+"-") || !strings.HasSuffix(generated.FileName, "Z.key") {
		t.Fatalf("the key file name must carry the fingerprint and the generation time, got %q", generated.FileName)
	}
	held, ok := heldLocalKey(ctx, generated.Fingerprint)
	if !ok || held.GeneratedAt.Before(before) || held.GeneratedAt.After(time.Now()) {
		t.Fatalf("this node must hold the generated key right away with the generation time from the file name, got %+v", held)
	}
	accepted, err := acceptedFingerprint(ctx, generated.Fingerprint)
	if err != nil || !accepted {
		t.Fatalf("a generated key must be registered so other nodes accept it, accepted=%v err=%v", accepted, err)
	}
}
