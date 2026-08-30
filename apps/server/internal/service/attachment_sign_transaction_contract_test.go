package service

import (
	"strings"
	"testing"
)

func TestAttachmentSignURLClosesTenantTransactionBeforeCredentialIO(t *testing.T) {
	source := readServiceSource(t, "attachment.go")
	signURL := serviceMethodBody(t, source, "SignUrl")
	for _, expected := range []string{
		"withAttachmentTenantTransaction",
		"gdb.PropagationRequiresNew",
		"loadAuthorizedAttachmentSignTargetTx",
		"s.signAttachmentSignTarget",
	} {
		if !strings.Contains(signURL, expected) {
			t.Fatalf("Attachment.SignUrl must use a bounded tenant transaction before signing, missing %s", expected)
		}
	}
	assertCallOutsideFunctionLiteral(t, source, "SignUrl", "signAttachmentSignTarget")

	authorizedLoader := serviceMethodBody(t, source, "loadAuthorizedAttachmentSignTargetTx")
	for _, expected := range []string{
		"checkCreatorAccess(ctx, tx",
		"loadAttachmentSignTargetTx(ctx, tx",
	} {
		if !strings.Contains(authorizedLoader, expected) {
			t.Fatalf("attachment authorization and locator lookup must share the short transaction, missing %s", expected)
		}
	}

	targetLoader := serviceMethodBody(t, source, "loadAttachmentSignTargetTx")
	if !strings.Contains(targetLoader, "loadAttachmentSignTargetsTx(ctx, tx") {
		t.Fatal("single attachment signing must reuse the transaction-bound batch locator loader")
	}
	batchLoader := serviceMethodBody(t, source, "loadAttachmentSignTargetsTx")
	for _, expected := range []string{
		"dao.SysAttachment.Ctx(ctx).TX(tx)",
		"dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx)",
		"attachmentLocatorFromSnapshotOrLegacyTx(ctx, tx",
		"attachmentConfigInt64Tx(ctx, tx",
	} {
		if !strings.Contains(batchLoader, expected) {
			t.Fatalf("attachment sign target must be loaded entirely in the explicit transaction, missing %s", expected)
		}
	}

	dataScopeSource := readServiceSource(t, "data_scope.go")
	txChecker := serviceFunctionBody(t, dataScopeSource, "checkCreatorDataScopeAccessTx")
	for _, expected := range []string{"currentDataScopeTx(ctx, tx)", "tx.Raw("} {
		if !strings.Contains(txChecker, expected) {
			t.Fatalf("attachment creator data-scope check must bind to the explicit transaction, missing %s", expected)
		}
	}
}
