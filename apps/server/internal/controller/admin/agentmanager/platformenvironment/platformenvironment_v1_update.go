package platformenvironment

import (
	"context"

	"vogo/api/admin/agentmanager/platformenvironment/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.agentManagerSvc.PlatformRuntimeEnvironmentUpdate(ctx, agentmodel.PlatformRuntimeEnvironmentUpdateInput{
		TenantId:                      req.TenantId,
		RuntimeEnvironmentUpdateInput: agentmodel.RuntimeEnvironmentUpdateInput{Id: req.Id, RuntimeEnvironmentCreateInput: agentmodel.RuntimeEnvironmentCreateInput{Code: req.Code, Name: req.Name, Description: req.Description, Enabled: req.Enabled}},
	})
	return &v1.UpdateRes{Id: id}, err
}
