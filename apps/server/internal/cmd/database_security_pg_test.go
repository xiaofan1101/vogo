package cmd

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
)

const databaseSecurityIntegrationEnv = "VOGO_PG_SECURITY_ASSERT_INITIALIZED"

func TestReadDatabaseRoleSecurityAgainstInitializedPostgres(t *testing.T) {
	if strings.TrimSpace(os.Getenv(databaseSecurityIntegrationEnv)) != "1" {
		t.Skipf("set %s=1 after applying roles.sql, public.sql and shared.sql to the integration database", databaseSecurityIntegrationEnv)
	}
	rawDSN := strings.TrimSpace(os.Getenv("VOGO_PG_INTEGRATION_DSN"))
	if rawDSN == "" {
		t.Fatal("VOGO_PG_INTEGRATION_DSN is required")
	}

	for _, testCase := range []struct {
		role     string
		validate func(string, databaseRoleSecurity) error
	}{
		{role: "vogo_app", validate: validateDatabaseRoleForMode},
		{role: "vogo_ddl", validate: validateDDLDatabaseRoleForMode},
	} {
		t.Run(testCase.role, func(t *testing.T) {
			db := newRoleSecurityIntegrationDB(t, rawDSN, testCase.role)
			role, err := readDatabaseRoleSecurity(context.Background(), db)
			if err != nil {
				t.Fatalf("read effective role security failed: %v", err)
			}
			if err = testCase.validate("product", role); err != nil {
				t.Fatalf("initialized restricted role failed production startup validation: %v; role=%+v", err, role)
			}
		})
	}
}

func TestReadDatabaseRoleSecurityRejectsSchemaOwnerMembers(t *testing.T) {
	if strings.TrimSpace(os.Getenv(databaseSecurityIntegrationEnv)) != "1" {
		t.Skipf("set %s=1 after applying roles.sql, public.sql and shared.sql to the integration database", databaseSecurityIntegrationEnv)
	}
	rawDSN := strings.TrimSpace(os.Getenv("VOGO_PG_INTEGRATION_DSN"))
	if rawDSN == "" {
		t.Fatal("VOGO_PG_INTEGRATION_DSN is required")
	}

	ctx := context.Background()
	adminDB := newRawSecurityIntegrationDB(t, rawDSN)
	probeRole := fmt.Sprintf("vogo_schema_owner_probe_%d", time.Now().UnixNano())
	if _, err := adminDB.Exec(ctx, "CREATE ROLE "+probeRole+" NOLOGIN"); err != nil {
		t.Fatalf("create schema owner membership probe failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.Exec(context.Background(), "REVOKE vogo_schema_owner FROM "+probeRole)
		_, _ = adminDB.Exec(context.Background(), "DROP ROLE IF EXISTS "+probeRole)
	})
	if _, err := adminDB.Exec(ctx, "GRANT vogo_schema_owner TO "+probeRole); err != nil {
		t.Fatalf("grant schema owner membership probe failed: %v", err)
	}

	appDB := newRoleSecurityIntegrationDB(t, rawDSN, "vogo_app")
	role, err := readDatabaseRoleSecurity(ctx, appDB)
	if err != nil {
		t.Fatalf("read role security with schema owner member failed: %v", err)
	}
	if !role.SchemaOwnerHasMembers {
		t.Fatal("startup inspection must detect every member of the NOLOGIN schema owner role")
	}
	if err = validateDatabaseRoleForMode("product", role); err == nil {
		t.Fatal("production startup must reject a schema owner role that has any member")
	}
}

func newRoleSecurityIntegrationDB(t *testing.T, rawDSN, role string) gdb.DB {
	t.Helper()
	parsed, err := url.Parse(rawDSN)
	if err != nil {
		t.Fatal(err)
	}
	password := "123456"
	parsed.User = url.UserPassword(role, password)
	port := parsed.Port()
	if port == "" {
		port = "5432"
	}
	db, err := gdb.New(gdb.ConfigNode{
		Type:  "pgsql",
		Host:  parsed.Hostname(),
		Port:  port,
		User:  role,
		Pass:  password,
		Name:  strings.TrimPrefix(parsed.Path, "/"),
		Extra: parsed.Query().Encode(),
	})
	if err != nil {
		t.Fatalf("create GoFrame PostgreSQL connection for %s failed: %v", role, err)
	}
	return db
}

func newRawSecurityIntegrationDB(t *testing.T, rawDSN string) gdb.DB {
	t.Helper()
	parsed, err := url.Parse(rawDSN)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.User == nil || parsed.User.Username() == "" {
		t.Fatal("VOGO_PG_INTEGRATION_DSN must include an admin username")
	}
	username := parsed.User.Username()
	password, _ := parsed.User.Password()
	port := parsed.Port()
	if port == "" {
		port = "5432"
	}
	db, err := gdb.New(gdb.ConfigNode{
		Type:  "pgsql",
		Host:  parsed.Hostname(),
		Port:  port,
		User:  username,
		Pass:  password,
		Name:  strings.TrimPrefix(parsed.Path, "/"),
		Extra: parsed.Query().Encode(),
	})
	if err != nil {
		t.Fatal("create GoFrame PostgreSQL admin connection failed")
	}
	return db
}
