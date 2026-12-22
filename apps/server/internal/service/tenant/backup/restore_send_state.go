package backup

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
)

// 恢复回原租户时配置表里记着「发到哪了」的列（2026-12-21 维护人定：恢复不能让已经发出去的再发一遍）。外发进度、站内信整表保持现状
// （sendStateRestoreTables），下面这些列在照常回滚的配置表里，写回前把恢复前的值存进临时表（snapshotSendStateTx），写回后改回去
// （restoreSendStateTx）：
//   - 日志外发目标的生效时间 log_forward_target.effective_from：某种日志还没有外发进度时从它开始发。备份之后重新启用过、改过设置的目标
//     删过进度、生效时间改成了那时，回到备份时的生效时间会把以前发过的再发一遍，所以两边都有的目标用恢复前的；只在备份里有的
//     （备份之后删掉了，进度也删了）当作重新启用，从这次恢复开始发，不补发以前的。只在现在有的目标随恢复回滚掉，它的外发进度跟着删掉。
//   - 监控告警规则最近一次通知的时间 monitor_alert_rule.last_notified_at：冷却时间从它算起。回到备份时，备份之后已经通知过、
//     还在冷却里的告警恢复后马上会再通知一次，所以两边都有的规则用恢复前的。
// 任务告警的冷却靠告警事件表（日志表，保持现状），任务调度的重复触发靠执行表的触发标识（日志表）去重，不用另外处理。

const (
	// restoreLogForwardCurrent、restoreMonitorAlertCurrent 是写回事务里的临时表，存恢复前的外发目标和告警规则的发送状态。
	restoreLogForwardCurrent   = "restore_log_forward_current"
	restoreMonitorAlertCurrent = "restore_monitor_alert_current"
)

// snapshotSendStateTx 在写回前把恢复前的外发目标（编号、生效时间）和告警规则（编号、最近通知时间）存进临时表，提交或回滚时自动删除。
func snapshotSendStateTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	for _, statement := range []string{
		`CREATE TEMP TABLE ` + restoreLogForwardCurrent + ` ON COMMIT DROP AS
			SELECT id, effective_from FROM log_forward_target WHERE tenant_id = $1`,
		`CREATE TEMP TABLE ` + restoreMonitorAlertCurrent + ` ON COMMIT DROP AS
			SELECT id, last_notified_at FROM monitor_alert_rule WHERE tenant_id = $1`,
	} {
		if _, err := tx.ExecContext(ctx, statement, tenantId); err != nil {
			return err
		}
	}
	return nil
}

// restoreSendStateTx 在写回后改回发送状态（见文件开头）：now 是这次恢复的时间，只在备份里有的外发目标从它开始发。
func restoreSendStateTx(ctx context.Context, tx gdb.TX, tenantId string, now time.Time) error {
	statements := []struct {
		sql  string
		args []any
	}{
		{`UPDATE log_forward_target t SET effective_from = c.effective_from FROM pg_temp.` + restoreLogForwardCurrent + ` c
			WHERE t.tenant_id = $1 AND t.id = c.id`, []any{tenantId}},
		{`UPDATE log_forward_target t SET effective_from = $2 WHERE t.tenant_id = $1
			AND NOT EXISTS (SELECT 1 FROM pg_temp.` + restoreLogForwardCurrent + ` c WHERE c.id = t.id)`, []any{tenantId, now.UTC()}},
		// 只删恢复前这个租户自己的目标的进度：平台目标的进度也在这个租户的分区里，目标在平台租户，不随这次恢复变。
		{`DELETE FROM log_forward_cursor k WHERE k.tenant_id = $1
			AND k.target_id IN (SELECT id FROM pg_temp.` + restoreLogForwardCurrent + `)
			AND NOT EXISTS (SELECT 1 FROM log_forward_target t WHERE t.tenant_id = $1 AND t.id = k.target_id)`, []any{tenantId}},
		{`UPDATE monitor_alert_rule r SET last_notified_at = c.last_notified_at FROM pg_temp.` + restoreMonitorAlertCurrent + ` c
			WHERE r.tenant_id = $1 AND r.id = c.id`, []any{tenantId}},
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement.sql, statement.args...); err != nil {
			return err
		}
	}
	return nil
}
