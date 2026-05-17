package service

import (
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
