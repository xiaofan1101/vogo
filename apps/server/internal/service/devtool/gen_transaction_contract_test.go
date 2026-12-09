package devtool

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestGeneratorExecuteKeepsProcessAndFilesystemIOOutsideTenantTransactions(t *testing.T) {
	source := sourcecheck.Read(t, "gen.go")
	execute := sourcecheck.MethodBody(t, source, "Execute")
	for _, forbidden := range []string{"dao.GenCodes.Ctx", "ensureGeneratedMenu("} {
		if strings.Contains(execute, forbidden) {
			t.Fatalf("Gen.Execute must defer database finalization to an independent short transaction; found %s", forbidden)
		}
	}
	if !strings.Contains(execute, "finalizeGenerationInNewTenantTransaction") {
		t.Fatal("Gen.Execute must finalize generated menu and status in an independent short transaction")
	}
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "Execute", "CommandContext")
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "Execute", "WriteFile")

	loader := sourcecheck.MethodBody(t, source, "loadGenerationData")
	if !strings.Contains(loader, "WithTenantContext") || !strings.Contains(loader, ".TX(tx)") {
		t.Fatal("generation configuration must be loaded through a bounded tenant transaction")
	}
	finalizer := sourcecheck.MethodBody(t, source, "finalizeGenerationInNewTenantTransaction")
	for _, expected := range []string{"WithNewTenantContext", "ensureGeneratedMenuTx", "dao.GenCodes.Ctx(ctx).TX(tx)"} {
		if !strings.Contains(finalizer, expected) {
			t.Fatalf("generation finalizer is missing %s", expected)
		}
	}
	ScopeInfo := sourcecheck.Read(t, "../../library/tenancy/tenant_scope.go")
	newTenantTransaction := sourcecheck.MethodBody(t, ScopeInfo, "WithNewTenantContext")
	for _, expected := range []string{"TransactionWithOptions", "gdb.PropagationRequiresNew", "SetTenantScopeTx"} {
		if !strings.Contains(newTenantTransaction, expected) {
			t.Fatalf("independent tenant finalization helper is missing %s", expected)
		}
	}
}
