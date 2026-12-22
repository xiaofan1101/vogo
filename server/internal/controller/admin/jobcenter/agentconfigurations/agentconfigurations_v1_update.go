package agentconfigurations

import (
	"context"

	"vogo/api/admin/jobcenter/agentconfigurations/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	err := c.jobCenterSvc.TaskAgentConfigurationUpdate(ctx, jobmodel.TaskAgentConfigurationUpdateInput{
		Id: req.Id, RouteStrategy: req.RouteStrategy, BlockStrategy: req.BlockStrategy,
		MaxConcurrency: req.MaxConcurrency, Settings: req.Settings,
	})
	return &v1.UpdateRes{}, err
}
