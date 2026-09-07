package service

import (
	"context"
	"github.com/gogf/gf/v2/database/gdb"
)

// These are revocable authorization references, not ownership relations.
// Retaining a revoked binding is safe: every external call requires a live parent.
var managedAPIRevocableReferences = map[string]bool{
	"open_api_token.role_id":                      true,
	"open_api_token.config_app_id":                true,
	"open_api_token.config_environment_id":        true,
	"open_api_token.job_id":                       true,
	"open_api_registration.config_app_id":         true,
	"open_api_registration.config_environment_id": true,
	"open_api_registration.job_id":                true,
}

// Public-to-tenant polymorphic joins are fixed SQL and run in the tenant transaction.
// The scan reports corruption; it never removes locators or business records.
func scanManagedAPILocatorsTx(ctx context.Context, tx gdb.TX, tenant string) ([]string, error) {
	queries := []struct{ name, sql string }{
		{"open_api_access_locator->open_api_token", `SELECT COUNT(*) FROM (SELECT 1 FROM public.open_api_access_locator l LEFT JOIN open_api_token t ON t.tenant_id=l.tenant_id AND t.id=l.record_id AND t.token_key=l.key_id WHERE l.tenant_id=? AND l.kind='token' AND t.id IS NULL LIMIT ?) orphan_rows`},
		{"open_api_access_locator->open_api_registration", `SELECT COUNT(*) FROM (SELECT 1 FROM public.open_api_access_locator l LEFT JOIN open_api_registration r ON r.tenant_id=l.tenant_id AND r.id=l.record_id AND r.public_key=l.key_id WHERE l.tenant_id=? AND l.kind='public' AND r.id IS NULL LIMIT ?) orphan_rows`},
	}
	found := []string{}
	for _, query := range queries {
		count, err := tx.Ctx(ctx).Raw(query.sql, tenant, orphanScanRowLimit).Value()
		if err != nil {
			return nil, err
		}
		if count.Int64() > 0 {
			found = append(found, tenant+":"+query.name+"="+formatOrphanCount(count.Int64()))
		}
	}
	return found, nil
}
