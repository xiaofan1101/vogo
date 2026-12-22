package attachment

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 文件数只算未删除的文件；占用空间含回收站里的文件，与存储配额的计算一致。
func TestAttachmentUsageCountsActiveFilesAndRecycledSpacePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	// 租户必须有套餐才能计算配额（套餐缺失按拒绝处理）；这个套餐不限存储。
	packageID := fmt.Sprint(snowflake.GenID())
	if _, err := g.DB().Exec(context.Background(), "INSERT INTO public.tenant_package (id,name,code,status) VALUES ($1,$1,$1,1)", packageID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET package_id=$2 WHERE id=$1", tenantID, packageID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "UPDATE public.tenant SET package_id=NULL WHERE id=$1", tenantID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", packageID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment WHERE tenant_id=$1", tenantID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment_usage WHERE tenant_id=$1", tenantID)
	})
	for _, row := range []struct {
		size    int64
		deleted bool
	}{{1024, false}, {2048, false}, {4096, true}} {
		deletedAt := "NULL"
		if row.deleted {
			deletedAt = "NOW()"
		}
		if _, err := g.DB().Exec(context.Background(),
			`INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, deleted_at) VALUES ($1, $2, 'usage.txt', 'local://usage', $3, `+deletedAt+`)`,
			snowflake.GenID(), tenantID, row.size); err != nil {
			t.Fatal(err)
		}
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	// 直接写进附件表的数据（恢复、导入）由核对按附件表算出用量。
	if fixed, err := ReconcileAttachmentUsage(ctx, tenantID); err != nil || fixed != 1 {
		t.Fatalf("reconciling must fill the usage of the one storage config, got %d err=%v", fixed, err)
	}

	usage, err := Default().Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if usage.FileCount != 2 || usage.TotalSize != 7168 || usage.QuotaMb != 0 {
		t.Fatalf("usage = %+v, want 2 active files, 7168 bytes including the recycle bin and no quota", usage)
	}
	// 上传前的前端预检使用与服务端相同的大小和后缀限制（租户未设置时继承平台）。
	if usage.MaxSizeMb != 100 || !slices.Contains(usage.AllowedExt, ".png") {
		t.Fatalf("usage must carry the upload limits, got %+v", usage)
	}
}

// 附件用量在改附件的同一事务里增减，始终和按附件表数出来的一样：上传加行数、未删除数和大小，删除进回收站只减未删除数，
// 永久删除减行数和大小；用量被改错时核对按附件表改正，没有偏差时核对不改任何配置。
func TestAttachmentUsageFollowsUploadDeleteAndPurgePostgres(t *testing.T) {
	useTempDefaultStorage(t)
	tenantID := newQuotaTenant(t, 0)
	ctx := uploadContext(tenantID, snowflake.GenID())
	check := func(step string, files, live, size int64) {
		t.Helper()
		var stored AttachmentUsageTotals
		if err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			var err error
			stored, err = AttachmentUsageTotalsTx(ctx, tx, tenantID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		var exact AttachmentUsageTotals
		if err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) AS file_count, COUNT(*) FILTER (WHERE deleted_at IS NULL) AS live_count,
			COALESCE(SUM(size), 0) AS total_size FROM shared.sys_attachment WHERE tenant_id = $1`, tenantID).Scan(&exact); err != nil {
			t.Fatal(err)
		}
		want := AttachmentUsageTotals{FileCount: files, LiveCount: live, TotalSize: size}
		if stored != want || exact != want {
			t.Fatalf("%s: stored usage %+v, attachment table %+v, want %+v", step, stored, exact, want)
		}
	}
	first, err := Default().Upload(ctx, &model.AttachmentUploadInput{File: uploadFile(t, "usage-a.txt", "hello")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Default().Upload(ctx, &model.AttachmentUploadInput{File: uploadFile(t, "usage-b.txt", "world!!")}); err != nil {
		t.Fatal(err)
	}
	check("upload", 2, 2, 12)
	// 文件管理的删除先按操作人的数据范围检查，再在租户事务里软删除；这里直接调后一步。
	if err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		return softDeleteAttachmentsRetainingObjectsTx(ctx, tx, []int64{first})
	}); err != nil {
		t.Fatal(err)
	}
	check("delete into the recycle bin", 2, 1, 12)
	if err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		return RequestAttachmentPurgeTx(ctx, tx, first)
	}); err != nil {
		t.Fatal(err)
	}
	if err = Default().ProcessDeleteQueue(context.Background()); err != nil {
		t.Fatal(err)
	}
	check("purge", 1, 1, 7)
	if fixed, err := ReconcileAttachmentUsage(ctx, tenantID); err != nil || fixed != 0 {
		t.Fatalf("kept-up usage needs no fix, got %d err=%v", fixed, err)
	}
	if _, err = g.DB().Exec(ctx, "UPDATE shared.sys_attachment_usage SET live_count = 5, total_size = 1 WHERE tenant_id = $1", tenantID); err != nil {
		t.Fatal(err)
	}
	if fixed, err := ReconcileAttachmentUsage(ctx, tenantID); err != nil || fixed != 1 {
		t.Fatalf("drifted usage must be fixed, got %d err=%v", fixed, err)
	}
	check("reconcile", 1, 1, 7)
}
