package system

import (
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestRoleEditValidatesAndReplacesStrongRelationsInOneTransaction(t *testing.T) {
	source := sourcecheck.Read(t, "role/role.go")
	body := sourcecheck.MethodBody(t, source, "Edit")
	for _, expected := range []string{
		"tenancy.Service().WithTenantContext",
		"EnsureTenantMenuIdsAssignableTx",
		"EnsureTenantDeptIdsAssignableTx",
		"ReplaceRoleDeptIdsTx",
		"dao.AdminRoleMenu.Ctx(ctx).TX(tx)",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("Role.Edit strong-relation transaction missing %s", expected)
		}
	}
}

func TestRoleAndMenuDeletePreserveRelationshipsInTransaction(t *testing.T) {
	roleSource := sourcecheck.Read(t, "role/role.go")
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

	menuSource := sourcecheck.Read(t, "menu/menu.go")
	menuDelete := sourcecheck.MethodBody(t, menuSource, "Delete")
	for _, expected := range []string{
		"tenancy.Service().WithTenantContext",
		"LockUpdate",
		"SoftDeletePermissionRelationsTx",
		"DeleteBatchId: batchID",
	} {
		if !strings.Contains(menuDelete, expected) {
			t.Fatalf("Menu.Delete relationship cleanup missing %s", expected)
		}
	}
}

func TestMenuEditValidatesParentAndUpdatesHierarchyInTransaction(t *testing.T) {
	source := sourcecheck.Read(t, "menu/menu.go")
	body := sourcecheck.MethodBody(t, source, "Edit")
	for _, expected := range []string{
		"tenancy.Service().WithTenantContext",
		"dao.AdminMenu.Ctx(ctx).TX(tx)",
		"LoadMenuMutationStateTx",
		"req.Pid == req.Id",
		"updateMenuDescendantPathsTx",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("Menu.Edit parent integrity missing %s", expected)
		}
	}
	loader := sourcecheck.FunctionBody(t, source, "LoadMenuMutationStateTx")
	if !strings.Contains(loader, "LockUpdate") {
		t.Fatal("menu parent/current validation must lock the referenced row")
	}
}
