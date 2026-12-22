package backup

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model/do"
	"vogo/internal/service/jobcenter"
)

// 维护状态（2026-12-15、12-16 维护人定）：维护期间租户只能看、不能改，都由平台手动设、手动解除，不自动进入
// （有的用户可能正在做重要操作，自动进入会打断他们）。请求和后台任务怎么按它拦写入见 library/tenancy/maintenance.go。
//   - 单个租户（public.tenant_maintenance）：租户列表「设为维护」「解除维护」（SetManualMaintenance）；租户删除时随租户删除。
//   - 平台整体（public.platform_maintenance）：平台租户以外的全部租户都在维护中（SetPlatformMaintenance）。
//
// 人工备份、删除前归档、恢复回原租户、恢复会员资料都要求租户在维护中（归档、删除只认单独设的维护），维护期间数据不变，
// 备份不用长事务、可以断点续做。同一租户同时只能有一个这类任务排队或进行中；有任务时不能解除维护。

const (
	// tenantTaskInProgressKey 是租户已有排队或进行中的备份、归档或恢复时，再发起一个或解除维护的报错。
	tenantTaskInProgressKey = "backup.tenant_task_in_progress"
	// tenantRequiresMaintenanceKey 是租户不在维护中时发起备份或恢复的报错。
	tenantRequiresMaintenanceKey = "backup.requires_maintenance"
	// tenantRequiresManualMaintenanceKey 是租户没有单独设维护时归档或删除的报错。
	tenantRequiresManualMaintenanceKey = "tenant.delete_requires_maintenance"
	// platformMaintenanceLock 是平台整体维护的锁：发起任务时拿共享锁，解除平台整体维护时拿排他锁，两者不会交错。
	platformMaintenanceLock = "platform-maintenance"
)

// maintenanceWriteWait 是开启维护时等进行中的写事务结束的上限，测试里调小。
var maintenanceWriteWait = tenancy.MaintenanceWriteWait

// tenantTaskState 是发起任务和改维护状态时要核对的租户现状。
type tenantTaskState struct {
	// Maintained 是这个租户单独设了维护；Platform 是平台整体维护中；Deleted 是租户已删除、数据还没清除（谁都不能再写）。
	Maintained bool `json:"maintained"`
	Platform   bool `json:"platform"`
	Deleted    bool `json:"deleted"`
	// Busy 是有排队或进行中的人工备份、删除前归档、恢复回原租户或会员资料恢复。
	Busy bool `json:"busy"`
}

// inMaintenance 判断租户是否在维护中（单独设的，或平台整体维护且不是平台租户）。
func (s tenantTaskState) inMaintenance(tenantId string) bool {
	return s.Maintained || (s.Platform && tenantId != consts.DefaultTenantId)
}

// lockTenantTasksTx 在事务里拿这个租户的任务锁（事务级 advisory lock）和平台整体维护的共享锁，读出维护状态和排队或进行中的任务。
// 发起任务、改维护状态都先拿这把锁，同时发起时一个等另一个提交后再核对。不锁租户行：恢复回原租户的写回事务一直锁着租户行，
// 锁它就要等那次恢复做完，第二个发起不能立即报错。
func lockTenantTasksTx(ctx context.Context, tx gdb.TX, tenantId string) (tenantTaskState, error) {
	var state tenantTaskState
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0)), pg_advisory_xact_lock_shared(hashtextextended($2, 0))`,
		"tenant-tasks:"+tenantId, platformMaintenanceLock); err != nil {
		return state, err
	}
	err := tx.GetScan(&state, `SELECT EXISTS (SELECT 1 FROM public.tenant_maintenance WHERE tenant_id = $1) AS maintained,
		EXISTS (SELECT 1 FROM public.platform_maintenance) AS platform,
		EXISTS (SELECT 1 FROM public.tenant WHERE id = $1 AND deleted_at IS NOT NULL) AS deleted,
		EXISTS (SELECT 1 FROM public.tenant_backup_record WHERE tenant_id = $1 AND type IN ('manual', 'archive') AND status IN ('queued', 'running'))
		OR EXISTS (SELECT 1 FROM public.tenant_restore WHERE tenant_id = $1 AND status IN ('queued', 'running'))
		OR EXISTS (SELECT 1 FROM public.tenant_member_restore WHERE tenant_id = $1 AND status IN ('queued', 'running')) AS busy`, tenantId)
	return state, err
}

// lockTenantTaskStartTx 在发起人工备份、恢复回原租户、恢复会员资料的事务里核对：租户在维护中，没有别的任务。
// 已删除、数据还没清除的租户不用设维护（也设不了）：谁都不能再写它，用归档恢复它时数据不会在恢复期间变。
func lockTenantTaskStartTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	state, err := lockTenantTasksTx(ctx, tx, tenantId)
	switch {
	case err != nil:
		return err
	case !state.inMaintenance(tenantId) && !state.Deleted:
		return inputerror.Invalid(tenantRequiresMaintenanceKey)
	case state.Busy:
		return inputerror.Invalid(tenantTaskInProgressKey)
	}
	return nil
}

// lockTenantArchiveTx 在排删除前归档、删除租户的事务里核对：租户单独设了维护（2026-12-16 维护人定：只能删除维护中的租户，
// 租户已经知道要删除），没有别的任务。
func lockTenantArchiveTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	state, err := lockTenantTasksTx(ctx, tx, tenantId)
	switch {
	case err != nil:
		return err
	case !state.Maintained:
		return inputerror.Invalid(tenantRequiresManualMaintenanceKey)
	case state.Busy:
		return inputerror.Invalid(tenantTaskInProgressKey)
	}
	return nil
}

// SetManualMaintenance 把租户设为维护（enabled）或解除维护。已经是要的状态时不变；有排队或进行中的备份、归档、恢复时不能解除。
// 解除后租户不再在维护中时，在同一个事务里顺延任务中心进行中的尝试的租约（jobcenter.ResumeLeasesAfterMaintenanceTx）。
// 平台租户不能设为维护：平台管理员的写操作都在平台租户上。设为维护时先等这个租户进行中的写事务结束（最多 maintenanceWriteWait，
// 等不到报错、不写维护记录），返回时维护已经开始、不会再有维护前进来的写入提交，可以马上备份。
func (s *TenantBackupService) SetManualMaintenance(ctx context.Context, tenantId string, enabled bool) error {
	if err := tenantvalidation.RejectPlatformTenant(tenantId, "tenant.platform_tenant_cannot_maintain"); err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		exists, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenantId}).WhereNull(dao.Tenant.Columns().DeletedAt).Exist()
		if err != nil {
			return err
		}
		if !exists {
			return inputerror.Invalid("tenant.not_found")
		}
		state, err := lockTenantTasksTx(ctx, tx, tenantId)
		switch {
		case err != nil:
			return err
		case enabled == state.Maintained:
			return nil
		case enabled:
			if err := tenancy.LockTenantWritesTx(ctx, tx, tenantId, maintenanceWriteWait); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by, started_by_name) VALUES ($1, $2, $3)`,
				tenantId, bizctx.UserID(ctx), bizctx.Username(ctx))
			return err
		case state.Busy:
			return inputerror.Invalid(tenantTaskInProgressKey)
		}
		if _, err = pgmodel.PublicTX(ctx, tx, dao.TenantMaintenance).Where(do.TenantMaintenance{TenantId: tenantId}).Delete(); err != nil {
			return err
		}
		if state.Platform {
			// 平台整体维护还没解除，租户仍在维护中，等平台整体维护解除时再顺延。
			return nil
		}
		return jobcenter.Default().ResumeLeasesAfterMaintenanceTx(ctx, tx, tenantId)
	})
}

// SetPlatformMaintenance 让平台整体进入维护（enabled）或解除：平台租户以外的全部租户只能看、不能改。进入时先等全部租户进行中的
// 写事务结束（同 SetManualMaintenance）。解除时如果有租户靠平台整体维护在做备份或恢复（这个租户没有单独设维护），拒绝解除，
// 免得任务做到一半租户又能写了。解除时同样顺延这时不在维护中的租户的任务租约。
func (s *TenantBackupService) SetPlatformMaintenance(ctx context.Context, enabled bool) error {
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, platformMaintenanceLock); err != nil {
			return err
		}
		if enabled {
			if err := tenancy.LockPlatformWritesTx(ctx, tx, maintenanceWriteWait); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO public.platform_maintenance (id, started_by, started_by_name) VALUES (true, $1, $2)
				ON CONFLICT (id) DO NOTHING`, bizctx.UserID(ctx), bizctx.Username(ctx))
			return err
		}
		running, err := tx.GetValue(`SELECT EXISTS (SELECT 1 FROM (
				SELECT tenant_id FROM public.tenant_backup_record WHERE type IN ('manual', 'archive') AND status IN ('queued', 'running')
				UNION ALL SELECT tenant_id FROM public.tenant_restore WHERE status IN ('queued', 'running')
				UNION ALL SELECT tenant_id FROM public.tenant_member_restore WHERE status IN ('queued', 'running')) t
			WHERE NOT EXISTS (SELECT 1 FROM public.tenant_maintenance m WHERE m.tenant_id = t.tenant_id))`)
		if err != nil {
			return err
		}
		if running.Bool() {
			return inputerror.Invalid("backup.platform_maintenance_tasks_running")
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM public.platform_maintenance`); err != nil {
			return err
		}
		return jobcenter.Default().ResumeLeasesAfterPlatformMaintenanceTx(ctx, tx)
	})
}
