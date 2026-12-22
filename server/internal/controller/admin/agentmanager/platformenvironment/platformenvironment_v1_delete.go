package platformenvironment

import (
	"context"

	"vogo/api/admin/agentmanager/platformenvironment/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	err := c.agentManagerSvc.PlatformRuntimeEnvironmentDelete(ctx, req.TenantId, req.Ids)
	return &v1.DeleteRes{}, err
}
