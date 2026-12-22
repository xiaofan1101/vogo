package backup

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/service/notification/inbox"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 恢复不让已经发出去的再发一遍（2026-12-21 维护人定）：备份之后外发过的日志、发过的到期提醒、刚通知过的告警，恢复后再跑一遍都不重发。
// 修复前外发进度和站内信跟着回到备份时：外发从第 10 条重新发，到期提醒的事件标识没了、再跑就再写一条站内信并再发邮件短信。
func TestRestoreKeepsSendStatePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("restore_send_%d", snowflake.GenID()%1_000_000_000)
		if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		kept, deleted, added, rule := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		// 备份时：目标 kept、deleted 从 2026-01-01 开始外发，kept 的操作日志发到第 10 条；告警规则还没通知过。
		if _, err := tx.ExecContext(ctx, `INSERT INTO log_forward_target (id,tenant_id,name,kind,enabled,log_types,effective_from)
			VALUES ($2,$1,'kept','http',true,'["operation"]','2026-01-01T00:00:00Z'), ($3,$1,'deleted','http',true,'["operation"]','2026-01-01T00:00:00Z')`,
			tenantID, kept, deleted); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO log_forward_cursor (target_id,tenant_id,log_type,last_time,last_id)
			VALUES ($2,$1,'operation','2026-01-02T00:00:00Z',10)`, tenantID, kept); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO monitor_alert_rule (id,tenant_id,name,metric,threshold) VALUES ($2,$1,'error rate','request.error_rate',5)`,
			tenantID, rule); err != nil {
			return err
		}
		backupTables, err := sendStateBackupTablesTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}

		// 备份之后：kept 停用又重新启用（进度删掉、生效时间改成那时），之后发到第 100 条；deleted 删掉了；新建的 added 也发过日志；
		// 发了到期提醒；告警规则刚通知过、还在冷却里。
		reenabledAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
		notifiedAt := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
		for _, statement := range []struct {
			sql  string
			args []any
		}{
			{`UPDATE log_forward_target SET effective_from=$3 WHERE tenant_id=$1 AND id=$2`, []any{tenantID, kept, reenabledAt}},
			{`UPDATE log_forward_cursor SET last_id=100,last_time=$3 WHERE tenant_id=$1 AND target_id=$2`, []any{tenantID, kept, reenabledAt}},
			{`DELETE FROM log_forward_target WHERE tenant_id=$1 AND id=$2`, []any{tenantID, deleted}},
			{`INSERT INTO log_forward_target (id,tenant_id,name,kind,enabled,log_types) VALUES ($2,$1,'added','http',true,'["operation"]')`, []any{tenantID, added}},
			{`INSERT INTO log_forward_cursor (target_id,tenant_id,log_type,last_time,last_id) VALUES ($2,$1,'operation',NOW(),5)`, []any{tenantID, added}},
			{`UPDATE monitor_alert_rule SET last_notified_at=$3 WHERE tenant_id=$1 AND id=$2`, []any{tenantID, rule, notifiedAt}},
		} {
			if _, err := tx.ExecContext(ctx, statement.sql, statement.args...); err != nil {
				return err
			}
		}
		remindExpiry := func() (bool, error) {
			text := inbox.SystemText{TitleKey: "tenant.inbox_expiry_reminder_title", ContentKey: "tenant.inbox_expiry_reminder_content",
				Params: i18n.Params{"tenant": tenantID, "expireAt": "2027-01-01 00:00 UTC"}}
			return inbox.RecordSystemOnceTx(ctx, tx, tenantID, "system", "tenant-expiry:7d:2027-01-01T00:00:00Z:1", 1, text)
		}
		if created, err := remindExpiry(); err != nil || !created {
			return fmt.Errorf("the first expiry reminder must be written, created=%v err=%v", created, err)
		}

		archive, err := openBackupArchive(writeArchiveFixture(t, tenantID, backupTables), tenantID)
		if err != nil {
			return err
		}
		defer archive.Close()
		restoredAt := time.Now().UTC().Truncate(time.Microsecond)
		if err := snapshotSendStateTx(ctx, tx, tenantID); err != nil {
			return err
		}
		write := tenantRestoreWrite{tenantId: tenantID, source: tenantRestoreSource{archive: archive}, flow: newRestoreFlowRewrite(restoredAt)}
		if err := restoreTenantTablesTx(ctx, tx, write); err != nil {
			return err
		}
		if err := restoreSendStateTx(ctx, tx, tenantID, restoredAt); err != nil {
			return err
		}

		// 再跑一遍到期提醒：同一事件已经有站内信，不再写，也就不再发邮件短信。
		if created, err := remindExpiry(); err != nil || created {
			return fmt.Errorf("the expiry reminder sent before the restore must not be sent again, created=%v err=%v", created, err)
		}
		var state struct {
			KeptLastId     int64 `json:"kept_last_id"`
			AddedCursors   int   `json:"added_cursors"`
			KeptFrom       bool  `json:"kept_from"`
			DeletedFrom    bool  `json:"deleted_from"`
			AddedTargets   int   `json:"added_targets"`
			RuleNotified   bool  `json:"rule_notified"`
			ExpiryNotices  int   `json:"expiry_notices"`
			ExpiryInboxes  int   `json:"expiry_inboxes"`
			RestoredTarget int   `json:"restored_target"`
		}
		if err := tx.GetScan(&state, `SELECT
				(SELECT last_id FROM log_forward_cursor WHERE tenant_id=$1 AND target_id=$2) AS kept_last_id,
				(SELECT COUNT(*) FROM log_forward_cursor WHERE tenant_id=$1 AND target_id=$4) AS added_cursors,
				(SELECT effective_from = $6 FROM log_forward_target WHERE tenant_id=$1 AND id=$2) AS kept_from,
				(SELECT effective_from = $7 FROM log_forward_target WHERE tenant_id=$1 AND id=$3) AS deleted_from,
				(SELECT COUNT(*) FROM log_forward_target WHERE tenant_id=$1 AND id=$4) AS added_targets,
				(SELECT last_notified_at = $8 FROM monitor_alert_rule WHERE tenant_id=$1 AND id=$5) AS rule_notified,
				(SELECT COUNT(*) FROM admin_notice WHERE tenant_id=$1 AND source_key LIKE 'tenant-expiry:%') AS expiry_notices,
				(SELECT COUNT(*) FROM admin_notice_recipient r JOIN admin_notice n ON n.tenant_id=r.tenant_id AND n.id=r.notice_id
					WHERE r.tenant_id=$1 AND n.source_key LIKE 'tenant-expiry:%') AS expiry_inboxes,
				(SELECT COUNT(*) FROM log_forward_target WHERE tenant_id=$1 AND id=$3) AS restored_target`,
			tenantID, kept, deleted, added, rule, reenabledAt, restoredAt, notifiedAt); err != nil {
			return err
		}
		want := state
		want.KeptLastId, want.AddedCursors, want.KeptFrom, want.DeletedFrom, want.AddedTargets = 100, 0, true, true, 0
		want.RuleNotified, want.ExpiryNotices, want.ExpiryInboxes, want.RestoredTarget = true, 1, 1, 1
		if state != want {
			return fmt.Errorf("restore must keep what was already sent: kept target's cursor and start time, the restored target starting now, "+
				"the removed target's cursor gone, the alert cooldown and the reminder; got %+v, want %+v", state, want)
		}
		return nil
	})
}

// sendStateBackupTablesTx 按现在的行做一份「备份」：外发目标、外发进度、告警规则各取 row_to_json（和备份写出的一样带全部列），
// 站内信两张表备份时还是空的。
func sendStateBackupTablesTx(ctx context.Context, tx gdb.TX, tenantID string) ([]archiveFixtureTable, error) {
	tables := []archiveFixtureTable{
		{schema: "shared", name: "log_forward_target"}, {schema: "shared", name: "log_forward_cursor"},
		{schema: "shared", name: "monitor_alert_rule"}, {schema: "shared", name: "admin_notice"}, {schema: "shared", name: "admin_notice_recipient"},
	}
	for i, table := range tables {
		records, err := tx.GetAll(fmt.Sprintf(`SELECT row_to_json(t)::text AS row FROM %s t WHERE tenant_id=$1`, table.name), tenantID)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			tables[i].rows = append(tables[i].rows, record["row"].Bytes())
		}
	}
	return tables, nil
}
