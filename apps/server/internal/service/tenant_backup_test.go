package service

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestTenantBackupFileNameUsesSafeTenantIdAndTimestamp(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		name, err := tenantBackupFileName("tenant_a", now)
		t.AssertNil(err)
		t.Assert(name, "tenant_a-20260517101112.json")

		_, err = tenantBackupFileName("../tenant", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupPathStaysUnderTenantDirectory(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		path, err := tenantBackupPath("/var/vogo/backups", "tenant_a", now)
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/tenant_a-20260517101112.json")

		_, err = tenantBackupPath("/var/vogo/backups", "bad/tenant", now)
		t.AssertNE(err, nil)
	})
}
