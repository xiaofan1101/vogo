package service

import (
	"os"
	"regexp"
	"sort"
	"testing"
)

func TestTenantScopedTablesMatchSharedRLSTables(t *testing.T) {
	sql, err := os.ReadFile("../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`ALTER TABLE shared\.([a-z0-9_]+) ENABLE ROW LEVEL SECURITY;`)
	matches := pattern.FindAllSubmatch(sql, -1)
	want := make([]string, 0, len(matches))
	for _, match := range matches {
		want = append(want, string(match[1]))
	}
	got := tenantScopedTableNames()
	sort.Strings(want)
	sort.Strings(got)
	if len(want) != len(got) {
		t.Fatalf("tenant table registry does not match shared RLS tables\nwant=%v\n got=%v", want, got)
	}
	for index := range want {
		if want[index] != got[index] {
			t.Fatalf("tenant table registry does not match shared RLS tables\nwant=%v\n got=%v", want, got)
		}
	}
}
