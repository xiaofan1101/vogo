package tenant

import (
	"os"
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestTenantDeleteCreatesCompletedArchiveBeforeSoftDelete(t *testing.T) {
	tenantSource, err := os.ReadFile("tenant.go")
	if err != nil {
		t.Fatal(err)
	}
	deleteBody := sourcecheck.MethodBody(t, string(tenantSource), "Delete")
	archiveIndex := strings.Index(deleteBody, "ExportArchive")
	deleteIndex := strings.Index(deleteBody, "tenantModel.Delete")
	if archiveIndex < 0 || deleteIndex < 0 || archiveIndex > deleteIndex {
		t.Fatal("tenant deletion must complete the archive backup before soft deletion")
	}
	for _, expected := range []string{`ArchiveStatus: "archived"`, "ArchivedAt:", "PurgeAfter:"} {
		if !strings.Contains(deleteBody, expected) {
			t.Fatalf("tenant deletion lifecycle missing %q", expected)
		}
	}

	backupSource, err := os.ReadFile("backup/tenant_backup.go")
	if err != nil {
		t.Fatal(err)
	}
	archiveBody := sourcecheck.MethodBody(t, string(backupSource), "ExportArchive")
	for _, expected := range []string{`backupType: "archive"`, "executeExportJob"} {
		if !strings.Contains(archiveBody, expected) {
			t.Fatalf("archive backup must be synchronous and typed; missing %q", expected)
		}
	}
}
