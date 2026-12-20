package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

func (c *ControllerV1) BatchStatus(ctx context.Context, req *v1.BatchStatusReq) (*v1.BatchStatusRes, error) {
	return &v1.BatchStatusRes{}, c.tenantSvc.BatchStatus(ctx, req.Ids, req.Status)
}
