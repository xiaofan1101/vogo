package encryption

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func configureDB(t *testing.T) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires isolated PostgreSQL")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
}

func platformRequest() context.Context {
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"}), 0)
	return ctx
}

func errorKey(err error) string {
	message, _ := inputerror.Message(err)
	return message.Key
}

// placeLocalKey 把一把本地主密钥写进本节点的主密钥目录（测试二进制里是临时目录，见 datadir.Root），返回文件路径；
// 测试结束时删掉文件并重新扫描。
func placeLocalKey(t *testing.T, encoded string) string {
	t.Helper()
	path, err := envelope.SaveLocalKey(encoded, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Remove(path)
		envelope.ReloadLocalKeys(context.Background())
	})
	return path
}

// dropLocalKey 删掉一把主密钥文件并立即重新扫描，模拟这台服务器上的主密钥丢失。
func dropLocalKey(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	envelope.ReloadLocalKeys(context.Background())
}

// 配置本地主密钥 → 加密 → 换成另一把（旧的进历史）→ 旧密文仍能解开 → 历史主密钥在重新加密前不能删 →
// 跑完重新加密后旧主密钥文件拿掉也能解开、历史主密钥可以删。
func TestMasterKeyChangeAndRewrapPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	keyA, fingerprintA, _ := envelope.GenerateLocalKey()
	keyB, fingerprintB, _ := envelope.GenerateLocalKey()
	fileA := placeLocalKey(t, keyA)
	placeLocalKey(t, keyB)
	previousVerify := VerifyOperator
	VerifyOperator = func(context.Context, string, string) error { return nil }
	envelope.SetLoader(loadSettings)
	marker := fmt.Sprintf("encryption.test.%d", snowflake.GenID())
	envelope.RegisterField(envelope.Field{Table: "shared.sys_config", Column: "value", JSON: true, Platform: true})
	t.Cleanup(func() {
		VerifyOperator = previousVerify
		envelope.SetLoader(nil)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key IN ($1, $2)", settingsKey, marker)
		_, _ = g.Redis().Do(context.Background(), "DEL", rewrapStatusKey, rewrapLockKey)
	})
	_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	_, _ = g.Redis().Do(ctx, "DEL", rewrapStatusKey, rewrapLockKey)
	envelope.Invalidate()
	if envelope.Configured(ctx) {
		t.Fatal("a fresh platform must start without a master key")
	}
	if _, err := envelope.EncryptText(ctx, consts.DefaultTenantId, 1, "test", "x"); !errors.Is(err, envelope.ErrMasterKeyMissing) {
		t.Fatalf("encrypt before configuring = %v, want ErrMasterKeyMissing", err)
	}

	input := UpdateInput{Master: envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: "0123456789abcdef"},
		ReuseSeconds: 3600, MaxUses: 1000, CacheInitialSeconds: 600, CacheExtendSeconds: 60, CacheMaxAgeSeconds: 259200, CacheMaxEntries: 100}
	if err := Update(ctx, input); errorKey(err) != "encryption.local_key_missing_on_node" {
		t.Fatalf("saving a fingerprint this node does not hold = %v", err)
	}
	input.Master.Fingerprint = fingerprintA
	if err := Update(ctx, input); err != nil {
		t.Fatal(err)
	}
	// 已删除、还能从回收站恢复的租户：它的密文也要被重新加密。
	deletedTenant := pgtest.NewTenant(t)
	targetID := snowflake.GenID()
	deletedSecret, err := envelope.EncryptText(ctx, deletedTenant, targetID, "log_forward_target", "tenant-secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.log_forward_target (id, tenant_id, name, kind, log_types, tenant_scope, settings, secret_ciphertext)
		VALUES ($1, $2, 'deleted', 'http', '["operation"]', 'own', '{}', $3)`, targetID, deletedTenant, deletedSecret); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET deleted_at = NOW() WHERE id = $1", deletedTenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE id=$1", targetID)
	})
	envelope.RegisterField(envelope.Field{Table: "shared.log_forward_target", Column: "secret_ciphertext"})
	sealed, err := envelope.EncryptText(ctx, consts.DefaultTenantId, 7, "test", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type)
		VALUES ($1, 'default', 'test', 'test', $2, $3, 'string')`, snowflake.GenID(), marker, sealed); err != nil {
		t.Fatal(err)
	}
	signingBefore, err := envelope.MAC(ctx, "test", "a")
	if err != nil {
		t.Fatal(err)
	}

	input.Master.Fingerprint = fingerprintB
	if err := Update(ctx, input); err != nil {
		t.Fatal(err)
	}
	settings, _ := loadSettings(ctx)
	if settings.Current.Fingerprint != fingerprintB || len(settings.History) != 1 || settings.History[0].Fingerprint != fingerprintA || settings.History[0].RetiredAt == "" {
		t.Fatalf("settings after the change = %+v", settings)
	}
	if plain, err := envelope.DecryptText(ctx, consts.DefaultTenantId, 7, "test", sealed); err != nil || plain != "secret" {
		t.Fatalf("old ciphertext after the change = %q, %v", plain, err)
	}
	if signingAfter, _ := envelope.MAC(ctx, "test", "a"); signingAfter != signingBefore {
		t.Fatal("changing the master key must not change the signing key")
	}
	refA := settings.History[0].Ref().String()
	if err := RemoveHistory(ctx, refA, "", ""); errorKey(err) != "encryption.history_in_use" {
		t.Fatalf("removing a history key before rewrap = %v, want history_in_use", err)
	}

	previousSettle := rewrapSettleWait
	rewrapSettleWait = 0
	t.Cleanup(func() { rewrapSettleWait = previousSettle })
	status := &RewrapStatus{State: RewrapRunning, StartedAt: "9999-01-01T00:00:00Z", Remaining: map[string]int64{}}
	runRewrap(ctx, settings, status)
	if status.State != RewrapFinished || status.Rewrapped == 0 || status.Remaining[refA] != 0 {
		t.Fatalf("rewrap status = %+v", status)
	}
	stored, err := g.DB().GetValue(ctx, "SELECT value FROM shared.sys_config WHERE tenant_id='default' AND key=$1", marker)
	if err != nil {
		t.Fatal(err)
	}
	dropLocalKey(t, fileA)
	envelope.Invalidate()
	if plain, err := envelope.DecryptText(ctx, consts.DefaultTenantId, 7, "test", stored.String()); err != nil || plain != "secret" {
		t.Fatalf("rewrapped ciphertext without key A = %q, %v", plain, err)
	}
	if !strings.HasPrefix(stored.String(), envelope.Prefix) || stored.String() == sealed {
		t.Fatal("the stored envelope must have been rewritten")
	}
	movedSecret, err := g.DB().GetValue(ctx, "SELECT secret_ciphertext FROM shared.log_forward_target WHERE id=$1", targetID)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := envelope.DecryptText(ctx, deletedTenant, targetID, "log_forward_target", movedSecret.String()); err != nil || plain != "tenant-secret" {
		t.Fatalf("a deleted tenant's ciphertext after rewrap without key A = %q, %v", plain, err)
	}
	if err := RemoveHistory(ctx, refA, "", ""); err != nil {
		t.Fatalf("removing the history key after rewrap = %v", err)
	}
}

// 重新加密按主键分段扫描、每批改写有上限：含信封的行分散在不同段里、一段里含信封的行比一批多、最后一段不满，
// 都要改写成用当前主密钥的信封；不含信封的行不动。
func TestRewrapScansTenantFieldInSegmentsPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	keyA, fingerprintA, _ := envelope.GenerateLocalKey()
	keyB, fingerprintB, _ := envelope.GenerateLocalKey()
	placeLocalKey(t, keyA)
	placeLocalKey(t, keyB)
	previousVerify := VerifyOperator
	VerifyOperator = func(context.Context, string, string) error { return nil }
	envelope.SetLoader(loadSettings)
	previousScanRows, previousBatch := rewrapScanRows, rewrapBatch
	rewrapScanRows, rewrapBatch = 3, 2
	tenant := pgtest.NewTenant(t)
	t.Cleanup(func() {
		VerifyOperator = previousVerify
		rewrapScanRows, rewrapBatch = previousScanRows, previousBatch
		envelope.SetLoader(nil)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	})
	_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	envelope.Invalidate()
	input := UpdateInput{Master: envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fingerprintA},
		ReuseSeconds: 3600, MaxUses: 1000, CacheInitialSeconds: 600, CacheExtendSeconds: 60, CacheMaxAgeSeconds: 259200, CacheMaxEntries: 100}
	if err := Update(ctx, input); err != nil {
		t.Fatal(err)
	}

	// 按编号从小到大：前三行含信封（一段 3 行、一批只改 2 行，第一段要分两批改），中间四行没有（占满第二段的后两行和
	// 第三段的前两行），最后一行含信封（第三段，之后再没有行）。
	withEnvelope := []bool{true, true, true, false, false, false, false, true}
	ids := make([]int64, len(withEnvelope))
	stored := make([]string, len(withEnvelope))
	for index, sealed := range withEnvelope {
		ids[index] = snowflake.GenID()
		stored[index] = fmt.Sprintf("plain-%d", index)
		if sealed {
			value, err := envelope.EncryptText(ctx, tenant, ids[index], "log_forward_target", stored[index])
			if err != nil {
				t.Fatal(err)
			}
			stored[index] = value
		}
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.log_forward_target (id, tenant_id, name, kind, log_types, tenant_scope, settings, secret_ciphertext)
			VALUES ($1, $2, $3, 'http', '["operation"]', 'own', '{}', $4)`, ids[index], tenant, fmt.Sprintf("segment-%d", index), stored[index]); err != nil {
			t.Fatal(err)
		}
	}
	input.Master.Fingerprint = fingerprintB
	if err := Update(ctx, input); err != nil {
		t.Fatal(err)
	}
	settings, err := loadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	current := settings.Current.Ref().String()

	status := &RewrapStatus{Remaining: map[string]int64{}}
	field := envelope.Field{Table: "shared.log_forward_target", Column: "secret_ciphertext", Key: "id"}
	if err := rewrapTenantField(ctx, envelope.NewRewrapper(settings), field, tenant, status); err != nil {
		t.Fatal(err)
	}
	if status.Rows != 4 || status.Rewrapped != 4 || status.Failed != 0 || len(status.Remaining) != 1 || status.Remaining[current] != 4 {
		t.Fatalf("rewrap status = %+v, want 4 envelopes rewrapped to %s", status, current)
	}
	for index, id := range ids {
		value, err := g.DB().GetValue(ctx, "SELECT secret_ciphertext FROM shared.log_forward_target WHERE tenant_id=$1 AND id=$2", tenant, id)
		if err != nil {
			t.Fatal(err)
		}
		if !withEnvelope[index] {
			if value.String() != stored[index] {
				t.Errorf("row %d without an envelope changed to %q", index, value.String())
			}
			continue
		}
		refs, err := envelope.Inspect(value.String())
		if err != nil || len(refs) != 1 || refs[0].String() != current || value.String() == stored[index] {
			t.Errorf("row %d: envelope refs %v (%v), want rewrapped to %s", index, refs, err, current)
		}
		if plain, err := envelope.DecryptText(ctx, tenant, id, "log_forward_target", value.String()); err != nil || plain != fmt.Sprintf("plain-%d", index) {
			t.Errorf("row %d decrypts to %q, %v", index, plain, err)
		}
	}
}

// 原主密钥丢失（文件没了、进程重启）：状态显示签名密钥解不开；换新主密钥时不选重置会被拒绝，
// 选了重置才生成新签名密钥（签名结果随之改变）；签名密钥能解开时不允许重置。
func TestSigningKeyResetAfterMasterKeyLossPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	keyA, fingerprintA, _ := envelope.GenerateLocalKey()
	keyB, fingerprintB, _ := envelope.GenerateLocalKey()
	fileA := placeLocalKey(t, keyA)
	placeLocalKey(t, keyB)
	previousVerify := VerifyOperator
	VerifyOperator = func(context.Context, string, string) error { return nil }
	envelope.SetLoader(loadSettings)
	t.Cleanup(func() {
		VerifyOperator = previousVerify
		envelope.SetLoader(nil)
		envelope.ResetCaches()
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	})
	_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	envelope.ResetCaches()
	input := UpdateInput{Master: envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fingerprintA},
		ReuseSeconds: 3600, MaxUses: 1000, CacheInitialSeconds: 600, CacheExtendSeconds: 60, CacheMaxAgeSeconds: 259200, CacheMaxEntries: 100}
	if err := Update(ctx, input); err != nil {
		t.Fatal(err)
	}
	before, err := envelope.MAC(ctx, "test", "a")
	if err != nil {
		t.Fatal(err)
	}

	dropLocalKey(t, fileA)
	envelope.ResetCaches()
	status, err := GetStatus(ctx)
	if err != nil || status.SigningKeyState != SigningKeyUnreadable {
		t.Fatalf("status after losing key A = %q, %v", status.SigningKeyState, err)
	}
	input.Master.Fingerprint = fingerprintB
	if err := Update(ctx, input); errorKey(err) != "encryption.signing_key_unavailable" {
		t.Fatalf("switching without reset = %v, want signing_key_unavailable", err)
	}
	input.ResetSigningKey = true
	if err := Update(ctx, input); err != nil {
		t.Fatalf("switching with reset = %v", err)
	}
	after, err := envelope.MAC(ctx, "test", "a")
	if err != nil || after == before {
		t.Fatalf("signing after reset = %q (%v), want a new value", after, err)
	}
	if status, _ := GetStatus(ctx); status.SigningKeyState != SigningKeyOK {
		t.Fatalf("status after reset = %q", status.SigningKeyState)
	}
	if err := Update(ctx, input); errorKey(err) != "encryption.signing_key_still_readable" {
		t.Fatalf("resetting a readable signing key = %v, want signing_key_still_readable", err)
	}
}

// 两个人几乎同时保存加密配置：后保存的人手里是旧快照，写回会冲掉先保存的主密钥，必须被拒绝，库里保留先保存的内容。
func TestSaveSettingsRejectsStaleSnapshotPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	cleanup := func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
	}
	cleanup()
	t.Cleanup(cleanup)
	stale, err := loadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, second := stale, stale
	first.ReuseSeconds, second.ReuseSeconds = 111, 222
	save := func(before, after envelope.Settings) error {
		return tenancy.WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			return saveSettingsIfUnchangedTx(ctx, tx, before, after, 1)
		})
	}
	if err := save(stale, first); err != nil {
		t.Fatal(err)
	}
	if err := save(stale, second); errorKey(err) != "encryption.settings_changed" {
		t.Fatalf("saving over a stale snapshot = %v, want encryption.settings_changed", err)
	}
	saved, err := loadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ReuseSeconds != 111 {
		t.Fatalf("saved reuse seconds = %d, want the first save (111) to survive", saved.ReuseSeconds)
	}
	if err := save(saved, second); err != nil {
		t.Fatalf("saving over the current snapshot = %v", err)
	}
}
