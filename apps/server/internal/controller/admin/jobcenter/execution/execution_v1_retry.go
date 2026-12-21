package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
	adminjobcenterctrl "vogo/internal/controller/admin/jobcenter"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (*v1.RetryRes, error) {
	data, err := c.jobCenterSvc.ExecutionRetry(ctx, jobmodel.ExecutionActionInput{Id: req.Id, Reason: req.Reason, OperatorId: adminjobcenterctrl.CurrentUserID(ctx)})
	if err != nil {
		return nil, err
	}
	return &v1.RetryRes{ExecutionId: data.ExecutionId, Reused: data.Reused}, nil
}
