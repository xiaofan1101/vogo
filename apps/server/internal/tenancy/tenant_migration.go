package tenancy

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dbmodel"
)

const tenantInitialSchemaVersion = "init"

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

type sTenantMigration struct{}

var tenantMigrationService = &sTenantMigration{}

func TenantMigration() *sTenantMigration {
	return tenantMigrationService
}

func (s *sTenantMigration) RecordInitialVersionTx(ctx context.Context, tx gdb.TX, tenantId, schemaName string) error {
	if schemaName == "shared" {
		return nil
	}
	return s.recordVersionTx(ctx, tx, tenantId, schemaName, tenantInitialSchemaVersion)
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

func (s *sTenantMigration) recordVersionTx(ctx context.Context, tx gdb.TX, tenantId, schemaName, version string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO public.tenant_schema_version
			(tenant_id, schema_name, version, status, applied_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'success', NOW(), NOW(), NOW())
		ON CONFLICT (tenant_id)
		DO UPDATE SET schema_name = EXCLUDED.schema_name,
		              version = EXCLUDED.version,
		              status = 'success',
		              error = '',
		              applied_at = NOW(),
		              updated_at = NOW()
	`, tenantId, schemaName, version)
	return err
}
