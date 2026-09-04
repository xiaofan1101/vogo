package service

import (
	"strings"
	"testing"
)

func TestRoleEditValidatesAndReplacesStrongRelationsInOneTransaction(t *testing.T) {
	source := readServiceSource(t, "role.go")
	body := serviceMethodBody(t, source, "Edit")
	for _, expected := range []string{
		"Tenant().WithTenantContext",
		"ensureTenantMenuIdsAssignableTx",
		"ensureTenantDeptIdsAssignableTx",
		"replaceRoleDeptIdsTx",
		"dao.AdminRoleMenu.Ctx(ctx).TX(tx)",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("Role.Edit strong-relation transaction missing %s", expected)
		}
	}
}

func TestRoleAndMenuDeleteCleanRelationshipsInTransaction(t *testing.T) {
	roleSource := readServiceSource(t, "role.go")
	roleDelete := serviceMethodBody(t, roleSource, "Delete")
	for _, expected := range []string{
		"Tenant().WithTenantContext",
		"dao.AdminRoleMenu.Ctx(ctx).TX(tx)",
		"dao.AdminRoleDept.Ctx(ctx).TX(tx)",
		"dao.AdminUserRole.Ctx(ctx).TX(tx)",
	} {
		if !strings.Contains(roleDelete, expected) {
			t.Fatalf("Role.Delete relationship cleanup missing %s", expected)
		}
	}

	menuSource := readServiceSource(t, "menu.go")
	menuDelete := serviceMethodBody(t, menuSource, "Delete")
	for _, expected := range []string{
		"Tenant().WithTenantContext",
		"LockUpdate",
		"dao.AdminRoleMenu.Ctx(ctx).TX(tx)",
	} {
		if !strings.Contains(menuDelete, expected) {
			t.Fatalf("Menu.Delete relationship cleanup missing %s", expected)
		}
	}
}

func TestMenuEditValidatesParentAndUpdatesHierarchyInTransaction(t *testing.T) {
	source := readServiceSource(t, "menu.go")
	body := serviceMethodBody(t, source, "Edit")
	for _, expected := range []string{
		"Tenant().WithTenantContext",
		"dao.AdminMenu.Ctx(ctx).TX(tx)",
		"loadMenuMutationStateTx",
		"req.Pid == req.Id",
		"updateMenuDescendantPathsTx",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("Menu.Edit parent integrity missing %s", expected)
		}
	}
	loader := serviceFunctionBody(t, source, "loadMenuMutationStateTx")
	if !strings.Contains(loader, "LockUpdate") {
		t.Fatal("menu parent/current validation must lock the referenced row")
	}
}
