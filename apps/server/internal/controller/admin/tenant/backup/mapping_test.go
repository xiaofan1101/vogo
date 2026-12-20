package backup

import (
	"testing"

	"vogo/internal/model"
)

func TestTenantBackupResponsesPreserveAPIContract(t *testing.T) {
	got := TenantBackupListResponse(&model.TenantBackupListOutput{Items: []model.TenantBackupItem{{
		Id: "backup-a", TenantId: "tenant-a", Type: "manual", Status: "success", Driver: "s3",
		FileName: "backup.json", Size: 42, Error: "", Remark: "remark", CreatedBy: 7, CreatedAt: "created",
	}}, Total: 1})
	if len(got.Items) != 1 || got.Total != 1 || got.Items[0].Driver != "s3" || got.Items[0].FileName != "backup.json" || got.Items[0].CreatedBy != 7 {
		t.Fatalf("backup list fields were not preserved: %#v", got)
	}

	exported := tenantBackupExportResponse(&model.TenantBackupExportOutput{Id: "backup-a", Size: 42, Status: "queued"})
	if exported.Id != "backup-a" || exported.Size != 42 || exported.Status != "queued" {
		t.Fatalf("backup export fields were not preserved: %#v", exported)
	}
}
