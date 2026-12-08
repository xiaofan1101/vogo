package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func tenantBackupWorkerFixture(t *testing.T) (context.Context, func(string) tenantBackupExportJob) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	raw, _ := json.Marshal(map[string]any{"tenant": map[string]any{"backup": map[string]any{"path": t.TempDir(), "driver": "local"}}})
	adapter, err := gcfg.NewAdapterContent(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
	// 平台租户不能导出备份，用一个带账号的普通租户。
	tenant := pgtest.NewTenant(t)
	// admin_user 有租户行级安全策略，应用角色必须在该租户上下文里写入和清理。
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.Exec(`INSERT INTO shared.admin_user (id,tenant_id,username,status,local_login_enabled) VALUES ($1,$2,'backup_admin',1,FALSE)`, snowflake.GenID(), tenant)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tenancy.Service().WithTenantContext(context.Background(), tenant, func(ctx context.Context, tx gdb.TX) error {
			_, err := tx.Exec("DELETE FROM shared.admin_user WHERE tenant_id=$1", tenant)
			return err
		}); err != nil {
			t.Errorf("cleanup backup fixture account: %v", err)
		}
	})
	return ctx, func(kind string) tenantBackupExportJob {
		t.Helper()
		job, err := (&sTenantBackup{}).createExportJob(ctx, tenantBackupExportOptions{tenantId: tenant, backupType: kind})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, err := pgmodel.Public(context.Background(), dao.TenantBackupRecord).Where(do.TenantBackupRecord{Id: job.id, TenantId: job.tenantId}).Delete()
			if err != nil {
				t.Error(err)
			}
		})
		return job
	}
}

func backupTestExpireLease(t *testing.T, ctx context.Context, job tenantBackupExportJob) {
	t.Helper()
	_, err := g.DB().Exec(ctx, `UPDATE public.tenant_backup_record SET lease_until=NOW()-INTERVAL '1 second'
		WHERE id=? AND tenant_id=? AND status='running' AND lease_token=?`, job.id, job.tenantId, job.lease)
	if err != nil {
		t.Fatal(err)
	}
}

func backupTestRecord(t *testing.T, ctx context.Context, job tenantBackupExportJob) entity.TenantBackupRecord {
	t.Helper()
	var row entity.TenantBackupRecord
	if err := pgmodel.Public(ctx, dao.TenantBackupRecord).Where(do.TenantBackupRecord{Id: job.id, TenantId: job.tenantId}).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestTenantBackupClaimRecoveryFencingPostgres(t *testing.T) {
	ctx, create := tenantBackupWorkerFixture(t)
	queued := create("manual")
	type claimed struct {
		job tenantBackupExportJob
		err error
	}
	start, replies := make(chan struct{}), make(chan claimed, 2)
	for range 2 {
		go func() {
			<-start
			job, err := (&sTenantBackup{}).claimExportJob(ctx, "", "")
			replies <- claimed{job, err}
		}()
	}
	close(start)
	var first tenantBackupExportJob
	winners := 0
	for range 2 {
		reply := <-replies
		if reply.err != nil {
			t.Fatal(reply.err)
		}
		if reply.job.id != "" {
			winners++
			first = reply.job
		}
	}
	if winners != 1 || first.id != queued.id || first.attempt != 1 {
		t.Fatalf("concurrent claim winners=%d job=%+v", winners, first)
	}
	if err := (&sTenantBackup{}).renewExportLease(ctx, first); err != nil {
		t.Fatal(err)
	}
	backupTestExpireLease(t, ctx, first)
	if err := (&sTenantBackup{}).renewExportLease(ctx, first); !errors.Is(err, errTenantBackupLeaseLost) {
		t.Fatalf("expired lease revived: %v", err)
	}
	// A new service instance simulates a restart: persisted state alone is enough.
	second, err := (&sTenantBackup{}).claimExportJob(ctx, "", "")
	if err != nil || second.id != first.id || second.attempt != 2 || second.lease == first.lease || second.path == first.path {
		t.Fatalf("recovery failed: %+v %v", second, err)
	}
	output := tenantBackupAttemptResult{size: 12, storage: tenantBackupStorageResult{Driver: "local", ObjectKey: second.path}}
	if err := (&sTenantBackup{}).finishExportJob(ctx, first, output, nil); !errors.Is(err, errTenantBackupLeaseLost) {
		t.Fatalf("stale worker published: %v", err)
	}
	foreign := second
	foreign.tenantId = "another-tenant"
	if err := (&sTenantBackup{}).finishExportJob(ctx, foreign, output, nil); !errors.Is(err, errTenantBackupLeaseLost) {
		t.Fatalf("foreign tenant acknowledged another tenant's backup: %v", err)
	}
	if err := (&sTenantBackup{}).finishExportJob(ctx, second, output, nil); err != nil {
		t.Fatal(err)
	}
	row := backupTestRecord(t, ctx, second)
	if row.Status != "success" || row.Path != second.path || row.LeaseToken != "" || row.LeaseUntil != nil || row.Attempts != 2 {
		t.Fatalf("invalid final state: %+v", row)
	}
	if next, err := (&sTenantBackup{}).claimExportJob(ctx, "", ""); err != nil || next.id != "" {
		t.Fatalf("completed backup was reclaimed: %+v %v", next, err)
	}
}

func TestTenantBackupRetryLimitAndArchiveOwnershipPostgres(t *testing.T) {
	ctx, create := tenantBackupWorkerFixture(t)
	manual := create("manual")
	worker := &sTenantBackup{}
	for attempt := 1; attempt <= tenantBackupMaxAttempts; attempt++ {
		job, err := worker.claimExportJob(ctx, "", "")
		if err != nil || job.id != manual.id || job.attempt != attempt {
			t.Fatalf("claim attempt %d: %+v %v", attempt, job, err)
		}
		if err := worker.finishExportJob(ctx, job, tenantBackupAttemptResult{}, errors.New("object store unavailable")); err != nil {
			t.Fatal(err)
		}
		row := backupTestRecord(t, ctx, job)
		if attempt < tenantBackupMaxAttempts {
			if row.Status != "queued" || row.NextAttemptAt == nil || !row.NextAttemptAt.Time.After(time.Now()) || row.FinishedAt != nil {
				t.Fatalf("retry not scheduled: %+v", row)
			}
			if next, err := worker.claimExportJob(ctx, "", ""); err != nil || next.id != "" {
				t.Fatalf("backoff ignored: %+v %v", next, err)
			}
			if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_backup_record SET next_attempt_at=NOW()-INTERVAL '1 second' WHERE id=? AND tenant_id=?`, job.id, job.tenantId); err != nil {
				t.Fatal(err)
			}
		} else if row.Status != "failed" || row.FinishedAt == nil {
			t.Fatalf("retry limit not terminal: %+v", row)
		}
	}
	exhausted := create("manual")
	if _, err := worker.claimExportJob(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_backup_record SET attempts=?, lease_until=NOW()-INTERVAL '1 second'
		WHERE id=? AND tenant_id=? AND status='running'`, tenantBackupMaxAttempts, exhausted.id, exhausted.tenantId); err != nil {
		t.Fatal(err)
	}
	if next, err := worker.claimExportJob(ctx, "", ""); err != nil || next.id != "" {
		t.Fatalf("exhausted interrupted job claimed again: %+v %v", next, err)
	}
	if row := backupTestRecord(t, ctx, exhausted); row.Status != "failed" || row.FinishedAt == nil {
		t.Fatalf("exhausted interrupted job not finalized: %+v", row)
	}
	archive := create("archive")
	if next, err := worker.claimExportJob(ctx, "", ""); err != nil || next.id != "" {
		t.Fatalf("background worker claimed archive: %+v %v", next, err)
	}
	if _, err := worker.claimExportJob(ctx, archive.id, "another-tenant"); !errors.Is(err, errTenantBackupLeaseLost) {
		t.Fatalf("foreign tenant archive claimed: %v", err)
	}
	job, err := worker.claimExportJob(ctx, archive.id, archive.tenantId)
	if err != nil {
		t.Fatal(err)
	}
	backupTestExpireLease(t, ctx, job)
	if next, err := worker.claimExportJob(ctx, "", ""); err != nil || next.id != "" {
		t.Fatalf("interrupted archive was resumed: %+v %v", next, err)
	}
	if row := backupTestRecord(t, ctx, job); row.Status != "failed" {
		t.Fatalf("interrupted archive remains unobservable: %+v", row)
	}
	unclaimedArchive := create("archive")
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_backup_record SET created_at=NOW()-INTERVAL '31 minutes'
		WHERE id=? AND tenant_id=? AND status='queued'`, unclaimedArchive.id, unclaimedArchive.tenantId); err != nil {
		t.Fatal(err)
	}
	if next, err := worker.claimExportJob(ctx, "", ""); err != nil || next.id != "" {
		t.Fatalf("unclaimed archive resumed in background: %+v %v", next, err)
	}
	if row := backupTestRecord(t, ctx, unclaimedArchive); row.Status != "failed" || row.FinishedAt == nil {
		t.Fatalf("unclaimed archive never finalized: %+v", row)
	}
}

func TestTenantBackupFinalizeFailureRecoversAndSnapshotIsCompletePostgres(t *testing.T) {
	ctx, create := tenantBackupWorkerFixture(t)
	// Under the application role, prove the fixture actually enforces RLS before
	// asking the background worker to establish the correct tenant context.
	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		bypass, err := tx.GetValue(`SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname=current_user`)
		if err != nil || bypass.Bool() {
			return err
		}
		if _, err := tx.Exec(`SELECT set_config('app.tenant_id', 'backup-other-test', true)`); err != nil {
			return err
		}
		count, err := tx.GetValue(`SELECT COUNT(*) FROM shared.admin_user WHERE tenant_id='default'`)
		if err == nil && count.Int() != 0 {
			return errors.New("fixture does not enforce tenant RLS")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	queued := create("manual")
	worker := &sTenantBackup{}
	first, err := worker.claimExportJob(ctx, "", "")
	if err != nil || first.id != queued.id {
		t.Fatalf("claim: %v", err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if err := worker.finishExportJob(canceled, first, tenantBackupAttemptResult{}, nil); err == nil {
		t.Fatal("failed acknowledgement was ignored")
	}
	backupTestExpireLease(t, ctx, first)
	recovered, err := (&sTenantBackup{}).claimExportJob(ctx, "", "")
	if err != nil || recovered.attempt != 2 {
		t.Fatalf("failed acknowledgement did not recover: %+v %v", recovered, err)
	}
	if _, err := worker.executeExportJob(ctx, recovered); err != nil {
		t.Fatal(err)
	}
	row := backupTestRecord(t, ctx, recovered)
	if row.Status != "success" || row.Size <= 0 {
		t.Fatalf("snapshot was not published: %+v", row)
	}
	raw, err := os.ReadFile(row.Path)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot tenantBackupSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	var users []struct {
		TenantID string `json:"tenant_id"`
	}
	if err := json.Unmarshal(snapshot.TenantTables["admin_user"], &users); err != nil {
		t.Fatal(err)
	}
	if snapshot.TenantId != recovered.tenantId || len(users) == 0 {
		t.Fatal("background snapshot lost tenant rows under RLS")
	}
	for _, user := range users {
		if user.TenantID != recovered.tenantId {
			t.Fatal("backup contains another tenant")
		}
	}
}

func TestTenantBackupRejectsAmbientTransactionPostgres(t *testing.T) {
	ctx, _ := tenantBackupWorkerFixture(t)
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		_, err := (&sTenantBackup{}).ExportArchive(ctx, "ambient_tenant", "must not start")
		if err == nil {
			return fmt.Errorf("backup ran inside an ambient transaction")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTenantBackupInvalidPathCannotBlockQueuePostgres(t *testing.T) {
	ctx, create := tenantBackupWorkerFixture(t)
	invalid := create("manual")
	valid := create("manual")
	outside := filepath.Join(t.TempDir(), "outside-backup-root.json")
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_backup_record SET path=?,created_at=NOW()-INTERVAL '1 minute'
		WHERE id=? AND tenant_id=? AND status='queued'`, outside, invalid.id, invalid.tenantId); err != nil {
		t.Fatal(err)
	}
	worker := &sTenantBackup{}
	if _, err := worker.claimExportJob(ctx, "", ""); err == nil {
		t.Fatal("invalid persisted backup path was accepted")
	}
	if row := backupTestRecord(t, ctx, invalid); row.Status != "failed" || row.FinishedAt == nil || row.Error == "" {
		t.Fatalf("invalid path remained claimable and blocked the queue: status=%s", row.Status)
	}
	if next, err := worker.claimExportJob(ctx, "", ""); err != nil || next.id != valid.id {
		t.Fatalf("valid job behind invalid path cannot be claimed: %+v %v", next, err)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("invalid path was unexpectedly written: %v", err)
	}
}
