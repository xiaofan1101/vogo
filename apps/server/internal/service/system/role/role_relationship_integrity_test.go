package role

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestRoleEditValidatesAndReplacesStrongRelationsInOneTransaction(t *testing.T) {
	source := sourcecheck.Read(t, "role.go")
	body := sourcecheck.MethodBody(t, source, "Edit")
	for _, expected := range []string{
		"EnsureTenantMenuIdsAssignableTx",
		"ReplaceRoleDeptIdsTx",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("Role.Edit strong-relation transaction missing %s", expected)
		}
	}
}

func TestRoleAndMenuDeletePreserveRelationshipsInTransaction(t *testing.T) {
	roleSource := sourcecheck.Read(t, "role.go")
	roleDelete := sourcecheck.MethodBody(t, roleSource, "Delete")
	for _, expected := range []string{
		"tenancy.Service().WithTenantContext",
		"SoftDeletePermissionRelationsTx",
		"DeleteBatchId: batchID",
	} {
		if !strings.Contains(roleDelete, expected) {
			t.Fatalf("Role.Delete relationship cleanup missing %s", expected)
		}
	}
}
