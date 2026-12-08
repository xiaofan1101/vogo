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
			"../../../manifest/sql/shared.sql",
		})

		initMatches, err := filepath.Glob("../../../manifest/sql/*.sql")
		t.AssertNil(err)
		t.Assert(initMatches, []string{
			"../../../manifest/sql/public.sql",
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
