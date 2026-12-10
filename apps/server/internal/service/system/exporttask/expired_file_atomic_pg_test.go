package exporttask

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	systemmaintenance "vogo/internal/service/system/maintenance"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 过期导出的文件删除和导出任务去掉文件引用在同一个事务里：任务已经变了、清不掉引用时，文件也不删。修复前文件先在自己的事务里
// 删掉，清引用失败（或进程在两步之间退出）后导出任务以强关系指向已删除的文件，孤儿巡检报
// sys_export_task.attachment_id->sys_attachment，直到下一轮清理重试。引用清掉时文件照常交给永久删除。
func TestExpiredExportFileAndTaskReferenceAreClearedTogetherPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup export tasks: %v", err)
		}
	})
	root := t.TempDir()
	changedTask, expiredTask := snowflake.GenID(), snowflake.GenID()
	var changedFile, expiredFile int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		if changedFile, err = insertStoredFile(ctx, tx, tenantID, root, time.Now(), true); err != nil {
			return err
		}
		if expiredFile, err = insertStoredFile(ctx, tx, tenantID, root, time.Now(), true); err != nil {
			return err
		}
		// changedTask 在领取之后又被改回成功（清引用的条件 status='expired' 不成立）；expiredTask 是正常领取到的过期任务。
		for task, row := range map[int64]struct {
			status string
			file   int64
		}{changedTask: {"succeeded", changedFile}, expiredTask: {"expired", expiredFile}} {
			if _, err = tx.ExecContext(ctx, `INSERT INTO sys_export_task (id,tenant_id,export_type,status,attachment_id,expires_at,created_by)
				VALUES($1,$2,'user',$3,$4,NOW()-INTERVAL '1 hour',1)`, task, tenantID, row.status, row.file); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := clearExpiredExportArtifact(ctx, tenantID, systemmaintenance.ExpiredExportTaskArtifact{Id: changedTask, AttachmentId: changedFile}); err == nil {
		t.Fatal("a task whose state changed after the claim must not lose its file reference")
	}
	if err := clearExpiredExportArtifact(ctx, tenantID, systemmaintenance.ExpiredExportTaskArtifact{Id: expiredTask, AttachmentId: expiredFile}); err != nil {
		t.Fatal(err)
	}

	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, check := range []struct {
			task, file       int64
			wantTaskFile     int64
			wantFileDeleted  bool
			wantPurgeRequest bool
		}{
			{task: changedTask, file: changedFile, wantTaskFile: changedFile},
			{task: expiredTask, file: expiredFile, wantTaskFile: 0, wantFileDeleted: true, wantPurgeRequest: true},
		} {
			taskFile, err := tx.Ctx(ctx).GetValue(`SELECT attachment_id FROM sys_export_task WHERE tenant_id=$1 AND id=$2`, tenantID, check.task)
			if err != nil {
				return err
			}
			deleted, err := tx.Ctx(ctx).GetValue(`SELECT deleted_at IS NOT NULL FROM sys_attachment WHERE tenant_id=$1 AND id=$2`, tenantID, check.file)
			if err != nil {
				return err
			}
			purge, err := exportFilePurgeQueued(ctx, tx, tenantID, check.file)
			if err != nil {
				return err
			}
			if taskFile.Int64() != check.wantTaskFile || deleted.Bool() != check.wantFileDeleted || purge != check.wantPurgeRequest {
				return fmt.Errorf("export task %d: task file=%d file deleted=%v purge queued=%v, want file=%d deleted=%v purge queued=%v",
					check.task, taskFile.Int64(), deleted.Bool(), purge, check.wantTaskFile, check.wantFileDeleted, check.wantPurgeRequest)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
