package tenant

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// listedTenant 返回平台租户列表里的这个租户，和列表上的平台整体维护状态（列表在请求事务里执行，补人名要按平台租户的 search_path 查账号表）。
func listedTenant(t *testing.T, ctx context.Context, tenantID string) (model.TenantItem, *model.PlatformMaintenanceInfo) {
	t.Helper()
	var list *model.TenantListOutput
	if err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, _ gdb.TX) error {
		var err error
		list, err = Tenant().List(ctx, &model.TenantListInput{Id: tenantID, Page: 1, PageSize: 10})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if item.Id == tenantID {
			return item, list.PlatformMaintenance
		}
	}
	t.Fatalf("tenant %s is not in the list", tenantID)
	return model.TenantItem{}, nil
}

func tenantDeleted(t *testing.T, tenantID string) bool {
	t.Helper()
	deleted, err := g.DB().GetValue(context.Background(), "SELECT deleted_at IS NOT NULL FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return deleted.Bool()
}

func cleanupTenantBackups(t *testing.T, tenantID string) {
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup backups: %v", err)
		}
	})
}

// 2026-12-16 维护人定：先设为维护，再归档，归档完成后才能删除，删除立即执行。没设维护时不能归档、不能删除；没有这次维护期间的
// 完成的归档时不能删除；归档进行中不能解除维护；删除后租户软删除、标为已归档、30 天后清除，维护随租户删除。
func TestTenantDeleteNeedsMaintenanceAndAFreshArchivePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	cleanupRestoreTasks(t, tenantID)
	cleanupTenantBackups(t, tenantID)

	_, err := Tenant().Archive(ctx, tenantID)
	if e := bizfixture.ExpectClientError(err, "tenant.delete_requires_maintenance"); e != nil {
		t.Fatalf("archive without maintenance: %v", e)
	}
	err = Tenant().Delete(ctx, []string{tenantID})
	if e := bizfixture.ExpectClientError(err, "tenant.delete_requires_maintenance"); e != nil {
		t.Fatalf("delete without maintenance: %v", e)
	}
	if err := Tenant().SetMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	err = Tenant().Delete(ctx, []string{tenantID})
	if e := bizfixture.ExpectClientError(err, "tenant.delete_requires_archive"); e != nil {
		t.Fatalf("delete without an archive: %v", e)
	}
	if _, err := Tenant().Archive(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if item, _ := listedTenant(t, ctx, tenantID); !item.Maintenance || item.MaintenanceStartedByName != "admin" || item.ArchiveState != "archiving" || !item.TaskRunning {
		t.Fatalf("the list must show the maintenance and the queued archive, got %+v", item)
	}
	for name, attempt := range map[string]func() error{
		"leave maintenance": func() error { return Tenant().SetMaintenance(ctx, tenantID, false) },
		"archive again": func() error {
			_, err := Tenant().Archive(ctx, tenantID)
			return err
		},
		"delete": func() error { return Tenant().Delete(ctx, []string{tenantID}) },
	} {
		if e := bizfixture.ExpectClientError(attempt(), "backup.tenant_task_in_progress"); e != nil {
			t.Fatalf("%s while the archive is queued: %v", name, e)
		}
	}

	if err := tenantbackup.TenantBackup().ProcessExports(context.Background()); err != nil {
		t.Fatal(err)
	}
	if item, _ := listedTenant(t, ctx, tenantID); item.ArchiveState != "ready" || item.TaskRunning || tenantDeleted(t, tenantID) {
		t.Fatalf("a finished archive only makes the tenant deletable, got %+v", item)
	}
	if err := Tenant().Delete(ctx, []string{tenantID}); err != nil {
		t.Fatal(err)
	}
	tenant, err := g.DB().GetOne(ctx, "SELECT archive_status, deleted_at, deleted_by, archived_at, purge_after FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if tenant["deleted_at"].IsNil() || tenant["deleted_by"].Int64() != 1 || tenant["archive_status"].String() != "archived" || tenant["archived_at"].IsNil() {
		t.Fatalf("the tenant must be deleted and archived, got %v", tenant.Map())
	}
	if retention := tenant["purge_after"].Time().Sub(tenant["archived_at"].Time()); (retention - tenantArchiveRetention).Abs() > time.Hour {
		t.Errorf("the tenant must be purged 30 days after it is archived, got %s", retention)
	}
	maintenance, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
	if err != nil || maintenance.Int() != 0 {
		t.Fatalf("the maintenance must end with the deletion, got %v %v", maintenance, err)
	}
	archive, err := g.DB().GetValue(ctx, "SELECT path FROM public.tenant_backup_record WHERE tenant_id=$1 AND type='archive' AND status='success'", tenantID)
	if err != nil || archive.IsEmpty() {
		t.Fatalf("deleting must leave the finished archive, got %v %v", archive, err)
	}
	if archived := archivedTenantRow(t, archive.String()); archived.DeletedAt != nil || archived.ArchiveStatus != "active" {
		t.Errorf("the archive must hold the tenant as it was before the deletion, got %+v", archived)
	}
}

// 归档是上一次维护期间做的（中间解除过维护又重新设）时不算：那之后数据可能改过，要重新归档。
func TestTenantDeleteRejectsAnArchiveFromAnEarlierMaintenancePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	cleanupRestoreTasks(t, tenantID)
	cleanupTenantBackups(t, tenantID)
	if err := Tenant().SetMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Tenant().Archive(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if err := tenantbackup.TenantBackup().ProcessExports(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := Tenant().SetMaintenance(ctx, tenantID, false); err != nil {
		t.Fatal(err)
	}
	if err := Tenant().SetMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	if item, _ := listedTenant(t, ctx, tenantID); item.ArchiveState != "" {
		t.Fatalf("an archive from an earlier maintenance must not show, got %+v", item)
	}
	err := Tenant().Delete(ctx, []string{tenantID})
	if e := bizfixture.ExpectClientError(err, "tenant.delete_requires_archive"); e != nil {
		t.Fatal(e)
	}
}

// 有待支付订单的租户不删（归档之后才出现的订单也一样）：客户可能已经拿到付款信息，租户删除后到账的付款无法履约。
func TestTenantDeleteStopsAtAPendingOrderPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	cleanupRestoreTasks(t, tenantID)
	cleanupTenantBackups(t, tenantID)
	if err := Tenant().SetMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Tenant().Archive(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if err := tenantbackup.TenantBackup().ProcessExports(context.Background()); err != nil {
		t.Fatal(err)
	}
	pkg, order := fmt.Sprint(snowflake.GenID()), fmt.Sprint(snowflake.GenID())
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_package (id,name,code,status) VALUES ($1,$1,$1,1)", pkg); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status) VALUES ($1,$2,$3,$1,100,'CNY',1,1)", order, tenantID, pkg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_order WHERE id=$1", order)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", pkg)
	})
	err := Tenant().Delete(ctx, []string{tenantID})
	if e := bizfixture.ExpectClientError(err, "tenant.pending_orders_block_delete"); e != nil {
		t.Fatal(e)
	}
	if tenantDeleted(t, tenantID) {
		t.Fatal("a tenant with a pending order must not be deleted")
	}
}

// 手动维护：平台租户不能设；设为维护和解除都可以重复调用；维护中可以恢复回原租户，恢复结束后维护仍然保持。
// 平台整体维护：列表显示状态；有租户只靠平台整体维护在恢复时不能解除平台整体维护。
func TestMaintenanceAllowsRestoreAndStaysAfterItPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	err := Tenant().SetMaintenance(ctx, consts.DefaultTenantId, true)
	if e := bizfixture.ExpectClientError(err, "tenant.platform_tenant_cannot_maintain"); e != nil {
		t.Fatal(e)
	}
	tenantID := newPackagedTenant(t, ctx, "mman")
	cleanupRestoreTasks(t, tenantID)
	cleanupTenantBackups(t, tenantID)
	backup, err := exportTenantBackupNow(ctx, tenantID, "维护中恢复")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Tenant().SetMaintenance(ctx, tenantID, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id}); err != nil {
		t.Fatalf("a tenant under maintenance must be restorable: %v", err)
	}
	if err := tenantbackup.TenantBackup().ProcessRestores(context.Background()); err != nil {
		t.Fatal(err)
	}
	if item, _ := listedTenant(t, ctx, tenantID); !item.Maintenance {
		t.Fatalf("the maintenance must stay after the restore, got %+v", item)
	}
	for range 2 {
		if err := Tenant().SetMaintenance(ctx, tenantID, false); err != nil {
			t.Fatal(err)
		}
	}
	if item, _ := listedTenant(t, ctx, tenantID); item.Maintenance {
		t.Fatal("leaving maintenance must end it")
	}

	// 平台整体维护：租户没有单独设维护也能恢复；恢复排队时不能解除平台整体维护。
	if err := Tenant().SetPlatformMaintenance(ctx, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = g.DB().Exec(context.Background(), "DELETE FROM public.platform_maintenance") })
	if _, platform := listedTenant(t, ctx, tenantID); platform == nil || platform.StartedByName != "admin" {
		t.Fatalf("the list must show the platform maintenance, got %+v", platform)
	}
	if _, err := tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id}); err != nil {
		t.Fatalf("a tenant under platform maintenance must be restorable: %v", err)
	}
	err = Tenant().SetPlatformMaintenance(ctx, false)
	if e := bizfixture.ExpectClientError(err, "backup.platform_maintenance_tasks_running"); e != nil {
		t.Fatal(e)
	}
	if err := tenantbackup.TenantBackup().ProcessRestores(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := Tenant().SetPlatformMaintenance(ctx, false); err != nil {
		t.Fatal(err)
	}
}
