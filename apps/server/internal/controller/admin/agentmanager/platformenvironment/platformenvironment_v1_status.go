package platformenvironment

import (
	"context"

	"vogo/api/admin/agentmanager/platformenvironment/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.agentManagerSvc.PlatformRuntimeEnvironmentStatus(ctx, agentmodel.PlatformRuntimeEnvironmentStatusInput{
		TenantId:                      req.TenantId,
		RuntimeEnvironmentStatusInput: agentmodel.RuntimeEnvironmentStatusInput{Ids: req.Ids, Enabled: req.Enabled},
	})
	return &v1.StatusRes{}, err
}
