package node

import (
	"context"

	"vogo/api/admin/agentmanager/node/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Approve(ctx context.Context, req *v1.ApproveReq) (*v1.ApproveRes, error) {
	err := c.agentManagerSvc.NodeApprove(ctx, agentmodel.NodeApproveInput{Id: req.Id})
	return &v1.ApproveRes{}, err
}
