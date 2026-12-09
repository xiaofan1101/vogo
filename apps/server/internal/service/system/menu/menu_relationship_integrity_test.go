package menu

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestMenuEditValidatesParentAndUpdatesHierarchyInTransaction(t *testing.T) {
	source := sourcecheck.Read(t, "menu.go")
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
