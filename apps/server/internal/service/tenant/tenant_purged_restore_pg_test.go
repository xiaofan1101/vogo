package tenant

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemmaintenance "vogo/internal/service/system/maintenance"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// tenantPurgeMaxBatches 是测试里清除一个租户最多跑的批数：测试租户的数据远少于一批，正常一两批就清完。
const tenantPurgeMaxBatches = 10

// purgeTenantNow 让已删除的租户到期，按真实的清除流程（认领、逐批清除）把它清完。
func purgeTenantNow(t *testing.T, ctx context.Context, tenantID string) {
	t.Helper()
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET purge_after=NOW()-INTERVAL '1 minute' WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	if claimed, err := systemmaintenance.ClaimTenantPurge(ctx, tenantID); err != nil || !claimed {
		t.Fatalf("the purge must claim the deleted tenant, claimed=%v err=%v", claimed, err)
	}
	for range tenantPurgeMaxBatches {
		completed, err := systemmaintenance.PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID})
		if err != nil {
			t.Fatal(err)
		}
		if completed {
			return
		}
	}
	t.Fatalf("the purge did not finish within %d batches", tenantPurgeMaxBatches)
}

// 2026-12-15 维护人定：数据已清除的租户不提供恢复回原租户，只提供备份下载。删除前的归档恢复时被拒绝、返回明确的编码，
// 租户保持已清除；平台备份列表里照样列出这份归档、标成不能恢复，下载照常可用。
func TestAPurgedTenantsArchiveCanBeDownloadedButNotRestoredPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "rpgd")
	archiveID := deleteTenantAndFindArchive(t, ctx, tenantID)
	purgeTenantNow(t, ctx, tenantID)

	_, err := tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: archiveID})
	if e := bizfixture.ExpectClientError(err, "backup.tenant_purged_cannot_restore"); e != nil {
		t.Fatal(e)
	}
	state, err := g.DB().GetOne(ctx, "SELECT deleted_at IS NOT NULL AS deleted, archive_status FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if !state["deleted"].Bool() || state["archive_status"].String() != "purged" {
		t.Errorf("the purged tenant must stay deleted and purged, got %v", state.Map())
	}

	list, err := tenantbackup.TenantBackup().List(ctx, &model.TenantBackupListInput{Page: 1, PageSize: 10, TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Id != archiveID || list.Items[0].Restorable {
		t.Fatalf("the backup list must show the purged tenant's archive as download-only, got %+v", list.Items)
	}
	download, err := tenantbackup.TenantBackup().Download(ctx, archiveID)
	if err != nil {
		t.Fatalf("the purged tenant's archive must stay downloadable: %v", err)
	}
	if download.Path == "" && download.Url == "" {
		t.Fatal("downloading the purged tenant's archive must return the file")
	}
}

// 清除做到一半（purging）的租户也不能恢复：一部分数据已经删了。在读备份文件之前就拒绝，租户保持原状，列表里只能下载。
func TestRestoringATenantWhilePurgingIsRejectedPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "rpug")
	archiveID := deleteTenantAndFindArchive(t, ctx, tenantID)
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET archive_status='purging' WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}

	_, err := tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: archiveID})
	if e := bizfixture.ExpectClientError(err, "backup.tenant_purging"); e != nil {
		t.Fatal(e)
	}
	state, err := g.DB().GetOne(ctx, "SELECT deleted_at IS NOT NULL AS deleted, archive_status FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if !state["deleted"].Bool() || state["archive_status"].String() != "purging" {
		t.Errorf("the tenant being purged must stay deleted and purging, got %v", state.Map())
	}
	list, err := tenantbackup.TenantBackup().List(ctx, &model.TenantBackupListInput{Page: 1, PageSize: 10, TenantId: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Restorable {
		t.Fatalf("the backup of a tenant being purged must be download-only, got %+v", list.Items)
	}
}
