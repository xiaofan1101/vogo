package service

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestTenantMigrationVersionFromFilename(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		version, ok := tenantMigrationVersionFromFilename("000012_add_invoice_table.up.sql")
		t.Assert(ok, true)
		t.Assert(version, "000012")

		_, ok = tenantMigrationVersionFromFilename("000012_add_invoice_table.down.sql")
		t.Assert(ok, false)

		_, ok = tenantMigrationVersionFromFilename("add_invoice_table.up.sql")
		t.Assert(ok, false)
	})
}

func TestTenantMigrationRenderSQL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sql, err := renderTenantMigrationSQL("tenant_acme_01", "CREATE TABLE {{schema}}.orders (id BIGINT); SET search_path TO {{schema}}, public;")
		t.AssertNil(err)
		t.Assert(sql, "CREATE TABLE tenant_acme_01.orders (id BIGINT); SET search_path TO tenant_acme_01, public;")

		_, err = renderTenantMigrationSQL("bad;drop", "SELECT 1")
		t.AssertNE(err, nil)
	})
}

func TestTenantMigrationPendingFiles(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		files := []tenantMigrationFile{
			{Version: "000001", Path: "000001_baseline.up.sql"},
			{Version: "000002", Path: "000002_add_table.up.sql"},
			{Version: "000010", Path: "000010_add_index.up.sql"},
		}

		pending := pendingTenantMigrationFiles(files, "")
		t.Assert(len(pending), 3)
		t.Assert(pending[0].Version, "000001")

		pending = pendingTenantMigrationFiles(files, "000001")
		t.Assert(len(pending), 2)
		t.Assert(pending[0].Version, "000002")

		pending = pendingTenantMigrationFiles(files, "000010")
		t.Assert(len(pending), 0)
	})
}

func TestSharedCompatibilityStatementsIncludeForcePasswordColumn(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		found := false
		for _, statement := range sharedCompatibilityStatements {
			if strings.Contains(statement, "shared.admin_user") &&
				strings.Contains(statement, "ADD COLUMN IF NOT EXISTS must_change_password") {
				found = true
				break
			}
		}
		t.Assert(found, true)
	})
}

func TestSharedCompatibilityStatementsPromoteAdminAsDefaultSuperUser(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		joined := strings.Join(sharedCompatibilityStatements, "\n")

		t.Assert(strings.Contains(joined, "username = 'admin'"), true)
		t.Assert(strings.Contains(joined, "username = 'vben'"), true)
		t.Assert(strings.Contains(joined, "username || '_legacy_' || id"), true)
	})
}

func TestSharedCompatibilityStatementsGrantSuperRoleAllDefaultMenus(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		joined := strings.Join(sharedCompatibilityStatements, "\n")

		t.Assert(strings.Contains(joined, "shared.admin_role_menu"), true)
		t.Assert(strings.Contains(joined, "shared.admin_menu"), true)
		t.Assert(strings.Contains(joined, "role_id, menu_id"), true)
		t.Assert(strings.Contains(joined, "900000000000 + m.id"), true)
	})
}
