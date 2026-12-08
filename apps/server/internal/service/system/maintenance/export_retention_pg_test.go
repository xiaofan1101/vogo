package maintenance

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/sourcecheck"
	"vogo/utility/snowflake"
)

// 已结束且没有文件的导出任务记录按「终态队列保留天数」清理；仍有文件或未结束的保留。
func TestFinishedExportTaskRecordsAreCleanedAfterRetentionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		old, recent := time.Now().AddDate(0, 0, -60), time.Now().AddDate(0, 0, -1)
		rows := map[string]struct {
			status     string
			attachment int64
			updatedAt  time.Time
			kept       bool
		}{
			"failed old":        {"failed", 0, old, false},
			"cancelled old":     {"cancelled", 0, old, false},
			"expired old":       {"expired", 0, old, false},
			"expired with file": {"expired", 5, old, true},
			"succeeded old":     {"succeeded", 5, old, true},
			"failed recent":     {"failed", 0, recent, true},
		}
		ids := map[string]int64{}
		for name, row := range rows {
			ids[name] = snowflake.GenID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO sys_export_task (id,tenant_id,export_type,status,attachment_id,created_by,updated_at) VALUES($1,$2,'user',$3,$4,$5,$6)`,
				ids[name], consts.DefaultTenantId, row.status, row.attachment, f.Actor, row.updatedAt); err != nil {
				return err
			}
		}
		if err := DeleteTenantRetentionBatchesTx(ctx, tx, "sys_export_task", "updated_at", consts.DefaultTenantId, time.Now().AddDate(0, 0, -30)); err != nil {
			return err
		}
		for name, row := range rows {
			count, err := tx.Ctx(ctx).GetValue("SELECT COUNT(*) FROM sys_export_task WHERE id=$1", ids[name])
			if err != nil {
				return err
			}
			if (count.Int() == 1) != row.kept {
				return fmt.Errorf("%s: kept=%v, want %v", name, count.Int() == 1, row.kept)
			}
		}
		return nil
	})
}

func TestOperationsRetentionCleansExportTaskRecords(t *testing.T) {
	source := sourcecheck.Read(t, "../exporttask/export_task.go")
	if body := sourcecheck.FunctionBody(t, source, "CleanupOperationsRetentionCron"); !containsAll(body, `"sys_export_task"`, `"updated_at"`) {
		t.Fatal("the operations retention job must clean finished export task records")
	}
}

func containsAll(text string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(text, part) {
			return false
		}
	}
	return true
}

// 附件仍在（含回收站）时，已完成的队列记录就是文件的存储定位，不能按保留天数清理。
func TestQueueRetentionKeepsLocatorsOfExistingAttachmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		live, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "live.png", "png")
		if err != nil {
			return err
		}
		recycled, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "recycled.png", "png")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sys_attachment SET deleted_at=NOW() WHERE id=$1`, recycled); err != nil {
			return err
		}
		old := time.Now().AddDate(0, 0, -60)
		queue := map[int64]bool{} // queue id -> kept
		for attachment, kept := range map[int64]bool{live: true, recycled: true, snowflake.GenID(): false} {
			id := snowflake.GenID()
			queue[id] = kept
			if _, err := tx.ExecContext(ctx, `INSERT INTO sys_attachment_delete_queue (id,tenant_id,attachment_id,driver,path,url,status,processed_at) VALUES($1,$2,$3,'local','p','u','done',$4)`,
				id, consts.DefaultTenantId, attachment, old); err != nil {
				return err
			}
		}
		if err := DeleteTenantRetentionBatchesTx(ctx, tx, "sys_attachment_delete_queue", "processed_at", consts.DefaultTenantId, time.Now().AddDate(0, 0, -30)); err != nil {
			return err
		}
		for id, kept := range queue {
			count, err := tx.Ctx(ctx).GetValue("SELECT COUNT(*) FROM sys_attachment_delete_queue WHERE id=$1", id)
			if err != nil {
				return err
			}
			if (count.Int() == 1) != kept {
				return fmt.Errorf("queue %d: kept=%v, want %v", id, count.Int() == 1, kept)
			}
		}
		return nil
	})
}
