package repocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestInitSQLOnlySeedsDefaultAdmin(t *testing.T) {
	sql, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	seed := regexp.MustCompile(`(?s)INSERT INTO shared\.admin_user \(.*?;`).FindString(string(sql))
	if strings.Count(seed, "'default'") != 1 || !strings.Contains(seed, "'admin'") {
		t.Fatal("initialization must create only the default admin account")
	}
}

func TestInitSQLDoesNotDestroyExistingDatabaseObjects(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, path := range []string{
			"../../../manifest/sql/roles.sql",
			"../../../manifest/sql/public.sql",
			"../../../manifest/sql/shared.sql",
		} {
			sql := strings.ToUpper(readInitSQL(t, path))
			for _, destructive := range []string{"DROP SCHEMA", "DROP TABLE", "TRUNCATE"} {
				t.Assert(strings.Contains(sql, destructive), false)
			}
		}
	})
}

func readInitSQL(t *gtest.T, path string) string {
	raw, err := os.ReadFile(path)
	t.AssertNil(err)
	return string(raw)
}

func TestInitSQLDoesNotIgnoreOrOverwriteConflicts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, path := range []string{
			"../../../manifest/sql/public.sql",
			"../../../manifest/sql/shared.sql",
		} {
			sql := strings.ToUpper(readInitSQL(t, path))

			t.Assert(strings.Contains(sql, "ON CONFLICT"), false)
			t.Assert(strings.Contains(sql, "DO UPDATE"), false)
			t.Assert(strings.Contains(sql, "DO NOTHING"), false)
		}
	})
}

func TestSQLContainsOnlyCurrentInitialization(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var sqlFiles []string
		err := filepath.WalkDir("../../..", func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".sql" {
				return nil
			}
			sqlFiles = append(sqlFiles, filepath.ToSlash(path))
			return nil
		})
		t.AssertNil(err)
		t.Assert(sqlFiles, []string{
			"../../../manifest/sql/public.sql",
			"../../../manifest/sql/roles.sql",
			"../../../manifest/sql/shared.sql",
		})

		initMatches, err := filepath.Glob("../../../manifest/sql/*.sql")
		t.AssertNil(err)
		t.Assert(initMatches, []string{
			"../../../manifest/sql/public.sql",
			"../../../manifest/sql/roles.sql",
			"../../../manifest/sql/shared.sql",
		})

		migrationMatches, err := filepath.Glob("../../../manifest/migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(migrationMatches), 0)

		tenantMigrationMatches, err := filepath.Glob("../../../manifest/tenant_migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(tenantMigrationMatches), 0)
	})
}

// 线上没有超级用户：roles.sql 由运维用超级用户执行一次（建账号、设置账号属性、数据库和 public schema 的权限、受控建表函数的属主），
// public.sql、shared.sql 由数据库属主账号执行，里面不能有只有超级用户才能执行的语句。
func TestSchemaInitSQLNeedsNoSuperuser(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		superuserOnly := []string{"CREATE ROLE", "ALTER ROLE", "OWNER TO", " ON DATABASE", "ON SCHEMA PUBLIC", "REVOKE VOGO_SCHEMA_OWNER", "FUNCTION PUBLIC.VOGO_CREATE_VISUAL_TABLE"}
		for _, path := range []string{"../../../manifest/sql/public.sql", "../../../manifest/sql/shared.sql"} {
			sql := strings.ToUpper(readInitSQL(t, path))
			for _, statement := range superuserOnly {
				if strings.Contains(sql, statement) {
					t.Fatalf("%s must run as the database owner without superuser, but contains %q; move it to roles.sql", path, statement)
				}
			}
		}
		roles := strings.ToUpper(readInitSQL(t, "../../../manifest/sql/roles.sql"))
		for _, statement := range []string{
			"CREATE ROLE VOGO_APP", "CREATE ROLE VOGO_DDL", "CREATE ROLE VOGO_SCHEMA_OWNER", "REVOKE VOGO_SCHEMA_OWNER FROM VOGO_APP, VOGO_DDL",
			"FUNCTION PUBLIC.VOGO_CREATE_VISUAL_TABLE", "OWNER TO VOGO_SCHEMA_OWNER", "GRANT EXECUTE ON FUNCTION PUBLIC.VOGO_CREATE_VISUAL_TABLE(TEXT, JSONB, TEXT) TO VOGO_DDL",
		} {
			if !strings.Contains(roles, statement) {
				t.Fatalf("roles.sql must contain %q", statement)
			}
		}
	})
}
