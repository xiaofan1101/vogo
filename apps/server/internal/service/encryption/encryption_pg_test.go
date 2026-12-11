package encryption

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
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

	input := SaveInput{Master: envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: "0123456789abcdef"},
		ReuseSeconds: 3600, MaxUses: 1000, CacheInitialSeconds: 600, CacheExtendSeconds: 60, CacheMaxAgeSeconds: 259200, CacheMaxEntries: 100}
	if err := Save(ctx, input); errorKey(err) != "encryption.local_key_missing_on_node" {
		t.Fatalf("saving a fingerprint this node does not hold = %v", err)
	}
	input.Master.Fingerprint = fingerprintA
	if err := Save(ctx, input); err != nil {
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
	if err := Save(ctx, input); err != nil {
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
	input := SaveInput{Master: envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fingerprintA},
		ReuseSeconds: 3600, MaxUses: 1000, CacheInitialSeconds: 600, CacheExtendSeconds: 60, CacheMaxAgeSeconds: 259200, CacheMaxEntries: 100}
	if err := Save(ctx, input); err != nil {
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
	if err := Save(ctx, input); errorKey(err) != "encryption.signing_key_unavailable" {
		t.Fatalf("switching without reset = %v, want signing_key_unavailable", err)
	}
	input.ResetSigningKey = true
	if err := Save(ctx, input); err != nil {
		t.Fatalf("switching with reset = %v", err)
	}
	after, err := envelope.MAC(ctx, "test", "a")
	if err != nil || after == before {
		t.Fatalf("signing after reset = %q (%v), want a new value", after, err)
	}
	if status, _ := GetStatus(ctx); status.SigningKeyState != SigningKeyOK {
		t.Fatalf("status after reset = %q", status.SigningKeyState)
	}
	if err := Save(ctx, input); errorKey(err) != "encryption.signing_key_still_readable" {
		t.Fatalf("resetting a readable signing key = %v, want signing_key_still_readable", err)
	}
}
