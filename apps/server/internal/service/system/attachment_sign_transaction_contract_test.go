package system

import (
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestAttachmentSignURLClosesTenantTransactionBeforeCredentialIO(t *testing.T) {
	source := sourcecheck.Read(t, "attachment.go")
	signURL := sourcecheck.MethodBody(t, source, "SignUrl")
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
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "SignUrl", "signAttachmentSignTarget")

	authorizedLoader := sourcecheck.MethodBody(t, source, "loadAuthorizedAttachmentSignTargetTx")
	for _, expected := range []string{
		"checkCreatorAccess(ctx, tx",
		"loadAttachmentSignTargetTx(ctx, tx",
	} {
		if !strings.Contains(authorizedLoader, expected) {
			t.Fatalf("attachment authorization and locator lookup must share the short transaction, missing %s", expected)
		}
	}

	targetLoader := sourcecheck.MethodBody(t, source, "loadAttachmentSignTargetTx")
	if !strings.Contains(targetLoader, "loadAttachmentSignTargetsTx(ctx, tx") {
		t.Fatal("single attachment signing must reuse the transaction-bound batch locator loader")
	}
	batchLoader := sourcecheck.MethodBody(t, source, "loadAttachmentSignTargetsTx")
	for _, expected := range []string{
		"dao.SysAttachment.Ctx(ctx).TX(tx)",
		"dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx)",
		"AttachmentLocatorFromSnapshot(",
		"attachmentConfigInt64Tx(ctx, tx",
	} {
		if !strings.Contains(batchLoader, expected) {
			t.Fatalf("attachment sign target must be loaded entirely in the explicit transaction, missing %s", expected)
		}
	}

	dataScopeSource := sourcecheck.Read(t, "data_scope.go")
	txChecker := sourcecheck.FunctionBody(t, dataScopeSource, "CheckCreatorDataScopeAccessTx")
	for _, expected := range []string{"CurrentDataScopeTx(ctx, tx)", "tx.Raw("} {
		if !strings.Contains(txChecker, expected) {
			t.Fatalf("attachment creator data-scope check must bind to the explicit transaction, missing %s", expected)
		}
	}
}

func TestAttachmentListSignsPreviewsAfterItsTenantTransaction(t *testing.T) {
	source := sourcecheck.Read(t, "attachment.go")
	if list := sourcecheck.MethodBody(t, source, "List"); !strings.Contains(list, "withAttachmentTenantTransaction") {
		t.Fatal("Attachment.List must read inside its own tenant transaction")
	}
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "List", "signAttachmentPreviews")
}
