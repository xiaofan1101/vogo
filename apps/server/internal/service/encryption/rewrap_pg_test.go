package encryption

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/envelope"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// useMasterKeys 放好两把本地主密钥并启用第一把，返回一个函数：换成第二把，返回换完后的配置（第一把进历史）。
func useMasterKeys(t *testing.T) (switchKey func() envelope.Settings) {
	t.Helper()
	ctx := platformRequest()
	keyA, fingerprintA, _ := envelope.GenerateLocalKey()
	keyB, fingerprintB, _ := envelope.GenerateLocalKey()
	placeLocalKey(t, keyA)
	placeLocalKey(t, keyB)
	previousVerify := VerifyOperator
	VerifyOperator = func(context.Context, string, string) error { return nil }
	envelope.SetLoader(loadSettings)
	reset := func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND key=$1", settingsKey)
		_, _ = g.Redis().Do(context.Background(), "DEL", rewrapStatusKey)
		_, _ = g.Redis().Do(context.Background(), "DEL", rewrapLockKey)
	}
	reset()
	t.Cleanup(func() {
		VerifyOperator = previousVerify
		envelope.SetLoader(nil)
		reset()
	})
	envelope.Invalidate()
	save := func(fingerprint string) {
		t.Helper()
		if err := Update(ctx, UpdateInput{Master: envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fingerprint},
			ReuseSeconds: 3600, MaxUses: 1000, CacheInitialSeconds: 600, CacheExtendSeconds: 60, CacheMaxAgeSeconds: 259200, CacheMaxEntries: 100}); err != nil {
			t.Fatal(err)
		}
	}
	save(fingerprintA)
	return func() envelope.Settings {
		t.Helper()
		save(fingerprintB)
		settings, err := loadSettings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return settings
	}
}

func sealFor(t *testing.T, tenant string, id int64, value string) string {
	t.Helper()
	sealed, err := envelope.EncryptText(platformRequest(), tenant, id, "rewrap_test", value)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

// 重新加密读出一行之后、写回之前，管理员保存了新密钥：新密钥必须留下，并且同样换成当前主密钥。
// 修复前写回只按主键更新，会用旧密钥盖掉刚保存的新密钥，没有任何提示。
func TestRewrapKeepsASecretSavedWhileItRunsPostgres(t *testing.T) {
	configureDB(t)
	switchKey := useMasterKeys(t)
	ctx := platformRequest()
	tenant := pgtest.NewTenant(t)
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.notification_channel WHERE tenant_id=$1", tenant)
	})
	textID, jsonID := snowflake.GenID(), snowflake.GenID()
	jsonValue := func(secret, note string) string {
		value, err := json.Marshal(map[string]any{"secret": sealFor(t, tenant, jsonID, secret), "note": note, "limit": 12345678901234567})
		if err != nil {
			t.Fatal(err)
		}
		return string(value)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.log_forward_target (id, tenant_id, name, kind, log_types, tenant_scope, settings, secret_ciphertext)
		VALUES ($1, $2, 'concurrent', 'http', '["operation"]', 'own', '{}', $3)`, textID, tenant, sealFor(t, tenant, textID, "old")); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.notification_channel (id, tenant_id, channel, settings)
		VALUES ($1, $2, 'email', $3)`, jsonID, tenant, jsonValue("old", "before")); err != nil {
		t.Fatal(err)
	}
	newText, newJSON := sealFor(t, tenant, textID, "new"), jsonValue("new", "after")
	settings := switchKey()
	current := settings.Current.Ref().String()

	for _, test := range []struct {
		field envelope.Field
		id    int64
		saved string
	}{
		{envelope.Field{Table: "shared.log_forward_target", Column: "secret_ciphertext", Key: "id"}, textID, newText},
		{envelope.Field{Table: "shared.notification_channel", Column: "settings", Key: "id", JSON: true}, jsonID, newJSON},
	} {
		status := &RewrapStatus{Remaining: map[string]int64{}}
		rewrapErr, err := pgtest.ContendWithHeldLocks(context.Background(), func(ctx context.Context, tx gdb.TX) error {
			_, err := tx.Exec(fmt.Sprintf("UPDATE %s SET %s=$1 WHERE tenant_id=$2 AND id=$3", test.field.Table, test.field.Column), test.saved, tenant, test.id)
			return err
		}, func() error {
			return rewrapTenantField(ctx, envelope.NewRewrapper(settings), test.field, tenant, status)
		})
		if err != nil || rewrapErr != nil {
			t.Fatalf("%s: hold=%v rewrap=%v", test.field.Table, err, rewrapErr)
		}

		stored, err := g.DB().GetValue(ctx, fmt.Sprintf("SELECT %s::text FROM %s WHERE tenant_id=$1 AND id=$2", test.field.Column, test.field.Table), tenant, test.id)
		if err != nil {
			t.Fatal(err)
		}
		sealed := stored.String()
		if test.field.JSON {
			var value map[string]any
			if err := json.Unmarshal([]byte(sealed), &value); err != nil {
				t.Fatal(err)
			}
			if value["note"] != "after" {
				t.Errorf("%s: the saved JSON was overwritten with the old one: note=%v", test.field.Table, value["note"])
			}
			sealed, _ = value["secret"].(string)
		}
		if plain, err := envelope.DecryptText(ctx, tenant, test.id, "rewrap_test", sealed); err != nil || plain != "new" {
			t.Errorf("%s: the secret saved during the rewrap = %q (%v), want new", test.field.Table, plain, err)
		}
		if refs, err := envelope.Inspect(sealed); err != nil || len(refs) != 1 || refs[0].String() != current {
			t.Errorf("%s: the newly saved secret must be rewrapped too, refs=%v (%v)", test.field.Table, refs, err)
		}
		if status.Rows != 1 || status.Rewrapped != 1 || status.Failed != 0 || len(status.Remaining) != 1 || status.Remaining[current] != 1 {
			t.Errorf("%s: each envelope must be counted once, got %+v", test.field.Table, status)
		}
	}
}

// 跑任务的 Server 进程退出后，进度一直记着「运行中」：锁已经没人持有时要按失败返回并写明原因，页面才能重新开始。
// 修复前页面上的按钮一直禁用，只能去 Redis 里手工清掉进度。
func TestInterruptedRewrapCanBeStartedAgainPostgres(t *testing.T) {
	configureDB(t)
	useMasterKeys(t)
	ctx := platformRequest()
	lock, err := acquireRewrapLock(ctx)
	if err != nil || lock == nil {
		t.Fatalf("acquire the free lock = %v, %v", lock, err)
	}
	saveRewrapStatus(ctx, &RewrapStatus{State: RewrapRunning, StartedAt: "2026-12-22T00:00:00Z"})
	if status, err := GetRewrapStatus(ctx); err != nil || status.State != RewrapRunning {
		t.Fatalf("a task whose lock is held is running, got %+v, %v", status, err)
	}
	if err := StartRewrap(ctx); errorKey(err) != "encryption.rewrap_running" {
		t.Fatalf("starting while a task runs = %v, want rewrap_running", err)
	}

	// 进程退出，锁到期。
	if _, err := g.Redis().Do(ctx, "DEL", rewrapLockKey); err != nil {
		t.Fatal(err)
	}

	status, err := GetRewrapStatus(ctx)
	if err != nil || status.State != RewrapFailed || status.LastError == "" {
		t.Fatalf("a task nobody runs any more must show as failed with a reason, got %+v, %v", status, err)
	}
	if err := StartRewrap(ctx); err != nil {
		t.Fatalf("starting again after an interruption = %v", err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if held, err := rewrapLockHeld(ctx); err != nil {
			t.Fatal(err)
		} else if !held {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the restarted task did not finish and release its lock")
		}
	}
	if status, err := GetRewrapStatus(ctx); err != nil || status.State != RewrapFinished {
		t.Fatalf("the restarted task must finish, got %+v, %v", status, err)
	}
}

// 任务跑多久锁就续多久，不看扫描进度：修复前扫描小表、等租户维护结束时都不续期，超过 120 秒锁就过期，能同时跑起两个任务。
func TestRewrapLockIsKeptUntilTheTaskEndsPostgres(t *testing.T) {
	configureDB(t)
	useMasterKeys(t)
	useShortRewrapLock(t)
	ctx := context.Background()
	lock, err := acquireRewrapLock(ctx)
	if err != nil || lock == nil {
		t.Fatalf("acquire the free lock = %v, %v", lock, err)
	}

	taskCtx, release := lock.keep(ctx)
	time.Sleep(2 * rewrapLockTTL)

	if other, err := acquireRewrapLock(ctx); err != nil || other != nil {
		t.Fatalf("the lock must stay held while the task runs, got %v, %v", other, err)
	}
	if taskCtx.Err() != nil {
		t.Fatal("a task that still holds its lock must go on")
	}
	release()
	if other, err := acquireRewrapLock(ctx); err != nil || other == nil {
		t.Fatalf("the lock must be free after the task ends, got %v, %v", other, err)
	}
}

// 锁已经被别的节点拿走时，原来的任务要停下，结束时也不能删掉别人的锁。
func TestRewrapStopsAfterLosingItsLockPostgres(t *testing.T) {
	configureDB(t)
	useMasterKeys(t)
	useShortRewrapLock(t)
	ctx := context.Background()
	lock, err := acquireRewrapLock(ctx)
	if err != nil || lock == nil {
		t.Fatalf("acquire the free lock = %v, %v", lock, err)
	}
	if _, err := g.Redis().Do(ctx, "SET", rewrapLockKey, "another-node", "EX", 60); err != nil {
		t.Fatal(err)
	}

	taskCtx, release := lock.keep(ctx)

	select {
	case <-taskCtx.Done():
	case <-time.After(2 * rewrapLockTTL):
		t.Fatal("a task that lost its lock must stop")
	}
	release()
	owner, err := g.Redis().Do(ctx, "GET", rewrapLockKey)
	if err != nil || owner.String() != "another-node" {
		t.Fatalf("the other node must keep its lock, got %q, %v", owner.String(), err)
	}
}

func useShortRewrapLock(t *testing.T) {
	t.Helper()
	previousTTL, previousInterval := rewrapLockTTL, rewrapLockRenewInterval
	rewrapLockTTL, rewrapLockRenewInterval = 400*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { rewrapLockTTL, rewrapLockRenewInterval = previousTTL, previousInterval })
}

// 刚换主密钥时先等其他 Server 节点都读到新配置再扫描；换了很久就不等，节点时钟不一致时也不会等得更久。
func TestRewrapWaitsForOtherNodesToSeeTheNewMasterKey(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	retired := func(offset time.Duration) envelope.Settings {
		return envelope.Settings{History: []envelope.MasterKeyConfig{{RetiredAt: now.Add(-time.Hour).Format(time.RFC3339)}, {RetiredAt: now.Add(offset).Format(time.RFC3339)}}}
	}
	for name, test := range map[string]struct {
		settings envelope.Settings
		want     time.Duration
	}{
		"从没换过":     {envelope.Settings{}, 0},
		"刚换 10 秒":  {retired(-10 * time.Second), rewrapSettleWait - 10*time.Second},
		"换了一小时":    {retired(-time.Hour), 0},
		"对方时钟快一小时": {retired(time.Hour), rewrapSettleWait},
	} {
		if got := settleWait(test.settings, now); got != test.want {
			t.Errorf("%s: wait = %s, want %s", name, got, test.want)
		}
	}
}
