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
			"../../../manifest/sql/tenant_partitions.sql",
			"../../../manifest/sql/shared.sql",
			"../../../manifest/sql/roles.sql",
			"../../../manifest/sql/devtool.sql",
		} {
			sql := readInitSQL(t, path)
			if strings.HasSuffix(path, "tenant_partitions.sql") {
				// 清除租户的函数在运行时删到期租户的分区和空 schema；初始化本身不删任何东西，删表只能写在这个函数里。
				sql = dollarQuotedBody.ReplaceAllStringFunc(sql, func(body string) string {
					if strings.Contains(body, "'tenant % is not ready for purge'") {
						return ""
					}
					return body
				})
			}
			for _, destructive := range []string{"DROP SCHEMA", "DROP TABLE", "TRUNCATE"} {
				t.Assert(strings.Contains(strings.ToUpper(sql), destructive), false)
			}
		}
	})
}

// dollarQuotedBody 匹配 tenant_partitions.sql 里一个函数的 $$ ... $$ 函数体。
var dollarQuotedBody = regexp.MustCompile(`(?s)\$\$.*?\$\$`)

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
		// 除初始化 SQL 外，只有手工测试数据的装入和清理两个文件（见 docs/vogo/development/test-data.md）；
		// 它们不属于初始化，建库、集成测试和打包都按文件名只执行五个初始化文件。
		t.Assert(sqlFiles, []string{
			"../../../manifest/sql/devtool.sql",
			"../../../manifest/sql/public.sql",
			"../../../manifest/sql/roles.sql",
			"../../../manifest/sql/shared.sql",
			"../../../manifest/sql/tenant_partitions.sql",
			"../../../manifest/sql/test-data-cleanup.sql",
			"../../../manifest/sql/test-data.sql",
		})

		initMatches, err := filepath.Glob("../../../manifest/sql/*.sql")
		t.AssertNil(err)
		t.Assert(initMatches, []string{
			"../../../manifest/sql/devtool.sql",
			"../../../manifest/sql/public.sql",
			"../../../manifest/sql/roles.sql",
			"../../../manifest/sql/shared.sql",
			"../../../manifest/sql/tenant_partitions.sql",
			"../../../manifest/sql/test-data-cleanup.sql",
			"../../../manifest/sql/test-data.sql",
		})

		migrationMatches, err := filepath.Glob("../../../manifest/migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(migrationMatches), 0)

		tenantMigrationMatches, err := filepath.Glob("../../../manifest/tenant_migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(tenantMigrationMatches), 0)
	})
}

// 初始化 SQL 分三类，执行人不同：public.sql、shared.sql 只建表、索引、RLS 和写种子数据，由 Archery 等建表账号执行，
// 不出现任何账号名和授权；roles.sql 是交给运维的运行账号和授权（线上只有这一个运行账号）；devtool.sql 是开发环境的
// 可视化建表账号和受控建表函数，线上不执行。
func TestInitSQLSeparatesSchemaFromAccounts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// 账号和授权语句按行首关键字找（表名 platform_member_oauth_grant 之类不能算作 GRANT），账号名按出现即算。
		accountStatement := regexp.MustCompile(`(?im)^\s*(?:(?:CREATE ROLE|ALTER ROLE|GRANT|REVOKE|ALTER DEFAULT PRIVILEGES)\b|DO \$)|OWNER TO|\bON DATABASE\b|vogo_(?:app|ddl|schema_owner)\b|FUNCTION public\.vogo_create_visual_table`)
		for _, path := range []string{"../../../manifest/sql/public.sql", "../../../manifest/sql/shared.sql"} {
			if found := accountStatement.FindString(readInitSQL(t, path)); found != "" {
				t.Fatalf("%s must only create tables and seed data, but contains %q; accounts and grants belong to roles.sql or devtool.sql", path, found)
			}
		}
		roles := strings.ToUpper(readInitSQL(t, "../../../manifest/sql/roles.sql"))
		for _, statement := range []string{
			"CREATE ROLE VOGO_APP", "GRANT USAGE ON SCHEMA PUBLIC, SHARED TO VOGO_APP",
			"ON ALL TABLES IN SCHEMA PUBLIC, SHARED TO VOGO_APP", "ALTER DEFAULT PRIVILEGES FOR ROLE",
		} {
			if !strings.Contains(roles, statement) {
				t.Fatalf("roles.sql must contain %q", statement)
			}
		}
		for _, devOnly := range []string{"VOGO_DDL", "VOGO_SCHEMA_OWNER", "VOGO_CREATE_VISUAL_TABLE"} {
			if strings.Contains(roles, devOnly) {
				t.Fatalf("roles.sql runs in production and must not set up the development-only %q", devOnly)
			}
		}
		for _, statement := range []string{
			"GRANT EXECUTE ON FUNCTION PUBLIC.VOGO_CREATE_TENANT_PARTITIONS(TEXT), PUBLIC.VOGO_DROP_TENANT_PARTITION(TEXT, TEXT) TO VOGO_APP",
			"SELECT PUBLIC.VOGO_CREATE_TENANT_PARTITIONS(ID) FROM PUBLIC.TENANT",
		} {
			if !strings.Contains(roles, statement) {
				t.Fatalf("roles.sql must contain %q", statement)
			}
		}
		// tenant_partitions.sql 由建表账号执行：只建分区函数，不出现账号名，授权只有把函数的默认执行权限从 PUBLIC 收回。
		partitions := readInitSQL(t, "../../../manifest/sql/tenant_partitions.sql")
		partitionAccount := regexp.MustCompile(`(?im)^\s*(?:CREATE ROLE|ALTER ROLE|GRANT|ALTER DEFAULT PRIVILEGES)\b|OWNER TO|\bON DATABASE\b|vogo_(?:app|ddl|schema_owner)\b`)
		if found := partitionAccount.FindString(dollarQuotedBody.ReplaceAllString(partitions, "")); found != "" {
			t.Fatalf("tenant_partitions.sql must not set up accounts or grants, but contains %q", found)
		}
		for _, routine := range []string{
			"FUNCTION public.vogo_sync_tenant_partition(regclass, regclass)", "FUNCTION public.vogo_ensure_tenant_partitions(text)",
			"FUNCTION public.vogo_create_tenant_partitions(text)",
			"FUNCTION public.vogo_drop_tenant_partition(text, text)", "PROCEDURE public.vogo_sync_tenant_partitions()",
		} {
			if !strings.Contains(partitions, "REVOKE ALL ON "+routine+" FROM PUBLIC;") {
				t.Fatalf("tenant_partitions.sql must revoke the default execute privilege of %s from PUBLIC", routine)
			}
		}
		devtool := strings.ToUpper(readInitSQL(t, "../../../manifest/sql/devtool.sql"))
		for _, statement := range []string{
			"CREATE ROLE VOGO_DDL", "CREATE ROLE VOGO_SCHEMA_OWNER", "FUNCTION PUBLIC.VOGO_CREATE_VISUAL_TABLE",
			"OWNER TO VOGO_SCHEMA_OWNER", "GRANT EXECUTE ON FUNCTION PUBLIC.VOGO_CREATE_VISUAL_TABLE(TEXT, JSONB, TEXT) TO VOGO_DDL",
		} {
			if !strings.Contains(devtool, statement) {
				t.Fatalf("devtool.sql must contain %q", statement)
			}
		}
	})
}
