package cron

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/logforward"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
)

func (s *CronEngineService) schedulerLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		s.schedulerTick(ctx)
	}
}

// 定时任务处理器都是平台级的，租户没有定时任务入口（租户调度用任务中心），所以只调度平台租户。
func (s *CronEngineService) schedulerTick(ctx context.Context) {
	if err := s.tickTenant(ctx, consts.DefaultTenantId); err != nil {
		g.Log().Errorf(ctx, "定时任务调度失败 error=%s", safelog.DiagnosticError(err))
	}
}

func (s *CronEngineService) tickTenant(parent context.Context, tenant string) error {
	ctx, cancel := context.WithTimeout(bizctx.WithValues(parent, bizctx.Values{TenantID: tenant}), 10*time.Second)
	defer cancel()
	// Recovery locks executions only. Commit it before acquiring definitions so
	// edits (definition -> execution) cannot deadlock with a recovery scan.
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return recoverCronExecutionsTx(ctx, tx, tenant)
	}); err != nil {
		return err
	}
	canClaim := false
	select {
	case s.slots <- struct{}{}:
		canClaim = true
	default:
	}
	var run cronExecution
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		now, err := tx.Ctx(ctx).Raw("SELECT NOW()").Value()
		if err != nil {
			return err
		}
		if err := s.scheduleDueCronTx(ctx, tx, tenant, now.Time()); err != nil {
			return err
		}
		if !canClaim {
			return nil
		}
		run, err = claimCronExecutionTx(ctx, tx, tenant)
		return err
	})
	if err != nil || run.Id == 0 {
		if canClaim {
			<-s.slots
		}
		return err
	}
	go func() {
		defer func() { <-s.slots }()
		s.executeCronRun(bizctx.WithValues(parent, bizctx.Values{TenantID: tenant}), run)
	}()
	return nil
}

// Renewal has a deadline shorter than the lease. Losing ownership or receiving
// cancellation stops the handler's context. The worker slot remains occupied
// until the handler exits, so a context-ignoring handler cannot spawn more work.
func runCronHandlerWithLease(parent context.Context, fn CronFunc, interval time.Duration, renew func(context.Context) error) (err error) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
				check, done := context.WithTimeout(ctx, 5*time.Second)
				renewErr := renew(check)
				done()
				if renewErr != nil {
					cancel(errors.Join(errCronLeaseLost, renewErr))
					return
				}
			}
		}
	}()
	defer func() {
		close(stop)
		<-stopped
		if recovered := recover(); recovered != nil {
			err = gerror.Newf("panic: %v", recovered)
		}
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
	}()
	return fn(ctx)
}

func renewCronExecution(ctx context.Context, run cronExecution) error {
	return tenancy.Service().WithTenantContext(ctx, run.TenantId, func(ctx context.Context, tx gdb.TX) error {
		result, err := tx.ExecContext(ctx, `UPDATE sys_cron_log l SET lease_until=NOW()+($4*INTERVAL '1 second')
			WHERE l.tenant_id=$1 AND l.id=$2 AND l.lease_owner=$3 AND l.status=0 AND NOT l.cancel_requested
			AND l.lease_until>NOW() AND l.timeout_at>NOW()
			AND EXISTS (SELECT 1 FROM sys_cron c WHERE c.tenant_id=l.tenant_id AND c.id=l.task_id AND c.deleted_at IS NULL
			AND c.definition_version=l.definition_version AND (l.trigger_kind<>'scheduled' OR c.status=1))
			AND EXISTS (SELECT 1 FROM public.tenant t WHERE t.id=l.tenant_id AND t.status=1 AND t.deleted_at IS NULL)`, run.TenantId, run.Id, run.LeaseOwner, cronLeaseSeconds)
		return cronRequireOne(result, err)
	})
}

func (s *CronEngineService) executeCronRun(parent context.Context, run cronExecution) {
	ctx, cancel := context.WithDeadline(parent, run.TimeoutAt.Time)
	defer cancel()
	started := time.Now()
	var runErr error
	fn, ok := s.handler(run.InvokeTarget)
	if !ok {
		runErr = inputerror.Internal("cron.handler_not_registered", i18n.Params{"target": run.InvokeTarget})
	} else if runErr = validateCronInvocationScope(run.TenantId, run.InvokeTarget); runErr == nil {
		// Recheck after committing the claim; configuration may have changed before
		// this worker was scheduled. No external side effect precedes this check.
		if runErr = renewCronExecution(ctx, run); runErr == nil {
			runErr = runCronHandlerWithLease(ctx, fn, 10*time.Second, func(ctx context.Context) error { return renewCronExecution(ctx, run) })
		}
	}
	// 入库的错误会经任务列表和日志详情返回前端，只存 safelog.PublicMessage 转成的编码和参数（不带堆栈和 SQL），
	// 读出时按查看人的语言渲染；完整诊断只写服务端日志。
	status, reason := cronSucceeded, i18n.Message{}
	if runErr != nil {
		status, reason = cronFailed, safelog.PublicMessage(runErr, cronPublicErrorLimit)
		if ctx.Err() != nil || errors.Is(runErr, errCronLeaseLost) {
			status = cronUnknown
		}
		g.Log().Errorf(parent, "定时任务执行失败 id=%d tenant=%s error=%s", run.Id, run.TenantId, safelog.DiagnosticError(runErr))
	}
	finish, done := context.WithTimeout(context.WithoutCancel(parent), 10*time.Second)
	defer done()
	err := finishCronExecution(finish, run, status, reason, time.Since(started).Milliseconds())
	if err != nil {
		g.Log().Errorf(parent, "定时任务结果落库失败 id=%d error=%s", run.Id, safelog.DiagnosticError(err))
	}
}

// cronPublicErrorLimit 是执行日志里错误原文（第三方返回的文字）的最大字符数，与队列、短信记录的错误一致。
const cronPublicErrorLimit = 500

// finishCronExecution 写入执行结果；reason 是失败原因的编码和参数，成功时为空。
func finishCronExecution(ctx context.Context, run cronExecution, status int, reason i18n.Message, duration int64) error {
	return tenancy.Service().WithTenantContext(ctx, run.TenantId, func(ctx context.Context, tx gdb.TX) error {
		// Keep the same definition -> execution lock order as edit/claim. Include
		// soft-deleted definitions so a concurrent edit cannot race finalization.
		if _, err := tx.Ctx(ctx).Raw(`SELECT id FROM sys_cron WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, run.TenantId, run.TaskId).Value(); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE sys_cron_log l
			SET status=$4,error=$5,text_params=$6::jsonb,duration=$7,finished_at=NOW(),lease_until=NULL
			WHERE l.tenant_id=$1 AND l.id=$2 AND l.lease_owner=$3 AND l.status=0 AND NOT l.cancel_requested
			AND l.lease_until>clock_timestamp() AND l.timeout_at>clock_timestamp()
			AND EXISTS (SELECT 1 FROM sys_cron c WHERE c.tenant_id=l.tenant_id AND c.id=l.task_id AND c.deleted_at IS NULL
			AND c.definition_version=l.definition_version AND (l.trigger_kind<>'scheduled' OR c.status=1))
			AND EXISTS (SELECT 1 FROM public.tenant t WHERE t.id=l.tenant_id AND t.status=1 AND t.deleted_at IS NULL)`,
			run.TenantId, run.Id, run.LeaseOwner, status, reason.Key, i18n.ParamsJSON(reason.Params).MustToJsonString(), duration)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil || changed == 1 {
			if changed == 1 {
				logforward.MarkNew(ctx, run.TenantId, logforward.Cron)
			}
			return err
		}
		// The callback may have finished after its lease, deadline or definition
		// became invalid. Do not publish a success or retryable failure then. If
		// recovery already finalized this run, its result remains untouched.
		return cronRequireOne(tx.ExecContext(ctx, `UPDATE sys_cron_log
			SET status=5,error=$5,text_params='{}'::jsonb,duration=$4,finished_at=NOW(),lease_until=NULL
			WHERE tenant_id=$1 AND id=$2 AND lease_owner=$3 AND status=0`, run.TenantId, run.Id, run.LeaseOwner, duration, cronRunResultUnconfirmedKey))
	})
}
