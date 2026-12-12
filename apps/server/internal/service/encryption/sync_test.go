package encryption

import (
	"context"
	"crypto/mlkem"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/envelope"
	"vogo/internal/library/servernode"
	"vogo/internal/library/tenancy"
)

func newSyncKey(t *testing.T) (*mlkem.DecapsulationKey1024, string) {
	t.Helper()
	key, err := mlkem.GenerateKey1024()
	if err != nil {
		t.Fatal(err)
	}
	return key, base64.StdEncoding.EncodeToString(key.EncapsulationKey().Bytes())
}

// 发给一个进程的主密钥只有那个进程能解开，且只能用在这一次请求、这个进程、这个指纹上：
// 换成别的进程的私钥、改了归属或改了密文都解不开。
func TestSealedMasterKeyOpensOnlyForItsTarget(t *testing.T) {
	target, targetPublic := newSyncKey(t)
	other, _ := newSyncKey(t)
	master := []byte("0123456789abcdef0123456789abcdef")
	binding := syncBinding{RequestID: "request-1", NodeID: 2, InstanceID: "pod-2", Fingerprint: "0011223344556677"}

	sealed, err := sealForNode(targetPublic, master, binding)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := openForNode(target, sealed, binding)
	if err != nil || string(opened) != string(master) {
		t.Fatalf("the target must open its master key, err=%v", err)
	}

	if _, err := openForNode(other, sealed, binding); err == nil {
		t.Fatal("another process must not open a master key sealed for the target")
	}
	for _, changed := range []syncBinding{
		{RequestID: "request-2", NodeID: 2, InstanceID: "pod-2", Fingerprint: binding.Fingerprint},
		{RequestID: binding.RequestID, NodeID: 3, InstanceID: "pod-2", Fingerprint: binding.Fingerprint},
		{RequestID: binding.RequestID, NodeID: 2, InstanceID: "pod-3", Fingerprint: binding.Fingerprint},
		{RequestID: binding.RequestID, NodeID: 2, InstanceID: "pod-2", Fingerprint: "7766554433221100"},
	} {
		if _, err := openForNode(target, sealed, changed); err == nil {
			t.Fatalf("a sealed master key must not open under %+v", changed)
		}
	}
	tampered := sealed
	raw, _ := base64.StdEncoding.DecodeString(sealed.Ciphertext)
	raw[0] ^= 1
	tampered.Ciphertext = base64.StdEncoding.EncodeToString(raw)
	if _, err := openForNode(target, tampered, binding); err == nil {
		t.Fatal("a tampered sealed master key must not open")
	}
}

// 目标节点只接收登记过的主密钥（或当前、历史主密钥），解开后还要核对指纹：只能改 Redis 的人塞不进别的主密钥文件。
func TestNodeStoresOnlyRegisteredMasterKeysPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", localKeysKey)
	})
	private, err := syncPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	self := syncTarget{NodeID: 7, InstanceID: "pod-7"}
	deliver := func(encoded, fingerprint string) syncMessage {
		t.Helper()
		raw, _ := base64.StdEncoding.DecodeString(encoded)
		binding := syncBinding{RequestID: "request", NodeID: self.NodeID, InstanceID: self.InstanceID, Fingerprint: fingerprint}
		sealed, err := sealForNode(base64.StdEncoding.EncodeToString(private.EncapsulationKey().Bytes()), raw, binding)
		if err != nil {
			t.Fatal(err)
		}
		return syncMessage{RequestID: "request", Fingerprint: fingerprint, GeneratedAt: "2026-12-12T01:02:03Z", Sealed: &sealed}
	}
	unregistered, unregisteredFingerprint, _ := envelope.GenerateLocalKey()
	if status, reason := storeSyncedKey(ctx, deliver(unregistered, unregisteredFingerprint), self); status != SyncFailed || reason != syncReasonNotRegistered {
		t.Fatalf("an unregistered master key must be refused, got %s/%s", status, reason)
	}

	registered, registeredFingerprint, _ := envelope.GenerateLocalKey()
	if err := registerLocalKey(ctx, localKeyRecord{Fingerprint: registeredFingerprint, GeneratedAt: "2026-12-12T01:02:03Z"}, 1); err != nil {
		t.Fatal(err)
	}
	if status, reason := storeSyncedKey(ctx, deliver(unregistered, registeredFingerprint), self); status != SyncFailed || reason != syncReasonMismatch {
		t.Fatalf("key material that does not match the registered fingerprint must be refused, got %s/%s", status, reason)
	}

	status, reason := storeSyncedKey(ctx, deliver(registered, registeredFingerprint), self)
	path := filepath.Join(envelope.LocalKeyDir(), envelope.LocalKeyFileName(registeredFingerprint, time.Date(2026, 12, 12, 1, 2, 3, 0, time.UTC)))
	t.Cleanup(func() {
		_ = os.Remove(path)
		envelope.ReloadLocalKeys(context.Background())
	})
	if status != SyncSynced || reason != "" {
		t.Fatalf("a registered master key must be stored, got %s/%s", status, reason)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the synced key must keep its original file name, %v", err)
	}
	if status, _ := storeSyncedKey(ctx, deliver(registered, registeredFingerprint), self); status != SyncAlready {
		t.Fatalf("syncing a key the node already holds must be reported as already there, got %s", status)
	}
}

// onlineServerNode 在 Server 节点表里放一个在线节点，持有 fingerprints 里的本地主密钥。
func onlineServerNode(t *testing.T, nodeID int, name string, fingerprints ...string) {
	t.Helper()
	keys := make([]servernode.MasterKey, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		keys = append(keys, servernode.MasterKey{Fingerprint: fingerprint})
	}
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO public.server_node (node_id, instance_id, hostname, master_keys, lease_until)
		VALUES ($1, $2, $2, $3::jsonb, NOW() + interval '1 minute')
		ON CONFLICT (node_id) DO UPDATE SET instance_id=EXCLUDED.instance_id, hostname=EXCLUDED.hostname,
		master_keys=EXCLUDED.master_keys, lease_until=EXCLUDED.lease_until`, nodeID, name, mustJSON(t, keys)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.server_node WHERE node_id=$1", nodeID)
	})
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// 换成一把本地主密钥前，每个在线 Server 节点都要持有它：缺的节点列出来、拒绝切换，同步过去后才能换。
func TestSwitchingLocalKeyRequiresEveryOnlineNodePostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	key, fingerprint, _ := envelope.GenerateLocalKey()
	placeLocalKey(t, key)
	previousVerify := VerifyOperator
	VerifyOperator = func(context.Context, string, string) error { return nil }
	envelope.SetLoader(loadSettings)
	t.Cleanup(func() {
		VerifyOperator = previousVerify
		envelope.SetLoader(nil)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	})
	_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	onlineServerNode(t, 1020, "node-lacking-the-key")
	save := func() error {
		defaults := envelope.DefaultSettings()
		return Save(ctx, SaveInput{Master: envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fingerprint},
			ReuseSeconds: defaults.ReuseSeconds, MaxUses: defaults.MaxUses, CacheInitialSeconds: defaults.CacheInitialSeconds,
			CacheExtendSeconds: defaults.CacheExtendSeconds, CacheMaxAgeSeconds: defaults.CacheMaxAgeSeconds, CacheMaxEntries: defaults.CacheMaxEntries})
	}

	if err := save(); errorKey(err) != "encryption.local_key_missing_on_nodes" {
		t.Fatalf("switching to a key another online node lacks must be refused, got %v", err)
	}

	onlineServerNode(t, 1020, "node-lacking-the-key", fingerprint)
	if err := save(); err != nil {
		t.Fatalf("switching must pass once every online node holds the key: %v", err)
	}
}

// 本节点缺当前主密钥、别的在线节点有时，就绪检查不通过，负载均衡不再把请求发过来；全部节点都缺时不拦，否则后台也进不去。
func TestReadinessFailsOnlyWhenOtherNodesHoldTheMissingKeyPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	_, fingerprint, _ := envelope.GenerateLocalKey()
	current := envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fingerprint}
	settings := envelope.DefaultSettings()
	settings.Current = &current
	if err := tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		return saveSettingsTx(ctx, tx, settings, 1)
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	})

	onlineServerNode(t, 1021, "node-also-lacking-the-key")
	if err := MasterKeyReadiness(ctx); err != nil {
		t.Fatalf("when no node holds the current key, readiness must not block every node: %v", err)
	}

	onlineServerNode(t, 1022, "node-holding-the-key", fingerprint)
	if err := MasterKeyReadiness(ctx); err == nil {
		t.Fatal("a node lacking the current key that another online node holds must not be ready")
	}
}
