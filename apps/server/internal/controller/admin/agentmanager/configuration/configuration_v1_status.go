package configuration

import (
	"context"

	"vogo/api/admin/agentmanager/configuration/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.agentManagerSvc.ConfigurationStatus(ctx, req.Ids, req.Enabled)
	return &v1.StatusRes{}, err
}
