package cron

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/internal/tenancy"
)

func (s *sCronEngine) schedulerLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		// Page database reads without sleeping between pages. An artificial pause
		// per page would turn healthy tenants' scheduled occurrences into misfires.
		for cursor := ""; ; {
			tenants, err := cronTenantPage(ctx, cursor)
			if err != nil {
				g.Log().Errorf(ctx, "定时任务租户读取失败 error=%s", safelog.DiagnosticError(err))
				break
			}
			for _, tenant := range tenants {
				if ctx.Err() != nil {
					return
				}
				if err := s.tickTenant(ctx, tenant); err != nil {
					g.Log().Errorf(ctx, "定时任务调度失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
				}
			}
			if len(tenants) < 20 {
				break
			}
			cursor = tenants[len(tenants)-1]
		}
	}
}

func cronTenantPage(ctx context.Context, cursor string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var tenants []string
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		values, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").Where(do.Tenant{Status: 1}).WhereGT("id", cursor).Order("id").Limit(20).Array()
		for _, value := range values {
			tenants = append(tenants, value.String())
		}
		return err
	})
	return tenants, err
}

func (s *sCronEngine) tickTenant(parent context.Context, tenant string) error {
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
			err = fmt.Errorf("panic: %v", recovered)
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

func (s *sCronEngine) executeCronRun(parent context.Context, run cronExecution) {
	ctx, cancel := context.WithDeadline(parent, run.TimeoutAt.Time)
	defer cancel()
	started := time.Now()
	var runErr error
	fn, ok := s.handler(run.InvokeTarget)
	if !ok {
		runErr = fmt.Errorf("未注册的任务函数")
	} else if runErr = validateCronInvocationScope(run.TenantId, run.InvokeTarget); runErr == nil {
		// Recheck after committing the claim; configuration may have changed before
		// this worker was scheduled. No external side effect precedes this check.
		if runErr = renewCronExecution(ctx, run); runErr == nil {
			runErr = runCronHandlerWithLease(ctx, fn, 10*time.Second, func(ctx context.Context) error { return renewCronExecution(ctx, run) })
		}
	}
	status, diagnostic := cronSucceeded, ""
	if runErr != nil {
		status, diagnostic = cronFailed, safelog.DiagnosticError(runErr)
		if ctx.Err() != nil || errors.Is(runErr, errCronLeaseLost) {
			status = cronUnknown
		}
		g.Log().Errorf(parent, "定时任务执行失败 id=%d tenant=%s error=%s", run.Id, run.TenantId, diagnostic)
	}
	finish, done := context.WithTimeout(context.WithoutCancel(parent), 10*time.Second)
	defer done()
	err := finishCronExecution(finish, run, status, diagnostic, time.Since(started).Milliseconds())
	if err != nil {
		g.Log().Errorf(parent, "定时任务结果落库失败 id=%d error=%s", run.Id, safelog.DiagnosticError(err))
	}
}

func finishCronExecution(ctx context.Context, run cronExecution, status int, diagnostic string, duration int64) error {
	return tenancy.Service().WithTenantContext(ctx, run.TenantId, func(ctx context.Context, tx gdb.TX) error {
		// Keep the same definition -> execution lock order as edit/claim. Include
		// soft-deleted definitions so a concurrent edit cannot race finalization.
		if _, err := tx.Ctx(ctx).Raw(`SELECT id FROM sys_cron WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, run.TenantId, run.TaskId).Value(); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE sys_cron_log l
			SET status=$4,error=$5,duration=$6,finished_at=NOW(),lease_until=NULL
			WHERE l.tenant_id=$1 AND l.id=$2 AND l.lease_owner=$3 AND l.status=0 AND NOT l.cancel_requested
			AND l.lease_until>clock_timestamp() AND l.timeout_at>clock_timestamp()
			AND EXISTS (SELECT 1 FROM sys_cron c WHERE c.tenant_id=l.tenant_id AND c.id=l.task_id AND c.deleted_at IS NULL
			AND c.definition_version=l.definition_version AND (l.trigger_kind<>'scheduled' OR c.status=1))
			AND EXISTS (SELECT 1 FROM public.tenant t WHERE t.id=l.tenant_id AND t.status=1 AND t.deleted_at IS NULL)`,
			run.TenantId, run.Id, run.LeaseOwner, status, diagnostic, duration)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil || changed == 1 {
			return err
		}
		// The callback may have finished after its lease, deadline or definition
		// became invalid. Do not publish a success or retryable failure then. If
		// recovery already finalized this run, its result remains untouched.
		return cronRequireOne(tx.ExecContext(ctx, `UPDATE sys_cron_log
			SET status=5,error='租约或任务定义已失效，执行结果无法确认',duration=$4,finished_at=NOW(),lease_until=NULL
			WHERE tenant_id=$1 AND id=$2 AND lease_owner=$3 AND status=0`, run.TenantId, run.Id, run.LeaseOwner, duration))
	})
}
