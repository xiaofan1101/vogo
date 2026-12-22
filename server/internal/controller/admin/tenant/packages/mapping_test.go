package packages

import (
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/model"
)

func TestTenantPackageResponsesPreserveAPIContract(t *testing.T) {
	detail := tenantPackageDetailResponse(&model.TenantPackageDetailOutput{
		Id: "package-a", Name: "Package A", Code: "pro", Version: 3,
		MaxUsers: 100, MaxStorage: 2048, MonthlyPriceCents: 9900,
		MenuIds: []int64{1, 2}, Status: 1, Sort: 2, Remark: "remark", CreatedAt: gtime.NewFromStr("2026-12-09T03:30:47Z"),
	})
	if detail.Id != "package-a" || detail.Version != 3 || detail.MonthlyPriceCents != 9900 || !reflect.DeepEqual(detail.MenuIds, []int64{1, 2}) {
		t.Fatalf("package detail fields were not preserved: %#v", detail)
	}

	preview := tenantPackageSyncPreviewResponse(&model.TenantPackageSyncPreviewOutput{
		PackageId: "package-a", PackageVersion: 3, TenantCount: 4, MenuCount: 2, MenuIds: []int64{1, 2},
	})
	if preview.PackageId != "package-a" || preview.PackageVersion != 3 || preview.TenantCount != 4 || preview.MenuCount != 2 {
		t.Fatalf("package sync preview fields were not preserved: %#v", preview)
	}
}
