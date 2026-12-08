package exporttask

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/base/i18n"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 登录状态变化导致导出失败后，用户重新登录再点「重试」要按当前会话执行，并清空上次的执行时间。
func TestExportRetryUsesTheCurrentSessionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:user:export"}); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		id := snowflake.GenID()
		stale := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version - 1, Filters: map[string]any{}}
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId, ExportType: "user",
			Query: gjson.New(stale), Status: "failed", Error: "export.login_expired", StartedAt: gtime.Now(), FinishedAt: gtime.Now(), CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if err := ExportTask().Retry(ctx, id, version); err != nil {
			return err
		}
		var task entity.SysExportTask
		if err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id}).Scan(&task); err != nil {
			return err
		}
		envelope, err := decodeExportTaskEnvelope(task.Query)
		if err != nil {
			return err
		}
		if task.Status != "queued" || envelope.ActorSessionVersion != version || task.StartedAt != nil || task.FinishedAt != nil {
			return fmt.Errorf("a retried task must run with the current session and forget the old run, got status=%s version=%d started=%v finished=%v",
				task.Status, envelope.ActorSessionVersion, task.StartedAt, task.FinishedAt)
		}
		return nil
	})
}

// 失败原因只保存可以给用户看的说明（编码和参数），堆栈和 SQL 只进服务端日志；很长的原因不会被截坏中文导致保存失败。
func TestExportFailureReasonIsSafeForUsersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		internal := snowflake.GenID()
		long := snowflake.GenID()
		for _, id := range []int64{internal, long} {
			if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId, ExportType: "user",
				Status: "running", CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
		}
		task := entity.SysExportTask{Id: internal, TenantId: consts.DefaultTenantId, CreatedBy: f.Actor, ExportType: "user"}
		if err := ExportTask().failClaimed(ctx, task, errors.New("pq: syntax error at SELECT secret FROM admin_user")); err != nil {
			return err
		}
		task.Id = long
		if err := ExportTask().failClaimed(ctx, task, exportTaskInputError(strings.Repeat("导", 600))); err != nil {
			return err
		}
		reasons, err := dao.SysExportTask.Ctx(ctx).TX(tx).WhereIn("id", []int64{internal, long}).Fields("id,error,text_params::text AS text_params").All()
		if err != nil {
			return err
		}
		for _, row := range reasons {
			reason := i18n.Stored(ctx, row["error"].String(), row["text_params"].String())
			if strings.Contains(reason, "SELECT") || strings.Contains(reason, ".go:") {
				return fmt.Errorf("internal details must not be shown to users, got %q", reason)
			}
			if !utf8.ValidString(reason) || len(reason) > 2000 {
				return fmt.Errorf("the saved reason must be short valid text, got %d bytes", len(reason))
			}
			if row["id"].Int64() == internal && row["error"].String() != "export.failed_retry_later" {
				return fmt.Errorf("internal errors must be saved as the generic reason, got %q", row["error"].String())
			}
		}
		return nil
	})
}

// 系统任务日志每天写入上万条，必须随每小时的运维清理一起按保留天数删除，否则清理速度赶不上写入。
func TestOperationsRetentionCleansOldCronLogsPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	old, recent := snowflake.GenID(), snowflake.GenID()
	for id, created := range map[int64]time.Time{old: time.Now().AddDate(0, 0, -200), recent: time.Now()} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_cron_log (id,tenant_id,task_name,invoke_target,status,task_id,definition_version,trigger_kind,request_id,created_at)
			VALUES($1,$2,'保留回归','cleanExpiredLogs',1,1,1,'manual',$3,$4)`, id, tenant, fmt.Sprintf("retention:%d", id), created); err != nil {
			t.Fatal(err)
		}
	}
	if err := CleanupOperationsRetentionCron(ctx); err != nil {
		t.Fatal(err)
	}
	for id, kept := range map[int64]bool{old: false, recent: true} {
		count, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.sys_cron_log WHERE id=$1", id)
		if err != nil {
			t.Fatal(err)
		}
		if (count.Int() == 1) != kept {
			t.Fatalf("cron log %d kept=%v, want %v", id, count.Int() == 1, kept)
		}
	}
}

// 某个过期导出文件清理失败时，跳过它继续处理其他文件、其他租户和后面的保留清理，最后汇总报错。
func TestOneBrokenExportFileDoesNotStopRetentionCleanupPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	attachment, task, cronLog := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE id=$1", task)
	})
	statements := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO shared.sys_attachment (id,tenant_id,name,url,size,ext,mime_type,driver,path) VALUES($1,$2,'export.csv','',3,'csv','text/csv','local','/missing/export.csv')`, []any{attachment, tenant}},
		{`INSERT INTO shared.sys_attachment_delete_queue (id,tenant_id,attachment_id,driver,path,url,status) VALUES($1,$2,$3,'local','/missing/export.csv','corrupt-locator','done')`, []any{snowflake.GenID(), tenant, attachment}},
		{`INSERT INTO shared.sys_export_task (id,tenant_id,export_type,status,attachment_id,expires_at,created_by) VALUES($1,$2,'user','succeeded',$3,NOW()-INTERVAL '1 day',1)`, []any{task, tenant, attachment}},
		{`INSERT INTO shared.sys_cron_log (id,tenant_id,task_name,invoke_target,status,task_id,definition_version,trigger_kind,request_id,created_at)
			VALUES($1,$2,'保留回归','cleanExpiredLogs',1,1,1,'manual',$3,NOW()-INTERVAL '200 days')`, []any{cronLog, tenant, fmt.Sprintf("broken:%d", cronLog)}},
	}
	for _, statement := range statements {
		if _, err := g.DB().Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := CleanupOperationsRetentionCron(ctx); err == nil {
		t.Fatal("the broken export file must still be reported")
	}
	count, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.sys_cron_log WHERE id=$1", cronLog)
	if err != nil || count.Int() != 0 {
		t.Fatalf("retention cleanup must still run after a broken export file, got %v %v", count, err)
	}
}
