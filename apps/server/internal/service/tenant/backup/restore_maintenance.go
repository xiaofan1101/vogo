package backup

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
)

// 租户维护状态（2026-12-15 维护人定）：租户在恢复数据期间进入维护，只能看、不能改，恢复结束自动解除。状态记在
// public.tenant_maintenance，一个租户最多一条；请求和后台任务怎么按它拦写入见 library/tenancy/restore_maintenance.go。
//
//   - 恢复回原租户：发起时和恢复任务在同一个事务里进入维护（createTenantRestore），恢复成功或最终失败时和任务状态一起解除。
//   - 从备份恢复会员资料：后台任务领取开始执行时进入（claimMemberRestore），成功或最终失败时解除；失败后等待重试期间保持。
//   - 执行的 Server 中途退出时任务留在 running，租约过期后别的 Server 接手，维护一直保持到任务结束。
//   - 启动时清掉指向已经结束或不存在的任务的维护（releaseStaleMaintenance），防止租户一直卡在维护中。

const (
	// maintenanceReasonRestore 是恢复回原租户，maintenanceReasonMemberRestore 是从备份恢复会员资料。
	maintenanceReasonRestore       = "restore"
	maintenanceReasonMemberRestore = "member_restore"
)

// restoreInProgressKey 是同一租户已有恢复（恢复回原租户、恢复会员资料互斥）时发起第二个的报错。
const restoreInProgressKey = "backup.restore_in_progress"

// lockTenantRestoreTx 在发起恢复的事务里拿这个租户的恢复锁（事务级 advisory lock），再核对没有别的恢复：排队或进行中的
// 恢复回原租户、会员资料恢复，或维护状态。两种恢复的发起都先拿这把锁，同时发起时一个等另一个提交后再核对。不锁租户行：
// 恢复回原租户的写回事务一直锁着租户行，锁它就要等那次恢复做完，第二个发起不能立即报错。
func lockTenantRestoreTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "tenant-restore:"+tenantId); err != nil {
		return err
	}
	busy, err := tx.GetValue(`SELECT EXISTS (SELECT 1 FROM public.tenant_restore WHERE tenant_id = $1 AND status IN ('queued', 'running'))
		OR EXISTS (SELECT 1 FROM public.tenant_member_restore WHERE tenant_id = $1 AND status IN ('queued', 'running'))
		OR EXISTS (SELECT 1 FROM public.tenant_maintenance WHERE tenant_id = $1)`, tenantId)
	if err != nil {
		return err
	}
	if busy.Bool() {
		return inputerror.Invalid(restoreInProgressKey)
	}
	return nil
}

// enterMaintenanceTx 让租户进入维护。已经是这个任务的维护时不变（会员资料恢复重试时再次领取）；被别的任务占着时报
// restoreInProgressKey，发起时已核对互斥，正常不会发生。
func enterMaintenanceTx(ctx context.Context, tx gdb.TX, tenantId, reason, taskId string, userId int64, username string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, reason, task_id, started_by, started_by_name)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id) DO NOTHING`, tenantId, reason, taskId, userId, username); err != nil {
		return err
	}
	holder, err := pgmodel.PublicTX(ctx, tx, dao.TenantMaintenance).Fields(dao.TenantMaintenance.Columns().TaskId).
		Where(do.TenantMaintenance{TenantId: tenantId}).Value()
	if err != nil {
		return err
	}
	if holder.String() != taskId {
		return inputerror.Invalid(restoreInProgressKey)
	}
	return nil
}

// releaseMaintenanceTx 解除这个任务让租户进入的维护；维护已不是这个任务的时不动。
func releaseMaintenanceTx(ctx context.Context, tx gdb.TX, tenantId, taskId string) error {
	_, err := pgmodel.PublicTX(ctx, tx, dao.TenantMaintenance).Where(do.TenantMaintenance{TenantId: tenantId, TaskId: taskId}).Delete()
	return err
}

// releaseStaleMaintenance 清掉指向已经结束（成功、失败）或不存在的任务的维护，返回清掉了几条。进入、解除维护都和任务状态
// 在同一个事务里改，正常不会留下这种记录；手工改了任务表或数据出过意外时，启动时清掉，免得租户一直只能看。
func releaseStaleMaintenance(ctx context.Context) (int, error) {
	records, err := g.DB().GetAll(ctx, `DELETE FROM public.tenant_maintenance m
		 WHERE NOT (m.reason = $1 AND EXISTS (SELECT 1 FROM public.tenant_restore r
		                WHERE r.id = m.task_id AND r.tenant_id = m.tenant_id AND r.status IN ('queued', 'running')))
		   AND NOT (m.reason = $2 AND EXISTS (SELECT 1 FROM public.tenant_member_restore r
		                WHERE r.id = m.task_id AND r.tenant_id = m.tenant_id AND r.status IN ('queued', 'running')))
		RETURNING m.tenant_id, m.reason, m.task_id`, maintenanceReasonRestore, maintenanceReasonMemberRestore)
	if err != nil {
		return 0, err
	}
	for _, record := range records {
		g.Log().Warningf(ctx, "租户维护状态指向的恢复任务已经结束或不存在，已解除维护 tenant=%s reason=%s taskId=%s",
			record["tenant_id"].String(), record["reason"].String(), record["task_id"].String())
	}
	return len(records), nil
}

// releaseStaleMaintenanceAtStart 在后台任务启动时清一次卡住的维护；失败只记日志，不影响启动。
func releaseStaleMaintenanceAtStart(ctx context.Context) {
	if _, err := releaseStaleMaintenance(ctx); err != nil && ctx.Err() == nil {
		g.Log().Errorf(ctx, "清理卡住的租户维护状态失败 error=%s", safelog.DiagnosticError(err))
	}
}
