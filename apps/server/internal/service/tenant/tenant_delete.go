package tenant

import (
	"context"
	"database/sql"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model/do"
	tenantbackup "vogo/internal/service/tenant/backup"
)

// 删除租户（2026-12-16 维护人定）：先在租户列表把租户设为维护（只读不写），再点「归档」生成删除前归档，归档完成后「删除」才能用。
// 删除核对这次维护开始之后有完成的归档（维护期间租户只读，这份归档就是现在的完整数据）、没有待支付订单，然后立即软删除、
// 标记已归档和 30 天后的清除时间、解除维护。

// Archive 为删除租户排一条删除前归档，后台备份任务完成后才能删除。租户要单独设了维护、没有别的备份、归档或恢复。
func (s *sTenant) Archive(ctx context.Context, id string) (string, error) {
	if err := operlog.Require(ctx); err != nil {
		return "", err
	}
	if err := tenantvalidation.RejectPlatformTenant(id, "tenant.platform_tenant_cannot_delete"); err != nil {
		return "", err
	}
	if err := ensureTenantNotDeleted(ctx, id); err != nil {
		return "", err
	}
	backupId, err := tenantbackup.TenantBackup().QueueArchive(ctx, id)
	if err != nil {
		return "", err
	}
	operlog.Record(ctx, "tenant", "archive", id, nil, map[string]interface{}{"backupId": backupId})
	return backupId, nil
}

// Delete 删除租户：先整体检查（批量里有平台租户、不存在或已删除的租户时一个都不删），再逐个在短事务里核对并删除。
// 某个租户核对不过（没设维护、没有可用的归档、有待支付订单等）时返回原因，排在它前面的已经删除。
func (s *sTenant) Delete(ctx context.Context, ids []string) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	for _, id := range ids {
		if err := tenantvalidation.RejectPlatformTenant(id, "tenant.platform_tenant_cannot_delete"); err != nil {
			return err
		}
		if err := ensureTenantNotDeleted(ctx, id); err != nil {
			return err
		}
	}
	for _, id := range ids {
		var backupId string
		err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
			var err error
			backupId, err = deleteTenantTx(ctx, tx, id)
			return err
		})
		if err != nil {
			return err
		}
		// 删除前归档的编号记在删除这一条里。
		operlog.Record(ctx, "tenant", "delete", id, nil, map[string]interface{}{"archiveStatus": "archived", "backupId": backupId})
	}
	return nil
}

// deleteTenantTx 在一个事务里核对并删除一个租户，返回用到的删除前归档。先核对、后写入：核对不过时还没写任何东西；
// 写入没改到一行时返回内部报错，整个事务回滚，不留下删了一半的租户。
func deleteTenantTx(ctx context.Context, tx gdb.TX, tenantId string) (string, error) {
	backupId, err := tenantbackup.TenantBackup().PrepareTenantDeleteTx(ctx, tx, tenantId)
	if err != nil {
		return "", err
	}
	// 锁住租户行后再查待支付订单：下单对租户行加共享锁，删除等进行中的下单提交，看得到它创建的订单。
	if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").Where(do.Tenant{Id: tenantId}).WhereNull(dao.Tenant.Columns().DeletedAt).LockUpdate().Value(); err != nil && !pgmodel.IsNoRows(err) {
		return "", err
	}
	if err := ensureNoPendingOrders(ctx, tenantId); err != nil {
		return "", err
	}
	now := time.Now()
	tenantModel := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenantId})
	if err := changedOneRow(tenantModel.Data(do.Tenant{
		DeletedBy: bizctx.UserID(ctx), ArchiveStatus: "archived", ArchivedAt: gtime.New(now), PurgeAfter: gtime.New(tenantArchivePurgeAfter(now)),
	}).Update()); err != nil {
		return "", err
	}
	if err := changedOneRow(tenantModel.Delete()); err != nil {
		return "", err
	}
	return backupId, changedOneRow(pgmodel.PublicTX(ctx, tx, dao.TenantMaintenance).Where(do.TenantMaintenance{TenantId: tenantId}).Delete())
}

// changedOneRow 要求写入恰好改到一行，否则返回内部报错（让事务回滚）。
func changedOneRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return gerror.Newf("删除租户时预期改到 1 行，实际 %d 行", affected)
	}
	return nil
}

// SetMaintenance 把租户设为维护或解除维护（维护期间租户只能看、不能改）。
func (s *sTenant) SetMaintenance(ctx context.Context, id string, enabled bool) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	if err := tenantbackup.TenantBackup().SetManualMaintenance(ctx, id, enabled); err != nil {
		return err
	}
	operlog.Record(ctx, "tenant", "maintenance", id, nil, map[string]interface{}{"enabled": enabled})
	return nil
}

// SetPlatformMaintenance 让平台整体进入维护或解除：平台租户以外的全部租户只能看、不能改。
func (s *sTenant) SetPlatformMaintenance(ctx context.Context, enabled bool) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	if err := tenantbackup.TenantBackup().SetPlatformMaintenance(ctx, enabled); err != nil {
		return err
	}
	operlog.Record(ctx, "tenant", "platform_maintenance", "", nil, map[string]interface{}{"enabled": enabled})
	return nil
}
