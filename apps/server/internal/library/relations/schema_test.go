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
		pattern := regexp.MustCompile(`(?s)CREATE TABLE shared\.` + regexp.QuoteMeta(table) + `\s*\((.*?)\n\);`)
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
