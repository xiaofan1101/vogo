package system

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
	"vogo/utility"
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
			ids[name] = utility.GenID()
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
	source := sourcecheck.Read(t, "exporttask/export_task.go")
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
