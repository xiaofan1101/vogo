package relations

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/library/tenancy"
)

func TestOrphanSoftDeleteMetadataMatchesSharedSchema(t *testing.T) {
	sql, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tenancy.TenantScopedTableNames() {
		pattern := regexp.MustCompile(`(?s)CREATE TABLE shared\.` + regexp.QuoteMeta(table) + `\s*\((.*?)\n\) PARTITION BY LIST \(tenant_id\);`)
		match := pattern.FindSubmatch(sql)
		if len(match) != 2 {
			t.Fatalf("shared table %s not found", table)
		}
		_, got := tenantSoftDeleteTables[table]
		want := strings.Contains(string(match[1]), "\n    deleted_at ")
		if got != want {
			t.Fatalf("soft-delete metadata for %s = %v, want %v", table, got, want)
		}
	}
}

// 代码生成的模块登记的表算作软删除表（生成的表都有 deleted_at），引用它的强关系要求父记录有效；只接受已登记的租户表。
// 这里借用没有软删除的租户表 sys_log 演示，结束后还原。
func TestGeneratedTablesAreSoftDeleteParents(t *testing.T) {
	if tenantSoftDeleteTables["sys_log"] {
		t.Fatal("sys_log must not be a soft-delete table for this test")
	}
	t.Cleanup(func() { delete(tenantSoftDeleteTables, "sys_log") })
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("a table outside the tenant whitelist was registered")
			}
		}()
		RegisterGeneratedSoftDeleteTable("demo_unregistered_table")
	}()
	RegisterGeneratedSoftDeleteTable("sys_log")
	if !TenantOrphanParentMustBeActive("demo_child", "log_id", "sys_log") {
		t.Fatal("a strong reference to a generated table must require an active parent")
	}
}
