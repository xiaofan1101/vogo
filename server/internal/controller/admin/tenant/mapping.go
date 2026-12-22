package tenant

import (
	tenantapi "vogo/api/admin/tenant"
	"vogo/internal/model"
)

func TenantQuotaParams(params []tenantapi.TenantQuotaParam) []model.TenantQuotaParam {
	if params == nil {
		return nil
	}
	quotas := make([]model.TenantQuotaParam, len(params))
	for i, quota := range params {
		quotas[i] = model.TenantQuotaParam{Key: quota.Key, Value: quota.Value}
	}
	return quotas
}
