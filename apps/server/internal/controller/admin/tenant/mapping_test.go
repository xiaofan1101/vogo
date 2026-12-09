package tenant

import (
	"reflect"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/model"
)

func TestTenantDetailResponsePreservesAPIContract(t *testing.T) {
	override := int64(80)
	// 数据库按会话时区返回时间，接口统一转成 UTC 的 RFC 3339。
	at := gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600)))
	got := tenantDetailResponse(&model.TenantDetailOutput{
		Id: "tenant-a", Name: "Tenant A", PackageId: "package-a",
		PackageName: "Package A",
		ContactName: "Alice", ContactPhone: "10086", ContactEmail: "a@example.com",
		Domain:   "a.example.com",
		ExpireAt: at, GraceDays: 7, Status: 1, Sort: 2, Remark: "remark", CreatedAt: at,
		Quotas: []model.TenantQuotaInfo{{
			Key: "max_users", PackageValue: 100, OverrideVal: &override,
			CurrentUsage: 50, Limit: 80, Percent: 62, WarnLevel: "",
		}},
	})
	want := &v1.TenantDetailRes{
		Id: "tenant-a", Name: "Tenant A", PackageId: "package-a",
		PackageName: "Package A",
		ContactName: "Alice", ContactPhone: "10086", ContactEmail: "a@example.com",
		Domain:   "a.example.com",
		ExpireAt: "2026-12-09T03:30:47Z", GraceDays: 7, Status: 1, Sort: 2, Remark: "remark", CreatedAt: "2026-12-09T03:30:47Z",
		Quotas: []v1.TenantQuotaInfo{{
			Key: "max_users", PackageValue: 100, OverrideVal: &override,
			CurrentUsage: 50, Limit: 80, Percent: 62, WarnLevel: "",
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tenantDetailResponse() = %#v, want %#v", got, want)
	}
}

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

func TestTenantBackupResponsesPreserveAPIContract(t *testing.T) {
	got := tenantBackupListResponse(&model.TenantBackupListOutput{Items: []model.TenantBackupItem{{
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

func TestTenantListResponsesKeepEmptyItemsNonNil(t *testing.T) {
	if got := tenantListResponse(&model.TenantListOutput{}); got.Items == nil {
		t.Fatal("tenant items must be an empty array, not null")
	}
	if got := tenantRenewRecordListResponse(&model.TenantRenewRecordListOutput{}); got.Items == nil {
		t.Fatal("tenant renewal items must be an empty array, not null")
	}
	if got := tenantPackageListResponse(&model.TenantPackageListOutput{}); got.Items == nil {
		t.Fatal("tenant package items must be an empty array, not null")
	}
	if got := tenantBackupListResponse(&model.TenantBackupListOutput{}); got.Items == nil {
		t.Fatal("tenant backup items must be an empty array, not null")
	}
}

func TestTenantListResponsePreservesSort(t *testing.T) {
	got := tenantListResponse(&model.TenantListOutput{Items: []model.TenantItem{{Id: "tenant-a", Sort: 17}}})
	if len(got.Items) != 1 || got.Items[0].Sort != 17 {
		t.Fatalf("tenant list sort was not preserved: %#v", got)
	}
}
