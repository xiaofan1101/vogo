package integration

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)

const (
	integrationDsnEnv   = "VOGO_PG_INTEGRATION_DSN"
	integrationResetEnv = "VOGO_PG_INTEGRATION_RESET"
	integrationAppRole  = "vogo_integration_app"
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

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin no-context RLS check failed: %v", err)
	}
	defer tx.Rollback()
	setIntegrationAppRole(t, tx)
	var count int
	err = tx.QueryRow(`SELECT COUNT(*) FROM shared.admin_user WHERE username IN ('alice', 'bob')`).Scan(&count)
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
		GRANT USAGE ON SCHEMA tenant_it_iso TO `+integrationAppRole+`;
		GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA tenant_it_iso TO `+integrationAppRole+`;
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

func TestPostgresSeedsProtectedRoleIdentities(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	var roleIdentities string
	if err := db.QueryRow(`
		SELECT string_agg(code || ':' || is_builtin::text, ',' ORDER BY id)
		  FROM shared.admin_role
		 WHERE tenant_id = 'default' AND code IN ('superadmin', 'admin')
	`).Scan(&roleIdentities); err != nil {
		t.Fatalf("query built-in role identities failed: %v", err)
	}
	if roleIdentities != "superadmin:true,admin:true" {
		t.Fatalf("unexpected built-in role identities: %s", roleIdentities)
	}

	var accountBindings string
	if err := db.QueryRow(`
		SELECT string_agg(u.username || ':' || r.code, ',' ORDER BY u.id)
		  FROM shared.admin_user u
		  JOIN shared.admin_user_role ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id
		  JOIN shared.admin_role r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		 WHERE u.tenant_id = 'default' AND u.username IN ('admin', 'it')
	`).Scan(&accountBindings); err != nil {
		t.Fatalf("query platform account bindings failed: %v", err)
	}
	if accountBindings != "admin:superadmin,it:admin" {
		t.Fatalf("unexpected platform account bindings: %s", accountBindings)
	}

	var superMenuCount, adminMenuCount int
	if err := db.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE role_id = 1), COUNT(*) FILTER (WHERE role_id = 2)
		  FROM shared.admin_role_menu
		 WHERE tenant_id = 'default'
	`).Scan(&superMenuCount, &adminMenuCount); err != nil {
		t.Fatalf("query platform role menu bindings failed: %v", err)
	}
	if superMenuCount == 0 || adminMenuCount != superMenuCount {
		t.Fatalf("expected platform admin menu count %d, got %d", superMenuCount, adminMenuCount)
	}

	if _, err := db.Exec(`
		INSERT INTO shared.admin_role (id, tenant_id, name, code, is_builtin, status)
		VALUES (990001, 'default', '伪造租户管理员', 'tenant_admin', FALSE, 1)
	`); err == nil {
		t.Fatal("expected reserved tenant_admin role code to be rejected in default tenant")
	}
	if _, err := db.Exec(`
		UPDATE shared.admin_role SET data_scope = 4
		 WHERE tenant_id = 'default' AND code = 'superadmin'
	`); err == nil {
		t.Fatal("expected superadmin data scope downgrade to be rejected")
	}
}

func TestPostgresConfigCenterTenantIsolationAndInstanceIdentity(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	execSQL(t, db, `
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES
			('tenant_cfg_a', 'Config Tenant A', 'shared', 'shared', 1),
			('tenant_cfg_b', 'Config Tenant B', 'shared', 'shared', 1);
	`)
	execInTenantScope(t, db, "tenant_cfg_a", "shared", `
		INSERT INTO config_app (id, tenant_id, app_id, name, status)
		VALUES (920001, 'tenant_cfg_a', 'order-service', 'Order A', 1);
	`)
	execInTenantScope(t, db, "tenant_cfg_b", "shared", `
		INSERT INTO config_app (id, tenant_id, app_id, name, status)
		VALUES (920002, 'tenant_cfg_b', 'order-service', 'Order B', 1);
	`)

	assertTenantConfigAppNames(t, db, "tenant_cfg_a", []string{"Order A"})
	assertTenantConfigAppNames(t, db, "tenant_cfg_b", []string{"Order B"})
	execInTenantScopeExpectError(t, db, "tenant_cfg_a", "shared", `
		INSERT INTO config_app (id, tenant_id, app_id, name, status)
		VALUES (920003, 'tenant_cfg_a', 'order-service', 'Duplicate', 1);
	`)

	execInTenantScope(t, db, "tenant_cfg_a", "shared", `
		INSERT INTO config_instance
			(id, tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip)
		VALUES
			(930001, 'tenant_cfg_a', 920001, 921001, 'default', 'dc-a', 'application', 'key-1', '10.0.0.1'),
			(930002, 'tenant_cfg_a', 920001, 921001, 'default', 'dc-b', 'application', 'key-1', '10.0.0.1');
	`)
	execInTenantScopeExpectError(t, db, "tenant_cfg_a", "shared", `
		INSERT INTO config_instance
			(id, tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip)
		VALUES
			(930003, 'tenant_cfg_a', 920001, 921001, 'default', 'dc-a', 'application', 'key-1', '10.0.0.1');
	`)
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
		DROP SCHEMA IF EXISTS public CASCADE;
		CREATE SCHEMA public;
		GRANT ALL ON SCHEMA public TO public;
	`)

	for _, filename := range []string{"public.sql", "shared.sql"} {
		initPath := filepath.Join("..", "..", "manifest", "sql", filename)
		content, err := os.ReadFile(initPath)
		if err != nil {
			t.Fatalf("read init sql %s failed: %v", filename, err)
		}
		if _, err = db.Exec(string(content)); err != nil {
			t.Fatalf("apply init sql %s failed: %v", filename, err)
		}
	}
	execSQL(t, db, `
		DO $block$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '`+integrationAppRole+`') THEN
				CREATE ROLE `+integrationAppRole+` NOLOGIN NOSUPERUSER NOBYPASSRLS;
			END IF;
		END
		$block$;
		GRANT USAGE ON SCHEMA shared TO `+integrationAppRole+`;
		GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA shared TO `+integrationAppRole+`;
	`)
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
	setIntegrationAppRole(t, tx)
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
	setIntegrationAppRole(t, tx)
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

func execInTenantScopeExpectError(t *testing.T, db *sql.DB, tenantId, schemaName, sqlText string, args ...any) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin scope failed: %v", err)
	}
	defer tx.Rollback()
	setIntegrationAppRole(t, tx)
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set tenant failed: %v", err)
	}
	if _, err = tx.Exec("SET LOCAL search_path TO " + schemaName + ", public"); err != nil {
		t.Fatalf("set search_path failed: %v", err)
	}
	if _, err = tx.Exec(sqlText, args...); err == nil {
		t.Fatal("expected scoped SQL to fail")
	}
}

func assertTenantConfigAppNames(t *testing.T, db *sql.DB, tenantId string, expected []string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin scope failed: %v", err)
	}
	defer tx.Rollback()
	setIntegrationAppRole(t, tx)
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set tenant failed: %v", err)
	}
	rows, err := tx.Query(`SELECT name FROM shared.config_app WHERE app_id = 'order-service' ORDER BY name`)
	if err != nil {
		t.Fatalf("query config apps failed: %v", err)
	}
	defer rows.Close()
	var actual []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatalf("scan config app failed: %v", err)
		}
		actual = append(actual, name)
	}
	if strings.Join(actual, ",") != strings.Join(expected, ",") {
		t.Fatalf("expected visible config apps %v, got %v", expected, actual)
	}
}

func setIntegrationAppRole(t *testing.T, tx *sql.Tx) {
	t.Helper()
	if _, err := tx.Exec("SET LOCAL ROLE " + integrationAppRole); err != nil {
		t.Fatalf("set non-bypass integration role failed: %v", err)
	}
}

func execSQL(t *testing.T, db *sql.DB, sqlText string, args ...any) {
	t.Helper()
	if _, err := db.Exec(sqlText, args...); err != nil {
		t.Fatalf("exec sql failed: %v", err)
	}
}
