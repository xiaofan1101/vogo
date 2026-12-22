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
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/internal/test/pgtest/pgdsn"
)

const databaseSecurityIntegrationEnv = "VOGO_PG_SECURITY_ASSERT_INITIALIZED"

func TestReadDatabaseRoleSecurityAgainstInitializedPostgres(t *testing.T) {
	if strings.TrimSpace(os.Getenv(databaseSecurityIntegrationEnv)) != "1" {
		t.Skipf("set %s=1 after applying public.sql, shared.sql, roles.sql and devtool.sql to the integration database", databaseSecurityIntegrationEnv)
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
	} {
		t.Run(testCase.role, func(t *testing.T) {
			db := newRoleSecurityIntegrationDB(t, rawDSN, testCase.role)
			role, err := readDatabaseRoleSecurity(context.Background(), db)
			if err != nil {
				t.Fatalf("read effective role security failed: %v", err)
			}
			if role.Name != testCase.role {
				t.Fatal("expected the restricted application role on the effective database connection")
			}
			if err = testCase.validate("product", role); err != nil {
				t.Fatalf("initialized restricted role failed production startup validation: %v; role=%+v", err, role)
			}
		})
	}
}

func TestReadDatabaseRoleSecurityRejectsSchemaOwnerMembers(t *testing.T) {
	if strings.TrimSpace(os.Getenv(databaseSecurityIntegrationEnv)) != "1" {
		t.Skipf("set %s=1 after applying public.sql, shared.sql, roles.sql and devtool.sql to the integration database", databaseSecurityIntegrationEnv)
	}
	rawDSN := strings.TrimSpace(os.Getenv("VOGO_PG_INTEGRATION_DSN"))
	if rawDSN == "" {
		t.Fatal("VOGO_PG_INTEGRATION_DSN is required")
	}

	ctx := context.Background()
	adminDB, err := pgdsn.Open(ctx, rawDSN, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })
	probeRole := fmt.Sprintf("vogo_schema_owner_probe_%d", time.Now().UnixNano())
	if _, err := adminDB.ExecContext(ctx, "CREATE ROLE "+probeRole+" NOLOGIN"); err != nil {
		t.Fatalf("create schema owner membership probe failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), "REVOKE vogo_schema_owner FROM "+probeRole)
		_, _ = adminDB.ExecContext(context.Background(), "DROP ROLE IF EXISTS "+probeRole)
	})
	if _, err := adminDB.ExecContext(ctx, "GRANT vogo_schema_owner TO "+probeRole); err != nil {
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
	parsed, err := pgdsn.Parse(rawDSN)
	if err != nil {
		t.Fatal(err)
	}
	// 受限账号回归直接检查 pgtest 为业务代码配置的真实连接，不能改写它的密码或切换角色。
	if parsed.User != nil && parsed.User.Username() == role {
		pgtest.RequireDB(t)
		db := g.DB()
		checkRoleConnection(t, db, parsed)
		return db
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
	t.Cleanup(func() { _ = db.Close(context.Background()) })
	checkRoleConnection(t, db, parsed)
	return db
}

func checkRoleConnection(t *testing.T, db gdb.DB, target *url.URL) {
	t.Helper()
	pool, err := db.Master()
	if err != nil {
		t.Fatal("failed to initialize test connection")
	}
	if err = pgdsn.Check(t.Context(), pool, strings.TrimPrefix(target.Path, "/"), target.User.Username(), false); err != nil {
		t.Fatal(err)
	}
}

func TestStartupEveryConfiguredNodePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	if os.Getenv(databaseSecurityIntegrationEnv) != "1" {
		t.Skip("requires initialized database")
	}
	raw := os.Getenv(pgtest.PostgresDSNEnv)
	u, err := pgdsn.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.User.Username() == "vogo_app" {
		t.Skip("requires the test administrator")
	}
	restricted := *newRoleSecurityIntegrationDB(t, raw, "vogo_app").GetConfig()
	admin := restricted
	admin.User = u.User.Username()
	admin.Pass, _ = u.User.Password()
	admin.Role = "slave"
	// GoFrame routes reads to the slave. An unsafe master must not go unnoticed either.
	if err = validateDatabaseNodes(t.Context(), "product", gdb.ConfigGroup{restricted, admin}); err == nil || !strings.Contains(err.Error(), "[1]") {
		t.Fatalf("unsafe second node: %v", err)
	}
	admin.Role = ""
	safeSlave := restricted
	safeSlave.Role = "slave"
	if err = validateDatabaseNodes(t.Context(), "product", gdb.ConfigGroup{admin, safeSlave}); err == nil || !strings.Contains(err.Error(), "[0]") {
		t.Fatalf("unsafe first node: %v", err)
	}
	if err = validateDatabaseNodes(t.Context(), "product", gdb.ConfigGroup{restricted, safeSlave}); err != nil {
		t.Fatalf("two restricted connections rejected: %v", err)
	}
}
