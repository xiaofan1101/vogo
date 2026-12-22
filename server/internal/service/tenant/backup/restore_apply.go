package backup

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemattachment "vogo/internal/service/system/attachment"
)

// 租户的归档状态（public.tenant.archive_status）里恢复要拒绝的两个。
const (
	// tenantArchivePurging 是清除任务正在删这个租户的数据。
	tenantArchivePurging = "purging"
	// tenantArchivePurged 是数据已清除：清除任务删完了它的分区和平台表里的行，租户行和备份留着。
	tenantArchivePurged = "purged"
)

// tenantRestoreTarget 是恢复要看的租户状态：读备份文件之前读一次（loadTenantRestoreTarget），恢复事务锁住租户行后再看一次
// （restoreTenantMetadataTx）。
type tenantRestoreTarget struct {
	Id            string `json:"id"`
	PackageId     string `json:"package_id"`
	ArchiveStatus string `json:"archive_status"`
}

// restoreRejection 返回租户不能恢复数据的原因。2026-12-15 维护人定：数据已清除的租户不提供恢复，只提供备份下载；
// 要继续用这个租户号，重新开通一个全新的租户。清除做到一半时一部分数据已经删了，同样不能恢复。
func (t tenantRestoreTarget) restoreRejection() error {
	switch {
	case t.Id == "":
		return inputerror.Invalid("tenant.not_found")
	case t.ArchiveStatus == tenantArchivePurging:
		return inputerror.Invalid("backup.tenant_purging")
	case t.ArchiveStatus == tenantArchivePurged:
		return inputerror.Invalid("backup.tenant_purged_cannot_restore")
	}
	return nil
}

// loadTenantRestoreTarget 在读备份文件之前读出租户的状态和现在的套餐，不能恢复时直接拒绝。已删除、还没清除的租户的套餐还在：
// 删除套餐时会检查归档未清除的租户。
func loadTenantRestoreTarget(ctx context.Context, tenantId string) (tenantRestoreTarget, error) {
	var target tenantRestoreTarget
	if err := pgmodel.Public(ctx, dao.Tenant).Unscoped().
		Fields(dao.Tenant.Columns().Id, dao.Tenant.Columns().PackageId, dao.Tenant.Columns().ArchiveStatus).
		Where(do.Tenant{Id: tenantId}).Scan(&target); err != nil && !pgmodel.IsNoRows(err) {
		return tenantRestoreTarget{}, err
	}
	return target, target.restoreRejection()
}

// tenantRestoreWrite 是恢复事务里要写回的数据：source 是打开并核对过的备份文件，flow 是流程实例的按批改写。
type tenantRestoreWrite struct {
	tenantId  string
	source    tenantRestoreSource
	flow      restoreFlowRewrite
	syncMenus func(context.Context, gdb.TX) error
}

// tenantRestoreResult 是恢复事务的结果：会话作废了的管理员（提交后清他们的在线会话缓存）、账号名撞上换了名字的管理员（记进操作日志）。
type tenantRestoreResult struct {
	expiredAdmins []int64
	renamedAdmins []adminRename
}

// applyTenantRestoreTx 在恢复事务里写回数据：租户行（清掉删除状态）、分区、暂存表上的核对和改写（管理员的凭据换成恢复前的等），
// 租户业务表（配置表里记着发送状态的列改回恢复前的值，见 restore_send_state.go），写回后的收尾核对，全部管理员的会话版本换新，
// 最后按套餐同步菜单。订单、支付等平台维护的记录不动。
func applyTenantRestoreTx(ctx context.Context, tx gdb.TX, write tenantRestoreWrite) (tenantRestoreResult, error) {
	if err := restoreTenantMetadataTx(ctx, tx, write.tenantId); err != nil {
		return tenantRestoreResult{}, err
	}
	// 分区已经有了，这里只补齐租户建好之后新增的表的分区。恢复的数据都写进这些分区。
	if err := tenancy.EnsureTenantPartitionsTx(ctx, tx, write.tenantId); err != nil {
		return tenantRestoreResult{}, err
	}
	if err := tenancy.SetTenantScopeTx(ctx, tx, write.tenantId); err != nil {
		return tenantRestoreResult{}, err
	}
	if err := loadBackupMemberAvatarsTx(ctx, tx, write.source.archive); err != nil {
		return tenantRestoreResult{}, err
	}
	if err := stageRestoreTablesTx(ctx, tx, write.source.archive); err != nil {
		return tenantRestoreResult{}, err
	}
	admins, err := prepareStagedRestoreTx(ctx, tx, write.tenantId)
	if err != nil {
		return tenantRestoreResult{}, err
	}
	if err := snapshotSendStateTx(ctx, tx, write.tenantId); err != nil {
		return tenantRestoreResult{}, err
	}
	if err := restoreTenantTablesTx(ctx, tx, write); err != nil {
		return tenantRestoreResult{}, err
	}
	now := time.Now()
	if err := restoreSendStateTx(ctx, tx, write.tenantId, now); err != nil {
		return tenantRestoreResult{}, err
	}
	if err := finishRestoredTablesTx(ctx, tx, write.tenantId, now); err != nil {
		return tenantRestoreResult{}, err
	}
	// 附件回滚到备份时（会员头像保持现状），用量按写回后的附件表重算，不沿用备份里或恢复前的用量。
	if _, err := systemattachment.ReconcileAttachmentUsageTx(ctx, tx, write.tenantId); err != nil {
		return tenantRestoreResult{}, err
	}
	expired, err := expireAdminSessionsTx(ctx, tx, write.tenantId)
	if err != nil {
		return tenantRestoreResult{}, err
	}
	return tenantRestoreResult{expiredAdmins: expired, renamedAdmins: admins.renamed}, write.syncMenus(ctx, tx)
}

// restoreKeptRowsFor 返回一张回滚的表里保持现状的行：会员的行（memberKeptRows），和两边都有的管理员的企业身份源登录绑定
// （admin_external_identity 里 user_id 是这些管理员的行，见 prepareAdminRestoreTx；只在备份里有的管理员用备份里的绑定，
// 只在现在有的随管理员一起回滚）。
func restoreKeptRowsFor(table string) (restoreKeptRows, bool, error) {
	if table == "admin_external_identity" {
		return restoreKeptRows{condition: "COALESCE(user_id, 0) IN (SELECT id FROM pg_temp.restore_both_admin)"}, true, nil
	}
	return memberKeptRows(table)
}

// restoreTenantTablesTx 按 manifest 的顺序把备份里每张租户表的行写回：先删掉租户在这张表里的行，再按备份插入；备份里没有的表、
// 恢复时整表保持现状的表（restoreKeptTable：会员数据、日志等）不动，平台表（public）不写回。表里保持现状的行
// （restoreKeptRowsFor：会员的行、管理员的登录绑定）不删，备份里的也不插入。暂存过的表（restoreStagedTables）整表从临时表插入，
// 其余的按批从备份文件读、按批插入，内存里只有一批。
func restoreTenantTablesTx(ctx context.Context, tx gdb.TX, write tenantRestoreWrite) error {
	for _, table := range write.source.archive.manifest.Tables {
		if table.Schema == "public" || !tenancy.IsTenantScopedTable(table.Name) || restoreKeptTable(table.Name) {
			continue
		}
		qualified, err := tenancy.TenantQualifiedTable(table.Name)
		if err != nil {
			return err
		}
		if qualified != table.qualified() {
			return backupArchiveInvalid()
		}
		target, err := newRestoreTableTarget(table.Name, qualified, write.tenantId)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE tenant_id = $1%s", qualified, target.keepClause()), target.args...); err != nil {
			return err
		}
		if err := restoreTableRowsTx(ctx, tx, write, table, target); err != nil {
			return err
		}
	}
	return nil
}

// restoreTableTarget 是写回的一张表：args 是 $1 租户号和保持现状的行的参数。
type restoreTableTarget struct {
	table     string
	qualified string
	kept      restoreKeptRows
	hasKept   bool
	args      []any
}

func newRestoreTableTarget(table, qualified, tenantId string) (restoreTableTarget, error) {
	kept, hasKept, err := restoreKeptRowsFor(table)
	if err != nil {
		return restoreTableTarget{}, err
	}
	return restoreTableTarget{table: table, qualified: qualified, kept: kept, hasKept: hasKept, args: append([]any{tenantId}, kept.args...)}, nil
}

func (t restoreTableTarget) keepClause() string {
	if !t.hasKept {
		return ""
	}
	return fmt.Sprintf(" AND NOT (%s)", t.kept.condition)
}

// restoreTableRowsTx 插入备份里一张表的行：暂存过的表从暂存表整表插入；其余的按批读、按批插入（流程实例、开放接口先按批改写）。
func restoreTableRowsTx(ctx context.Context, tx gdb.TX, write tenantRestoreWrite, table backupManifestTable, target restoreTableTarget) error {
	if isRestoreStaged(target.table) {
		return insertStagedRestoreRowsTx(ctx, tx, target)
	}
	_, managedAPI := managedAPIRestoreTables[target.table]
	if managedAPI {
		if err := resetManagedAPILocatorsTx(ctx, tx, write.tenantId, target.table); err != nil {
			return err
		}
	}
	return write.source.archive.readTable(table, func(batch backupRowBatch) error {
		switch {
		case target.table == "flow_instance":
			rows, events, err := write.flow.rewriteBatch(batch)
			if err != nil {
				return err
			}
			if err := insertRestoreRowsTx(ctx, tx, target, rows); err != nil {
				return err
			}
			return insertFlowEventsTx(ctx, tx, events)
		case managedAPI:
			rows, decoded, err := rewriteManagedAPIBatch(ctx, target.table, batch)
			if err != nil {
				return err
			}
			if err := insertRestoreRowsTx(ctx, tx, target, rows); err != nil {
				return err
			}
			return insertManagedAPILocatorsTx(ctx, tx, write.tenantId, target.table, decoded)
		}
		return insertRestoreRowsTx(ctx, tx, target, batch.jsonArray())
	})
}

// insertStagedRestoreRowsTx 把暂存表里的行插进正式表；有保持现状的行时跳过这些行。
func insertStagedRestoreRowsTx(ctx context.Context, tx gdb.TX, target restoreTableTarget) error {
	query := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s WHERE tenant_id = $1", target.qualified, restoreStage(target.table))
	if target.hasKept {
		query += fmt.Sprintf(" AND NOT (%s)", target.kept.condition)
	}
	_, err := tx.ExecContext(ctx, query, target.args...)
	return err
}

// insertRestoreRowsTx 插入一批行（JSON 数组）；有保持现状的行时跳过备份里的这些行。
// 备份是同一个租户的快照，行的 tenant_id 都是这个租户，过滤条件里写上它只是让 $1 有用处。
func insertRestoreRowsTx(ctx context.Context, tx gdb.TX, target restoreTableTarget, rows string) error {
	if !target.hasKept {
		_, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %[1]s
			SELECT * FROM jsonb_populate_recordset(NULL::%[1]s, $1::jsonb)
		`, target.qualified), rows)
		return err
	}
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s
		SELECT * FROM jsonb_populate_recordset(NULL::%[1]s, $%[2]d::jsonb)
		 WHERE tenant_id = $1 AND NOT (%[3]s)
	`, target.qualified, len(target.args)+1, target.kept.condition), append(append([]any{}, target.args...), rows)...)
	return err
}
