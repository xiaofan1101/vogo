package quota

import (
	quotav1 "vogo/api/admin/tenant/quota/v1"
	admintenantctrl "vogo/internal/controller/admin/tenant"
	"vogo/internal/model"
)

func tenantQuotaUpdateInput(req *quotav1.UpdateReq) *model.TenantQuotaUpdateInput {
	return &model.TenantQuotaUpdateInput{TenantId: req.TenantId, Quotas: admintenantctrl.TenantQuotaParams(req.Quotas)}
}
