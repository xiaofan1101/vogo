package cron

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/test/processcheck"
)

func TestCronProcessKillPreservesQueueAndDoesNotReplayUnknownPostgres(t *testing.T) {
	processcheck.Require(t, processcheck.EnabledEnv)
	ctx, tenant, id, handler := newCronQueueFixture(t)
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `UPDATE sys_cron SET status=2,concurrent=true WHERE tenant_id=$1 AND id=$2`, tenant, id)
		return err
	})
	dir := t.TempDir()
	const first = "process-crash-request-0001"
	const second = "process-queued-request-0002"
	if err := NewCronService().RunNow(ctx, id, first); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"VOGO_CRON_PROCESS_TENANT": tenant, "VOGO_CRON_PROCESS_HANDLER": handler, "VOGO_CRON_PROCESS_DIR": dir, "VOGO_CRON_PROCESS_MODE": "hold"}
	crashed := processcheck.Start(t, "TestCronProcessWorker", "cron-crash", env)
	processcheck.WaitFile(t, filepath.Join(dir, "entered"))
	crashed.Kill(t)
	killedAt := time.Now()
	if err := NewCronService().RunNow(ctx, id, second); err != nil {
		t.Fatal(err)
	}
	env["VOGO_CRON_PROCESS_MODE"] = "complete"
	processcheck.Start(t, "TestCronProcessWorker", "cron-restarted-a", env)
	processcheck.Start(t, "TestCronProcessWorker", "cron-restarted-b", env)
	status := func(request string, want int) (bool, error) {
		matches := false
		err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			value, err := tx.Ctx(ctx).Raw(`SELECT status FROM sys_cron_log WHERE tenant_id=$1 AND request_id=$2`, tenant, "manual:"+request).Value()
			matches = value != nil && !value.IsNil() && value.Int() == want
			return err
		})
		return matches, err
	}
	processcheck.Wait(t, 10*time.Second, "queued job completed after restart", func() (bool, error) { return status(second, cronSucceeded) })
	if ok, err := status(first, cronRunning); err != nil || !ok {
		t.Fatalf("in-flight job changed before the natural lease expired: %v", err)
	}
	processcheck.Wait(t, 40*time.Second, "crashed job becomes unknown after natural lease expiry", func() (bool, error) { return status(first, cronUnknown) })
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2`, tenant, id).Value()
		if err == nil && value.Int() != 2 {
			t.Errorf("unexpected executions after restart: %d", value.Int())
		}
		return err
	})
	effects, err := os.ReadFile(filepath.Join(dir, "effects"))
	if err != nil || string(effects) != "xx" {
		t.Fatalf("side effects repeated or queued job lost: count=%d error=%v", len(effects), err)
	}
	t.Logf("process_fault cron: SIGKILL, two replacement processes, natural_lease_seconds=%d recovery_ms=%d side_effects=%d", cronLeaseSeconds, time.Since(killedAt).Milliseconds(), len(effects))
}

func TestCronProcessWorker(t *testing.T) {
	mode := os.Getenv("VOGO_CRON_PROCESS_MODE")
	if mode == "" {
		t.Skip("subprocess helper")
	}
	processcheck.Require(t, processcheck.EnabledEnv)
	tenant, dir := os.Getenv("VOGO_CRON_PROCESS_TENANT"), os.Getenv("VOGO_CRON_PROCESS_DIR")
	ctx, cancel := context.WithTimeout(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant}), 90*time.Second)
	defer cancel()
	engine := &CronEngineService{registry: map[string]CronFunc{}, slots: make(chan struct{}, cronWorkerLimit)}
	engine.Register(os.Getenv("VOGO_CRON_PROCESS_HANDLER"), func(ctx context.Context) error {
		file, err := os.OpenFile(filepath.Join(dir, "effects"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		_, err = file.WriteString("x")
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if mode == "hold" {
			if err := os.WriteFile(filepath.Join(dir, "entered"), []byte("ready"), 0o600); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	})
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := engine.tickTenant(ctx, tenant); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}
