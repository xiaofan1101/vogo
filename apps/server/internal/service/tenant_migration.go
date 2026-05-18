package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
)

const tenantInitialSchemaVersion = "init"

type sTenantMigration struct{}

var tenantMigrationService = &sTenantMigration{}

func TenantMigration() *sTenantMigration {
	return tenantMigrationService
}

func (s *sTenantMigration) RecordInitialVersionTx(ctx context.Context, tx gdb.TX, tenantId, schemaName string) error {
	if schemaName == "shared" {
		return nil
	}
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
	`, tenantId, schemaName, tenantInitialSchemaVersion)
	return err
}
