package node

import (
	"context"

	"vogo/api/admin/agentmanager/node/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.agentManagerSvc.NodeStatus(ctx, agentmodel.NodeStatusInput{Ids: req.Ids, Enabled: req.Enabled})
	return &v1.StatusRes{}, err
}
