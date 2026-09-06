package jobcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	core "vogo/internal/service"
)

func init() {
	core.RegisterDeletedRestoreHook("job_definition", restoreJobDefinitionTx)
	core.RegisterDeletedRestoreHook("job_dependency", restoreJobDependencyTx)
	core.RegisterDeletedRestoreHook("job_alert_rule", func(ctx context.Context, tx gdb.TX, row gdb.Record) error {
		if row["job_id"].Int64() > 0 {
			_, err := ensureJobAccess(ctx, tenantIdFromContext(ctx), row["job_id"].Int64())
			return err
		}
		return nil
	})
}

func revokeDeletedJobTriggerTx(ctx context.Context, tx gdb.TX, tenantID string, jobID int64, tokenID string) error {
	// Explicit public schema; avoid the qualified-table struct conversion bug
	// in GoFrame 2.10 while retaining the same transaction and tenant boundary.
	_, err := tx.Ctx(ctx).Exec(`UPDATE public.job_trigger_identity_locator SET status='revoked',updated_at=now() WHERE tenant_id=$1 AND job_id=$2 AND token_id=$3`, tenantID, jobID, tokenID)
	return err
}

func restoreJobDefinitionTx(ctx context.Context, tx gdb.TX, record gdb.Record) error {
	var row entity.JobDefinition
	err := dao.JobDefinition.Ctx(ctx).TX(tx).Unscoped().Where(do.JobDefinition{TenantId: tenantIdFromContext(ctx), Id: record["id"].Int64()}).
		Fields("id,runtime_environment_id,dept_id,code,name,schedule_type,cron_expression,timezone,interval_seconds,misfire_policy,handler_type,handler_params,route_strategy,block_strategy,timeout_seconds,retry_count,retry_interval_seconds,shard_count,max_concurrency").Scan(&row)
	if err != nil {
		return err
	}
	if err := ensureScriptJobPermission(ctx, row.HandlerType); err != nil {
		return err
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return err
	}
	params := map[string]any{}
	if row.HandlerParams != nil {
		params, _, err = jobpayload.DecryptJSONObject(key, tenantIdFromContext(ctx), row.Id, jobpayload.PurposeJobHandlerParams, row.HandlerParams.Map())
		if err != nil {
			return businessError("任务参数无法解密，不能恢复")
		}
	}
	input := jobmodel.JobSaveInput{Id: row.Id, EnvironmentId: row.RuntimeEnvironmentId, DeptId: row.DeptId, Code: row.Code, Name: row.Name, ScheduleType: row.ScheduleType, CronExpression: row.CronExpression, Timezone: row.Timezone, IntervalSeconds: row.IntervalSeconds, MisfirePolicy: row.MisfirePolicy, HandlerType: row.HandlerType, HandlerParams: params, RouteStrategy: row.RouteStrategy, BlockStrategy: row.BlockStrategy, TimeoutSeconds: row.TimeoutSeconds, RetryCount: row.RetryCount, RetryIntervalSeconds: row.RetryIntervalSeconds, ShardCount: row.ShardCount, MaxConcurrency: row.MaxConcurrency, Enabled: false}
	if err := validateJobSave(input); err != nil {
		return err
	}
	if _, err := loadTaskConfigurationTx(ctx, tx, tenantIdFromContext(ctx), row.RuntimeEnvironmentId, true); err != nil {
		return err
	}
	root := dao.JobDefinition.Ctx(ctx).TX(tx).Unscoped().Where(do.JobDefinition{TenantId: tenantIdFromContext(ctx), Id: row.Id}).WhereNotNull("deleted_at")
	if _, err := root.Data(do.JobDefinition{Version: gdb.Raw("version + 1")}).Update(); err != nil {
		return err
	}
	_, err = root.Data("next_trigger_at", gdb.Raw("NULL")).Update()
	return err
}

func restoreJobDependencyTx(ctx context.Context, tx gdb.TX, row gdb.Record) error {
	parent, child := row["parent_job_id"].Int64(), row["child_job_id"].Int64()
	if parent == child {
		return inputError("任务不能依赖自身")
	}
	for _, id := range []int64{parent, child} {
		if _, err := ensureJobAccess(ctx, tenantIdFromContext(ctx), id); err != nil {
			return err
		}
	}
	// Both endpoints are already locked by the lifecycle dependency validator.
	cycle, err := tx.Ctx(ctx).GetValue(`WITH RECURSIVE descendants(id) AS (
	 SELECT child_job_id FROM job_dependency WHERE tenant_id=$1 AND parent_job_id=$2 AND status='enabled' AND deleted_at IS NULL
	 UNION SELECT d.child_job_id FROM job_dependency d JOIN descendants x ON d.parent_job_id=x.id WHERE d.tenant_id=$1 AND d.status='enabled' AND d.deleted_at IS NULL
	) SELECT EXISTS(SELECT 1 FROM descendants WHERE id=$3)`, tenantIdFromContext(ctx), child, parent)
	if err != nil {
		return err
	}
	if cycle.Bool() {
		return inputError("恢复该依赖会形成任务环")
	}
	return nil
}
