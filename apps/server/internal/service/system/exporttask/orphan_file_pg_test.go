package exporttask

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	systemattachment "vogo/internal/service/system/attachment"
	systemmaintenance "vogo/internal/service/system/maintenance"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertStoredFile 登记一个已上传完成的本地文件：附件记录加上传完成时写入的定位快照。generated 为真时与导出生成的文件相同，
// deleted_by 从登记起就是系统标识 0。
func insertStoredFile(ctx context.Context, tx gdb.TX, tenantID, root string, createdAt time.Time, generated bool) (int64, error) {
	id := snowflake.GenID()
	path := filepath.Join(root, tenantID, fmt.Sprintf("%d.csv", id))
	locator, err := json.Marshal(systemattachment.AttachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: root})
	if err != nil {
		return 0, err
	}
	var deletedBy any
	if generated {
		deletedBy = 0
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sys_attachment (id,tenant_id,name,url,size,ext,mime_type,driver,path,created_by,created_at,deleted_by)
		VALUES($1,$2,'export.csv','/export.csv',12,'csv','text/csv','local',$3,1,$4,$5)`, id, tenantID, path, createdAt, deletedBy); err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sys_attachment_delete_queue (id,tenant_id,attachment_id,driver,path,url,status,processed_at)
		VALUES($1,$2,$3,'local',$4,$5,'done',NOW())`, snowflake.GenID(), tenantID, id, path, string(locator))
	return id, err
}

// 导出文件从登记起就不属于文件管理；若导出任务没能写入 attachment_id（进程在两者之间退出、回写失败、租约过期重跑），
// 维护任务要把登记超过一天、没有任何导出任务引用的生成文件交给永久删除队列，扣回租户存储用量。
// 被导出任务引用的、刚登记（导出可能仍在回写）的生成文件，以及普通上传的文件都不动；
// 某个孤儿文件的定位快照损坏、清理失败时，报告错误并继续清理其他孤儿文件。
func TestOrphanGeneratedExportFilesAreCleanedPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup export tasks: %v", err)
		}
	})
	root := t.TempDir()
	old := time.Now().Add(-2 * systemmaintenance.OrphanGeneratedAttachmentMinAge)
	var orphan, broken, referenced, fresh, uploaded int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		if orphan, err = insertStoredFile(ctx, tx, tenantID, root, old, true); err != nil {
			return err
		}
		// 更早登记的孤儿文件排在前面先处理。
		if broken, err = insertStoredFile(ctx, tx, tenantID, root, old.Add(-time.Hour), true); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE sys_attachment_delete_queue SET url='{}' WHERE tenant_id=$1 AND attachment_id=$2`, tenantID, broken); err != nil {
			return err
		}
		if referenced, err = insertStoredFile(ctx, tx, tenantID, root, old, true); err != nil {
			return err
		}
		if fresh, err = insertStoredFile(ctx, tx, tenantID, root, time.Now(), true); err != nil {
			return err
		}
		if uploaded, err = insertStoredFile(ctx, tx, tenantID, root, old, false); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO sys_export_task (id,tenant_id,export_type,status,attachment_id,expires_at) VALUES($1,$2,'user','succeeded',$3,$4)`,
			snowflake.GenID(), tenantID, referenced, time.Now().Add(24*time.Hour))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if err := ExportTask().cleanupExpiredForTenant(ctx, tenantID); err == nil || !strings.Contains(err.Error(), strconv.FormatInt(broken, 10)) {
		t.Fatalf("the broken orphan file must be reported, got %v", err)
	}

	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for id, wantDeleted := range map[int64]bool{orphan: true, broken: false, referenced: false, fresh: false, uploaded: false} {
			row, err := tx.Ctx(ctx).GetOne(`SELECT deleted_at IS NOT NULL AS deleted FROM sys_attachment WHERE tenant_id=$1 AND id=$2`, tenantID, id)
			if err != nil {
				return err
			}
			if row["deleted"].Bool() != wantDeleted {
				return fmt.Errorf("attachment %d: deleted=%v, want %v", id, row["deleted"].Bool(), wantDeleted)
			}
		}
		queued, err := tx.Ctx(ctx).GetValue(`SELECT COUNT(*) FROM sys_attachment_delete_queue
			WHERE tenant_id=$1 AND attachment_id=$2 AND status='pending' AND purge_requested`, tenantID, orphan)
		if err != nil {
			return err
		}
		if queued.Int() != 1 {
			return fmt.Errorf("the orphan file must be queued for permanent deletion, got %d queue rows", queued.Int())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
