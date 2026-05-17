package integration

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)

const (
	integrationDsnEnv   = "VOGO_PG_INTEGRATION_DSN"
	integrationResetEnv = "VOGO_PG_INTEGRATION_RESET"
)

func TestPostgresSharedRLSIsolation(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	execSQL(t, db, `
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES
			('tenant_it_a', 'Tenant A', 'shared', 'shared', 1),
			('tenant_it_b', 'Tenant B', 'shared', 'shared', 1)
		ON CONFLICT (id) DO NOTHING;
	`)
	insertTenantUser(t, db, "tenant_it_a", 900001, "alice")
	insertTenantUser(t, db, "tenant_it_b", 900002, "bob")

	assertVisibleUsers(t, db, "tenant_it_a", []string{"alice"})
	assertVisibleUsers(t, db, "tenant_it_b", []string{"bob"})

	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM shared.admin_user WHERE username IN ('alice', 'bob')`).Scan(&count)
	if err != nil {
		t.Fatalf("query without tenant context failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected RLS to hide tenant rows without app.tenant_id, got %d rows", count)
	}
}

func TestPostgresIsolatedSearchPathUsesTenantSchema(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	execSQL(t, db, `
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES ('tenant_it_iso', 'Tenant Isolated', 'isolated', 'tenant_it_iso', 1)
		ON CONFLICT (id) DO NOTHING;

		CREATE SCHEMA IF NOT EXISTS tenant_it_iso;
		CREATE TABLE IF NOT EXISTS tenant_it_iso.admin_user (LIKE shared.admin_user INCLUDING ALL);
	`)
	insertTenantUser(t, db, "tenant_it_iso", 910001, "shared_user")
	execInTenantScope(t, db, "tenant_it_iso", "tenant_it_iso", `
		INSERT INTO admin_user (id, tenant_id, username, password, real_name, status)
		VALUES (910002, 'tenant_it_iso', 'isolated_user', 'x', 'Isolated User', 1);
	`)

	assertSearchPathUsers(t, db, "shared", "tenant_it_iso", []string{"shared_user"})
	assertSearchPathUsers(t, db, "tenant_it_iso", "tenant_it_iso", []string{"isolated_user"})
}

func TestPostgresSharedTablesForceRLS(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	rows, err := db.Query(`
		SELECT n.nspname || '.' || c.relname
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'shared'
		   AND c.relkind = 'r'
		   AND c.relrowsecurity = true
		   AND c.relforcerowsecurity = false
		 ORDER BY 1
	`)
	if err != nil {
		t.Fatalf("query force rls tables failed: %v", err)
	}
	defer rows.Close()

	var notForced []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatalf("scan force rls table failed: %v", err)
		}
		notForced = append(notForced, table)
	}
	if len(notForced) > 0 {
		t.Fatalf("expected all shared RLS tables to FORCE ROW LEVEL SECURITY, not forced: %s", strings.Join(notForced, ", "))
	}
}

func openIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(integrationDsnEnv))
	if dsn == "" {
		t.Skipf("set %s to run PostgreSQL integration tests", integrationDsnEnv)
	}
	if os.Getenv(integrationResetEnv) != "1" {
		t.Skipf("set %s=1 to allow destructive reset of the integration database", integrationResetEnv)
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres failed: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	if err := db.Ping(); err != nil {
		t.Fatalf("ping postgres failed: %v", err)
	}
	return db
}

func resetAndMigrate(t *testing.T, db *sql.DB) {
	t.Helper()
	execSQL(t, db, `
		DROP SCHEMA IF EXISTS tenant_it_iso CASCADE;
		DROP SCHEMA IF EXISTS shared CASCADE;
		DROP TABLE IF EXISTS public.tenant_schema_version CASCADE;
		DROP TABLE IF EXISTS public.tenant_backup_record CASCADE;
		DROP TABLE IF EXISTS public.tenant_contract CASCADE;
		DROP TABLE IF EXISTS public.tenant_invoice CASCADE;
		DROP TABLE IF EXISTS public.tenant_payment CASCADE;
		DROP TABLE IF EXISTS public.tenant_order CASCADE;
		DROP TABLE IF EXISTS public.tenant_subscription CASCADE;
		DROP TABLE IF EXISTS public.tenant_quota CASCADE;
		DROP TABLE IF EXISTS public.tenant_package CASCADE;
		DROP TABLE IF EXISTS public.tenant CASCADE;
	`)

	paths, err := filepath.Glob(filepath.Join("..", "..", "manifest", "migrations", "*.up.sql"))
	if err != nil {
		t.Fatalf("glob migrations failed: %v", err)
	}
	sort.Strings(paths)
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read migration %s failed: %v", path, err)
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("begin migration %s failed: %v", path, err)
		}
		if _, err = tx.Exec(string(content)); err != nil {
			_ = tx.Rollback()
			t.Fatalf("apply migration %s failed: %v", path, err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatalf("commit migration %s failed: %v", path, err)
		}
	}
}

func insertTenantUser(t *testing.T, db *sql.DB, tenantId string, id int64, username string) {
	t.Helper()
	execInTenantScope(t, db, tenantId, "shared", `
		INSERT INTO admin_user (id, tenant_id, username, password, real_name, status)
		VALUES ($1, $2, $3, 'x', $3, 1);
	`, id, tenantId, username)
}

func assertVisibleUsers(t *testing.T, db *sql.DB, tenantId string, expected []string) {
	t.Helper()
	assertSearchPathUsers(t, db, "shared", tenantId, expected)
}

func assertSearchPathUsers(t *testing.T, db *sql.DB, schemaName, tenantId string, expected []string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin scope failed: %v", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set tenant failed: %v", err)
	}
	if _, err = tx.Exec("SET LOCAL search_path TO " + schemaName + ", public"); err != nil {
		t.Fatalf("set search_path failed: %v", err)
	}
	rows, err := tx.Query(`SELECT username FROM admin_user WHERE username LIKE '%user' OR username IN ('alice', 'bob') ORDER BY username`)
	if err != nil {
		t.Fatalf("query users failed: %v", err)
	}
	defer rows.Close()

	var actual []string
	for rows.Next() {
		var username string
		if err := rows.Scan(&username); err != nil {
			t.Fatalf("scan username failed: %v", err)
		}
		actual = append(actual, username)
	}
	if strings.Join(actual, ",") != strings.Join(expected, ",") {
		t.Fatalf("expected visible users %v, got %v", expected, actual)
	}
}

func execInTenantScope(t *testing.T, db *sql.DB, tenantId, schemaName, sqlText string, args ...any) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin scope failed: %v", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set tenant failed: %v", err)
	}
	if _, err = tx.Exec("SET LOCAL search_path TO " + schemaName + ", public"); err != nil {
		t.Fatalf("set search_path failed: %v", err)
	}
	if _, err = tx.Exec(sqlText, args...); err != nil {
		t.Fatalf("exec scoped sql failed: %v", err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatalf("commit scope failed: %v", err)
	}
}

func execSQL(t *testing.T, db *sql.DB, sqlText string, args ...any) {
	t.Helper()
	if _, err := db.Exec(sqlText, args...); err != nil {
		t.Fatalf("exec sql failed: %v", err)
	}
}
