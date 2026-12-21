package attachment

import (
	"context"
	"errors"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/dao"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

// 附件用量（sys_attachment_usage）：按存储配置记本租户附件的行数、未删除数和总大小，文件管理的用量、上传前的存储配额检查和
// 存储配置的用量都读它，不再每次把附件表数一遍（1000 万档大租户 200 万个附件，数一遍约 150 毫秒，上传前每次都要数）。
// 改附件的地方在改完附件的同一事务里调 adjustAttachmentUsageTx；「统计汇总刷新」任务每小时按附件表重算核对
// （ReconcileAttachmentUsage），租户恢复后也重算（ReconcileAttachmentUsageTx）。

// attachmentUsageDelta 是一次改动对用量的增减：附件行数、未删除数、大小（字节）。
type attachmentUsageDelta struct {
	files, live, size int64
}

// adjustAttachmentUsageTx 在改完附件之后调用。用量行已有时按增量改；还没有时（新的存储配置、恢复导入的数据）按附件表
// 算出这个存储配置现在的准确值插入，算的时候已经包含本事务刚做的改动，所以不再加增量；并发插入撞上时按增量改对方插入的行
// （对方算的时候看不到本事务还没提交的改动）。增减后不会小于 0：数出过偏差时不挡住用户的操作，由每小时的核对改正。
func adjustAttachmentUsageTx(ctx context.Context, tx gdb.TX, tenantID string, storageConfigID int64, delta attachmentUsageDelta) error {
	if delta == (attachmentUsageDelta{}) {
		return nil
	}
	result, err := tx.Ctx(ctx).Exec(`
		UPDATE sys_attachment_usage SET file_count = GREATEST(file_count + $3, 0), live_count = GREATEST(live_count + $4, 0),
		       total_size = GREATEST(total_size + $5, 0), updated_at = now()
		 WHERE tenant_id = $1 AND storage_config_id = $2`, tenantID, storageConfigID, delta.files, delta.live, delta.size)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil || affected > 0 {
		return err
	}
	_, err = tx.Ctx(ctx).Exec(`
		INSERT INTO sys_attachment_usage (tenant_id, storage_config_id, file_count, live_count, total_size)
		SELECT $1::varchar, $2::bigint, COUNT(*), COUNT(*) FILTER (WHERE deleted_at IS NULL), COALESCE(SUM(size), 0)
		  FROM sys_attachment WHERE tenant_id = $1 AND storage_config_id = $2
		ON CONFLICT (tenant_id, storage_config_id) DO UPDATE SET
		       file_count = GREATEST(sys_attachment_usage.file_count + $3, 0), live_count = GREATEST(sys_attachment_usage.live_count + $4, 0),
		       total_size = GREATEST(sys_attachment_usage.total_size + $5, 0), updated_at = now()`,
		tenantID, storageConfigID, delta.files, delta.live, delta.size)
	return err
}

type attachmentUsageRow struct {
	StorageConfigId int64 `json:"storage_config_id"`
	Size            int64 `json:"size"`
	Live            bool  `json:"live"`
}

// loadAttachmentUsageRowTx 读一个附件记在用量里的存储配置、大小和是否未删除（含回收站里的）；没有这条附件时 found 为 false。
func loadAttachmentUsageRowTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) (attachmentUsageRow, bool, error) {
	var row attachmentUsageRow
	record, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantID, Id: id}).
		Fields("storage_config_id, size, deleted_at IS NULL AS live").One()
	if err != nil || record.IsEmpty() {
		return row, false, err
	}
	return row, true, record.Struct(&row)
}

// recordAttachmentLiveChangeTx 在软删除（live 为 -1）或从回收站恢复（+1）一个附件之后调用：只改未删除数，大小仍计入用量。
func recordAttachmentLiveChangeTx(ctx context.Context, tx gdb.TX, tenantID string, id, live int64) error {
	row, found, err := loadAttachmentUsageRowTx(ctx, tx, tenantID, id)
	if err != nil || !found {
		return err
	}
	return adjustAttachmentUsageTx(ctx, tx, tenantID, row.StorageConfigId, attachmentUsageDelta{live: live})
}

// RecordAttachmentRestoredTx 在回收站恢复附件（清掉删除时间）之后、同一事务里调用。
func RecordAttachmentRestoredTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) error {
	return recordAttachmentLiveChangeTx(ctx, tx, tenantID, id, 1)
}

// MoveAttachmentUsageTx 在存储迁移把一个附件从 from 配置改到 to 配置之后、同一事务里调用。
func MoveAttachmentUsageTx(ctx context.Context, tx gdb.TX, tenantID string, id, from, to int64) error {
	row, found, err := loadAttachmentUsageRowTx(ctx, tx, tenantID, id)
	if err != nil || !found || from == to {
		return err
	}
	live := int64(0)
	if row.Live {
		live = 1
	}
	if err := adjustAttachmentUsageTx(ctx, tx, tenantID, from, attachmentUsageDelta{files: -1, live: -live, size: -row.Size}); err != nil {
		return err
	}
	return adjustAttachmentUsageTx(ctx, tx, tenantID, to, attachmentUsageDelta{files: 1, live: live, size: row.Size})
}

// AttachmentUsageTotals 是一个租户各存储配置用量的合计。
type AttachmentUsageTotals struct {
	FileCount int64 `json:"file_count"`
	LiveCount int64 `json:"live_count"`
	TotalSize int64 `json:"total_size"`
}

// AttachmentUsageTotalsTx 读一个租户的用量合计（总大小含回收站里的，与存储配额一致）。
func AttachmentUsageTotalsTx(ctx context.Context, tx gdb.TX, tenantID string) (AttachmentUsageTotals, error) {
	var totals AttachmentUsageTotals
	err := dao.SysAttachmentUsage.Ctx(ctx).TX(tx).Where(do.SysAttachmentUsage{TenantId: tenantID}).
		Fields("COALESCE(SUM(file_count), 0) AS file_count, COALESCE(SUM(live_count), 0) AS live_count, COALESCE(SUM(total_size), 0) AS total_size").
		Scan(&totals)
	return totals, err
}

// attachmentUsageLockTimeout 是核对等本租户附件写入结束的最长时间：等不到这一轮跳过，下一轮再核对。
const attachmentUsageLockTimeout = "2s"

// sqlStateLockNotAvailable 是 lock_timeout 到点时数据库报的错误码。
const sqlStateLockNotAvailable = "55P03"

// ReconcileAttachmentUsage 按附件表重算一个租户的用量并改正，返回有偏差、被改正的存储配置数。附件写入多、等不到锁时
// 跳过这一轮（返回 0 和 nil）。
func ReconcileAttachmentUsage(ctx context.Context, tenantID string) (int, error) {
	fixed := 0
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Ctx(ctx).Exec("SET LOCAL lock_timeout = '" + attachmentUsageLockTimeout + "'"); err != nil {
			return err
		}
		var err error
		fixed, err = ReconcileAttachmentUsageTx(ctx, tx, tenantID)
		return err
	})
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && string(pqErr.Code) == sqlStateLockNotAvailable {
		g.Log().Infof(ctx, "附件用量核对等不到附件表的锁，下一轮再核对 tenant=%s", tenantID)
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if fixed > 0 {
		g.Log().Warningf(ctx, "附件用量和附件表对不上，已按附件表改正 tenant=%s configs=%d", tenantID, fixed)
	}
	return fixed, nil
}

// ReconcileAttachmentUsageTx 在调用方的租户事务里重算并改正用量，返回有偏差的存储配置数。先对本租户的附件表加 SHARE 锁
// （挡住改附件的写入，不挡读）：正在改附件的事务都提交了才开始数，数的时候也没有新的改动，数出来的就是准的；锁到事务结束。
func ReconcileAttachmentUsageTx(ctx context.Context, tx gdb.TX, tenantID string) (int, error) {
	if _, err := tx.Ctx(ctx).Exec("LOCK TABLE sys_attachment IN SHARE MODE"); err != nil {
		return 0, err
	}
	var result struct {
		Fixed int `json:"fixed"`
	}
	err := tx.Ctx(ctx).Raw(`
		WITH exact AS (
			SELECT storage_config_id, COUNT(*) AS file_count, COUNT(*) FILTER (WHERE deleted_at IS NULL) AS live_count,
			       COALESCE(SUM(size), 0) AS total_size
			  FROM sys_attachment WHERE tenant_id = $1 GROUP BY storage_config_id
		), fixed AS (
			INSERT INTO sys_attachment_usage (tenant_id, storage_config_id, file_count, live_count, total_size)
			SELECT $1::varchar, storage_config_id, file_count, live_count, total_size FROM exact
			ON CONFLICT (tenant_id, storage_config_id) DO UPDATE SET
			       file_count = EXCLUDED.file_count, live_count = EXCLUDED.live_count, total_size = EXCLUDED.total_size, updated_at = now()
			 WHERE (sys_attachment_usage.file_count, sys_attachment_usage.live_count, sys_attachment_usage.total_size)
			       IS DISTINCT FROM (EXCLUDED.file_count, EXCLUDED.live_count, EXCLUDED.total_size)
			RETURNING 1
		), removed AS (
			DELETE FROM sys_attachment_usage u
			 WHERE u.tenant_id = $1 AND NOT EXISTS (SELECT 1 FROM exact e WHERE e.storage_config_id = u.storage_config_id)
			RETURNING (u.file_count <> 0 OR u.live_count <> 0 OR u.total_size <> 0) AS drifted
		)
		SELECT (SELECT COUNT(*) FROM fixed) + (SELECT COUNT(*) FROM removed WHERE drifted) AS fixed`, tenantID).Scan(&result)
	return result.Fixed, err
}

// ReconcileAttachmentUsageCron 逐个可写的租户核对附件用量；一个租户失败不影响其余租户，最后汇总报错。
func ReconcileAttachmentUsageCron(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	var errs []error
	for _, scope := range scopes {
		if _, err := ReconcileAttachmentUsage(ctx, scope.Id); err != nil {
			g.Log().Warningf(ctx, "核对附件用量失败 tenant=%s error=%s", scope.Id, safelog.DiagnosticError(err))
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
