package jobcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	systemservice "vogo/internal/service/system"
	recycleservice "vogo/internal/service/system/recycle"
)

func init() {
	for _, table := range []string{
		"job_definition", "job_dependency", "job_alert_rule", "job_alert_event",
		"job_execution", "job_execution_shard", "job_execution_attempt", "job_log_chunk",
	} {
		recycleservice.RegisterDeletedScopeHook(table, func(ctx context.Context, tx gdb.TX, query *gdb.Model, scope systemservice.DataScopeContext) *gdb.Model {
			return applyDeletedJobDataScope(ctx, tx, query, table, scope)
		})
	}
	recycleservice.RegisterDeletedRestoreHook("job_definition", restoreJobDefinitionTx)
	recycleservice.RegisterDeletedRestoreHook("job_dependency", restoreJobDependencyTx)
	recycleservice.RegisterDeletedRestoreHook("job_alert_rule", func(ctx context.Context, tx gdb.TX, row gdb.Record) error {
		return ensureAlertRuleWritableTx(ctx, tx, tenantIdFromContext(ctx), row["job_id"].Int64(), true)
	})
}

// applyDeletedJobDataScope 是回收站里任务中心数据的范围条件，判断与在线查询共用 buildJobDataScopeCondition：
// 任务按当前部门和创建人；执行及其分片、尝试、日志按执行快照；依赖要求父子任务都可见；告警规则、告警事件跟随所属任务，
// 全局告警规则（job_id=0）只有全部数据范围可见。scope 由回收站传入（含已删除的下级部门），已删除的任务、执行同样参与判断。
func applyDeletedJobDataScope(ctx context.Context, tx gdb.TX, query *gdb.Model, table string, scope systemservice.DataScopeContext) *gdb.Model {
	if scope.Scope == systemservice.DataScopeAll {
		return query
	}
	tenantID := tenantIdFromContext(ctx)
	jobs := func() *gdb.Model {
		condition, args := buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, "", false)
		return dao.JobDefinition.Ctx(ctx).TX(tx).Unscoped().Where(do.JobDefinition{TenantId: tenantID}).Where(condition, args...).Fields("id")
	}
	executions := func() *gdb.Model {
		condition, args := buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, "", true)
		return dao.JobExecution.Ctx(ctx).TX(tx).Unscoped().Where(do.JobExecution{TenantId: tenantID}).Where(condition, args...).Fields("id")
	}
	switch table {
	case "job_definition":
		condition, args := buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, "d", false)
		return query.Where(condition, args...)
	case "job_execution":
		condition, args := buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, "d", true)
		return query.Where(condition, args...)
	case "job_dependency":
		return query.WhereIn("d.parent_job_id", jobs()).WhereIn("d.child_job_id", jobs())
	case "job_alert_rule", "job_alert_event":
		return query.WhereIn("d.job_id", jobs())
	case "job_execution_shard", "job_execution_attempt", "job_log_chunk":
		return query.WhereIn("d.execution_id", executions())
	default:
		return query.Where("1 = 0")
	}
}

// restoreJobDefinitionTx 恢复任务前按保存任务的同一套规则复核：归属部门可由操作人写入、脚本任务权限、参数和运行环境配置有效。
// 恢复后的任务保持停用、清空下次触发时间，需要操作人重新启用。
func restoreJobDefinitionTx(ctx context.Context, tx gdb.TX, record gdb.Record) error {
	var row entity.JobDefinition
	err := dao.JobDefinition.Ctx(ctx).TX(tx).Unscoped().Where(do.JobDefinition{TenantId: tenantIdFromContext(ctx), Id: record["id"].Int64()}).
		Fields("id,runtime_environment_id,dept_id,code,name,schedule_type,cron_expression,timezone,interval_seconds,misfire_policy,handler_type,handler_params,route_strategy,block_strategy,timeout_seconds,retry_count,retry_interval_seconds,shard_count,max_concurrency").Scan(&row)
	if err != nil {
		return err
	}
	deptID, err := resolveJobDeptWriteAccess(ctx, tenantIdFromContext(ctx), row.DeptId)
	if err != nil {
		return err
	}
	if deptID != row.DeptId {
		return permissionError("job.restore_unassigned_forbidden")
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
			return businessError("job.restore_decrypt_failed")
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

// restoreJobDependencyTx 恢复依赖等同于重新建立这条依赖，走保存任务时的同一个检查 authorizeJobDependenciesTx。
// 两端任务已由回收站的关联校验锁定，这里读到的子任务处理器类型不会被并发修改。
func restoreJobDependencyTx(ctx context.Context, tx gdb.TX, row gdb.Record) error {
	tenantID, childID := tenantIdFromContext(ctx), row["child_job_id"].Int64()
	handlerType, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: tenantID, Id: childID}).Fields("handler_type").Value()
	if err != nil {
		return err
	}
	if handlerType.IsEmpty() {
		return permissionError("job.dependency_unavailable_or_forbidden")
	}
	return authorizeJobDependenciesTx(ctx, tx, tenantID,
		jobDependencyChild{Id: childID, HandlerType: handlerType.String(), Persisted: true},
		[]int64{row["parent_job_id"].Int64()})
}
