package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTenantBackupAttemptArtifactsCannotOverwriteAnotherAttempt(t *testing.T) {
	base := filepath.Join(t.TempDir(), "tenant", "123.json")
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
	if _, err = writeTenantBackupFile(context.Background(), first, []byte("first snapshot")); err != nil {
		t.Fatal(err)
	}
	if _, err = writeTenantBackupFile(context.Background(), first, []byte("stale overwrite")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing artifact must not be overwritten: %v", err)
	}
	if _, err = writeTenantBackupFile(context.Background(), second, []byte("second snapshot")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(first)
	if err != nil || string(data) != "first snapshot" {
		t.Fatalf("stale attempt changed another artifact: %q %v", data, err)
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
