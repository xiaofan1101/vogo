package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertLocalStorageConfig 登记一个本地目录存储配置，测试结束后删除。
func insertLocalStorageConfig(t *testing.T, root string) int64 {
	t.Helper()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO public.sys_storage_config (id, name, driver, local_path, status) VALUES ($1, $2, 'local', $3, 1)`,
		id, fmt.Sprintf("迁移测试 %d", id), root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = g.DB().Exec(ctx, `DELETE FROM public.sys_storage_migration WHERE source_config_id=$1 OR target_config_id=$1`, id)
		_, _ = g.DB().Exec(ctx, `DELETE FROM public.sys_storage_config WHERE id=$1`, id)
	})
	return id
}

// insertCommittedAttachment 在租户下登记一个本地附件；content 为空时不写文件，用来模拟丢失的对象。
func insertCommittedAttachment(t *testing.T, tenant string, configID int64, root, name, content string, size int64) int64 {
	t.Helper()
	id := snowflake.GenID()
	path := filepath.Join(root, tenant, fmt.Sprintf("%d-%s", id, name))
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	locator, err := systemattachment.EncodeAttachmentObjectLocator(systemattachment.AttachmentObjectLocator{Driver: "local", Path: path, LocalRoot: root, CredentialRef: systemattachment.StorageCredentialRef(configID)})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, path, storage_config_id)
		VALUES ($1, $2, $3, '', $4, $5, 'text/plain', 'local', $6, $7)`, id, tenant, name, size, strings.TrimPrefix(filepath.Ext(name), "."), path, configID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status)
		VALUES ($1, $2, $3, 'local', $4, $5, 'done')`, snowflake.GenID(), tenant, id, path, locator); err != nil {
		t.Fatal(err)
	}
	return id
}

func platformContext() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1})
}

// 存储配置页按配置统计全部租户的文件数和大小，回收站里的文件也占用存储。
func TestStorageUsageCountsFilesPerConfigPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	root := t.TempDir()
	config := insertLocalStorageConfig(t, root)
	insertCommittedAttachment(t, tenant, config, root, "a.txt", "hello", 5)
	deleted := insertCommittedAttachment(t, tenant, config, root, "b.txt", "world!", 6)
	if _, err := g.DB().Exec(context.Background(), `UPDATE shared.sys_attachment SET deleted_at=NOW() WHERE id=$1`, deleted); err != nil {
		t.Fatal(err)
	}
	// 直接写进附件表的数据由核对算出用量（存储配置的用量读附件用量）。
	if _, err := systemattachment.ReconcileAttachmentUsage(context.Background(), tenant); err != nil {
		t.Fatal(err)
	}
	usage, err := New().Usage(platformContext())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range usage {
		if item.ConfigId == config {
			if item.FileCount != 2 || item.TotalSize != 11 {
				t.Fatalf("usage must count every file stored on the config, got %+v", item)
			}
			return
		}
	}
	t.Fatalf("usage must list the config that holds files, got %+v", usage)
}

// 迁移把文件复制到目标配置并改指向目标，源文件保留；读不到的文件跳过并计入失败数。
func TestStorageMigrationCopiesFilesAndRepointsAttachmentsPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	sourceRoot, targetRoot := t.TempDir(), t.TempDir()
	source := insertLocalStorageConfig(t, sourceRoot)
	target := insertLocalStorageConfig(t, targetRoot)
	moved := insertCommittedAttachment(t, tenant, source, sourceRoot, "report.txt", "quarterly", 9)
	insertCommittedAttachment(t, tenant, source, sourceRoot, "lost.txt", "", 4)
	ctx := platformContext()

	if _, err := New().StartMigration(ctx, 1, target); err == nil {
		t.Fatal("files of the default config must not be migrated while new uploads still land there")
	}
	if _, err := New().StartMigration(ctx, source, source); err == nil {
		t.Fatal("a config cannot be migrated onto itself")
	}
	id, err := New().StartMigration(ctx, source, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New().StartMigration(ctx, source, target); err == nil {
		t.Fatal("only one migration may run at a time")
	}
	finished := false
	for range 10 {
		if err := ProcessStorageMigrationsCron(context.Background()); err != nil {
			t.Fatal(err)
		}
		items, err := New().Migrations(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if item, ok := findMigration(items, id); ok && item.Status == "done" {
			if item.TotalCount != 2 || item.MigratedCount != 1 || item.FailedCount != 1 || item.LastError == "" {
				t.Fatalf("progress must count the copied and the unreadable file, got %+v", item)
			}
			finished = true
			break
		}
	}
	if !finished {
		t.Fatal("the migration must finish once every file was handled")
	}
	var row struct {
		StorageConfigId int64  `json:"storage_config_id"`
		Path            string `json:"path"`
	}
	if err := g.DB().GetScan(context.Background(), &row, `SELECT storage_config_id, path FROM shared.sys_attachment WHERE id=$1`, moved); err != nil {
		t.Fatal(err)
	}
	canonicalTarget, err := filepath.EvalSymlinks(targetRoot)
	if err != nil {
		t.Fatal(err)
	}
	if row.StorageConfigId != target || !strings.HasPrefix(row.Path, canonicalTarget) {
		t.Fatalf("the attachment must point at the target storage, got %+v", row)
	}
	stream, err := systemattachment.Default().OpenForTenant(context.Background(), tenant, moved)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Reader.Close()
	content, _ := io.ReadAll(stream.Reader)
	if string(content) != "quarterly" {
		t.Fatalf("the copied object must hold the same content, got %q", content)
	}
	matches, _ := filepath.Glob(filepath.Join(sourceRoot, tenant, "*-report.txt"))
	if len(matches) != 1 {
		t.Fatal("the source object must be kept")
	}
	// 迁移改附件的存储配置时同一事务里挪了用量：按附件表核对没有偏差，迁走的文件记在目标配置上。
	if fixed, err := systemattachment.ReconcileAttachmentUsage(context.Background(), tenant); err != nil || fixed != 0 {
		t.Fatalf("migrating must keep the usage in step with the attachments, fixed=%d err=%v", fixed, err)
	}
	targetFiles, err := g.DB().GetValue(context.Background(), `SELECT file_count FROM shared.sys_attachment_usage WHERE tenant_id=$1 AND storage_config_id=$2`, tenant, target)
	if err != nil || targetFiles.Int64() != 1 {
		t.Fatalf("the moved file must count on the target config, got %v err=%v", targetFiles, err)
	}
}

func findMigration(items []model.StorageMigrationItem, id int64) (model.StorageMigrationItem, bool) {
	for _, item := range items {
		if item.Id == id {
			return item, true
		}
	}
	return model.StorageMigrationItem{}, false
}

// migrationStatus 返回迁移状态和按默认语言（中文）渲染的进度说明：说明存的是编码和参数。
func migrationStatus(t *testing.T, id int64) (string, string) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), `SELECT status, last_error, text_params::text AS text_params FROM public.sys_storage_migration WHERE id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	return row["status"].String(), i18n.Stored(context.Background(), row["last_error"].String(), row["text_params"].String())
}

// 删除队列还在处理（待删除、失败待重试、已请求永久删除）的文件不迁移，避免删除流程与迁移互相覆盖。
func TestStorageMigrationSkipsFilesOwnedByTheDeleteQueuePostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	sourceRoot, targetRoot := t.TempDir(), t.TempDir()
	source := insertLocalStorageConfig(t, sourceRoot)
	target := insertLocalStorageConfig(t, targetRoot)
	insertCommittedAttachment(t, tenant, source, sourceRoot, "keep.txt", "keep", 4)
	busy := insertCommittedAttachment(t, tenant, source, sourceRoot, "busy.txt", "busy", 4)
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status)
		VALUES ($1, $2, $3, 'local', 'p', 'u', 'failed')`, snowflake.GenID(), tenant, busy); err != nil {
		t.Fatal(err)
	}
	id, err := New().StartMigration(platformContext(), source, target)
	if err != nil {
		t.Fatal(err)
	}
	items, err := New().Migrations(platformContext())
	if err != nil {
		t.Fatal(err)
	}
	if item, ok := findMigration(items, id); !ok || item.TotalCount != 1 {
		t.Fatalf("files held by the delete queue must not be counted, got %+v", item)
	}
	inUse, err := g.DB().GetValue(context.Background(), `SELECT in_use FROM public.sys_storage_config WHERE id=$1`, target)
	if err != nil || !inUse.Bool() {
		t.Fatalf("starting a migration must lock the target location against deletion, got %v %v", inUse, err)
	}
	if err := New().SetDefault(platformContext(), source); err == nil || !strings.Contains(err.Error(), "迁出") {
		t.Fatalf("the source of a running migration must not become the default again, got %v", err)
	}

	// 已开始的迁移在改指向前再次核对删除队列。
	if _, err := g.DB().Exec(context.Background(), `UPDATE shared.sys_attachment_delete_queue SET purge_requested=TRUE, status='pending' WHERE tenant_id=$1 AND attachment_id=$2 AND status='failed'`, tenant, busy); err != nil {
		t.Fatal(err)
	}
	err = tenancy.WithTenantContext(platformContext(), tenant, func(ctx context.Context, tx gdb.TX) error {
		return repointAttachmentTx(ctx, tx, tenant, source, systemattachment.StorageConfig{Id: target}, busy, &systemattachment.StoredAttachmentObject{Driver: "local", Path: "x"}, systemattachment.AttachmentObjectLocator{Driver: "local", Path: "x"}, "snapshot")
	})
	if err == nil {
		t.Fatal("a file whose deletion was requested must not be repointed")
	}
}

// 迁移目标与源是同一个存储位置时拒绝，复制会覆盖或删除源对象。
func TestStorageMigrationRejectsTheSameLocationPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	root := t.TempDir()
	source := insertLocalStorageConfig(t, root)
	target := insertLocalStorageConfig(t, root)
	insertCommittedAttachment(t, tenant, source, root, "a.txt", "a", 1)
	if _, err := New().StartMigration(platformContext(), source, target); err == nil {
		t.Fatal("a target that stores files in the same place as the source must be rejected")
	}
}

// 迁移途中目标被停用时停止迁移并说明原因，不能一直卡在进行中。
func TestStorageMigrationStopsWhenTheTargetIsDisabledPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	sourceRoot, targetRoot := t.TempDir(), t.TempDir()
	source := insertLocalStorageConfig(t, sourceRoot)
	target := insertLocalStorageConfig(t, targetRoot)
	insertCommittedAttachment(t, tenant, source, sourceRoot, "a.txt", "a", 1)
	id, err := New().StartMigration(platformContext(), source, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(context.Background(), `UPDATE public.sys_storage_config SET status=2 WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	if err := ProcessStorageMigrationsCron(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status, lastError := migrationStatus(t, id); status != "stopped" || lastError == "" {
		t.Fatalf("a disabled target must stop the migration with a reason, got %s %q", status, lastError)
	}
}

// 管理员可以随时停止进行中的迁移；已迁移的文件保持在目标存储。
func TestStorageMigrationCanBeStoppedPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	sourceRoot, targetRoot := t.TempDir(), t.TempDir()
	source := insertLocalStorageConfig(t, sourceRoot)
	target := insertLocalStorageConfig(t, targetRoot)
	insertCommittedAttachment(t, tenant, source, sourceRoot, "a.txt", "a", 1)
	id, err := New().StartMigration(platformContext(), source, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := New().StopMigration(platformContext(), id); err != nil {
		t.Fatal(err)
	}
	if status, lastError := migrationStatus(t, id); status != "stopped" || !strings.Contains(lastError, "管理员") {
		t.Fatalf("a stopped migration must say who stopped it, got %s %q", status, lastError)
	}
	if err := New().StopMigration(platformContext(), id); err == nil {
		t.Fatal("a migration that is no longer running cannot be stopped again")
	}
}

// 停止迁移时正在处理的那一批也要停下，不能继续复制、改指向并改写已停止记录的进度。
func TestStoppingAMigrationStopsTheBatchInFlightPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	sourceRoot, targetRoot := t.TempDir(), t.TempDir()
	source := insertLocalStorageConfig(t, sourceRoot)
	target := insertLocalStorageConfig(t, targetRoot)
	first := insertCommittedAttachment(t, tenant, source, sourceRoot, "a.txt", "a", 1)
	insertCommittedAttachment(t, tenant, source, sourceRoot, "b.txt", "b", 1)
	id, err := New().StartMigration(platformContext(), source, target)
	if err != nil {
		t.Fatal(err)
	}
	var inFlight entity.SysStorageMigration
	if err := pgmodel.Public(context.Background(), dao.SysStorageMigration).Where(do.SysStorageMigration{Id: id}).Scan(&inFlight); err != nil {
		t.Fatal(err)
	}
	if err := New().StopMigration(platformContext(), id); err != nil {
		t.Fatal(err)
	}
	if err := processStorageMigration(context.Background(), inFlight); err != nil {
		t.Fatal(err)
	}
	row, err := g.DB().GetOne(context.Background(), `SELECT migrated_count, cursor_attachment_id FROM public.sys_storage_migration WHERE id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	if row["migrated_count"].Int() != 0 || row["cursor_attachment_id"].Int64() != 0 {
		t.Fatalf("a stopped migration must not keep copying, got %v", row)
	}
	config, err := g.DB().GetValue(context.Background(), `SELECT storage_config_id FROM shared.sys_attachment WHERE id=$1`, first)
	if err != nil || config.Int64() != source {
		t.Fatalf("files must stay on the source after the migration stopped, got %v %v", config, err)
	}
}

// 写不进目标存储时不把文件记为失败、不推进进度，下次继续；连续失败太多次才停止并说明原因。
func TestStorageMigrationRetriesWhenTheTargetCannotBeWrittenPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	sourceRoot, targetRoot := t.TempDir(), t.TempDir()
	source := insertLocalStorageConfig(t, sourceRoot)
	target := insertLocalStorageConfig(t, targetRoot)
	insertCommittedAttachment(t, tenant, source, sourceRoot, "a.txt", "a", 1)
	id, err := New().StartMigration(platformContext(), source, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(targetRoot, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(targetRoot, 0o700) })

	if err := ProcessStorageMigrationsCron(context.Background()); err != nil {
		t.Fatal(err)
	}
	items, err := New().Migrations(platformContext())
	if err != nil {
		t.Fatal(err)
	}
	item, _ := findMigration(items, id)
	if item.Status != "running" || item.FailedCount != 0 || item.MigratedCount != 0 || item.LastError == "" {
		t.Fatalf("a target write failure must pause without counting the file as failed, got %+v", item)
	}
	for range storageMigrationMaxRetries {
		if err := ProcessStorageMigrationsCron(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if status, lastError := migrationStatus(t, id); status != "stopped" || !strings.Contains(lastError, "目标存储") {
		t.Fatalf("repeated target failures must stop the migration with a reason, got %s %q", status, lastError)
	}
}

// 同一时间只允许一个迁移批次运行：已有批次持有锁时，新批次直接跳过，不会复制同一个附件后删掉对方迁好的对象。
func TestStorageMigrationBatchesAreMutuallyExclusivePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	ctx := context.Background()
	innerRan := false
	if err := withStorageMigrationLock(ctx, func() error {
		return withStorageMigrationLock(ctx, func() error {
			innerRan = true
			return nil
		})
	}); err != nil {
		t.Fatal(err)
	}
	if innerRan {
		t.Fatal("a second batch must skip while another batch holds the migration lock")
	}
	ran := false
	if err := withStorageMigrationLock(ctx, func() error {
		ran = true
		return nil
	}); err != nil || !ran {
		t.Fatalf("the lock must be released after a batch, ran=%v err=%v", ran, err)
	}
}
