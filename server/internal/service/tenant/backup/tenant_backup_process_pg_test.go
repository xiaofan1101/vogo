package backup

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/datadir"
	"vogo/internal/test/processcheck"
)

func TestTenantBackupProcessKillAfterFileBeforeCommitPostgres(t *testing.T) {
	processcheck.Require(t, processcheck.EnabledEnv)
	ctx, create := tenantBackupWorkerFixture(t)
	queued := create("manual")
	dir := t.TempDir()
	env := map[string]string{"VOGO_BACKUP_PROCESS_DIR": dir, "VOGO_BACKUP_PROCESS_ROOT": datadir.Root(), "VOGO_BACKUP_PROCESS_MODE": "controlled"}
	crashed := processcheck.Start(t, "TestTenantBackupProcessWorker", "backup-crash", env)
	processcheck.WaitFile(t, filepath.Join(dir, "exported"))
	first := backupTestRecord(t, ctx, queued)
	if first.Status != "running" || first.Attempts != 1 {
		t.Fatal("first process did not persist its claim")
	}
	// 分表备份每写一个断点都会更新同一行。等真实文件写完再锁，只阻塞最终确认。
	lock, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := lock.GetValue(`SELECT id FROM public.tenant_backup_record WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, queued.tenantId, queued.id); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "continue"), []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	processcheck.Wait(t, 15*time.Second, "real export finished and acknowledgement is blocked", func() (bool, error) {
		if _, err := os.Stat(first.Path); os.IsNotExist(err) {
			return false, nil
		}
		archive, err := openBackupArchive(first.Path, queued.tenantId)
		if err != nil {
			return false, err
		}
		_ = archive.Close()
		value, err := g.DB().GetValue(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname=current_database() AND application_name=$1 AND wait_event_type='Lock'`, "backup-crash")
		return err == nil && value.Int() > 0, err
	})
	raw, err := os.ReadFile(first.Path)
	if err != nil {
		t.Fatal(err)
	}
	before := sha256.Sum256(raw)
	crashed.Kill(t)
	killedAt := time.Now()
	if err := lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	env["VOGO_BACKUP_PROCESS_MODE"] = "worker"
	processcheck.Start(t, "TestTenantBackupProcessWorker", "backup-restarted-a", env)
	processcheck.Start(t, "TestTenantBackupProcessWorker", "backup-restarted-b", env)
	processcheck.Wait(t, 40*time.Second, "backup recovered after natural lease expiry", func() (bool, error) {
		return backupTestRecord(t, ctx, queued).Status == "success", nil
	})
	final := backupTestRecord(t, ctx, queued)
	if final.Attempts != 2 || final.Path == first.Path || final.LeaseToken != "" || final.LeaseUntil != nil {
		t.Fatal("recovery did not publish exactly one fresh attempt")
	}
	old, err := os.ReadFile(first.Path)
	if err != nil || sha256.Sum256(old) != before {
		t.Fatal("replacement worker changed or removed the crashed attempt's artifact")
	}
	complete, err := os.ReadFile(final.Path)
	if err != nil || int64(len(complete)) != final.Size {
		t.Fatal("recovered archive is missing or its recorded size is wrong")
	}
	archive, err := openBackupArchive(final.Path, queued.tenantId)
	if err != nil {
		t.Fatalf("recovered archive is incomplete or belongs to another tenant: %v", err)
	}
	defer archive.Close()
	if len(archive.manifest.Tables) == 0 {
		t.Fatal("recovered archive lists no tables")
	}
	t.Logf("process_fault backup: SIGKILL after file sync before state commit, two replacement processes, natural_lease_seconds=30 recovery_ms=%d attempts=%d archive_bytes=%d", time.Since(killedAt).Milliseconds(), final.Attempts, len(complete))
}

func TestTenantBackupProcessWorker(t *testing.T) {
	mode := os.Getenv("VOGO_BACKUP_PROCESS_MODE")
	if mode == "" {
		t.Skip("subprocess helper")
	}
	processcheck.Require(t, processcheck.EnabledEnv)
	dir := os.Getenv("VOGO_BACKUP_PROCESS_DIR")
	// 子进程沿用父进程的数据目录，备份文件写在同一个 backups/ 下；配置用空配置，不读本地配置文件。
	datadir.UseRootForTest(os.Getenv("VOGO_BACKUP_PROCESS_ROOT"))
	adapter, err := gcfg.NewAdapterContent("{}")
	if err != nil {
		t.Fatal(err)
	}
	g.Cfg().SetAdapter(adapter)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	worker := &TenantBackupService{}
	if mode == "controlled" {
		job, err := worker.claimExportJob(ctx)
		if err != nil || job.id == "" {
			t.Fatalf("claim backup: %v", err)
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: job.tenantId})
		size, err := worker.writeExportArtifact(ctx, job, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		storage, err := syncTenantBackupObject(ctx, job.tenantId, job.path, job.storageConfigId)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "exported"), []byte("ready"), 0o600); err != nil {
			t.Fatal(err)
		}
		processcheck.WaitFile(t, filepath.Join(dir, "continue"))
		if err := worker.finishExportJob(ctx, job, tenantBackupAttemptResult{size: size, storage: storage}, nil); err != nil {
			t.Fatal(err)
		}
		return
	}
	worker.exportWorker(ctx)
}
