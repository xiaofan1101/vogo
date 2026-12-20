package tenant

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
)

const (
	// tenantArchiveRetention 是租户删除后到清除数据的保留期。
	tenantArchiveRetention = 30 * 24 * time.Hour
)

// archivedTenantRow 读出归档文件（zip）里的租户行：tables/public.tenant.jsonl 只有一行。
func archivedTenantRow(t *testing.T, path string) (row struct {
	DeletedAt     *string `json:"deleted_at"`
	ArchiveStatus string  `json:"archive_status"`
}) {
	t.Helper()
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open the archive file: %v", err)
	}
	defer archive.Close()
	stream, err := archive.Open("tables/public.tenant.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	raw, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bytes.TrimSuffix(raw, []byte("\n")), &row); err != nil {
		t.Fatal(err)
	}
	return row
}

// newListedTenant 建一个绑定套餐的租户，返回租户和套餐编号。
func newListedTenant(t *testing.T) (tenantID, packageID string) {
	t.Helper()
	tenantID = pgtest.NewTenant(t)
	packageID = pgtest.AllowCustomBrand(t, tenantID)
	return tenantID, packageID
}

func softDeleteTenant(t *testing.T, tenantID string) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET deleted_at=NOW() WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
}

// 租户列表连着套餐名称查询，返回排序值和套餐名；已删除的租户不出现在列表里。
// 防的是两件事：查询漏了排序列时管理页上所有租户都显示 0；连表后软删除条件不带表别名，整个列表报列名歧义。
func TestTenantListReturnsPackageOfLiveTenantsPostgres(t *testing.T) {
	tenantID, packageID := newListedTenant(t)
	ctx := platformAdminContext()
	list, err := Default().List(ctx, &model.TenantListInput{Page: 1, PageSize: 10, Id: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Total != 1 {
		t.Fatalf("the tenant list must find the tenant, got total=%d items=%+v", list.Total, list.Items)
	}
	if item := list.Items[0]; item.PackageId != packageID || item.PackageName == "" {
		t.Errorf("the tenant list must return package %s with its name, got %+v", packageID, item)
	}

	softDeleteTenant(t, tenantID)
	list, err = Default().List(ctx, &model.TenantListInput{Page: 1, PageSize: 10, Id: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 0 || list.Total != 0 {
		t.Errorf("a deleted tenant must not be listed, got total=%d items=%+v", list.Total, list.Items)
	}
}

// 租户详情连着套餐名称查询，返回排序值和套餐名；已删除的租户按租户不存在处理。
func TestTenantDetailReturnsLiveTenantsWithTheirPackagePostgres(t *testing.T) {
	tenantID, packageID := newListedTenant(t)
	ctx := platformAdminContext()
	detail, err := Default().Detail(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Id != tenantID || detail.PackageId != packageID || detail.PackageName == "" {
		t.Errorf("the tenant detail must return package %s with its name, got %+v", packageID, detail)
	}

	softDeleteTenant(t, tenantID)
	if _, err := Default().Detail(ctx, tenantID); func() string { message, _ := inputerror.Message(err); return message.Key }() != "tenant.not_found" {
		t.Errorf("a deleted tenant's detail must be tenant.not_found, got %v", err)
	}
}
