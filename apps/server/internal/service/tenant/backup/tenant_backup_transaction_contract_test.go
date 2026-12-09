package backup

import (
	"os"
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestTenantBackupTransferLoadsRecordInIndependentShortTransaction(t *testing.T) {
	source := sourcecheck.Read(t, "tenant_backup.go")
	for _, method := range []string{"Restore", "Download"} {
		body := sourcecheck.MethodBody(t, source, method)
		if !strings.Contains(body, "loadTenantBackupRecordInShortTransaction") {
			t.Fatalf("TenantBackup.%s must close its record transaction before file or response I/O", method)
		}
	}

	helper := sourcecheck.FunctionBody(t, source, "loadTenantBackupRecordInShortTransaction")
	for _, expected := range []string{"TransactionWithOptions", "gdb.PropagationRequiresNew", "pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord)"} {
		if !strings.Contains(helper, expected) {
			t.Fatalf("backup record loader must use an explicit independent public-schema transaction, missing %s", expected)
		}
	}
	restore := sourcecheck.MethodBody(t, source, "restoreFromPath")
	readIndex := strings.Index(restore, "os.ReadFile")
	transactionIndex := strings.Index(restore, "g.DB().Transaction")
	if readIndex < 0 || transactionIndex < 0 || readIndex > transactionIndex {
		t.Fatal("backup file reading and parsing must finish before the atomic restore transaction starts")
	}
}

func TestTenantRestoreRejectsPurgeInProgress(t *testing.T) {
	backupSource, err := os.ReadFile("tenant_backup.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.FunctionBody(t, string(backupSource), "restoreTenantMetadataTx")
	for _, expected := range []string{"FOR UPDATE", "archive_status", `"purging"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("tenant restore must reject a concurrent purge; missing %q", expected)
		}
	}
}
