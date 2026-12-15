package backup

import (
	"context"
	"errors"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// 恢复回原租户的后台任务（public.tenant_restore）：恢复接口只登记任务、让租户进入维护状态，立即返回；后台任务领取后在
// 一个事务里写回数据（restoreFromPath），不受请求超时限制。领取、租约、重试和中断接手见 tenant_restore_worker.go。

const (
	tenantRestoreQueued  = "queued"
	tenantRestoreRunning = "running"
	tenantRestoreSuccess = "success"
	tenantRestoreFailed  = "failed"
	// tenantRestoreUnfinishedIndex 保证同一租户同时只有一个排队或进行中的恢复回原租户；和会员资料恢复的互斥见 lockTenantRestoreTx。
	tenantRestoreUnfinishedIndex = "uk_tenant_restore_unfinished"
)

// createTenantRestore 登记一个恢复任务并让租户进入维护，在一个独立的短事务里提交，返回任务编号。同一租户已有恢复
// （恢复回原租户或会员资料恢复）时报 backup.restore_in_progress。
func createTenantRestore(ctx context.Context, tenantId, backupId string) (string, error) {
	id := strconv.FormatInt(snowflake.GenID(), 10)
	userId, username := bizctx.UserID(ctx), bizctx.Username(ctx)
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := lockTenantRestoreTx(ctx, tx, tenantId); err != nil {
			return err
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.TenantRestore).Data(do.TenantRestore{
			Id: id, TenantId: tenantId, BackupId: backupId, CreatedBy: userId, CreatedByName: username,
		}).Insert(); err != nil {
			return err
		}
		return enterMaintenanceTx(ctx, tx, tenantId, maintenanceReasonRestore, id, userId, username)
	})
	if isUniqueConflict(err, tenantRestoreUnfinishedIndex) || isUniqueConflict(err, "tenant_maintenance_pkey") {
		return "", inputerror.Invalid(restoreInProgressKey)
	}
	return id, err
}

// isUniqueConflict 判断报错是不是撞上了指定的唯一索引。
func isUniqueConflict(err error, constraint string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == constraint
}

// tenantRestoreListFields 是恢复任务列表读出的列。
const tenantRestoreListFields = `id, tenant_id, backup_id, status, attempts, error, text_params::text AS text_params,
	renamed_admins::text AS renamed_admins, created_by, created_by_name, created_at, started_at, finished_at,
	CASE WHEN status = 'queued' THEN next_attempt_at END AS next_attempt_at`

// ListRestores 列出一份备份的恢复回原租户任务，新的在前；失败或等待重试的原因按查看人的语言显示。
func (s *sTenantBackup) ListRestores(ctx context.Context, in *model.TenantRestoreListInput) (*model.TenantRestoreListOutput, error) {
	base := func() *gdb.Model {
		return pgmodel.Public(ctx, dao.TenantRestore).Where(do.TenantRestore{BackupId: in.BackupId})
	}
	total, err := base().Count()
	if err != nil {
		return nil, err
	}
	items := []model.TenantRestoreItem{}
	if total > 0 {
		if err = base().Fields(tenantRestoreListFields).Order("created_at DESC, id DESC").
			Limit((in.Page-1)*in.PageSize, in.PageSize).Scan(&items); err != nil {
			return nil, err
		}
	}
	for i := range items {
		if err := localizeTenantRestoreItem(ctx, &items[i]); err != nil {
			return nil, err
		}
	}
	return &model.TenantRestoreListOutput{Items: items, Total: total}, nil
}

// localizeTenantRestoreItem 按查看人的语言渲染原因，解出换了账号名的管理员。
func localizeTenantRestoreItem(ctx context.Context, item *model.TenantRestoreItem) error {
	item.Error = i18n.Stored(ctx, item.Error, item.TextParams)
	item.Renamed = []model.TenantRestoreRenamedAdmin{}
	return decodeRestoreJSON([]byte(item.RenamedAdmins), &item.Renamed)
}
