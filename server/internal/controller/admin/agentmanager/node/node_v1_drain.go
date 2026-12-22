package node

import (
	"context"

	"vogo/api/admin/agentmanager/node/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Drain(ctx context.Context, req *v1.DrainReq) (*v1.DrainRes, error) {
	err := c.agentManagerSvc.NodeDrain(ctx, agentmodel.NodeDrainInput{Id: req.Id, Draining: req.Draining})
	return &v1.DrainRes{}, err
}
