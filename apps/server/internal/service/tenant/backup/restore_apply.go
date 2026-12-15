package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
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

// tenantRestoreWrite 是恢复事务里要写回的数据：tables 是备份里要回滚的租户业务表（日志、会员表等不回滚的已经去掉），
// backupAvatars 是备份里会员引用的头像附件（见 memberKeptRows），bothAdmins 是两边都有的管理员（见 restoreKeptRowsFor）。
type tenantRestoreWrite struct {
	tenantId      string
	tables        map[string]json.RawMessage
	backupAvatars []int64
	bothAdmins    []int64
	syncMenus     func(context.Context, gdb.TX) error
}

// tenantRestoreResult 是恢复事务的结果：会话作废了的管理员（提交后清他们的在线会话缓存）、账号名撞上换了名字的管理员（记进操作日志）。
type tenantRestoreResult struct {
	expiredAdmins []int64
	renamedAdmins []adminRename
}

// applyTenantRestoreTx 在恢复事务里写回数据：租户行（清掉删除状态）、分区、租户业务表（管理员的凭据换成恢复前的）、平台定位表，
// 全部管理员的会话版本换新，最后按套餐同步菜单。订单、支付等平台维护的记录不动。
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
	admins, err := prepareAdminRestoreTx(ctx, tx, write.tenantId, write.tables)
	if err != nil {
		return tenantRestoreResult{}, err
	}
	write.bothAdmins = admins.both
	if err := restoreTenantTablesTx(ctx, tx, write); err != nil {
		return tenantRestoreResult{}, err
	}
	if err := restoreManagedAPILocatorsTx(ctx, tx, write.tenantId, write.tables); err != nil {
		return tenantRestoreResult{}, err
	}
	expired, err := expireAdminSessionsTx(ctx, tx, write.tenantId, admins.credentials)
	if err != nil {
		return tenantRestoreResult{}, err
	}
	return tenantRestoreResult{expiredAdmins: expired, renamedAdmins: admins.renamed}, write.syncMenus(ctx, tx)
}

// restoreKeptRowsFor 返回一张回滚的表里保持现状的行：会员的行（memberKeptRows），和两边都有的管理员的企业身份源登录绑定
// （admin_external_identity 里 user_id 是这些管理员的行；只在备份里有的管理员用备份里的绑定，只在现在有的随管理员一起回滚）。
func restoreKeptRowsFor(table string, write tenantRestoreWrite) (restoreKeptRows, bool, error) {
	if table == "admin_external_identity" {
		return restoreKeptRows{condition: "COALESCE(user_id, 0) = ANY($2::bigint[])", args: []any{postgresBigintArray(write.bothAdmins)}}, true, nil
	}
	return memberKeptRows(table, write.backupAvatars)
}

// restoreTenantTablesTx 按租户表的顺序把备份里每张表的行写回：先删掉租户在这张表里的行，再按备份插入；备份里没有的表不动。
// 表里保持现状的行（restoreKeptRowsFor：会员的行、管理员的登录绑定）不删，备份里的也不插入。日志表（consts.LogTables）只会带着恢复时系统新写的记录
// （如流程取消事件）进来，不删现有的行，只追加。
func restoreTenantTablesTx(ctx context.Context, tx gdb.TX, write tenantRestoreWrite) error {
	for _, table := range tenancy.TenantScopedTableNames() {
		rawRows, ok := write.tables[table]
		if !ok {
			continue
		}
		qualified, err := tenancy.TenantQualifiedTable(table)
		if err != nil {
			return err
		}
		kept, hasKept, err := restoreKeptRowsFor(table, write)
		if err != nil {
			return err
		}
		args := append([]any{write.tenantId}, kept.args...)
		keepClause := ""
		if hasKept {
			keepClause = fmt.Sprintf(" AND NOT (%s)", kept.condition)
		}
		if !slices.Contains(consts.LogTables, table) {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE tenant_id = $1%s", qualified, keepClause), args...); err != nil {
				return err
			}
		}
		if string(rawRows) == "[]" {
			continue
		}
		if err := insertRestoreRowsTx(ctx, tx, qualified, rawRows, kept, hasKept, args); err != nil {
			return err
		}
	}
	return nil
}

// insertRestoreRowsTx 插入备份里一张表的行；有保持现状的会员行时跳过备份里的这些行（args 是 $1 租户号和 kept 的参数）。
// 备份是同一个租户的快照，行的 tenant_id 都是这个租户，过滤条件里写上它只是让 $1 有用处。
func insertRestoreRowsTx(ctx context.Context, tx gdb.TX, qualified string, rawRows json.RawMessage, kept restoreKeptRows, hasKept bool, args []any) error {
	if !hasKept {
		_, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s
			SELECT * FROM jsonb_populate_recordset(NULL::%s, $1::jsonb)
		`, qualified, qualified), string(rawRows))
		return err
	}
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO %s
		SELECT * FROM jsonb_populate_recordset(NULL::%s, $%d::jsonb)
		 WHERE tenant_id = $1 AND NOT (%s)
	`, qualified, qualified, len(args)+1, kept.condition), append(args, string(rawRows))...)
	return err
}
