package backup

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/logforward"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
	systemdict "vogo/internal/service/system/dict"
	"vogo/utility/snowflake"
)

// 恢复回原租户的后台任务：领取、租约、重试和中断接手照后台建租户（tenant_provision_worker.go）和会员资料恢复的写法。
//   - 领取：排队到期或租约过期的任务 FOR UPDATE SKIP LOCKED，多台 Server 同时领时一个任务只被一台领到；换新租约、次数加一。
//   - 执行：写回在一个事务里做完（restoreFromPath），事务提交前核对租约还是自己的，同时记下成功、解除维护；后台任务的上下文
//     不是 HTTP 请求，没有单条语句 30 秒的上限。执行期间每 15 秒续一次 60 秒的租约。
//   - 中断：执行的 Server 退出时写回事务回滚，任务留在 running，租约过期后别的 Server 接手从头再做，维护一直保持。
//   - 失败：备份或租户已经不能用（给人看的报错，如备份文件不在了、数据已清除、域名被占）直接失败；其余报错按 10 秒、30 秒
//     推后重试，第 3 次仍失败（或第 3 次也被中断）时失败。失败时解除维护。

const (
	// tenantRestoreMaxAttempts 是一个任务最多领取几次。
	tenantRestoreMaxAttempts = 3
	// tenantRestoreLease 是一次领取的租约，执行期间每 tenantRestoreHeartbeat 续一次；Server 中途退出后最迟这么久被别的 Server 接手。
	tenantRestoreLease     = 60 * time.Second
	tenantRestoreHeartbeat = 15 * time.Second
	// tenantRestorePollInterval 是检查排队的间隔；发起恢复时本机的后台任务被唤醒立即检查，别的 Server 最迟这么久后领到。
	tenantRestorePollInterval = 2 * time.Second
	// tenantRestoreErrorLimit 是失败原因里第三方原文最多保留的字符数。
	tenantRestoreErrorLimit = 200
	// tenantRestoreRoute 是发起恢复的接口，写进恢复完成的操作日志。
	tenantRestoreRoute = "/admin/platform/backup/restore"
)

// tenantRestoreBackoff 是第 1、2 次失败后等多久再试。
var tenantRestoreBackoff = []time.Duration{10 * time.Second, 30 * time.Second}

// errTenantRestoreLeaseLost 表示领到的任务已经不归自己：租约过期后被别的执行者接手，或已被处理完。
var errTenantRestoreLeaseLost = errors.New("恢复任务的租约已被别的执行者接手")

// tenantRestoreWake 唤醒本机的恢复后台任务；容量 1，已有一次唤醒没处理时不再排。
var tenantRestoreWake = make(chan struct{}, 1)

// tenantRestoreRun 是领到的一个恢复任务。
type tenantRestoreRun struct {
	id, tenantId, backupId, lease string
	attempt                       int
	createdBy                     int64
	createdByName                 string
}

// tenantRestoreWorker 随备份的后台任务启动：先清一次卡住的维护，再每 2 秒检查一次排队，发起恢复时立即检查。
func (s *sTenantBackup) tenantRestoreWorker(ctx context.Context) {
	releaseStaleMaintenanceAtStart(ctx)
	ticker := time.NewTicker(tenantRestorePollInterval)
	defer ticker.Stop()
	for {
		if err := s.ProcessRestores(ctx); err != nil && ctx.Err() == nil {
			g.Log().Warningf(ctx, "恢复回原租户本轮有失败 error=%s", safelog.DiagnosticError(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-tenantRestoreWake:
		}
	}
}

// wakeTenantRestoreWorker 让本机的恢复后台任务立即检查一次排队。
func wakeTenantRestoreWorker() {
	select {
	case tenantRestoreWake <- struct{}{}:
	default:
	}
}

// ProcessRestores 把现在能领到的恢复任务逐个执行完再返回：后台任务每轮调用它；不起后台任务的测试和接口巡检在发起恢复后
// 调用它，等恢复真正做完再检查。失败推后重试的任务不在这一轮里再领；返回这一轮各次失败的原因（已写进表）。
func (s *sTenantBackup) ProcessRestores(ctx context.Context) error {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return errors.New("恢复回原租户必须在事务之外执行")
	}
	var failures []error
	for ctx.Err() == nil {
		run, ok, err := claimTenantRestore(ctx)
		if err != nil {
			return joinRestoreFailures(append(failures, err))
		}
		if !ok {
			break
		}
		if err = s.runTenantRestore(ctx, run); err != nil {
			failures = append(failures, err)
		}
	}
	return joinRestoreFailures(failures)
}

// joinRestoreFailures 合并这一轮的失败；只有一个时原样返回，调用方还能取到它的编码。
func joinRestoreFailures(failures []error) error {
	if len(failures) == 1 {
		return failures[0]
	}
	return errors.Join(failures...)
}

// claimTenantRestore 领一个恢复任务：排队且到了下次尝试时间，或运行中但租约已过期（执行它的 Server 中途退出了）。
// 已被中断 3 次的标为失败并解除维护，不再领。
func claimTenantRestore(ctx context.Context) (run tenantRestoreRun, ok bool, err error) {
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		for {
			var row entity.TenantRestore
			if err := pgmodel.PublicTX(ctx, tx, dao.TenantRestore).Fields("id,tenant_id,backup_id,status,attempts,created_by,created_by_name").
				Where("(status = ? AND next_attempt_at <= NOW()) OR (status = ? AND lease_until <= NOW())", tenantRestoreQueued, tenantRestoreRunning).
				Order("next_attempt_at, created_at, id").Limit(1).LockUpdateSkipLocked().
				Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if row.Id == "" {
				return nil
			}
			if row.Status == tenantRestoreRunning && row.Attempts >= tenantRestoreMaxAttempts {
				g.Log().Errorf(ctx, "恢复回原租户多次中断，标为失败 restoreId=%s tenant=%s attempts=%d", row.Id, row.TenantId, row.Attempts)
				if err := failInterruptedTenantRestoreTx(ctx, tx, row); err != nil {
					return err
				}
				continue
			}
			lease := guid.S()
			if err := pgmodel.RequireOne(tx.Exec(`UPDATE public.tenant_restore
				SET status = ?, attempts = attempts + 1, lease_token = ?, lease_until = NOW() + ? * INTERVAL '1 second',
				    started_at = COALESCE(started_at, NOW()), updated_at = NOW()
				WHERE id = ? AND status = ? AND attempts = ?`,
				tenantRestoreRunning, lease, int(tenantRestoreLease/time.Second), row.Id, row.Status, row.Attempts)); err != nil {
				return err
			}
			run = tenantRestoreRun{id: row.Id, tenantId: row.TenantId, backupId: row.BackupId, lease: lease, attempt: row.Attempts + 1,
				createdBy: row.CreatedBy, createdByName: row.CreatedByName}
			ok = true
			return nil
		}
	})
	return run, ok && err == nil, err
}

// failInterruptedTenantRestoreTx 把多次中断的任务标为失败并解除维护。
func failInterruptedTenantRestoreTx(ctx context.Context, tx gdb.TX, row entity.TenantRestore) error {
	if err := pgmodel.RequireOne(tx.Exec(`UPDATE public.tenant_restore
		SET status = ?, lease_token = '', lease_until = NULL, error = ?, text_params = '{}', finished_at = NOW(), updated_at = NOW()
		WHERE id = ? AND status = ? AND attempts = ?`,
		tenantRestoreFailed, "backup.restore_interrupted_limit", row.Id, row.Status, row.Attempts)); err != nil {
		return err
	}
	return releaseMaintenanceTx(ctx, tx, row.TenantId, row.Id)
}

// runTenantRestore 执行领到的恢复；失败时按原因决定推后重试还是标为失败。写进租户数据的操作人是发起恢复的平台用户，和在请求里做时一样。
func (s *sTenantBackup) runTenantRestore(ctx context.Context, run tenantRestoreRun) error {
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: run.createdBy, Username: run.createdByName})
	renamed, err := s.executeTenantRestore(ctx, run)
	switch {
	case err == nil:
		g.Log().Infof(ctx, "恢复回原租户完成 restoreId=%s tenant=%s backupId=%s attempt=%d", run.id, run.tenantId, run.backupId, run.attempt)
		afterTenantRestored(ctx, run, renamed)
		return nil
	case errors.Is(err, errTenantRestoreLeaseLost):
		g.Log().Warningf(ctx, "恢复回原租户的租约已被接手，放弃这次执行 restoreId=%s tenant=%s attempt=%d", run.id, run.tenantId, run.attempt)
		return nil
	case ctx.Err() != nil:
		// 进程正在退出：写回事务已回滚，任务留在 running，租约过期后由别的 Server 接手。
		return err
	}
	if recordErr := recordTenantRestoreFailure(ctx, run, err); recordErr != nil {
		return errors.Join(err, recordErr)
	}
	return err
}

// executeTenantRestore 核对备份后写回数据，执行期间续租约；写回事务提交前核对租约、记下成功并解除维护（finishTenantRestoreTx）。
func (s *sTenantBackup) executeTenantRestore(ctx context.Context, run tenantRestoreRun) ([]adminRename, error) {
	record, err := loadTenantBackupRecordInShortTransaction(ctx, run.backupId)
	if err != nil {
		return nil, err
	}
	if record.Path == "" || record.Status != "success" {
		return nil, inputerror.Invalid("backup.not_found_or_unfinished")
	}
	if record.TenantId != run.tenantId {
		return nil, inputerror.Invalid("backup.tenant_mismatch")
	}
	if err := ensureBackupAfterTenantOpened(ctx, run.backupId, run.tenantId); err != nil {
		return nil, err
	}
	workCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var finishing atomic.Bool
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		renewTenantRestoreLeaseLoop(workCtx, run, &finishing, cancel)
	}()
	renamed, err := s.restoreFromPath(workCtx, record.Path, run.tenantId, func(ctx context.Context, tx gdb.TX, result tenantRestoreResult) error {
		finishing.Store(true)
		return finishTenantRestoreTx(ctx, tx, run, result.renamedAdmins)
	})
	cancel(nil)
	<-heartbeatDone
	if err != nil && errors.Is(context.Cause(workCtx), errTenantRestoreLeaseLost) {
		return nil, errTenantRestoreLeaseLost
	}
	return renamed, err
}

// renewTenantRestoreLeaseLoop 每 15 秒续一次租约，直到执行结束。任务已被别的执行者接手（续约影响 0 行）时取消这次执行，
// 写回事务随之回滚；数据库暂时连不上时继续试，租约 60 秒内总能再续上几次。写回事务开始提交（finishing）后不再续约。
func renewTenantRestoreLeaseLoop(ctx context.Context, run tenantRestoreRun, finishing *atomic.Bool, cancel context.CancelCauseFunc) {
	ticker := time.NewTicker(tenantRestoreHeartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if finishing.Load() {
			return
		}
		renewed, err := renewTenantRestoreLease(ctx, run)
		if finishing.Load() || ctx.Err() != nil {
			return
		}
		if err != nil {
			g.Log().Warningf(ctx, "恢复回原租户续约失败，稍后再试 restoreId=%s error=%s", run.id, safelog.DiagnosticError(err))
			continue
		}
		if !renewed {
			cancel(errTenantRestoreLeaseLost)
			return
		}
	}
}

// renewTenantRestoreLease 续租约：只认租约标识，租约已过期但还没被别人领走时照样续上；用数据库的当前时间（不是事务开始时间）。
func renewTenantRestoreLease(ctx context.Context, run tenantRestoreRun) (bool, error) {
	result, err := g.DB().Exec(ctx, `UPDATE public.tenant_restore
		SET lease_until = clock_timestamp() + $3::int * INTERVAL '1 second', updated_at = clock_timestamp()
		WHERE id = $1 AND lease_token = $2 AND status = 'running'`, run.id, run.lease, int(tenantRestoreLease/time.Second))
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

// finishTenantRestoreTx 在写回事务里记下成功、换了账号名的管理员，并解除维护；租约已不是自己的时报 errTenantRestoreLeaseLost，
// 整个写回回滚。
func finishTenantRestoreTx(ctx context.Context, tx gdb.TX, run tenantRestoreRun, renamed []adminRename) error {
	if renamed == nil {
		renamed = []adminRename{}
	}
	raw, err := json.Marshal(renamed)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE public.tenant_restore
		SET status = 'success', lease_token = '', lease_until = NULL, error = '', text_params = '{}', renamed_admins = $3::jsonb,
		    finished_at = clock_timestamp(), updated_at = clock_timestamp()
		WHERE id = $1 AND lease_token = $2 AND status = 'running'`, run.id, run.lease, string(raw))
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		return errors.Join(errTenantRestoreLeaseLost, err)
	}
	return releaseMaintenanceTx(ctx, tx, run.tenantId, run.id)
}

// afterTenantRestored 是恢复提交后的收尾：恢复覆盖了租户的系统参数和字典，相关缓存要重新读取；在平台租户的操作日志里记一条
// 恢复完成，带上换了账号名的管理员，操作人按它通知这些管理员用新账号名登录。收尾失败只记日志，恢复已经完成。
func afterTenantRestored(ctx context.Context, run tenantRestoreRun, renamed []adminRename) {
	systemconfig.Config().InvalidatePublicProfile(ctx, run.tenantId)
	systemdict.InvalidateDictOptions(ctx, run.tenantId)
	if err := recordTenantRestoreLog(ctx, run, renamed); err != nil {
		g.Log().Errorf(ctx, "写入恢复完成的操作日志失败 restoreId=%s tenant=%s error=%s", run.id, run.tenantId, safelog.DiagnosticError(err))
	}
}

// recordTenantRestoreLog 在平台租户的操作日志里记「平台管理 - 恢复备份完成」：发起人、任务和备份编号、换了账号名的管理员。
func recordTenantRestoreLog(ctx context.Context, run tenantRestoreRun, renamed []adminRename) error {
	request, err := json.Marshal(map[string]string{"restoreId": run.id, "backupId": run.backupId})
	if err != nil {
		return err
	}
	after := map[string]any{"backupId": run.backupId, "restoreId": run.id}
	if len(renamed) > 0 {
		after["renamedAdmins"] = renamed
	}
	title, params := systemauditlog.OperationLogTitle("platform", "restore-finished")
	err = tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: run.createdBy,
			Username: run.createdByName, Title: title, TextParams: systemauditlog.OperationLogTitleParams(params), Method: "POST",
			Url: tenantRestoreRoute, RequestBody: string(request),
			ChangeDetail: gjson.New([]operlog.Change{operlog.NewChange("tenant_backup", "restore", run.tenantId, nil, after)}),
			TargetType:   "tenant_backup", TargetIds: gjson.New([]string{run.tenantId}), Status: 1, FinishedAt: gtime.Now()}).Insert()
		return err
	})
	if err == nil {
		logforward.MarkNew(ctx, consts.DefaultTenantId, logforward.Operation)
	}
	return err
}

// recordTenantRestoreFailure 记下一次失败：备份或租户已经不能用（给人看的报错）和第 3 次失败标为失败并解除维护，其余回到排队，
// 按 10 秒、30 秒推后再试，维护保持。失败原因存编码和参数，列表按查看人的语言显示。只改自己领到的那一次。
func recordTenantRestoreFailure(ctx context.Context, run tenantRestoreRun, cause error) error {
	message := safelog.PublicMessage(cause, tenantRestoreErrorLimit)
	status, delay := tenantRestoreRetryPlan(run.attempt, inputerror.IsClientError(cause))
	g.Log().Warningf(ctx, "恢复回原租户失败 restoreId=%s tenant=%s attempt=%d next=%s error=%s",
		run.id, run.tenantId, run.attempt, status, safelog.DiagnosticError(cause))
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		result, err := tx.Exec(`UPDATE public.tenant_restore
			SET status = ?, lease_token = '', lease_until = NULL, next_attempt_at = NOW() + ? * INTERVAL '1 second',
			    error = ?, text_params = ?::jsonb, finished_at = CASE WHEN ?::boolean THEN NOW() END, updated_at = NOW()
			WHERE id = ? AND lease_token = ? AND status = ?`,
			status, int(delay/time.Second), message.Key, i18n.ParamsJSON(message.Params).MustToJsonString(), status == tenantRestoreFailed,
			run.id, run.lease, tenantRestoreRunning)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 || status != tenantRestoreFailed {
			return err
		}
		return releaseMaintenanceTx(ctx, tx, run.tenantId, run.id)
	})
}

// tenantRestoreRetryPlan 返回第 attempt 次失败之后的状态，回到排队时还返回等多久再试。permanent 是备份或租户已经不能用，再试也不会成功。
func tenantRestoreRetryPlan(attempt int, permanent bool) (string, time.Duration) {
	if permanent || attempt >= tenantRestoreMaxAttempts {
		return tenantRestoreFailed, 0
	}
	index := min(max(attempt-1, 0), len(tenantRestoreBackoff)-1)
	return tenantRestoreQueued, tenantRestoreBackoff[index]
}
