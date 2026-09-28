package recycle

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	systemservice "vogo/internal/service/system"
)

func deletedJobScopeModel(ctx context.Context, tx gdb.TX, scope systemservice.DataScopeContext) *gdb.Model {
	m := dao.JobDefinition.Ctx(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx))
	if scope.Scope == systemservice.DataScopeAll {
		return m
	}
	if scope.Scope == systemservice.DataScopeSelf {
		if len(scope.DeptTreeIds) == 0 {
			return m.Where("created_by", scope.UserId)
		}
		return m.Where("created_by = ? OR dept_id IN (?)", scope.UserId, scope.DeptTreeIds)
	}
	ids := systemservice.MergeDataScopeDeptIds([]int64{scope.DeptId}, scope.DeptTreeIds)
	if len(ids) == 0 {
		return m.Where("dept_id", 0)
	}
	return m.Where("dept_id = 0 OR dept_id IN (?)", ids)
}

func applyDeletedJobScope(ctx context.Context, tx gdb.TX, query *gdb.Model, table string, scope systemservice.DataScopeContext) *gdb.Model {
	if scope.Scope == systemservice.DataScopeAll {
		return query
	}
	jobs := deletedJobScopeModel(ctx, tx, scope).Fields("id")
	switch table {
	case "job_definition":
		return query.WhereIn("d.id", jobs)
	case "job_dependency":
		return query.WhereIn("d.parent_job_id", jobs).WhereIn("d.child_job_id", deletedJobScopeModel(ctx, tx, scope).Fields("id"))
	case "job_alert_rule", "job_alert_event":
		return query.WhereIn("d.job_id", jobs)
	case "job_execution":
		return query.WhereIn("d.id", deletedJobExecutionScopeModel(ctx, tx, scope).Fields("id"))
	case "job_execution_shard", "job_execution_attempt", "job_log_chunk":
		executions := deletedJobExecutionScopeModel(ctx, tx, scope).Fields("id")
		return query.WhereIn("d.execution_id", executions)
	default:
		return query.Where("1 = 0")
	}
}

func deletedJobExecutionScopeModel(ctx context.Context, tx gdb.TX, scope systemservice.DataScopeContext) *gdb.Model {
	m := dao.JobExecution.Ctx(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx))
	if scope.Scope == systemservice.DataScopeAll {
		return m
	}
	// Execution visibility follows its immutable department/creator snapshot,
	// matching the ordinary history page when a job subsequently moves.
	dept := "COALESCE(NULLIF(definition_snapshot->>'deptId','')::bigint,0)"
	creator := "COALESCE(NULLIF(definition_snapshot->>'createdBy','')::bigint,requested_by,0)"
	if scope.Scope == systemservice.DataScopeSelf {
		if len(scope.DeptTreeIds) == 0 {
			return m.Where(creator+" = ?", scope.UserId)
		}
		return m.Where(creator+" = ? OR "+dept+" IN (?)", scope.UserId, scope.DeptTreeIds)
	}
	ids := systemservice.MergeDataScopeDeptIds([]int64{scope.DeptId}, scope.DeptTreeIds)
	if len(ids) == 0 {
		return m.Where(dept + " = 0")
	}
	return m.Where(dept+" = 0 OR "+dept+" IN (?)", ids)
}
