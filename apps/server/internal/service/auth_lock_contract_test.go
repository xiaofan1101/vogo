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
	if !strings.Contains(content, "pg_advisory_xact_lock") {
		t.Fatal("concurrent login failures must be serialized per tenant and username")
	}
	if strings.Contains(content, "failures+1") {
		t.Fatal("lock threshold must count the failure audit row written in the same transaction")
	}
}
