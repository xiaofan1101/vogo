package backup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
)

// 恢复时要跨行、跨表核对或改写的表（管理员、人员和企业登录绑定、角色、身份源、通知渠道、流程定义和授权），2026-12-16 起不再整表读进
// 内存（人员表来自企业通讯录，可能有几十万行）：在写回事务里先按批写进临时表（暂存表，提交或回滚时自动删除），核对和改写都用 SQL
// 在暂存表上做，写回时整表从暂存表插入正式表。内存里最多一批（backupBatchRows 行、backupBatchBytes 字节）；只有撞名要换账号名的
// 管理员（restoreAdminRenamesTx）读进 Go 处理。

// restoreStagedTables 是先写进暂存表的表。
var restoreStagedTables = []string{
	"admin_user", "admin_employee", "admin_external_identity", "admin_role", "admin_identity_source",
	"notification_channel", "alert_bot", "flow_bot", "flow_definition", "flow_version", "flow_definition_role", "flow_delegation",
}

// restoreStage 是一张表的暂存表名（在 pg_temp 里）。
func restoreStage(table string) string {
	return "pg_temp.restore_stage_" + table
}

// stageRestoreTablesTx 给 restoreStagedTables 每张表建暂存表，把备份里有的表按批写进去（读的时候核对行数和校验值）。
func stageRestoreTablesTx(ctx context.Context, tx gdb.TX, archive *backupArchiveReader) error {
	for _, table := range restoreStagedTables {
		qualified, err := tenancy.TenantQualifiedTable(table)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("CREATE TEMP TABLE restore_stage_%s (LIKE %s) ON COMMIT DROP", table, qualified)); err != nil {
			return err
		}
		manifestTable, ok := archive.table(qualified)
		if !ok {
			continue
		}
		insert := fmt.Sprintf("INSERT INTO %s SELECT * FROM jsonb_populate_recordset(NULL::%s, $1::jsonb)", restoreStage(table), qualified)
		if err := archive.readTable(manifestTable, func(batch backupRowBatch) error {
			_, err := tx.ExecContext(ctx, insert, batch.jsonArray())
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// isRestoreStaged 判断一张表写回时是不是从暂存表插入。
func isRestoreStaged(table string) bool {
	for _, staged := range restoreStagedTables {
		if staged == table {
			return true
		}
	}
	return false
}

// prepareStagedRestoreTx 在暂存表上核对和改写：人员与账号的关联、流程版本和授权指向的定义；管理员换成恢复前的凭据、撞名的换名字；
// 流程定义停用、授权和委托只留角色和管理员还在的；身份源、企业登录绑定、通知渠道要重新启用或重新同步。返回管理员的处理结果。
func prepareStagedRestoreTx(ctx context.Context, tx gdb.TX, tenantId string) (adminRestoreState, error) {
	if err := validateEmployeeRestoreLinksTx(ctx, tx); err != nil {
		return adminRestoreState{}, err
	}
	if err := checkStagedFlowTx(tx); err != nil {
		return adminRestoreState{}, err
	}
	admins, err := prepareAdminRestoreTx(ctx, tx, tenantId)
	if err != nil {
		return adminRestoreState{}, err
	}
	return admins, rewriteStagedTablesTx(ctx, tx)
}

// employeeRestoreChecks 是人员与账号关联的核对，按顺序报第一项不通过的（和后台编辑人员时的规则一致）。
var employeeRestoreChecks = []struct{ key, condition string }{
	// 没合并的人员关联的账号不在备份里，或者同一个账号被几个人员关联。
	{"backup.restore_employee_user_link_invalid", `EXISTS (SELECT 1 FROM e WHERE COALESCE(e.merged_into_id, 0) = 0 AND COALESCE(e.user_id, 0) > 0
		AND NOT EXISTS (SELECT 1 FROM u WHERE u.id = e.user_id))
		OR EXISTS (SELECT 1 FROM e WHERE COALESCE(e.merged_into_id, 0) = 0 AND COALESCE(e.user_id, 0) > 0 GROUP BY e.user_id HAVING COUNT(*) > 1)`},
	// 本地人员（没有主身份）没有账号。
	{"backup.restore_employee_local_user_missing", `EXISTS (SELECT 1 FROM e WHERE COALESCE(e.merged_into_id, 0) = 0
		AND COALESCE(e.primary_identity_id, 0) = 0 AND COALESCE(e.user_id, 0) = 0)`},
	// 主身份不在备份里，或者不属于这个人员。
	{"backup.restore_employee_primary_identity_invalid", `EXISTS (SELECT 1 FROM e WHERE COALESCE(e.merged_into_id, 0) = 0
		AND COALESCE(e.primary_identity_id, 0) <> 0
		AND NOT EXISTS (SELECT 1 FROM i WHERE i.id = e.primary_identity_id AND COALESCE(i.employee_id, 0) = e.id))`},
	// 账号没有对应的人员。
	{"backup.restore_user_employee_missing", `EXISTS (SELECT 1 FROM u WHERE NOT EXISTS (SELECT 1 FROM e
		WHERE COALESCE(e.merged_into_id, 0) = 0 AND e.user_id = u.id))`},
	// 企业登录绑定指向的人员不在、已合并或没有主身份。
	{"backup.restore_identity_employee_invalid", `EXISTS (SELECT 1 FROM i LEFT JOIN e ON e.id = i.employee_id
		WHERE COALESCE(i.employee_id, 0) <> 0 AND (e.id IS NULL OR COALESCE(e.merged_into_id, 0) > 0 OR COALESCE(e.primary_identity_id, 0) = 0))`},
	// 企业登录绑定的账号和人员的账号不一致。
	{"backup.restore_identity_user_mismatch", `EXISTS (SELECT 1 FROM i JOIN e ON e.id = i.employee_id
		WHERE COALESCE(i.employee_id, 0) <> 0 AND COALESCE(i.user_id, 0) > 0 AND i.user_id <> COALESCE(e.user_id, 0))`},
}

// validateEmployeeRestoreLinksTx 核对备份里人员与账号的关联完整：备份内容有问题时拒绝，报给平台管理员，不当作服务器内部错误。
func validateEmployeeRestoreLinksTx(ctx context.Context, tx gdb.TX) error {
	with := fmt.Sprintf("WITH u AS (SELECT * FROM %s), e AS (SELECT * FROM %s), i AS (SELECT * FROM %s) ",
		restoreStage("admin_user"), restoreStage("admin_employee"), restoreStage("admin_external_identity"))
	for _, check := range employeeRestoreChecks {
		failed, err := tx.GetValue(with + "SELECT " + check.condition)
		if err != nil {
			return err
		}
		if failed.Bool() {
			return inputerror.Invalid(check.key)
		}
	}
	return nil
}

// checkStagedFlowTx 核对流程版本、授权指向的流程定义都在备份里。
func checkStagedFlowTx(tx gdb.TX) error {
	for _, child := range []string{"flow_version", "flow_definition_role"} {
		orphan, err := tx.GetValue(fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s c WHERE NOT EXISTS (SELECT 1 FROM %s d WHERE d.id = c.definition_id))`,
			restoreStage(child), restoreStage("flow_definition")))
		if err != nil {
			return err
		}
		if orphan.Bool() {
			return gerror.Newf("flow backup contains orphan %s.definition_id", child)
		}
	}
	return nil
}

// rewriteStagedTablesTx 改写暂存表：
//   - 流程定义停用；授权只留角色还在备份里的（可撤销的授权可能比身份活得久，不恢复无效的授权）；委托只留双方都还在的，并停用；
//   - 企业身份源停用、版本加一，企业登录绑定作废（重新同步后再生效）；通知渠道、告警机器人、流程机器人停用：恢复回来的配置要管理员确认后再启用。
func rewriteStagedTablesTx(ctx context.Context, tx gdb.TX) error {
	statements := []string{
		fmt.Sprintf("UPDATE %s SET enabled = false", restoreStage("flow_definition")),
		fmt.Sprintf("DELETE FROM %s g WHERE NOT EXISTS (SELECT 1 FROM %s r WHERE r.id = g.role_id)", restoreStage("flow_definition_role"), restoreStage("admin_role")),
		fmt.Sprintf(`DELETE FROM %[1]s d WHERE NOT EXISTS (SELECT 1 FROM %[2]s u WHERE u.id = d.user_id)
			OR NOT EXISTS (SELECT 1 FROM %[2]s u WHERE u.id = d.delegate_id)`, restoreStage("flow_delegation"), restoreStage("admin_user")),
		fmt.Sprintf("UPDATE %s SET enabled = false", restoreStage("flow_delegation")),
		fmt.Sprintf("UPDATE %s SET status = 2, version = COALESCE(version, 0) + 1", restoreStage("admin_identity_source")),
		fmt.Sprintf("UPDATE %s SET source_version = 0, valid_until = '1970-01-01T00:00:00Z'", restoreStage("admin_external_identity")),
		fmt.Sprintf("UPDATE %s SET status = 2", restoreStage("notification_channel")),
		fmt.Sprintf("UPDATE %s SET status = 2", restoreStage("alert_bot")),
		fmt.Sprintf("UPDATE %s SET status = 2", restoreStage("flow_bot")),
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// finishRestoredTablesTx 在写回之后的正式表上收尾（这几张表都整表回滚成了备份里的样子，库里的就是备份里的）：
//   - 待办：办理人不在备份里的管理员中时指向占位编号（负的待办编号，不会是真的账号，几个历史办理人也不会撞成同一个），待办的取消；
//   - 核对每个待办指向的流程实例都在、没删除的字典数据指向的字典类型都在。
func finishRestoredTablesTx(ctx context.Context, tx gdb.TX, tenantId string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE flow_task SET assignee_id = -id WHERE tenant_id = $1
		AND NOT EXISTS (SELECT 1 FROM admin_user u WHERE u.tenant_id = $1 AND u.id = flow_task.assignee_id)`, tenantId); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE flow_task SET status = 'cancelled', completed_at = $2 WHERE tenant_id = $1 AND status = 'pending'`,
		tenantId, now.UTC()); err != nil {
		return err
	}
	if err := checkFlowRestoreTx(ctx, tx, tenantId); err != nil {
		return err
	}
	orphan, err := tx.GetValue(`SELECT EXISTS (SELECT 1 FROM sys_dict_data d WHERE d.tenant_id = $1 AND d.deleted_at IS NULL
		AND (COALESCE(d.dict_type, '') = '' OR NOT EXISTS (SELECT 1 FROM sys_dict_type t
		WHERE t.tenant_id = $1 AND t.deleted_at IS NULL AND t.type = d.dict_type)))`, tenantId)
	if err != nil {
		return err
	}
	if orphan.Bool() {
		return errors.New("restore sys_dict_data.dict_type references a missing sys_dict_type")
	}
	return nil
}
