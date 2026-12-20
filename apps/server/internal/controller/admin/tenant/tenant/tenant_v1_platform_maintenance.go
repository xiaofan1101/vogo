package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// PlatformMaintenance 平台整体维护或解除
func (c *ControllerV1) PlatformMaintenance(ctx context.Context, req *v1.PlatformMaintenanceReq) (res *v1.PlatformMaintenanceRes, err error) {
	err = c.tenantSvc.SetPlatformMaintenance(ctx, req.Maintenance)
	return &v1.PlatformMaintenanceRes{}, err
}
