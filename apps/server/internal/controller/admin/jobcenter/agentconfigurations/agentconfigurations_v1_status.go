package agentconfigurations

import (
	"context"

	"vogo/api/admin/jobcenter/agentconfigurations/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.jobCenterSvc.TaskAgentConfigurationStatus(ctx, req.Ids, req.Enabled)
	return &v1.StatusRes{}, err
}
