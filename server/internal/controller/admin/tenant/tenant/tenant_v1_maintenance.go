package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Maintenance 设为维护或解除维护
func (c *ControllerV1) Maintenance(ctx context.Context, req *v1.MaintenanceReq) (res *v1.MaintenanceRes, err error) {
	err = c.tenantSvc.SetMaintenance(ctx, req.Id, req.Maintenance)
	return &v1.MaintenanceRes{}, err
}
