package tenant

import (
	"reflect"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	tenantv1 "vogo/api/admin/tenant/tenant/v1"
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
		ExpireAt: at, GraceDays: 7, Status: 1, Remark: "remark", CreatedAt: at,
		Quotas: []model.TenantQuotaInfo{{
			Key: "max_users", PackageValue: 100, OverrideVal: &override,
			CurrentUsage: 50, Limit: 80, Percent: 62, WarnLevel: "",
		}},
	})
	want := &tenantv1.GetOneRes{
		Id: "tenant-a", Name: "Tenant A", PackageId: "package-a",
		PackageName: "Package A",
		ContactName: "Alice", ContactPhone: "10086", ContactEmail: "a@example.com",
		Domain:   "a.example.com",
		ExpireAt: "2026-12-09T03:30:47Z", GraceDays: 7, Status: 1, Remark: "remark", CreatedAt: "2026-12-09T03:30:47Z",
		Quotas: []tenantv1.QuotaInfo{{
			Key: "max_users", PackageValue: 100, OverrideVal: &override,
			CurrentUsage: 50, Limit: 80, Percent: 62, WarnLevel: "",
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tenantDetailResponse() = %#v, want %#v", got, want)
	}
}
