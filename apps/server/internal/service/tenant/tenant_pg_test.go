package tenant

import (
	"context"
	"encoding/json"
	"os"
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
	// listedTenantSort 是列表、详情测试给租户设的排序值。
	listedTenantSort = 7
)

// 删除租户前先同步生成一份删除前归档（type=archive），归档完成（success）之后才软删除租户，并把租户标为 archived、
// 记下归档时间和 30 天后的清除时间。清除任务只清除有成功归档的租户：先删后归档或归档只排了队，租户就没有可恢复的副本。
func TestTenantDeleteArchivesTheTenantBeforeSoftDeletePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := platformAdminContext()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup archive records: %v", err)
		}
	})

	if err := Tenant().Delete(ctx, []string{tenantID}); err != nil {
		t.Fatalf("deleting the tenant must archive and delete it: %v", err)
	}
	tenant, err := g.DB().GetOne(ctx, "SELECT archive_status, deleted_at, archived_at, purge_after FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if tenant["deleted_at"].IsNil() || tenant["archive_status"].String() != "archived" || tenant["archived_at"].IsNil() {
		t.Errorf("the deleted tenant must be archived with its archive time, got %v", tenant.Map())
	}
	if retention := tenant["purge_after"].Time().Sub(tenant["archived_at"].Time()); (retention - tenantArchiveRetention).Abs() > time.Hour {
		t.Errorf("the tenant must be purged 30 days after it is archived, got %s", retention)
	}
	archives, err := g.DB().GetAll(ctx, "SELECT type, status, path FROM public.tenant_backup_record WHERE tenant_id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 1 || archives[0]["type"].String() != "archive" || archives[0]["status"].String() != "success" {
		t.Fatalf("deleting the tenant must leave one finished archive backup, got %v", archives.List())
	}
	if archived := archivedTenantRow(t, archives[0]["path"].String()); archived.DeletedAt != nil || archived.ArchiveStatus != "active" {
		t.Errorf("the archive must hold the tenant as it was before the deletion, got %+v", archived)
	}
}

// archivedTenantRow 读出归档文件里的租户行。
func archivedTenantRow(t *testing.T, path string) (row struct {
	DeletedAt     *string `json:"deleted_at"`
	ArchiveStatus string  `json:"archive_status"`
}) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the archive file: %v", err)
	}
	var snapshot struct {
		PublicTables map[string]json.RawMessage `json:"publicTables"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(snapshot.PublicTables["tenant"], &row); err != nil {
		t.Fatal(err)
	}
	return row
}

// newListedTenant 建一个绑定套餐、排序值为 listedTenantSort 的租户，返回租户和套餐编号。
func newListedTenant(t *testing.T) (tenantID, packageID string) {
	t.Helper()
	tenantID = pgtest.NewTenant(t)
	packageID = pgtest.AllowCustomBrand(t, tenantID)
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET sort=$1 WHERE id=$2", listedTenantSort, tenantID); err != nil {
		t.Fatal(err)
	}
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
func TestTenantListReturnsSortAndPackageOfLiveTenantsPostgres(t *testing.T) {
	tenantID, packageID := newListedTenant(t)
	ctx := platformAdminContext()
	list, err := Tenant().List(ctx, &model.TenantListInput{Page: 1, PageSize: 10, Id: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Total != 1 {
		t.Fatalf("the tenant list must find the tenant, got total=%d items=%+v", list.Total, list.Items)
	}
	if item := list.Items[0]; item.Sort != listedTenantSort || item.PackageId != packageID || item.PackageName == "" {
		t.Errorf("the tenant list must return the sort value %d and package %s with its name, got %+v", listedTenantSort, packageID, item)
	}

	softDeleteTenant(t, tenantID)
	list, err = Tenant().List(ctx, &model.TenantListInput{Page: 1, PageSize: 10, Id: tenantID})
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
	detail, err := Tenant().Detail(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Id != tenantID || detail.Sort != listedTenantSort || detail.PackageId != packageID || detail.PackageName == "" {
		t.Errorf("the tenant detail must return the sort value %d and package %s with its name, got %+v", listedTenantSort, packageID, detail)
	}

	softDeleteTenant(t, tenantID)
	if _, err := Tenant().Detail(ctx, tenantID); func() string { message, _ := inputerror.Message(err); return message.Key }() != "tenant.not_found" {
		t.Errorf("a deleted tenant's detail must be tenant.not_found, got %v", err)
	}
}
