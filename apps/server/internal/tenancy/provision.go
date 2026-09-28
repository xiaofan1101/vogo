package tenancy

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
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
