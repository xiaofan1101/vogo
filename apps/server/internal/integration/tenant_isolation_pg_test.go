package integration

import (
	"database/sql"
	"net/url"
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

func TestPostgresRestrictedDDLRoleAndAtomicIsolatedProvisioning(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	var (
		appCreateDatabase, appCreateSharedSchema bool
		ddlCreateDatabase, ddlCreateSharedSchema bool
		ddlExistingBusinessTableDML              bool
	)
	if err := db.QueryRow(`
		SELECT has_database_privilege('vogo_app', current_database(), 'CREATE'),
		       has_schema_privilege('vogo_app', 'shared', 'CREATE'),
		       has_database_privilege('vogo_ddl', current_database(), 'CREATE'),
		       has_schema_privilege('vogo_ddl', 'shared', 'CREATE'),
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_tables business_table
		            WHERE business_table.schemaname = 'shared'
		              AND (
		                  has_table_privilege('vogo_ddl', format('%I.%I', business_table.schemaname, business_table.tablename), 'SELECT')
		                  OR has_table_privilege('vogo_ddl', format('%I.%I', business_table.schemaname, business_table.tablename), 'INSERT')
		                  OR has_table_privilege('vogo_ddl', format('%I.%I', business_table.schemaname, business_table.tablename), 'UPDATE')
		                  OR has_table_privilege('vogo_ddl', format('%I.%I', business_table.schemaname, business_table.tablename), 'DELETE')
		              )
		       )
	`).Scan(
		&appCreateDatabase,
		&appCreateSharedSchema,
		&ddlCreateDatabase,
		&ddlCreateSharedSchema,
		&ddlExistingBusinessTableDML,
	); err != nil {
		t.Fatalf("query restricted database role privileges failed: %v", err)
	}
	if appCreateDatabase || appCreateSharedSchema {
		t.Fatal("vogo_app must not retain database or shared schema CREATE privileges")
	}
	if ddlCreateDatabase || ddlCreateSharedSchema || ddlExistingBusinessTableDML {
		t.Fatal("vogo_ddl must not have database/schema CREATE or existing business-table DML")
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin isolated tenant provisioning transaction failed: %v", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`SET LOCAL ROLE vogo_app`); err != nil {
		t.Fatalf("switch to vogo_app failed: %v", err)
	}
	if _, err = tx.Exec(`
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES ('it_atomic', 'Atomic Tenant', 'isolated', 'tenant_it_atomic', 1)
	`); err != nil {
		t.Fatalf("insert isolated tenant metadata failed: %v", err)
	}
	if _, err = tx.Exec(`SELECT public.vogo_provision_tenant_schema('tenant_it_atomic')`); err != nil {
		t.Fatalf("provision isolated tenant schema failed: %v", err)
	}

	var (
		hasAdminUser, hasAppConfig bool
		adminUserRLSReady          bool
	)
	if err = tx.QueryRow(`
		SELECT to_regclass('tenant_it_atomic.admin_user') IS NOT NULL,
		       to_regclass('tenant_it_atomic.app_config') IS NOT NULL,
		       COALESCE((
		           SELECT relation.relrowsecurity
		                  AND relation.relforcerowsecurity
		                  AND EXISTS (
		                      SELECT 1
		                        FROM pg_catalog.pg_policies policy
		                       WHERE policy.schemaname = 'tenant_it_atomic'
		                         AND policy.tablename = 'admin_user'
		                         AND policy.policyname = 'tenant_isolation_admin_user'
		                  )
		             FROM pg_catalog.pg_class relation
		             JOIN pg_catalog.pg_namespace namespace ON namespace.oid = relation.relnamespace
		            WHERE namespace.nspname = 'tenant_it_atomic'
		              AND relation.relname = 'admin_user'
		       ), false)
	`).Scan(&hasAdminUser, &hasAppConfig, &adminUserRLSReady); err != nil {
		t.Fatalf("inspect isolated tenant schema failed: %v", err)
	}
	if !hasAdminUser || hasAppConfig || !adminUserRLSReady {
		t.Fatalf("unexpected isolated schema state admin_user=%t app_config=%t rls_ready=%t", hasAdminUser, hasAppConfig, adminUserRLSReady)
	}

	if err = tx.Rollback(); err != nil {
		t.Fatalf("rollback isolated tenant provisioning failed: %v", err)
	}
	var schemaCount, tenantCount int
	if err = db.QueryRow(`SELECT COUNT(*) FROM pg_catalog.pg_namespace WHERE nspname = 'tenant_it_atomic'`).Scan(&schemaCount); err != nil {
		t.Fatalf("query rolled-back schema failed: %v", err)
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM public.tenant WHERE id = 'it_atomic'`).Scan(&tenantCount); err != nil {
		t.Fatalf("query rolled-back tenant metadata failed: %v", err)
	}
	if schemaCount != 0 || tenantCount != 0 {
		t.Fatalf("tenant metadata and schema must roll back together, schema=%d tenant=%d", schemaCount, tenantCount)
	}

	execSQL(t, db, `CREATE SCHEMA tenant_it_hostile AUTHORIZATION postgres`)
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS tenant_it_hostile CASCADE`)
	})
	hostileTx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin hostile schema transaction failed: %v", err)
	}
	defer hostileTx.Rollback()
	if _, err = hostileTx.Exec(`SET LOCAL ROLE vogo_app`); err != nil {
		t.Fatalf("switch to vogo_app for hostile schema failed: %v", err)
	}
	if _, err = hostileTx.Exec(`
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES ('it_hostile', 'Hostile Tenant', 'isolated', 'tenant_it_hostile', 1)
	`); err != nil {
		t.Fatalf("insert hostile tenant metadata failed: %v", err)
	}
	if _, err = hostileTx.Exec(`SELECT public.vogo_provision_tenant_schema('tenant_it_hostile')`); err == nil {
		t.Fatal("provisioning must fail instead of adopting a pre-existing hostile schema")
	}
	if err = hostileTx.Rollback(); err != nil {
		t.Fatalf("rollback hostile schema transaction failed: %v", err)
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM public.tenant WHERE id = 'it_hostile'`).Scan(&tenantCount); err != nil {
		t.Fatalf("query hostile tenant rollback failed: %v", err)
	}
	if tenantCount != 0 {
		t.Fatalf("hostile schema failure must roll back tenant metadata, count=%d", tenantCount)
	}

	longSchema := "tenant_" + strings.Repeat("a", 57)
	lengthTx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin overlong schema transaction failed: %v", err)
	}
	defer lengthTx.Rollback()
	if _, err = lengthTx.Exec(`SET LOCAL ROLE vogo_app`); err != nil {
		t.Fatalf("switch to vogo_app for overlong schema failed: %v", err)
	}
	if _, err = lengthTx.Exec(`
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES ('it_overlong', 'Overlong Tenant', 'isolated', $1, 1)
	`, longSchema); err != nil {
		t.Fatalf("insert overlong tenant metadata failed: %v", err)
	}
	if _, err = lengthTx.Exec(`SELECT public.vogo_provision_tenant_schema($1)`, longSchema); err == nil {
		t.Fatal("provisioning must reject schema identifiers longer than 63 bytes")
	}
	if err = lengthTx.Rollback(); err != nil {
		t.Fatalf("rollback overlong schema transaction failed: %v", err)
	}
}

func TestPostgresIsolatedTenantSchemaNameIsUnique(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	execSQL(t, db, `
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES ('tenant_unique_a', 'Unique A', 'isolated', 'tenant_unique_schema', 1)
	`)
	if _, err := db.Exec(`
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES ('tenant_unique_b', 'Unique B', 'isolated', 'tenant_unique_schema', 1)
	`); err == nil {
		t.Fatal("duplicate active isolated schema_name must be rejected by the database")
	}
}

func TestPostgresVisualTableUsesNoLoginOwnerAndTenantRLS(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	assertRestrictedLoginRole(t, "vogo_app")
	assertRestrictedLoginRole(t, "vogo_ddl")

	execSQL(t, db, `
		INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES
			('tenant_visual_a', 'Visual A', 'shared', 'shared', 1),
			('tenant_visual_b', 'Visual B', 'shared', 'shared', 1),
			('tenant_visual_iso', 'Visual Isolated', 'isolated', 'tenant_it_iso', 1);
	`)
	execAsRoleExpectError(t, db, "vogo_ddl", `CREATE TABLE shared.it_direct_ddl_denied (id bigint)`)
	execAsRoleExpectError(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table(
			'shared',
			'it_missing_tenant',
			'[{"name":"id","sqlType":"bigserial","comment":"","isPrimary":true,"nullable":false,"defaultValue":""}]'::jsonb,
			'must fail'
		)
	`)
	execAsRoleExpectError(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table(
			'tenant_not_registered',
			'it_unregistered',
			'[{"name":"tenant_id","sqlType":"varchar(32)","comment":"","isPrimary":false,"nullable":false,"defaultValue":""}]'::jsonb,
			'must fail'
		)
	`)
	execAsRoleExpectError(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table(
			'shared',
			'it_malicious_json',
			'[
				{"name":"tenant_id","sqlType":"varchar(32)","comment":"","isPrimary":false,"nullable":false,"defaultValue":""},
				{"name":"name); DROP TABLE shared.admin_user; --","sqlType":"text","comment":"","isPrimary":false,"nullable":true,"defaultValue":""}
			]'::jsonb,
			'must fail'
		)
	`)

	const visualColumns = `[
		{"name":"id","sqlType":"bigserial","comment":"primary","isPrimary":true,"nullable":false,"defaultValue":""},
		{"name":"tenant_id","sqlType":"varchar(32)","comment":"tenant","isPrimary":false,"nullable":false,"defaultValue":"'default'"},
		{"name":"name","sqlType":"varchar(64)","comment":"name","isPrimary":false,"nullable":false,"defaultValue":""}
	]`
	execAsRole(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table('shared', 'it_visual_order', $1::jsonb, 'visual order')
	`, visualColumns)
	execAsRole(t, db, "vogo_app", `SELECT public.vogo_provision_tenant_schema('tenant_it_iso')`)
	execAsRole(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table('tenant_it_iso', 'it_visual_asset', $1::jsonb, 'visual asset')
	`, visualColumns)

	for _, table := range []string{"shared.it_visual_order", "tenant_it_iso.it_visual_order", "tenant_it_iso.it_visual_asset"} {
		parts := strings.Split(table, ".")
		var (
			owner                         string
			rlsEnabled, rlsForced, policy bool
		)
		if err := db.QueryRow(`
			SELECT table_role.rolname,
			       relation.relrowsecurity,
			       relation.relforcerowsecurity,
			       EXISTS (
			           SELECT 1
			             FROM pg_catalog.pg_policies policy
			            WHERE policy.schemaname = $1
			              AND policy.tablename = $2
			              AND policy.policyname = 'tenant_isolation_' || $2
			              AND policy.qual LIKE '%tenant_id%current_setting%app.tenant_id%'
			              AND policy.with_check LIKE '%tenant_id%current_setting%app.tenant_id%'
			       )
			  FROM pg_catalog.pg_class relation
			  JOIN pg_catalog.pg_namespace namespace ON namespace.oid = relation.relnamespace
			  JOIN pg_catalog.pg_roles table_role ON table_role.oid = relation.relowner
			 WHERE namespace.nspname = $1
			   AND relation.relname = $2
		`, parts[0], parts[1]).Scan(&owner, &rlsEnabled, &rlsForced, &policy); err != nil {
			t.Fatalf("inspect visual table %s failed: %v", table, err)
		}
		if owner != "vogo_schema_owner" || !rlsEnabled || !rlsForced || !policy {
			t.Fatalf("visual table %s is not hardened owner=%s rls=%t force=%t policy=%t", table, owner, rlsEnabled, rlsForced, policy)
		}
	}

	for _, table := range []string{"shared.it_visual_order", "tenant_it_iso.it_visual_order"} {
		parts := strings.Split(table, ".")
		var (
			identityKind   string
			sequenceSchema string
		)
		if err := db.QueryRow(`
			SELECT attribute.attidentity,
			       sequence_namespace.nspname
			  FROM pg_catalog.pg_attribute attribute
			  JOIN pg_catalog.pg_class table_relation ON table_relation.oid = attribute.attrelid
			  JOIN pg_catalog.pg_namespace table_namespace ON table_namespace.oid = table_relation.relnamespace
			  JOIN pg_catalog.pg_depend dependency
			    ON dependency.refobjid = table_relation.oid
			   AND dependency.refobjsubid = attribute.attnum
			   AND dependency.deptype = 'i'
			  JOIN pg_catalog.pg_class sequence_relation
			    ON sequence_relation.oid = dependency.objid
			   AND sequence_relation.relkind = 'S'
			  JOIN pg_catalog.pg_namespace sequence_namespace ON sequence_namespace.oid = sequence_relation.relnamespace
			 WHERE table_namespace.nspname = $1
			   AND table_relation.relname = $2
			   AND attribute.attname = 'id'
		`, parts[0], parts[1]).Scan(&identityKind, &sequenceSchema); err != nil {
			t.Fatalf("inspect identity sequence for %s failed: %v", table, err)
		}
		if identityKind != "d" || sequenceSchema != parts[0] {
			t.Fatalf("table %s must use a schema-local BY DEFAULT identity, kind=%q sequence_schema=%q", table, identityKind, sequenceSchema)
		}
	}

	var (
		ddlDML, ddlCanAssumeOwner, ownerHasMembers bool
		ownerCanLogin                              bool
	)
	if err := db.QueryRow(`
		SELECT has_table_privilege('vogo_ddl', 'shared.it_visual_order', 'SELECT')
		       OR has_table_privilege('vogo_ddl', 'shared.it_visual_order', 'INSERT')
		       OR has_table_privilege('vogo_ddl', 'shared.it_visual_order', 'UPDATE')
		       OR has_table_privilege('vogo_ddl', 'shared.it_visual_order', 'DELETE'),
		       pg_has_role('vogo_ddl', 'vogo_schema_owner', 'MEMBER'),
		       (SELECT rolcanlogin FROM pg_catalog.pg_roles WHERE rolname = 'vogo_schema_owner'),
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_auth_members membership
		            WHERE membership.roleid = (
		                SELECT oid FROM pg_catalog.pg_roles WHERE rolname = 'vogo_schema_owner'
		            )
		       )
	`).Scan(&ddlDML, &ddlCanAssumeOwner, &ownerCanLogin, &ownerHasMembers); err != nil {
		t.Fatalf("inspect visual owner privileges failed: %v", err)
	}
	if ddlDML || ddlCanAssumeOwner || ownerCanLogin || ownerHasMembers {
		t.Fatalf("unsafe visual owner privileges dml=%t assume_owner=%t owner_login=%t owner_has_members=%t", ddlDML, ddlCanAssumeOwner, ownerCanLogin, ownerHasMembers)
	}
	for _, statement := range []string{
		`INSERT INTO shared.it_visual_order (name) VALUES ('ddl')`,
		`ALTER TABLE shared.it_visual_order ADD COLUMN ddl_owned text`,
		`DROP TABLE shared.it_visual_order`,
	} {
		execAsRoleExpectError(t, db, "vogo_ddl", statement)
	}

	insertVisualOrder(t, db, "tenant_visual_a", "Order A")
	insertVisualOrder(t, db, "tenant_visual_b", "Order B")
	assertVisualOrders(t, db, "tenant_visual_a", []string{"Order A"})
	assertVisualOrders(t, db, "tenant_visual_b", []string{"Order B"})
	execAsRoleInTenantExpectError(t, db, "vogo_app", "tenant_visual_a", `
		INSERT INTO shared.it_visual_order (tenant_id, name)
		VALUES ('tenant_visual_b', 'cross tenant')
	`)
	execAsRoleExpectError(t, db, "vogo_app", `DROP TABLE shared.it_visual_order`)
	insertIsolatedVisualOrder(t, db, "tenant_visual_iso", "Isolated Order")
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
	if accountBindings != "admin:superadmin" {
		t.Fatalf("unexpected platform account bindings: %s", accountBindings)
	}

	var superMenuCount, adminMenuCount, unexpectedAdminMenus int
	if err := db.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE role_id = 1), COUNT(*) FILTER (WHERE role_id = 2)
		  FROM shared.admin_role_menu
		 WHERE tenant_id = 'default'
	`).Scan(&superMenuCount, &adminMenuCount); err != nil {
		t.Fatalf("query platform role menu bindings failed: %v", err)
	}
	// Superadmin access is granted by its protected role identity, not by an
	// exhaustive role-menu list. The explicit bindings still seed admin's baseline.
	if superMenuCount == 0 {
		t.Fatal("expected a non-empty platform superadmin menu baseline")
	}
	// New management modules require an explicit grant for ordinary roles. The admin baseline
	// contains only its explicitly assigned current menus.
	const superOnlyMenus = "1800,1801,1802,1803,1901,1902,1903,1904,2000,2001,2002,2003,2004,2005,2006,2200,2210,2300,2301,18010,18011,18012,18020,18021,18030,18031,19010,19011,19012,19020,19021,19040,19041,20010,20011,20020,20030,20031,20040,20041,20042,20050,20060,20061,22001,22002,22003,22004,22005,22006,22101,22102,22103,22104,23010,23011,23012,23013,23014,23015,23016,23017,23018,23019"
	var actualSuperOnlyMenus string
	if err := db.QueryRow(`
		SELECT COALESCE(string_agg(super.menu_id::text, ',' ORDER BY super.menu_id), '')
		  FROM shared.admin_role_menu super
		 WHERE super.tenant_id = 'default' AND super.role_id = 1 AND super.deleted_at IS NULL
		   AND NOT EXISTS (
		       SELECT 1 FROM shared.admin_role_menu admin
		        WHERE admin.tenant_id = super.tenant_id AND admin.role_id = 2
		          AND admin.menu_id = super.menu_id AND admin.deleted_at IS NULL
		   )
	`).Scan(&actualSuperOnlyMenus); err != nil {
		t.Fatalf("query explicit-grant management menus failed: %v", err)
	}
	if actualSuperOnlyMenus != superOnlyMenus {
		t.Fatalf("unexpected superadmin-only menu set: want %s, got %s", superOnlyMenus, actualSuperOnlyMenus)
	}
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM shared.admin_role_menu admin
		 WHERE admin.tenant_id = 'default' AND admin.role_id = 2 AND admin.deleted_at IS NULL
		   AND NOT EXISTS (
		       SELECT 1 FROM shared.admin_role_menu super
		        WHERE super.tenant_id = admin.tenant_id AND super.role_id = 1
		          AND super.menu_id = admin.menu_id AND super.deleted_at IS NULL
		   )
	`).Scan(&unexpectedAdminMenus); err != nil {
		t.Fatalf("query unexpected admin menu grants failed: %v", err)
	}
	if adminMenuCount == 0 || unexpectedAdminMenus != 0 {
		t.Fatalf("invalid original admin menu baseline: count=%d, unexpected=%d", adminMenuCount, unexpectedAdminMenus)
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
		INSERT INTO config_environment (id, tenant_id, app_id, code, name, status)
		VALUES (921001, 'tenant_cfg_a', 920001, 'integration', 'Integration', 1);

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

func assertRestrictedLoginRole(t *testing.T, role string) {
	t.Helper()
	parsed, err := url.Parse(strings.TrimSpace(os.Getenv(integrationDsnEnv)))
	if err != nil {
		t.Fatalf("parse integration DSN for role %s failed: %v", role, err)
	}
	parsed.User = url.UserPassword(role, "123456")
	roleDB, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatalf("open direct role %s connection failed: %v", role, err)
	}
	t.Cleanup(func() {
		_ = roleDB.Close()
	})
	if err = roleDB.Ping(); err != nil {
		t.Fatalf("ping direct role %s failed: %v", role, err)
	}

	var (
		currentUser                                 string
		superuser, bypassRLS, inherit, createRole   bool
		createDBAttribute, replication              bool
		databaseCreate, publicCreate, anyMembership bool
		ownerMembership                             bool
	)
	if err = roleDB.QueryRow(`
		SELECT current_user,
		       role.rolsuper,
		       role.rolbypassrls,
		       role.rolinherit,
		       role.rolcreaterole,
		       role.rolcreatedb,
		       role.rolreplication,
		       has_database_privilege(current_user, current_database(), 'CREATE'),
		       has_schema_privilege(current_user, 'public', 'CREATE'),
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_auth_members membership
		            WHERE membership.member = role.oid
		       ),
		       pg_has_role(current_user, 'vogo_schema_owner', 'MEMBER')
		  FROM pg_catalog.pg_roles role
		 WHERE role.rolname = current_user
	`).Scan(
		&currentUser,
		&superuser,
		&bypassRLS,
		&inherit,
		&createRole,
		&createDBAttribute,
		&replication,
		&databaseCreate,
		&publicCreate,
		&anyMembership,
		&ownerMembership,
	); err != nil {
		t.Fatalf("inspect direct role %s failed: %v", role, err)
	}
	if currentUser != role || superuser || bypassRLS || inherit || createRole || createDBAttribute || replication ||
		databaseCreate || publicCreate || anyMembership || ownerMembership {
		t.Fatalf(
			"unsafe direct role %s current=%s super=%t bypass=%t inherit=%t createrole=%t createdb=%t replication=%t db_create=%t public_create=%t membership=%t owner_membership=%t",
			role,
			currentUser,
			superuser,
			bypassRLS,
			inherit,
			createRole,
			createDBAttribute,
			replication,
			databaseCreate,
			publicCreate,
			anyMembership,
			ownerMembership,
		)
	}
	if _, err = roleDB.Exec(`SET ROLE vogo_schema_owner`); err == nil {
		t.Fatalf("direct role %s must not be able to SET ROLE vogo_schema_owner", role)
	}
	if _, err = roleDB.Exec(`CREATE TABLE public.it_public_create_denied (id bigint)`); err == nil {
		t.Fatalf("direct role %s must not be able to create objects in public", role)
	}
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

func execAsRole(t *testing.T, db *sql.DB, role string, sqlText string, args ...any) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin role %s transaction failed: %v", role, err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SET LOCAL ROLE " + role); err != nil {
		t.Fatalf("set role %s failed: %v", role, err)
	}
	if _, err = tx.Exec(sqlText, args...); err != nil {
		t.Fatalf("exec as role %s failed: %v", role, err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatalf("commit role %s transaction failed: %v", role, err)
	}
}

func execAsRoleExpectError(t *testing.T, db *sql.DB, role string, sqlText string, args ...any) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin role %s error transaction failed: %v", role, err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SET LOCAL ROLE " + role); err != nil {
		t.Fatalf("set role %s failed: %v", role, err)
	}
	if _, err = tx.Exec(sqlText, args...); err == nil {
		t.Fatalf("expected SQL to fail as role %s: %s", role, sqlText)
	}
}

func execAsRoleInTenantExpectError(t *testing.T, db *sql.DB, role, tenantId, sqlText string, args ...any) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin tenant role transaction failed: %v", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SET LOCAL ROLE " + role); err != nil {
		t.Fatalf("set role %s failed: %v", role, err)
	}
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set tenant %s failed: %v", tenantId, err)
	}
	if _, err = tx.Exec(sqlText, args...); err == nil {
		t.Fatalf("expected tenant SQL to fail as role %s: %s", role, sqlText)
	}
}

func insertVisualOrder(t *testing.T, db *sql.DB, tenantId, name string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin visual insert failed: %v", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`SET LOCAL ROLE vogo_app`); err != nil {
		t.Fatalf("set vogo_app failed: %v", err)
	}
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set visual tenant failed: %v", err)
	}
	var insertedTenantId string
	if err = tx.QueryRow(`INSERT INTO shared.it_visual_order (name) VALUES ($1) RETURNING tenant_id`, name).Scan(&insertedTenantId); err != nil {
		t.Fatalf("insert visual order failed: %v", err)
	}
	if insertedTenantId != tenantId {
		t.Fatalf("visual tenant default expected %s, got %s", tenantId, insertedTenantId)
	}
	if err = tx.Commit(); err != nil {
		t.Fatalf("commit visual insert failed: %v", err)
	}
}

func insertIsolatedVisualOrder(t *testing.T, db *sql.DB, tenantId, name string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin isolated visual insert failed: %v", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`SET LOCAL ROLE vogo_app`); err != nil {
		t.Fatalf("set vogo_app failed: %v", err)
	}
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set isolated visual tenant failed: %v", err)
	}
	var (
		id               int64
		insertedTenantId string
	)
	if err = tx.QueryRow(`
		INSERT INTO tenant_it_iso.it_visual_order (name)
		VALUES ($1)
		RETURNING id, tenant_id
	`, name).Scan(&id, &insertedTenantId); err != nil {
		t.Fatalf("insert isolated visual order failed: %v", err)
	}
	if id <= 0 || insertedTenantId != tenantId {
		t.Fatalf("unexpected isolated identity result id=%d tenant=%s", id, insertedTenantId)
	}
	if err = tx.Commit(); err != nil {
		t.Fatalf("commit isolated visual insert failed: %v", err)
	}
}

func assertVisualOrders(t *testing.T, db *sql.DB, tenantId string, expected []string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin visual query failed: %v", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`SET LOCAL ROLE vogo_app`); err != nil {
		t.Fatalf("set vogo_app failed: %v", err)
	}
	if _, err = tx.Exec(`SELECT set_config('app.tenant_id', $1, true)`, tenantId); err != nil {
		t.Fatalf("set visual tenant failed: %v", err)
	}
	rows, err := tx.Query(`SELECT name FROM shared.it_visual_order ORDER BY name`)
	if err != nil {
		t.Fatalf("query visual orders failed: %v", err)
	}
	defer rows.Close()
	actual := make([]string, 0, len(expected))
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatalf("scan visual order failed: %v", err)
		}
		actual = append(actual, name)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("iterate visual orders failed: %v", err)
	}
	if strings.Join(actual, ",") != strings.Join(expected, ",") {
		t.Fatalf("tenant %s expected visual orders %v, got %v", tenantId, expected, actual)
	}
}
