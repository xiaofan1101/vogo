package exporttask

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// exportFileContent 是测试导出文件的内容，长度与 insertStoredFile 登记的 12 字节一致。
const exportFileContent = "id,name\n1,a\n"

// errorKey 取出按编码创建的报错的编码，其他报错返回空串。
func errorKey(err error) string {
	message, ok := inputerror.Message(err)
	if !ok {
		return ""
	}
	return message.Key
}

// commitExportFile 在默认租户提交一个本地导出文件（文件放在 t.TempDir 里），测试结束删除登记记录。
// 下载在独立事务里打开文件，夹具事务里未提交的附件记录看不到，所以文件登记要先提交。
func commitExportFile(t *testing.T) int64 {
	t.Helper()
	pgtest.RequireDB(t)
	root := t.TempDir()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId})
	var id int64
	if err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		id, err = insertStoredFile(ctx, tx, consts.DefaultTenantId, root, time.Now(), true)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 AND attachment_id=$2",
			"DELETE FROM shared.sys_attachment WHERE tenant_id=$1 AND id=$2",
		} {
			if _, err := g.DB().Exec(context.Background(), query, consts.DefaultTenantId, id); err != nil {
				t.Errorf("cleanup export file: %v", err)
			}
		}
	})
	dir := filepath.Join(root, consts.DefaultTenantId)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.csv", id)), []byte(exportFileContent), 0o600); err != nil {
		t.Fatal(err)
	}
	return id
}

// insertSucceededUserExport 在夹具事务里插入 owner 创建的、已生成好的用户导出任务：生成时数据范围为全部，文件只含用户名列。
func insertSucceededUserExport(ctx context.Context, tx gdb.TX, owner, attachmentID int64) (int64, error) {
	id := snowflake.GenID()
	query := map[string]any{"actorUserId": owner, "actorSessionVersion": 1, "filters": map[string]any{},
		"fieldRefs": []string{"system:user.username"}, "dataScope": map[string]any{"all": true}}
	_, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId, ExportType: "user", Query: gjson.New(query),
		Status: "succeeded", AttachmentId: attachmentID, FileName: "users.csv", ExpiresAt: gtime.NewFromTime(time.Now().Add(time.Hour)), CreatedBy: owner}).Insert()
	return id, err
}

// downloadContent 下载导出文件并读出全部内容。
func downloadContent(ctx context.Context, id int64) (string, error) {
	output, err := ExportTask().Download(ctx, id)
	if err != nil {
		return "", err
	}
	defer output.Reader.Close()
	content, err := io.ReadAll(output.Reader)
	return string(content), err
}

// 导出文件只能由创建任务的人下载：同租户的其他人（即使是超级管理员）下载别人的任务，按文件不存在处理。
func TestExportDownloadIsLimitedToTheTaskOwnerPostgres(t *testing.T) {
	attachmentID := commitExportFile(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, err := insertSucceededUserExport(ctx, tx, f.Actor, attachmentID)
		if err != nil {
			return err
		}
		others, err := insertSucceededUserExport(ctx, tx, f.User, attachmentID)
		if err != nil {
			return err
		}
		// 对照：同样的任务，提交人自己能下载到文件。
		if content, err := downloadContent(ctx, own); err != nil || content != exportFileContent {
			return fmt.Errorf("the owner must download the export file, got %q, %v", content, err)
		}
		if _, err := ExportTask().Download(ctx, others); errorKey(err) != "export.file_unavailable" {
			return fmt.Errorf("downloading another user's export must be rejected as unavailable, got %v", err)
		}
		return nil
	})
}

// 下载时重新检查导出按钮权限：任务生成后操作人的角色去掉了导出权限，旧文件不能再下载。
func TestExportDownloadRechecksTheExportPermissionPostgres(t *testing.T) {
	attachmentID := commitExportFile(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:export"}); err != nil {
			return err
		}
		id, err := insertSucceededUserExport(ctx, tx, f.Actor, attachmentID)
		if err != nil {
			return err
		}
		if content, err := downloadContent(ctx, id); err != nil || content != exportFileContent {
			return fmt.Errorf("with the export permission the file must download, got %q, %v", content, err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		if _, err := ExportTask().Download(ctx, id); errorKey(err) != "export.data_permission_revoked" {
			return fmt.Errorf("after the export permission is revoked the download must be rejected, got %v", err)
		}
		return nil
	})
}

// 导出任务详情只给提交人看：只有导出列表权限、没有审计权限的人打开别人的任务，按任务不存在处理。
func TestExportTaskDetailIsLimitedToTheOwnerPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:export:list"}); err != nil {
			return err
		}
		own, err := insertFixtureExportTask(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		others, err := insertFixtureExportTask(ctx, tx, f.User)
		if err != nil {
			return err
		}
		// 对照：提交人能打开自己的任务。
		if item, err := ExportTask().Detail(ctx, own); err != nil || item.Id != own {
			return fmt.Errorf("the owner must open the export task, got %+v, %v", item, err)
		}
		if item, err := ExportTask().Detail(ctx, others); errorKey(err) != "export.task_not_found" {
			return fmt.Errorf("without the audit permission another user's export must look missing, got %+v, %v", item, err)
		}
		return nil
	})
}

// useTempExportStorage 把默认存储（本地）临时指到 t.TempDir，导出生成的文件写进临时目录；测试结束恢复原配置。
func useTempExportStorage(t *testing.T) {
	t.Helper()
	pgtest.RequireDB(t)
	original, err := systemattachment.DefaultStorageConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if original.Driver != "local" {
		t.Fatalf("the default storage must be local, got %q", original.Driver)
	}
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.sys_storage_config SET local_path=$1 WHERE id=$2", t.TempDir(), original.Id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "UPDATE public.sys_storage_config SET local_path=$1, in_use=$2 WHERE id=$3",
			original.LocalPath, original.InUse, original.Id); err != nil {
			t.Errorf("restore the default storage: %v", err)
		}
	})
}

// cleanupGeneratedFilesOf 测试结束删除 *actor 生成的导出文件登记：附件存储在独立事务里提交登记，不随夹具事务回滚。
func cleanupGeneratedFilesOf(t *testing.T, actor *int64) {
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 AND attachment_id IN (SELECT id FROM shared.sys_attachment WHERE tenant_id=$1 AND created_by=$2)",
			"DELETE FROM shared.sys_attachment WHERE tenant_id=$1 AND created_by=$2",
		} {
			if _, err := g.DB().Exec(context.Background(), query, consts.DefaultTenantId, *actor); err != nil {
				t.Errorf("cleanup generated export files: %v", err)
			}
		}
	})
}

// startUserExport 在夹具事务里放一条操作人提交的用户导出任务，按操作人当前会话执行、只导出夹具建的用户；
// status 是任务此刻在库里的状态。返回的任务相当于已被后台领走，交给 processClaimed 生成文件。
func startUserExport(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, status string) (entity.SysExportTask, error) {
	var task entity.SysExportTask
	if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
		return task, err
	}
	version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
	if err != nil {
		return task, err
	}
	id := snowflake.GenID()
	envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version, Filters: map[string]any{"username": f.Username}}
	if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId, ExportType: "user",
		Query: gjson.New(envelope), Status: status, StartedAt: gtime.Now(), CreatedBy: f.Actor}).Insert(); err != nil {
		return task, err
	}
	err = dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id}).Scan(&task)
	return task, err
}

// exportFilePurgeQueued 判断导出文件是否已删除并交给永久删除队列（系统生成的文件不进回收站）。
func exportFilePurgeQueued(ctx context.Context, tx gdb.TX, tenantID string, id int64) (bool, error) {
	count, err := tx.Ctx(ctx).GetValue(`SELECT COUNT(*) FROM sys_attachment a
		JOIN sys_attachment_delete_queue q ON q.tenant_id=a.tenant_id AND q.attachment_id=a.id
		WHERE a.tenant_id=$1 AND a.id=$2 AND a.deleted_at IS NOT NULL AND q.status='pending' AND q.purge_requested`, tenantID, id)
	if err != nil {
		return false, err
	}
	return count.Int() == 1, nil
}

// 后台生成的导出文件交给附件存储保存（登记为系统生成的文件），任务记下附件编号；提交人下载到的就是存储里的这份文件。
func TestExportWorkerStoresTheFileInAttachmentStoragePostgres(t *testing.T) {
	useTempExportStorage(t)
	var actor int64
	cleanupGeneratedFilesOf(t, &actor)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		actor = f.Actor
		task, err := startUserExport(ctx, tx, f, "running")
		if err != nil {
			return err
		}
		if err := ExportTask().processClaimed(ctx, task); err != nil {
			return err
		}
		var done entity.SysExportTask
		if err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: task.Id}).Scan(&done); err != nil {
			return err
		}
		if done.Status != "succeeded" || done.AttachmentId <= 0 {
			return fmt.Errorf("a finished export must link its stored file, got status=%s attachment=%d", done.Status, done.AttachmentId)
		}
		generated, err := tx.Ctx(ctx).GetValue(`SELECT COUNT(*) FROM sys_attachment WHERE tenant_id=$1 AND id=$2 AND deleted_by=0 AND deleted_at IS NULL`,
			consts.DefaultTenantId, done.AttachmentId)
		if err != nil {
			return err
		}
		if generated.Int() != 1 {
			return fmt.Errorf("the export file %d must be stored as a system-generated attachment", done.AttachmentId)
		}
		if content, err := downloadContent(ctx, task.Id); err != nil || !strings.Contains(content, f.Username) {
			return fmt.Errorf("the owner must download the stored export file, got %q, %v", content, err)
		}
		return nil
	})
}

// 生成期间任务被取消（或租约过期被重新排队）时，任务不会引用刚存好的文件：文件要马上交给永久删除，不能留在存储里占用量。
func TestExportFileIsDeletedWhenTheTaskChangedDuringGenerationPostgres(t *testing.T) {
	useTempExportStorage(t)
	var actor int64
	cleanupGeneratedFilesOf(t, &actor)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		actor = f.Actor
		task, err := startUserExport(ctx, tx, f, "cancelled")
		if err != nil {
			return err
		}
		if err := ExportTask().processClaimed(ctx, task); err == nil {
			return fmt.Errorf("a task cancelled during generation must not be marked finished")
		}
		files, err := tx.Ctx(ctx).GetAll(`SELECT id FROM sys_attachment WHERE tenant_id=$1 AND created_by=$2`, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		if len(files) != 1 {
			return fmt.Errorf("the export must have stored exactly one file, got %v", files)
		}
		purged, err := exportFilePurgeQueued(ctx, tx, consts.DefaultTenantId, files[0]["id"].Int64())
		if err != nil {
			return err
		}
		if !purged {
			return fmt.Errorf("the export file no task references must be queued for permanent deletion")
		}
		return nil
	})
}

// 过期的导出文件交给附件的永久删除流程，之后任务才去掉文件引用；某个文件删除失败时任务保留引用，下次清理还能找到它重试。
func TestExpiredExportFilesAreDeletedFromAttachmentStoragePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup export tasks: %v", err)
		}
	})
	root := t.TempDir()
	expiredTask, brokenTask := snowflake.GenID(), snowflake.GenID()
	var expiredFile, brokenFile int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		if expiredFile, err = insertStoredFile(ctx, tx, tenantID, root, time.Now(), true); err != nil {
			return err
		}
		if brokenFile, err = insertStoredFile(ctx, tx, tenantID, root, time.Now(), true); err != nil {
			return err
		}
		// 定位快照损坏，删除这个文件会失败。
		if _, err = tx.ExecContext(ctx, `UPDATE sys_attachment_delete_queue SET url='{}' WHERE tenant_id=$1 AND attachment_id=$2`, tenantID, brokenFile); err != nil {
			return err
		}
		for task, file := range map[int64]int64{expiredTask: expiredFile, brokenTask: brokenFile} {
			if _, err = tx.ExecContext(ctx, `INSERT INTO sys_export_task (id,tenant_id,export_type,status,attachment_id,expires_at,created_by)
				VALUES($1,$2,'user','succeeded',$3,NOW()-INTERVAL '1 hour',1)`, task, tenantID, file); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ExportTask().cleanupExpiredArtifactsForTenant(ctx, tenantID); err == nil || !strings.Contains(err.Error(), strconv.FormatInt(brokenTask, 10)) {
		t.Fatalf("the export whose file cannot be deleted must be reported, got %v", err)
	}

	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for file, wantPurged := range map[int64]bool{expiredFile: true, brokenFile: false} {
			purged, err := exportFilePurgeQueued(ctx, tx, tenantID, file)
			if err != nil {
				return err
			}
			if purged != wantPurged {
				return fmt.Errorf("export file %d: purge queued=%v, want %v", file, purged, wantPurged)
			}
		}
		for task, wantFile := range map[int64]int64{expiredTask: 0, brokenTask: brokenFile} {
			row, err := tx.Ctx(ctx).GetOne(`SELECT status,attachment_id FROM sys_export_task WHERE tenant_id=$1 AND id=$2`, tenantID, task)
			if err != nil {
				return err
			}
			if row["status"].String() != "expired" || row["attachment_id"].Int64() != wantFile {
				return fmt.Errorf("export task %d: status=%s attachment=%d, want expired with attachment %d",
					task, row["status"].String(), row["attachment_id"].Int64(), wantFile)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// 已结束、文件已清理的导出任务记录随每小时的运维清理按终态队列保留天数（默认 30 天）删除；最近结束的保留。
func TestOperationsRetentionCleansFinishedExportTasksPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup export tasks: %v", err)
		}
	})
	old, recent := snowflake.GenID(), snowflake.GenID()
	for id, finished := range map[int64]time.Time{old: time.Now().AddDate(0, 0, -60), recent: time.Now()} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_export_task (id,tenant_id,export_type,status,created_by,updated_at) VALUES($1,$2,'user','failed',1,$3)`,
			id, tenantID, finished); err != nil {
			t.Fatal(err)
		}
	}
	if err := CleanupOperationsRetentionCron(ctx); err != nil {
		t.Fatal(err)
	}
	for id, kept := range map[int64]bool{old: false, recent: true} {
		count, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.sys_export_task WHERE id=$1", id)
		if err != nil {
			t.Fatal(err)
		}
		if (count.Int() == 1) != kept {
			t.Fatalf("export task %d kept=%v, want %v", id, count.Int() == 1, kept)
		}
	}
}
