package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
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

func ensureTenantTableRLSTx(ctx context.Context, tx gdb.TX, schemaName, table string) error {
	qualified, err := tenantQualifiedTable(schemaName, table)
	if err != nil {
		return err
	}
	policyName := "tenant_isolation_" + table
	if _, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ENABLE ROW LEVEL SECURITY", qualified)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s FORCE ROW LEVEL SECURITY", qualified)); err != nil {
		return err
	}
	var policy struct {
		Exists bool `json:"exists"`
	}
	if err = tx.Ctx(ctx).Raw(`
		SELECT EXISTS (
			SELECT 1 FROM pg_policies
			 WHERE schemaname=$1 AND tablename=$2 AND policyname=$3
		) AS exists
	`, schemaName, table, policyName).Scan(&policy); err != nil {
		return err
	}
	if policy.Exists {
		return nil
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(
		"CREATE POLICY %s ON %s USING ((tenant_id)::text = current_setting('app.tenant_id', true)::text) WITH CHECK ((tenant_id)::text = current_setting('app.tenant_id', true)::text)",
		policyName, qualified,
	))
	return err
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
