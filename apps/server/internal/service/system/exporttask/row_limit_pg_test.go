package exporttask

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 导出任务最多 maxExportTaskRows 行：正好这么多照常导出，多一行就拒绝。总数只数到上限加一条（WithListTotalLimit），
// 边界要和原来数全时一样。
func TestExportTaskAcceptsTheRowLimitAndRejectsOneMorePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"monitor:login-log:list", "system:export:create"}); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		username := fmt.Sprintf("row_limit_%d", snowflake.GenID())
		insertLogins := func(from, to int) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO sys_login_log (id, tenant_id, username, status, login_time)
				SELECT $1::bigint + g, 'default', $2, 1, NOW() - INTERVAL '1 hour' FROM generate_series($3::int, $4::int) AS g`,
				snowflake.GenID(), username, from, to)
			return err
		}
		envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version, Filters: map[string]any{"username": username}}
		if err = insertLogins(1, maxExportTaskRows); err != nil {
			return err
		}

		input := &model.ExportTaskCreateInput{ExportType: "login_log", Query: envelope.Filters, ActorUserId: f.Actor, ActorSessionVersion: version}
		n, confirm, err := ExportTask().Preview(ctx, input)
		if err != nil || n != maxExportTaskRows || !confirm {
			return fmt.Errorf("preview total=%d confirm=%v: %v", n, confirm, err)
		}
		if id, err := ExportTask().Create(ctx, input); err == nil || id != 0 {
			return fmt.Errorf("missing large export confirmation accepted")
		}
		artifact, err := buildExportTaskFile(ctx, "login_log", envelope)
		if err != nil {
			return fmt.Errorf("正好 %d 行应该照常导出：%w", maxExportTaskRows, err)
		}
		defer artifact.Download.Close()
		if artifact.RowCount != maxExportTaskRows {
			return fmt.Errorf("导出 %d 行，想要 %d 行", artifact.RowCount, maxExportTaskRows)
		}
		if err = insertLogins(maxExportTaskRows+1, maxExportTaskRows+1); err != nil {
			return err
		}
		input.Confirmed = true
		if id, err := ExportTask().Create(ctx, input); err == nil || id != 0 {
			return fmt.Errorf("an oversized task must never reach the queue")
		}
		_, err = buildExportTaskFile(ctx, "login_log", envelope)
		if message, ok := inputerror.Message(err); !ok || message.Key != "export.too_many_rows" {
			return fmt.Errorf("多一行应该拒绝导出，得到 %v", err)
		}
		return nil
	})
}
