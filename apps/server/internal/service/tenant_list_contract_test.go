package service

import (
	"os"
	"strings"
	"testing"
)

func TestTenantListSelectsSort(t *testing.T) {
	source, err := os.ReadFile("tenant.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "t.domain,t.expire_at,t.status,t.sort,t.created_by,t.updated_by,t.created_at,t.updated_at") {
		t.Fatal("tenant list query must select sort for the management table")
	}
}
