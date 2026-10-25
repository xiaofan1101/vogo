package tenancy

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dbmodel"
)

func InitIsolatedSchemaTx(ctx context.Context, tx gdb.TX, schemaName string) error {
	if _, err := tx.ExecContext(ctx, "SELECT public.vogo_provision_tenant_schema($1)", schemaName); err != nil {
		return fmt.Errorf("受控创建租户 schema 失败: %w", err)
	}
	for _, table := range tenantJobCenterTables {
		if err := verifyTenantTableRLSTx(ctx, tx, schemaName, table); err != nil {
			return fmt.Errorf("校验任务表 %s 的租户隔离策略失败: %w", table, err)
		}
	}
	return nil
}

// tenantJobCenterTables 是创建独立 schema 后必须启用强制 RLS 的任务与 Agent 表。
var tenantJobCenterTables = []string{
	"agent_runtime_environment",
	"agent_configuration",
	"agent_enrollment_ticket",
	"agent_node",
	"agent_certificate_authority",
	"agent_node_certificate",
	"agent_diagnostic_sample",
	"job_definition",
	"job_dependency",
	"job_execution",
	"job_execution_shard",
	"job_execution_attempt",
	"job_log_chunk",
	"job_alert_rule",
	"job_alert_event",
}

func verifyTenantTableRLSTx(ctx context.Context, tx gdb.TX, schemaName, table string) error {
	if _, err := TenantQualifiedTable(schemaName, table); err != nil {
		return err
	}
	policyName := "tenant_isolation_" + table
	var state struct {
		Ready bool `json:"ready"`
	}
	if err := tx.Ctx(ctx).Raw(`
		SELECT relation.relrowsecurity
		       AND relation.relforcerowsecurity
		       AND EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_policies policy
		            WHERE policy.schemaname = $1
		              AND policy.tablename = $2
		              AND policy.policyname = $3
		       ) AS ready
		  FROM pg_catalog.pg_class relation
		  JOIN pg_catalog.pg_namespace namespace ON namespace.oid = relation.relnamespace
		 WHERE namespace.nspname = $1
		   AND relation.relname = $2
	`, schemaName, table, policyName).Scan(&state); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if !state.Ready {
		return fmt.Errorf("租户表 %s.%s 未启用强制 RLS 或缺少隔离策略", schemaName, table)
	}
	return nil
}
