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
	sharedSearchPathSQL = "SET LOCAL search_path TO shared, public"
)

func TestPostgresSharedRLSIsolation(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	execSQL(t, db, `
		INSERT INTO public.tenant (id, name, status)
		VALUES
			('tenant_it_a', 'Tenant A', 1),
			('tenant_it_b', 'Tenant B', 1)
		ON CONFLICT (id) DO NOTHING;
		SELECT public.vogo_create_tenant_partitions(id) FROM public.tenant WHERE id IN ('tenant_it_a', 'tenant_it_b');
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

// shared 下的父表都启用并强制行级安全：经 shared.<表> 的查询只看得到当前租户（app.tenant_id）的行。租户的分区不启用、
// 也没有策略：一个分区里只有这个租户的行，运行账号经 search_path 只访问本租户的分区，分区上的行级安全过滤不掉任何行，
// 却让 PostgreSQL 不把 ILIKE、jsonb @>、lower() 这类条件当索引条件（关键字搜索、按对象查操作日志只能全表扫）。
func TestPostgresSharedParentsForceRLSWhileTenantPartitionsDoNot(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	parents := queryNames(t, db, `
		SELECT n.nspname || '.' || c.relname
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'shared' AND c.relkind = 'p' AND NOT (c.relrowsecurity AND c.relforcerowsecurity)
		 ORDER BY 1
	`)
	if len(parents) > 0 {
		t.Fatalf("every shared parent table must ENABLE and FORCE ROW LEVEL SECURITY, not forced: %s", strings.Join(parents, ", "))
	}
	partitions := queryNames(t, db, `
		SELECT n.nspname || '.' || c.relname
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE c.relkind = 'r' AND c.relispartition
		   AND EXISTS (SELECT 1 FROM pg_inherits i JOIN pg_class parent ON parent.oid = i.inhparent
		                WHERE i.inhrelid = c.oid AND parent.relnamespace = 'shared'::regnamespace)
		   AND (c.relrowsecurity OR c.relforcerowsecurity OR EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid))
		 ORDER BY 1
	`)
	if len(partitions) > 0 {
		t.Fatalf("tenant partitions must not enable row level security or carry policies: %s", strings.Join(partitions, ", "))
	}
}

func queryNames(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatalf("query relations failed: %v", err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan relation failed: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read relations failed: %v", err)
	}
	return names
}

func TestPostgresRestrictedDDLRolePrivileges(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)

	var (
		appCreateDatabase, appCreateSharedSchema bool
		ddlCreateDatabase, ddlCreateSharedSchema bool
		ddlExistingBusinessTableDML              bool
		ownerCreateDatabase, ownerReadsBusiness  bool
		provisionFunctionExists                  bool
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
		       ),
		       has_database_privilege('vogo_schema_owner', current_database(), 'CREATE'),
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_tables business_table
		            WHERE business_table.schemaname IN ('public', 'shared')
		              AND has_table_privilege('vogo_schema_owner', format('%I.%I', business_table.schemaname, business_table.tablename), 'SELECT')
		       ),
		       EXISTS (
		           SELECT 1 FROM pg_catalog.pg_proc WHERE proname = 'vogo_provision_tenant_schema'
		       )
	`).Scan(
		&appCreateDatabase,
		&appCreateSharedSchema,
		&ddlCreateDatabase,
		&ddlCreateSharedSchema,
		&ddlExistingBusinessTableDML,
		&ownerCreateDatabase,
		&ownerReadsBusiness,
		&provisionFunctionExists,
	); err != nil {
		t.Fatalf("query restricted database role privileges failed: %v", err)
	}
	if appCreateDatabase || appCreateSharedSchema {
		t.Fatal("vogo_app must not retain database or shared schema CREATE privileges")
	}
	if ddlCreateDatabase || ddlCreateSharedSchema || ddlExistingBusinessTableDML {
		t.Fatal("vogo_ddl must not have database/schema CREATE or existing business-table DML")
	}
	if ownerCreateDatabase || ownerReadsBusiness {
		t.Fatalf("vogo_schema_owner must not create schemas or read existing tables, create_db=%t select=%t", ownerCreateDatabase, ownerReadsBusiness)
	}
	if provisionFunctionExists {
		t.Fatal("tenant data must stay in the shared schema without a per-tenant schema provisioning function")
	}
}

func TestPostgresVisualTableUsesNoLoginOwnerAndTenantRLS(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	assertRestrictedLoginRole(t, "vogo_app")
	assertRestrictedLoginRole(t, "vogo_ddl")

	execSQL(t, db, `
		INSERT INTO public.tenant (id, name, status)
		VALUES
			('tenant_visual_a', 'Visual A', 1),
			('tenant_visual_b', 'Visual B', 1);
		SELECT public.vogo_create_tenant_partitions(id) FROM public.tenant WHERE id IN ('tenant_visual_a', 'tenant_visual_b');
	`)
	execAsRoleExpectError(t, db, "vogo_ddl", `CREATE TABLE shared.it_direct_ddl_denied (id bigint)`)
	execAsRoleExpectError(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table(
			'it_missing_tenant',
			'[{"name":"id","sqlType":"bigserial","comment":"","isPrimary":true,"nullable":false,"defaultValue":""}]'::jsonb,
			'must fail'
		)
	`)
	execAsRoleExpectError(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table(
			'tenant',
			'[{"name":"tenant_id","sqlType":"varchar(32)","comment":"","isPrimary":false,"nullable":false,"defaultValue":""}]'::jsonb,
			'must not shadow public.tenant'
		)
	`)
	execAsRoleExpectError(t, db, "vogo_ddl", `
		SELECT public.vogo_create_visual_table(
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
		SELECT public.vogo_create_visual_table('it_visual_order', $1::jsonb, 'visual order')
	`, visualColumns)

	{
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
		`, "shared", "it_visual_order").Scan(&owner, &rlsEnabled, &rlsForced, &policy); err != nil {
			t.Fatalf("inspect visual table failed: %v", err)
		}
		if owner != "vogo_schema_owner" || !rlsEnabled || !rlsForced || !policy {
			t.Fatalf("visual table is not hardened owner=%s rls=%t force=%t policy=%t", owner, rlsEnabled, rlsForced, policy)
		}
	}

	{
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
		`, "shared", "it_visual_order").Scan(&identityKind, &sequenceSchema); err != nil {
			t.Fatalf("inspect identity sequence failed: %v", err)
		}
		if identityKind != "d" || sequenceSchema != "shared" {
			t.Fatalf("visual table must use a shared-schema BY DEFAULT identity, kind=%q sequence_schema=%q", identityKind, sequenceSchema)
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
	// 不带 tenant_id 时取默认值 'default'，在别的租户里被租户隔离策略的 WITH CHECK 拒绝，不会写进平台租户。
	execAsRoleInTenantExpectError(t, db, "vogo_app", "tenant_visual_a", `
		INSERT INTO shared.it_visual_order (name) VALUES ('implicit tenant')
	`)
	execAsRoleExpectError(t, db, "vogo_app", `DROP TABLE shared.it_visual_order`)

	// 按标准建表模板：tenant_id 默认 'default'，主键是 (tenant_id, id)，主键就是租户索引，不另建 idx_<表>_tenant。
	var tenantDefault, primaryKey string
	var tenantOnlyIndexed bool
	if err := db.QueryRow(`
		SELECT pg_catalog.pg_get_expr(def.adbin, def.adrelid),
		       (SELECT pg_catalog.pg_get_constraintdef(con.oid) FROM pg_catalog.pg_constraint con
		         WHERE con.conrelid = def.adrelid AND con.contype = 'p'),
		       to_regclass('shared.idx_it_visual_order_tenant') IS NOT NULL
		  FROM pg_catalog.pg_attrdef def
		  JOIN pg_catalog.pg_attribute attribute ON attribute.attrelid = def.adrelid AND attribute.attnum = def.adnum
		 WHERE def.adrelid = 'shared.it_visual_order'::regclass AND attribute.attname = 'tenant_id'
	`).Scan(&tenantDefault, &primaryKey, &tenantOnlyIndexed); err != nil {
		t.Fatalf("inspect visual tenant column failed: %v", err)
	}
	if tenantDefault != "'default'::character varying" || primaryKey != "PRIMARY KEY (tenant_id, id)" || tenantOnlyIndexed {
		t.Fatalf("visual table must follow the standard template, tenant default=%s primary key=%s separate tenant index=%t",
			tenantDefault, primaryKey, tenantOnlyIndexed)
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
	const superOnlyMenus = "1800,1801,1803,1901,1902,1903,1904,2000,2001,2002,2003,2004,2005,2200,2210,2300,2301,2400,2401,2402,18010,18011,18012,18030,18031,19010,19011,19012,19020,19021,19040,19041,20010,20011,20020,20030,20031,20040,20041,20042,20050,22001,22002,22003,22004,22005,22006,22101,22102,22103,22104,23010,23011,23012,23013,23014,23015,23016,23017,23018,23019,24010,24011,24020,24021"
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
		INSERT INTO public.tenant (id, name, status)
		VALUES
			('tenant_cfg_a', 'Config Tenant A', 1),
			('tenant_cfg_b', 'Config Tenant B', 1);
		SELECT public.vogo_create_tenant_partitions(id) FROM public.tenant WHERE id IN ('tenant_cfg_a', 'tenant_cfg_b');
	`)
	execInTenantScope(t, db, "tenant_cfg_a", `
		INSERT INTO config_app (id, tenant_id, app_id, name, status)
		VALUES (920001, 'tenant_cfg_a', 'order-service', 'Order A', 1);
	`)
	execInTenantScope(t, db, "tenant_cfg_b", `
		INSERT INTO config_app (id, tenant_id, app_id, name, status)
		VALUES (920002, 'tenant_cfg_b', 'order-service', 'Order B', 1);
	`)

	assertTenantConfigAppNames(t, db, "tenant_cfg_a", []string{"Order A"})
	assertTenantConfigAppNames(t, db, "tenant_cfg_b", []string{"Order B"})
	execInTenantScopeExpectError(t, db, "tenant_cfg_a", `
		INSERT INTO config_app (id, tenant_id, app_id, name, status)
		VALUES (920003, 'tenant_cfg_a', 'order-service', 'Duplicate', 1);
	`)

	execInTenantScope(t, db, "tenant_cfg_a", `
		INSERT INTO config_environment (id, tenant_id, app_id, code, name, status)
		VALUES (921001, 'tenant_cfg_a', 920001, 'integration', 'Integration', 1);

		INSERT INTO config_instance
			(id, tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip)
		VALUES
			(930001, 'tenant_cfg_a', 920001, 921001, 'default', 'dc-a', 'application', 'key-1', '10.0.0.1'),
			(930002, 'tenant_cfg_a', 920001, 921001, 'default', 'dc-b', 'application', 'key-1', '10.0.0.1');
	`)
	execInTenantScopeExpectError(t, db, "tenant_cfg_a", `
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
	// 租户分区在各租户自己的 schema（tenant_<租户号>，注释是 vogo tenant <租户号>）里。先逐个删租户 schema（每个一条语句、一个事务），再删 shared 和 public：
	// 一次删光要同时锁住所有分区和它们的索引，锁表是整个实例共用的，租户多了会报 out of shared memory。
	rows, err := db.Query(`SELECT nspname FROM pg_namespace WHERE obj_description(oid, 'pg_namespace') LIKE 'vogo tenant %'`)
	if err != nil {
		t.Fatalf("list tenant schemas failed: %v", err)
	}
	var tenantSchemas []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan tenant schema failed: %v", err)
		}
		tenantSchemas = append(tenantSchemas, name)
	}
	rows.Close()
	for _, name := range tenantSchemas {
		execSQL(t, db, `DROP SCHEMA IF EXISTS "`+name+`" CASCADE`)
	}
	execSQL(t, db, `
		DROP SCHEMA IF EXISTS shared CASCADE;
		DROP SCHEMA IF EXISTS public CASCADE;
	`)

	for _, filename := range []string{"public.sql", "tenant_partitions.sql", "shared.sql", "roles.sql", "devtool.sql"} {
		initPath := filepath.Join("..", "..", "..", "manifest", "sql", filename)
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
	execInTenantScope(t, db, tenantId, `
		INSERT INTO admin_user (id, tenant_id, username, password, real_name, status)
		VALUES ($1, $2, $3, 'x', $3, 1);
	`, id, tenantId, username)
}

func assertVisibleUsers(t *testing.T, db *sql.DB, tenantId string, expected []string) {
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
	if _, err = tx.Exec(sharedSearchPathSQL); err != nil {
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

func execInTenantScope(t *testing.T, db *sql.DB, tenantId, sqlText string, args ...any) {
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
	if _, err = tx.Exec(sharedSearchPathSQL); err != nil {
		t.Fatalf("set search_path failed: %v", err)
	}
	if _, err = tx.Exec(sqlText, args...); err != nil {
		t.Fatalf("exec scoped sql failed: %v", err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatalf("commit scope failed: %v", err)
	}
}

func execInTenantScopeExpectError(t *testing.T, db *sql.DB, tenantId, sqlText string, args ...any) {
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
	if _, err = tx.Exec(sharedSearchPathSQL); err != nil {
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
	// 业务代码写入时总带 tenant_id；按标准建表模板默认值是 'default'，只对平台租户成立。
	if err = tx.QueryRow(`INSERT INTO shared.it_visual_order (tenant_id, name) VALUES ($1, $2) RETURNING tenant_id`, tenantId, name).Scan(&insertedTenantId); err != nil {
		t.Fatalf("insert visual order failed: %v", err)
	}
	if insertedTenantId != tenantId {
		t.Fatalf("visual tenant expected %s, got %s", tenantId, insertedTenantId)
	}
	if err = tx.Commit(); err != nil {
		t.Fatalf("commit visual insert failed: %v", err)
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
