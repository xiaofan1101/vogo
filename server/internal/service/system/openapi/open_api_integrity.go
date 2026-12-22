package openapi

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
)

// Public-to-tenant polymorphic joins are fixed SQL and run in the tenant transaction.
// The scan reports corruption; it never removes locators or business records.
func ScanManagedAPILocatorsTx(ctx context.Context, tx gdb.TX, tenant string) ([]string, error) {
	queries := []struct{ name, sql string }{
		{"open_api_access_locator->open_api_token", `SELECT COUNT(*) FROM (SELECT 1 FROM public.open_api_access_locator l LEFT JOIN open_api_token t ON t.tenant_id=l.tenant_id AND t.id=l.record_id AND t.token_key=l.key_id WHERE l.tenant_id=? AND l.kind='token' AND t.id IS NULL LIMIT ?) orphan_rows`},
		{"open_api_access_locator->open_api_registration", `SELECT COUNT(*) FROM (SELECT 1 FROM public.open_api_access_locator l LEFT JOIN open_api_registration r ON r.tenant_id=l.tenant_id AND r.id=l.record_id AND r.public_key=l.key_id WHERE l.tenant_id=? AND l.kind='public' AND r.id IS NULL LIMIT ?) orphan_rows`},
	}
	found := []string{}
	for _, query := range queries {
		count, err := tx.Ctx(ctx).Raw(query.sql, tenant, OrphanScanRowLimit).Value()
		if err != nil {
			return nil, err
		}
		if count.Int64() > 0 {
			found = append(found, tenant+":"+query.name+"="+FormatOrphanCount(count.Int64()))
		}
	}
	return found, nil
}

const (
	OrphanScanRowLimit = 1001
)

func FormatOrphanCount(count int64) string {
	if count >= OrphanScanRowLimit {
		return strconv.Itoa(OrphanScanRowLimit-1) + "+"
	}
	return strconv.FormatInt(count, 10)
}
