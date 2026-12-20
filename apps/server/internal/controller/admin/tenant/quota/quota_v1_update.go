package quota

import (
	"context"

	"vogo/api/admin/tenant/quota/v1"
)

// Update 更新租户配额覆盖
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.tenantSvc.QuotaUpdate(ctx, tenantQuotaUpdateInput(req))
	return &v1.UpdateRes{}, err
}
