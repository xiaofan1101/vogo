package maintenance

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// exportTaskTenant 建一个已提交的测试租户，测试结束删掉它的导出任务。领取过期导出是按租户整批领取的，独立租户里只有本测试的任务。
func exportTaskTenant(t *testing.T) string {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup export tasks: %v", err)
		}
	})
	return tenantID
}

// insertExportTask 提交一条导出任务；expiresIn 是相对现在的到期时间。
func insertExportTask(t *testing.T, tenantID, status string, attachmentID int64, expiresIn time.Duration) int64 {
	t.Helper()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_export_task (id,tenant_id,export_type,status,attachment_id,expires_at,created_by)
		VALUES($1,$2,'user',$3,$4,$5,1)`, id, tenantID, status, attachmentID, time.Now().Add(expiresIn)); err != nil {
		t.Fatal(err)
	}
	return id
}

// claimExpiredExports 在租户事务里领取一批过期导出并提交，返回任务编号到文件编号的对应。
func claimExpiredExports(ctx context.Context, tenantID string, limit int) (map[int64]int64, error) {
	claimed := map[int64]int64{}
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		artifacts, err := ClaimExpiredExportArtifactsTx(ctx, tx, tenantID, limit)
		for _, artifact := range artifacts {
			claimed[artifact.Id] = artifact.AttachmentId
		}
		return err
	})
	return claimed, err
}

// exportTaskState 读出导出任务的状态和文件编号。
func exportTaskState(t *testing.T, id int64) (string, int64) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), "SELECT status,attachment_id FROM shared.sys_export_task WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	return row["status"].String(), row["attachment_id"].Int64()
}

// 领取过期导出：到期的成功导出和「已过期但文件还没删掉」（上次删除失败）的导出都要领取并带回文件编号，交给存储删除；
// 领取时只改状态，不清 attachment_id（文件删除进了队列才清）。已清掉文件的和没到期的不领。
// 防的是上次删除文件失败的导出再也没人重试，文件永远留在存储里。
func TestExpiredExportClaimRetriesFilesNotYetDeletedPostgres(t *testing.T) {
	tenantID := exportTaskTenant(t)
	due := insertExportTask(t, tenantID, "succeeded", 101, -time.Hour)
	retry := insertExportTask(t, tenantID, "expired", 102, -48*time.Hour)
	cleaned := insertExportTask(t, tenantID, "expired", 0, -48*time.Hour)
	notDue := insertExportTask(t, tenantID, "succeeded", 103, time.Hour)

	claimed, err := claimExpiredExports(context.Background(), tenantID, DatabaseMaintenanceBatchSize)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[int64]int64{due: 101, retry: 102}; !maps.Equal(claimed, want) {
		t.Errorf("claimed %v, want the due export and the expired one whose file is not deleted yet %v", claimed, want)
	}
	for id, wantFile := range map[int64]int64{due: 101, retry: 102, cleaned: 0} {
		if status, file := exportTaskState(t, id); status != "expired" || file != wantFile {
			t.Errorf("export %d: status=%s attachment=%d, want expired with attachment %d kept until the file is deleted", id, status, file, wantFile)
		}
	}
	if status, file := exportTaskState(t, notDue); status != "succeeded" || file != 103 {
		t.Errorf("an export that has not expired must stay downloadable, got status=%s attachment=%d", status, file)
	}
}

// 一次领取最多 limit 条，剩下的留给下一批：防止一次清理把整个租户的过期导出都锁住、处理时间失控。
func TestExpiredExportClaimTakesAtMostOneBatchPostgres(t *testing.T) {
	tenantID := exportTaskTenant(t)
	tasks := []int64{
		insertExportTask(t, tenantID, "succeeded", 201, -3*time.Hour),
		insertExportTask(t, tenantID, "succeeded", 202, -2*time.Hour),
		insertExportTask(t, tenantID, "succeeded", 203, -time.Hour),
	}

	claimed, err := claimExpiredExports(context.Background(), tenantID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 2 {
		t.Errorf("one claim must take at most 2 exports, got %v", claimed)
	}
	if status, _ := exportTaskState(t, tasks[2]); status != "succeeded" {
		t.Errorf("the export beyond the batch must wait for the next claim, got status %s", status)
	}
}

// 两个清理同时领取：先领的一方还没提交时，后来的一方不等它，也不重复领它锁住的导出，只领其余的。
// 防的是两边同时删同一个文件、互相等锁。
func TestConcurrentExpiredExportClaimsSkipEachOthersTasksPostgres(t *testing.T) {
	tenantID := exportTaskTenant(t)
	first := insertExportTask(t, tenantID, "succeeded", 301, -2*time.Hour)
	second := insertExportTask(t, tenantID, "succeeded", 302, -time.Hour)

	var contended map[int64]int64
	contenderErr, err := pgtest.ContendWithHeldLocks(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		held, err := ClaimExpiredExportArtifactsTx(ctx, tx, tenantID, 1)
		if err != nil {
			return err
		}
		if len(held) != 1 || held[0].Id != first {
			return fmt.Errorf("the first cleaner must claim the earliest expired export %d, got %v", first, held)
		}
		return nil
	}, func() error {
		var err error
		contended, err = claimExpiredExports(context.Background(), tenantID, DatabaseMaintenanceBatchSize)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if contenderErr != nil {
		t.Fatal(contenderErr)
	}
	if _, ok := contended[second]; len(contended) != 1 || !ok {
		t.Errorf("the second cleaner must skip the export held by the first one and claim only %d, got %v", second, contended)
	}
}

// 删除后的租户进入清除阶段（purging）时，清除任务删掉它在 public 下各表（订单、续费记录、开放接口定位等）的数据并标记 purged。
// 清单里的每张表都要在初始化脚本建出来的库里存在：清单里有一张不存在的表，清除就会报错，租户永远停在 purging。
func TestTenantPurgeClearsThePublicTablesOfAPurgingTenantPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM public.tenant_renewal_record WHERE tenant_id=$1",
			"DELETE FROM public.open_api_access_locator WHERE tenant_id=$1",
			"DELETE FROM public.tenant_backup_record WHERE tenant_id=$1",
			"DELETE FROM public.platform_member_oauth_app_tenant WHERE tenant_id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup purge fixture: %v", err)
			}
		}
	})
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE public.tenant SET deleted_at=NOW(),archive_status='purging',archived_at=NOW(),purge_after=NOW()-INTERVAL '1 minute' WHERE id=$1`, []any{tenantID}},
		{`INSERT INTO public.tenant_backup_record (id,tenant_id,type,status) VALUES($1,$2,'archive','success')`, []any{fmt.Sprint(snowflake.GenID()), tenantID}},
		{`INSERT INTO public.tenant_renewal_record (id,tenant_id,source,new_expire_at) VALUES($1,$2,'platform',NOW())`, []any{fmt.Sprint(snowflake.GenID()), tenantID}},
		{`INSERT INTO public.open_api_access_locator (key_id,kind,tenant_id,record_id) VALUES($1,'token',$2,$3)`, []any{fmt.Sprint(snowflake.GenID()), tenantID, snowflake.GenID()}},
		{`INSERT INTO public.platform_member_oauth_app_tenant (id,app_id,tenant_id) VALUES($1,$2,$3)`, []any{snowflake.GenID(), snowflake.GenID(), tenantID}},
	} {
		if _, err := g.DB().Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}

	completed, err := PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID})
	if err != nil || !completed {
		t.Fatalf("purging the tenant must finish, completed=%v err=%v", completed, err)
	}
	for _, table := range []string{"tenant_renewal_record", "open_api_access_locator", "platform_member_oauth_app_tenant"} {
		left, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM public."+table+" WHERE tenant_id=$1", tenantID)
		if err != nil {
			t.Fatal(err)
		}
		if left.Int() != 0 {
			t.Errorf("public.%s must be cleared for the purged tenant, %d rows left", table, left.Int())
		}
	}
	status, err := g.DB().GetValue(ctx, "SELECT archive_status FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if status.String() != "purged" {
		t.Errorf("the tenant must be marked purged, got %s", status.String())
	}
}

// 租户清理每张平台表每批只删 tenantPurgeBatchSize 行。订单的付款记录多于一批时，修复前第一批就把订单删了，剩下的付款记录
// 指向不存在的订单，平台表巡检报 tenant_payment.order_id->tenant_order，要等第二天的下一批才消失。现在订单等付款记录删完再删。
func TestTenantPurgeDeletesOrdersAfterTheirPaymentsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	packageID := "purge_" + fmt.Sprint(snowflake.GenID())
	orderID := fmt.Sprint(snowflake.GenID())
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM public.tenant_payment WHERE tenant_id=$1",
			"DELETE FROM public.tenant_order WHERE tenant_id=$1",
			"DELETE FROM public.tenant_backup_record WHERE tenant_id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup purge fixture: %v", err)
			}
		}
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", packageID); err != nil {
			t.Errorf("cleanup purge package: %v", err)
		}
	})
	payments := tenantPurgeBatchSize + 1
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO public.tenant_package (id,name,code) VALUES($1,'purge regression',$1)`, []any{packageID}},
		{`INSERT INTO public.tenant_order (id,order_no,tenant_id,package_id,months,amount_cents,status,currency,order_type)
			VALUES($1,$1,$2,$3,1,100,2,'CNY','platform')`, []any{orderID, tenantID, packageID}},
		{`INSERT INTO public.tenant_payment (id,tenant_id,order_id,provider,provider_trade_no,callback_id,amount_cents,status,raw_payload)
			SELECT $1||'-'||n,$2,$3,'manual',$1||'-'||n,$1||'-'||n,1,'success','{}'::jsonb FROM generate_series(1,$4::int) n`,
			[]any{orderID, tenantID, orderID, payments}},
		{`UPDATE public.tenant SET deleted_at=NOW(),archive_status='purging',archived_at=NOW(),purge_after=NOW()-INTERVAL '1 minute' WHERE id=$1`, []any{tenantID}},
		{`INSERT INTO public.tenant_backup_record (id,tenant_id,type,status) VALUES($1,$2,'archive','success')`, []any{fmt.Sprint(snowflake.GenID()), tenantID}},
	} {
		if _, err := g.DB().Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string) int {
		t.Helper()
		value, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM public."+table+" WHERE tenant_id=$1", tenantID)
		if err != nil {
			t.Fatal(err)
		}
		return value.Int()
	}
	assertNoPublicOrphans := func(step string) {
		t.Helper()
		found, err := ScanPublicOrphans(ctx, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 0 {
			t.Fatalf("%s: the purge left orphans in the platform tables: %v", step, found)
		}
	}

	completed, err := PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID})
	if err != nil || completed {
		t.Fatalf("the first batch cannot finish %d payments, completed=%v err=%v", payments, completed, err)
	}
	if count("tenant_payment") != 1 || count("tenant_order") != 1 {
		t.Fatalf("the order must wait for its last payment, payments=%d orders=%d", count("tenant_payment"), count("tenant_order"))
	}
	assertNoPublicOrphans("after the first batch")

	completed, err = PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID})
	if err != nil || !completed {
		t.Fatalf("the second batch must finish the purge, completed=%v err=%v", completed, err)
	}
	if count("tenant_payment") != 0 || count("tenant_order") != 0 {
		t.Fatalf("the second batch must delete the last payment and then the order, payments=%d orders=%d", count("tenant_payment"), count("tenant_order"))
	}
	assertNoPublicOrphans("after the second batch")
}

// 归档租户到了清除时间，清除任务整张删掉它在每张租户业务表上的分区（不再分批删行），删完最后一张时删掉它的空 schema，
// 当次就把租户标成已清除。以前按每批 1000 行删，一张表里有 100 万行的租户要连续删很多批。
func TestTenantPurgeCronDropsTheTenantPartitionsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup purge fixture: %v", err)
		}
	})
	rows := tenantPurgeBatchSize*2 + 1
	archivePurgingTenant(t, tenantID, rows, "archived")

	if err := PurgeArchivedTenantsCron(ctx); err != nil {
		t.Fatal(err)
	}
	if left := tenantPartitionCount(t, tenantID); left != 0 {
		t.Fatalf("one run must drop every partition of the purged tenant, %d left", left)
	}
	schema, err := g.DB().GetValue(ctx, "SELECT to_regnamespace($1) IS NOT NULL", tenancy.TenantSchema(tenantID))
	if err != nil {
		t.Fatal(err)
	}
	if schema.Bool() {
		t.Error("the empty schema of the purged tenant must be dropped with its last partition")
	}
	status, err := g.DB().GetValue(ctx, "SELECT archive_status FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if status.String() != "purged" {
		t.Errorf("the tenant must be marked purged in the same run, got %s", status.String())
	}
}

// 删分区要独占父表：有长查询正占着某张表时，清除这一批跳过这张表（拿不到锁 0.5 秒就放弃），别的表照删；被跳过的分区
// 即使是空的也算没删完，租户不标已清除，长查询结束后下一批删掉它并标成已清除。防的情形：清除任务排在长查询后面一直等锁，
// 后面所有查这张表的请求都排在它后面；或者按「还有没有数据行」判断完成，把留着空分区的租户标成已清除，分区和 schema 永远留下。
func TestTenantPurgeSkipsAPartitionHeldByALongQueryPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup purge fixture: %v", err)
		}
	})
	archivePurgingTenant(t, tenantID, 1, "purging")

	holder, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 这个租户在 sys_gallery_image 上没有数据，被占着的是一张空分区。
	if _, err = holder.Exec("SELECT count(*) FROM shared.sys_gallery_image WHERE tenant_id = $1", tenantID); err != nil {
		_ = holder.Rollback()
		t.Fatal(err)
	}
	completed, err := PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID})
	_ = holder.Rollback()
	if err != nil || completed {
		t.Fatalf("a partition held by another query must be left for the next batch, completed=%v err=%v", completed, err)
	}
	if left := tenantPartitionCount(t, tenantID); left != 1 {
		t.Fatalf("only the held partition may be left, %d left", left)
	}

	completed, err = PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID})
	if err != nil || !completed {
		t.Fatalf("the next batch must drop the released partition and finish, completed=%v err=%v", completed, err)
	}
	if left := tenantPartitionCount(t, tenantID); left != 0 {
		t.Fatalf("every partition must be dropped, %d left", left)
	}
}

// archivePurgingTenant 给租户写 rows 条操作日志，加一条成功的归档备份，并把租户标成已删除、清除时间已到（archive_status 为 status）。
func archivePurgingTenant(t *testing.T, tenantID string, rows int, status string) {
	t.Helper()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO shared.sys_log (id,tenant_id,title) SELECT $1::bigint*10000+n,$2,'purge' FROM generate_series(1,$3::int) n`,
			[]any{snowflake.GenID() % 100000000, tenantID, rows}},
		{`INSERT INTO public.tenant_backup_record (id,tenant_id,type,status) VALUES($1,$2,'archive','success')`, []any{fmt.Sprint(snowflake.GenID()), tenantID}},
		{`UPDATE public.tenant SET deleted_at=NOW(),archive_status=$2,archived_at=NOW(),purge_after=NOW()-INTERVAL '1 minute' WHERE id=$1`, []any{tenantID, status}},
	} {
		if _, err := g.DB().Exec(context.Background(), statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
}

func tenantPartitionCount(t *testing.T, tenantID string) int {
	t.Helper()
	count, err := g.DB().GetValue(context.Background(), `SELECT count(*) FROM pg_inherits i JOIN pg_class p ON p.oid = i.inhrelid
		WHERE pg_get_expr(p.relpartbound, p.oid) = format('FOR VALUES IN (%L)', $1::text)`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return count.Int()
}

// 清除前的兜底检查只认这一任租户的删除前归档：用原租户号重新开通过的，旧租户留下的归档不能让新租户被清除。
func TestTenantPurgeRequiresAnArchiveOfTheCurrentTenantPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	archiveID := fmt.Sprint(snowflake.GenID())
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup purge fixture: %v", err)
		}
	})
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO public.tenant_backup_record (id,tenant_id,type,status,created_at) VALUES($1,$2,'archive','success',NOW()-INTERVAL '1 day')`, []any{archiveID, tenantID}},
		{`UPDATE public.tenant SET deleted_at=NOW(),archive_status='archived',archived_at=NOW(),purge_after=NOW()-INTERVAL '1 minute' WHERE id=$1`, []any{tenantID}},
	} {
		if _, err := g.DB().Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	listed := func() bool {
		scopes, err := listTenantPurgeScopes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, scope := range scopes {
			if scope.Id == tenantID {
				return true
			}
		}
		return false
	}
	if listed() {
		t.Fatal("an archive older than the tenant itself must not let the tenant be purged")
	}
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_backup_record SET created_at=NOW() WHERE id=$1`, archiveID); err != nil {
		t.Fatal(err)
	}
	if !listed() {
		t.Fatal("an archive of the current tenant must let the tenant be purged")
	}
}
