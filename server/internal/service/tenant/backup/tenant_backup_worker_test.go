package backup

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestTenantBackupAttemptArtifactsCannotOverwriteAnotherAttempt(t *testing.T) {
	base := filepath.Join(t.TempDir(), "tenant", "123.zip")
	first, err := tenantBackupAttemptPath(base, "123", 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	second, err := tenantBackupAttemptPath(base, "123", 2, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || filepath.Dir(first) != filepath.Dir(base) {
		t.Fatal("attempt paths must be isolated within the tenant directory")
	}
	write := func(path, content string) error {
		_, err := writeBackupArchiveFile(context.Background(), path, time.Now(), func(archive *backupArchiveWriter) error {
			return archive.writeEntry("content.txt", []byte(content))
		})
		return err
	}
	if err = write(first, "first snapshot"); err != nil {
		t.Fatal(err)
	}
	if err = write(first, "stale overwrite"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing artifact must not be overwritten: %v", err)
	}
	if err = write(second, "second snapshot"); err != nil {
		t.Fatal(err)
	}
	if data := readZipEntry(t, first, "content.txt"); data != "first snapshot" {
		t.Fatalf("stale attempt changed another artifact: %q", data)
	}
	// 写到一半出错的尝试不留半成品。
	failed := filepath.Join(filepath.Dir(base), "failed.zip")
	if _, err = writeBackupArchiveFile(context.Background(), failed, time.Now(), func(*backupArchiveWriter) error { return errors.New("snapshot failed") }); err == nil {
		t.Fatal("a failed attempt must report its error")
	}
	if _, err := os.Stat(failed); !os.IsNotExist(err) {
		t.Fatalf("a failed attempt must remove its partial file: %v", err)
	}
	if _, err = tenantBackupAttemptPath(base, "../escape", 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err == nil {
		t.Fatal("invalid job id accepted")
	}
}

func TestTenantBackupLostLeaseCancelsExport(t *testing.T) {
	lost := errors.New("lease lost")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := withTenantBackupLease(ctx, time.Millisecond, func(context.Context) error { return lost }, func(ctx context.Context) (tenantBackupAttemptResult, error) {
		<-ctx.Done()
		return tenantBackupAttemptResult{}, ctx.Err()
	})
	if !errors.Is(err, lost) {
		t.Fatalf("lease failure must propagate instead of publishing success: %v", err)
	}
}

func TestTenantBackupWorkFailureAndShutdownRemainObservable(t *testing.T) {
	want := errors.New("snapshot unavailable")
	_, err := withTenantBackupLease(context.Background(), time.Hour, func(context.Context) error { return nil }, func(context.Context) (tenantBackupAttemptResult, error) { return tenantBackupAttemptResult{}, want })
	if !errors.Is(err, want) {
		t.Fatalf("work error disappeared: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = withTenantBackupLease(ctx, time.Hour, func(context.Context) error { return nil }, func(ctx context.Context) (tenantBackupAttemptResult, error) {
		return tenantBackupAttemptResult{}, ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown cancellation disappeared: %v", err)
	}
}

func readZipEntry(t *testing.T, path, name string) string {
	t.Helper()
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	stream, err := archive.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	data, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 卡死检测：进展超过 tenantBackupStallTimeout 没有更新时取消这次尝试，报 errTenantBackupStalled；一直有进展时不打断。
func TestTenantBackupStallCancelsOnlyStuckWork(t *testing.T) {
	// 虚拟时间按租约和心跳推进，避免机器繁忙时把调度延迟当作任务卡死。
	synctest.Test(t, func(t *testing.T) {
		const interval = tenantBackupStallTimeout / 4
		renew := func(context.Context) error { return nil }

		start := time.Now()
		stuck := withBackupHeartbeat(context.Background(), newBackupHeartbeat())
		_, err := withTenantBackupLease(stuck, interval, renew, func(ctx context.Context) (tenantBackupAttemptResult, error) {
			<-ctx.Done()
			return tenantBackupAttemptResult{}, ctx.Err()
		})
		if !errors.Is(err, errTenantBackupStalled) {
			t.Fatalf("work without progress must be cancelled as stalled, got %v", err)
		}

		if elapsed := time.Since(start); elapsed <= tenantBackupStallTimeout || elapsed > tenantBackupStallTimeout+interval {
			t.Fatalf("stalled work was cancelled after %s", elapsed)
		}

		progress := newBackupHeartbeat()
		busy := withBackupHeartbeat(context.Background(), progress)
		_, err = withTenantBackupLease(busy, interval, renew, func(ctx context.Context) (tenantBackupAttemptResult, error) {
			for deadline := time.Now().Add(2 * tenantBackupStallTimeout); time.Now().Before(deadline); {
				progress.mark()
				time.Sleep(interval / 2)
			}
			return tenantBackupAttemptResult{}, ctx.Err()
		})
		if err != nil {
			t.Fatalf("work that keeps making progress must not be cancelled, got %v", err)
		}
	})
}
