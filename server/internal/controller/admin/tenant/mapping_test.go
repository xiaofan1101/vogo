package tenant_test

import (
	"testing"

	admintenantbackupctrl "vogo/internal/controller/admin/tenant/backup"
	admintenantpackagesctrl "vogo/internal/controller/admin/tenant/packages"
	admintenantrenewrecordsctrl "vogo/internal/controller/admin/tenant/renewrecords"
	admintenanttenantctrl "vogo/internal/controller/admin/tenant/tenant"
	"vogo/internal/model"
)

func TestTenantListResponsesKeepEmptyItemsNonNil(t *testing.T) {
	if got := admintenanttenantctrl.TenantListResponse(&model.TenantListOutput{}); got.Items == nil {
		t.Fatal("tenant items must be an empty array, not null")
	}
	if got := admintenantrenewrecordsctrl.TenantRenewRecordListResponse(&model.TenantRenewRecordListOutput{}); got.Items == nil {
		t.Fatal("tenant renewal items must be an empty array, not null")
	}
	if got := admintenantpackagesctrl.TenantPackageListResponse(&model.TenantPackageListOutput{}); got.Items == nil {
		t.Fatal("tenant package items must be an empty array, not null")
	}
	if got := admintenantbackupctrl.TenantBackupListResponse(&model.TenantBackupListOutput{}); got.Items == nil {
		t.Fatal("tenant backup items must be an empty array, not null")
	}
}
