package cmd

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestRepositorySeparatesRestrictedAppRoleFromDatabaseAdmin(t *testing.T) {
	config := readRepositoryFile(t, "../../manifest/config/config.yaml")
	roleConfig := regexp.MustCompile(`(?s)database:\s+default:.*?user:\s*"vogo_app".*?ddl:.*?user:\s*"vogo_ddl".*?admin:.*?user:\s*"postgres"`)
	if !roleConfig.MatchString(config) {
		t.Fatal("database.default must use vogo_app, database.ddl must use vogo_ddl, and database.admin must keep the PostgreSQL admin role")
	}

	dockerInit := readRepositoryFile(t, "../../../docker/postgres/init/init.sql")
	for _, expected := range []string{
		"CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"CREATE ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"CREATE ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"REVOKE vogo_schema_owner FROM vogo_app, vogo_ddl",
		"GRANT CONNECT ON DATABASE vogo TO vogo_app",
		"GRANT CONNECT ON DATABASE vogo TO vogo_ddl",
		"GRANT CREATE ON DATABASE vogo TO vogo_schema_owner",
	} {
		if !strings.Contains(dockerInit, expected) {
			t.Fatalf("docker PostgreSQL initialization is missing %q", expected)
		}
	}
	for _, forbidden := range []string{
		"GRANT CONNECT, CREATE ON DATABASE vogo TO vogo_app",
		"GRANT CREATE ON DATABASE vogo TO vogo_app",
		"GRANT CREATE ON DATABASE vogo TO vogo_ddl",
		"OWNER TO vogo_app",
		"OWNER TO vogo_ddl",
	} {
		if strings.Contains(dockerInit, forbidden) {
			t.Fatalf("docker PostgreSQL initialization must not contain %q", forbidden)
		}
	}
}

func TestInitSQLGrantsAppRoleOnlyRequiredSchemaDataPrivileges(t *testing.T) {
	publicSQL := readRepositoryFile(t, "../../manifest/sql/public.sql")
	sharedSQL := readRepositoryFile(t, "../../manifest/sql/shared.sql")
	if !strings.Contains(publicSQL, "REVOKE CREATE ON SCHEMA public FROM PUBLIC") {
		t.Fatal("public schema creation must not remain available to every database role")
	}
	if strings.Contains(strings.ToUpper(publicSQL), "GRANT ALL ON SCHEMA PUBLIC TO PUBLIC") {
		t.Fatal("public schema must not grant CREATE to every database role")
	}

	for _, expected := range []string{
		"CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"CREATE ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"CREATE ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"ALTER ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"ALTER ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"ALTER ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"REVOKE vogo_schema_owner FROM vogo_app, vogo_ddl",
		"REVOKE CREATE ON DATABASE",
		"GRANT USAGE ON SCHEMA public TO vogo_app",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO vogo_app",
		"GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO vogo_app",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app",
	} {
		if !strings.Contains(publicSQL, expected) {
			t.Fatalf("public initialization is missing %q", expected)
		}
	}

	for _, expected := range []string{
		"REVOKE CREATE ON SCHEMA shared FROM vogo_app",
		"REVOKE ALL ON SCHEMA shared FROM vogo_ddl",
		"GRANT USAGE ON SCHEMA shared TO vogo_app",
		"GRANT USAGE, CREATE ON SCHEMA shared TO vogo_schema_owner",
		"GRANT SELECT ON ALL TABLES IN SCHEMA shared TO vogo_schema_owner",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT SELECT ON TABLES TO vogo_schema_owner",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA shared TO vogo_app",
		"GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA shared TO vogo_app",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app",
	} {
		if !strings.Contains(sharedSQL, expected) {
			t.Fatalf("shared initialization is missing %q", expected)
		}
	}

	for _, forbidden := range []string{
		"GRANT USAGE, CREATE ON SCHEMA shared TO vogo_app",
		"GRANT USAGE, CREATE ON SCHEMA shared TO vogo_ddl",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA shared TO vogo_ddl",
		"ALTER DEFAULT PRIVILEGES FOR ROLE vogo_ddl",
		"OWNER TO vogo_app",
		"OWNER TO vogo_ddl",
	} {
		if strings.Contains(publicSQL+sharedSQL, forbidden) {
			t.Fatalf("runtime/DDL role separation must not contain %q", forbidden)
		}
	}
}

func TestVisualTableFunctionOwnsAndIsolatesCreatedTables(t *testing.T) {
	publicSQL := readRepositoryFile(t, "../../manifest/sql/public.sql")
	for _, expected := range []string{
		"CREATE OR REPLACE FUNCTION public.vogo_create_visual_table",
		"SECURITY DEFINER",
		"SET search_path = pg_catalog, pg_temp",
		"ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY",
		"ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY",
		"CREATE POLICY %I ON %I.%I",
		"octet_length(column_specs::text) > 524288",
		"column_type = 'serial'",
		"integer GENERATED BY DEFAULT AS IDENTITY",
		"column_type = 'bigserial'",
		"bigint GENERATED BY DEFAULT AS IDENTITY",
		"REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) FROM PUBLIC",
		"REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) FROM vogo_app",
		"GRANT EXECUTE ON FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) TO vogo_ddl",
	} {
		if !strings.Contains(publicSQL, expected) {
			t.Fatalf("visual table SECURITY DEFINER contract missing %q", expected)
		}
	}
	if strings.Contains(publicSQL, "GRANT EXECUTE ON FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) TO PUBLIC") {
		t.Fatal("visual table creation must not be executable by PUBLIC")
	}
}

func TestTenantSchemaProvisionFunctionUsesHardenedSecurityDefiner(t *testing.T) {
	publicSQL := readRepositoryFile(t, "../../manifest/sql/public.sql")
	for _, expected := range []string{
		"CREATE OR REPLACE FUNCTION public.vogo_provision_tenant_schema",
		"SECURITY DEFINER",
		"SET search_path = pg_catalog, pg_temp",
		"REVOKE ALL ON FUNCTION public.vogo_provision_tenant_schema(text) FROM PUBLIC",
		"REVOKE ALL ON FUNCTION public.vogo_provision_tenant_schema(text) FROM vogo_ddl",
		"GRANT EXECUTE ON FUNCTION public.vogo_provision_tenant_schema(text) TO vogo_app",
		"schema_mode = 'isolated'",
		"schema_name = target_schema",
		"octet_length(target_schema) > 63",
		"CREATE SCHEMA %I AUTHORIZATION vogo_schema_owner",
		"CREATE TABLE %I.%I (LIKE %I.%I INCLUDING ALL)",
		"relation.relrowsecurity",
		"relation.relforcerowsecurity",
		"policy.policyname = ('tenant_isolation_' || table_info.tablename)::name",
	} {
		if !strings.Contains(publicSQL, expected) {
			t.Fatalf("tenant schema provision function is missing %q", expected)
		}
	}
	if strings.Contains(publicSQL, "GRANT EXECUTE ON FUNCTION public.vogo_provision_tenant_schema(text) TO PUBLIC") {
		t.Fatal("tenant schema provision function must not be executable by PUBLIC")
	}
	if strings.Contains(publicSQL, "CREATE SCHEMA IF NOT EXISTS %I AUTHORIZATION vogo_schema_owner") ||
		strings.Contains(publicSQL, "CREATE TABLE IF NOT EXISTS %I.%I") {
		t.Fatal("isolated tenant provisioning must fail on hostile pre-existing objects")
	}
	if !strings.Contains(publicSQL, "CREATE UNIQUE INDEX uk_tenant_isolated_schema_name ON public.tenant") {
		t.Fatal("isolated tenant schema_name must have a database-level unique constraint")
	}

	sharedSQL := readRepositoryFile(t, "../../manifest/sql/shared.sql")
	if strings.Contains(sharedSQL, "ALTER TABLE shared.app_config ENABLE ROW LEVEL SECURITY") ||
		strings.Contains(sharedSQL, "CREATE POLICY tenant_isolation_app_config") {
		t.Fatal("shared.app_config must remain a shared platform configuration table, not an isolated tenant table source")
	}
}

func TestVisualTableDDLIsExposedOnlyThroughThePlatformControlPlane(t *testing.T) {
	cmdSource := readRepositoryFile(t, "cmd.go")
	if count := strings.Count(cmdSource, "group.Bind(admin.Gen.CreateTable)"); count != 1 {
		t.Fatalf("visual table DDL must be bound only once under /admin/platform/gen, got %d bindings", count)
	}

	permissionSource := readRepositoryFile(t, "../middleware/permission.go")
	if strings.Contains(permissionSource, `"POST /admin/gen/create-table"`) {
		t.Fatal("legacy tenant control plane must not expose visual table DDL")
	}
	if !strings.Contains(permissionSource, `"POST /admin/platform/gen/create-table"`) {
		t.Fatal("platform visual table DDL permission rule is missing")
	}

	frontendAPI := readRepositoryFile(t, "../../../web-antd-vogo/src/api/dev/gen.ts")
	if !strings.Contains(frontendAPI, "/admin/platform/gen/create-table") {
		t.Fatal("frontend visual table DDL must use the platform-only endpoint")
	}
	platformPermission := readRepositoryFile(t, "../service/system/platform_permission.go")
	if !strings.Contains(platformPermission, `protectedPlatformAuthCodePrefixes = []string{"tenant:", "dev:", "platform:member-oauth-app:"}`) ||
		!strings.Contains(platformPermission, `path == "/dev"`) {
		t.Fatal("tenant packages and menus must keep developer tools platform-only")
	}
}

func readRepositoryFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
