package bizctx

import (
	"context"
	"strings"
)

// NormalizeTenantID trims a tenant identifier and applies the platform default.
func NormalizeTenantID(tenantId string) string {
	tenantId = strings.TrimSpace(tenantId)
	if tenantId == "" {
		return "default"
	}
	return tenantId
}

// TenantIDOrDefault reads the trusted business context, using the platform
// default only when no tenant has been placed in the context.
func TenantIDOrDefault(ctx context.Context) string {
	if tenantId := TenantID(ctx); tenantId != "" {
		return tenantId
	}
	return "default"
}
