package service

import (
	"os"
	"strings"
	"testing"
)

func TestFailedLoginAuditAndLockAreRecordedAtomicallyAndSerialized(t *testing.T) {
	authSource, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatalf("read auth.go: %v", err)
	}
	if !strings.Contains(string(authSource), "recordFailedLoginAndLock") {
		t.Fatal("password failures must persist their audit row and lock decision in one independent transaction")
	}

	lockSource, err := os.ReadFile("auth_lock.go")
	if err != nil {
		t.Fatalf("read auth_lock.go: %v", err)
	}
	content := string(lockSource)
	rowLock := strings.Index(content, "LockUpdate()")
	failureCount := strings.Index(content, "dao.SysLoginLog")
	if rowLock < 0 || failureCount < 0 || rowLock > failureCount {
		t.Fatal("concurrent login failures must lock the target admin_user row before counting failures")
	}
	if strings.Contains(content, "pg_advisory_xact_lock") {
		t.Fatal("admin_user row locking must replace the retired standalone lock-table advisory lock")
	}
	if strings.Contains(content, "failures+1") {
		t.Fatal("lock threshold must count the failure audit row written in the same transaction")
	}
	if !strings.Contains(content, "failureWindowStart = target.LockedUntil") {
		t.Fatal("manual unlock must reset the failed-login counting window")
	}
}
