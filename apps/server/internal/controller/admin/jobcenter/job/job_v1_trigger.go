package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
	adminjobcenterctrl "vogo/internal/controller/admin/jobcenter"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Trigger(ctx context.Context, req *v1.TriggerReq) (*v1.TriggerRes, error) {
	data, err := c.jobCenterSvc.Trigger(ctx, jobmodel.JobTriggerInput{Id: req.Id, RequestId: req.RequestId, Params: req.Params, Source: "manual", OperatorId: adminjobcenterctrl.CurrentUserID(ctx)})
	if err != nil {
		return nil, err
	}
	return &v1.TriggerRes{ExecutionId: data.ExecutionId, Reused: data.Reused}, nil
}
