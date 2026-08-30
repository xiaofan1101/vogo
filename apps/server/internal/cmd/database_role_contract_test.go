package cmd

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestRepositorySeparatesRestrictedAppRoleFromDatabaseAdmin(t *testing.T) {
	config := readRepositoryFile(t, "../../manifest/config/config.yaml")
	roleConfig := regexp.MustCompile(`(?s)database:\s+default:.*?user:\s*"vogo_app".*?admin:.*?user:\s*"postgres"`)
	if !roleConfig.MatchString(config) {
		t.Fatal("database.default must use vogo_app while database.admin keeps the PostgreSQL admin role")
	}

	dockerInit := readRepositoryFile(t, "../../../docker/postgres/init/init.sql")
	for _, expected := range []string{
		"CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS",
		"GRANT CONNECT, CREATE ON DATABASE vogo TO vogo_app",
	} {
		if !strings.Contains(dockerInit, expected) {
			t.Fatalf("docker PostgreSQL initialization is missing %q", expected)
		}
	}
	if strings.Contains(dockerInit, "OWNER TO vogo_app") {
		t.Fatal("the runtime app role must not own the database")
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
		"CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS",
		"ALTER ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS",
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
		"GRANT USAGE, CREATE ON SCHEMA shared TO vogo_app",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA shared TO vogo_app",
		"GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA shared TO vogo_app",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app",
	} {
		if !strings.Contains(sharedSQL, expected) {
			t.Fatalf("shared initialization is missing %q", expected)
		}
	}

	if strings.Contains(publicSQL+sharedSQL, "OWNER TO vogo_app") {
		t.Fatal("the runtime app role must not own database objects created by the admin initialization account")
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
