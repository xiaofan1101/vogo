package job

import (
	"context"

	"vogo/api/api/job/v1"
)

func (c *ControllerV1) Trigger(ctx context.Context, req *v1.TriggerReq) (*v1.TriggerRes, error) {
	service := c.jobCenterSvc
	identity, err := service.ManagedTrigger(ctx)
	if err != nil {
		return nil, err
	}
	data, err := service.TriggerAPI(ctx, identity, req.RequestId, req.Params)
	if err != nil {
		return nil, err
	}
	return &v1.TriggerRes{ExecutionId: data.ExecutionId, Accepted: true}, nil
}
