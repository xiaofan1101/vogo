package environment

import (
	"context"

	"vogo/api/admin/agentmanager/environment/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.agentManagerSvc.RuntimeEnvironmentCreate(ctx, agentmodel.RuntimeEnvironmentCreateInput{
		Code: req.Code, Name: req.Name, Description: req.Description, Enabled: req.Enabled,
	})
	return &v1.CreateRes{Id: id}, err
}
