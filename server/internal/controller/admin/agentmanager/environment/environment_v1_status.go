package environment

import (
	"context"

	"vogo/api/admin/agentmanager/environment/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.agentManagerSvc.RuntimeEnvironmentStatus(ctx, agentmodel.RuntimeEnvironmentStatusInput{Ids: req.Ids, Enabled: req.Enabled})
	return &v1.StatusRes{}, err
}
