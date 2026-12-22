package backup

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/library/tenancy"
)

func TestTenantBackupFileNameUsesSafeTenantIdTimestampAndUniqueJobId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		name, err := tenantBackupFileName("tenant_a", "12345", now)
		t.AssertNil(err)
		t.Assert(name, "tenant_a-20260517101112-12345.zip")
		other, err := tenantBackupFileName("tenant_a", "12346", now)
		t.AssertNil(err)
		t.AssertNE(name, other)

		_, err = tenantBackupFileName("../tenant", "12345", now)
		t.AssertNE(err, nil)
		_, err = tenantBackupFileName("tenant_a", "../backup", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupPathStaysUnderTenantDirectory(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		path, err := tenantBackupPath("/var/vogo/backups", "tenant_a", "12345", now)
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/tenant_a-20260517101112-12345.zip")

		_, err = tenantBackupPath("/var/vogo/backups", "bad/tenant", "12345", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupDownloadPathMustStayUnderRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		path, err := validateTenantBackupDownloadPath("/var/vogo/backups", "/var/vogo/backups/tenant_a/backup.zip")
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/backup.zip")

		_, err = validateTenantBackupDownloadPath("/var/vogo/backups", "/var/vogo/other/backup.zip")
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupObjectKeyIsTenantScoped(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		key, err := tenantBackupObjectKey("tenant_a", "/var/vogo/backups/tenant_a/tenant_a-20260517101112.zip")
		t.AssertNil(err)
		t.Assert(key, "tenant-backups/tenant_a/tenant_a-20260517101112.zip")

		_, err = tenantBackupObjectKey("../tenant", "/var/vogo/backups/tenant_a/backup.zip")
		t.AssertNE(err, nil)
	})
}

// 官网模板、首页 SEO 和板块都存在系统配置里，租户备份导出系统配置即可随恢复一起回来。
func TestTenantBackupCoversSiteSettings(t *testing.T) {
	if !tenancy.IsTenantScopedTable("sys_config") {
		t.Fatal("tenant backup must export sys_config so site template, SEO and sections survive restore")
	}
}
