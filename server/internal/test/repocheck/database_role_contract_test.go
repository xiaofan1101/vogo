package repocheck

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
)

func TestRepositoryUsesRestrictedDatabaseRoles(t *testing.T) {
	config, err := gjson.LoadContent([]byte(readRepositoryFile(t, "../../../manifest/config/config.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	defaultUser := config.Get("database.default.user").String()
	ddlUser := config.Get("database.ddl.user").String()
	if defaultUser != "vogo_app" || ddlUser != "vogo_ddl" {
		t.Fatalf("database.default must use vogo_app and database.ddl must use vogo_ddl: default=%q ddl=%q", defaultUser, ddlUser)
	}

	dockerInit := readRepositoryFile(t, "../../../../docker/postgres/init/init.sql")
	for _, expected := range []string{
		"CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"CREATE ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"CREATE ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT",
		"REVOKE vogo_schema_owner FROM vogo_app, vogo_ddl",
		"GRANT CONNECT ON DATABASE vogo TO vogo_app",
		"GRANT CONNECT ON DATABASE vogo TO vogo_ddl",
	} {
		if !strings.Contains(dockerInit, expected) {
			t.Fatalf("docker PostgreSQL initialization is missing %q", expected)
		}
	}
	for _, forbidden := range []string{
		"GRANT CONNECT, CREATE ON DATABASE vogo TO vogo_app",
		"GRANT CREATE ON DATABASE vogo TO vogo_app",
		"GRANT CREATE ON DATABASE vogo TO vogo_ddl",
		"GRANT CREATE ON DATABASE vogo TO vogo_schema_owner",
		"OWNER TO vogo_app",
		"OWNER TO vogo_ddl",
	} {
		if strings.Contains(dockerInit, forbidden) {
			t.Fatalf("docker PostgreSQL initialization must not contain %q", forbidden)
		}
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
