package cron

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
)

func (s *CronService) RunNow(ctx context.Context, id int64, requestID string) error {
	requestID = strings.TrimSpace(requestID)
	if !cronRequestIDPattern.MatchString(requestID) {
		return inputerror.Invalid("cron.request_id_invalid")
	}
	return enqueueManualCron(ctx, id, "manual:"+requestID, 0)
}

func (s *CronService) RetryLog(ctx context.Context, id int64) error {
	// Retrying the same failed attempt is one durable operation. A later failed
	// retry has its own log ID and can be retried explicitly in turn.
	return enqueueManualCron(ctx, 0, fmt.Sprintf("retry:%d", id), id)
}

func enqueueManualCron(ctx context.Context, taskID int64, requestID string, retryOf int64) error {
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var original cronExecution
		if retryOf > 0 {
			if err := tx.Ctx(ctx).Raw("SELECT "+cronExecutionFields+" FROM sys_cron_log WHERE tenant_id=$1 AND id=$2", tenant, retryOf).Scan(&original); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if original.Id == 0 || original.Status != cronFailed {
				return inputerror.Invalid("cron.retry_only_failed")
			}
			taskID = original.TaskId
		}
		task, err := cronDefinitionTx(ctx, tx, tenant, taskID)
		if err != nil {
			return err
		}
		if task.Id == 0 {
			return inputerror.Invalid("cron.task_not_found")
		}
		if err := validateCronInvocationScope(tenant, task.InvokeTarget); err != nil {
			return err
		}
		if err := Default().ValidateTask(ctx, task.InvokeTarget, task.CronExpression); err != nil {
			return err
		}
		if retryOf > 0 && original.DefinitionVersion != task.DefinitionVersion {
			return inputerror.Invalid("cron.task_changed")
		}
		var existing cronExecution
		if err := tx.Ctx(ctx).Raw("SELECT "+cronExecutionFields+" FROM sys_cron_log WHERE tenant_id=$1 AND request_id=$2", tenant, requestID).Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if existing.Id > 0 {
			if existing.TaskId != taskID || existing.RetryOf != retryOf {
				return inputerror.Invalid("cron.request_id_used")
			}
			return nil
		}
		count, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2 AND status IN(0,3)`, tenant, taskID).Value()
		if err != nil {
			return err
		}
		if count.Int() >= cronQueueLimit || (!task.Concurrent && count.Int() > 0) {
			return inputerror.Invalid("cron.run_pending")
		}
		kind := "manual"
		if retryOf > 0 {
			kind = "retry"
		}
		return insertCronExecutionTx(ctx, tx, tenant, task, kind, requestID, nil, retryOf)
	})
}
