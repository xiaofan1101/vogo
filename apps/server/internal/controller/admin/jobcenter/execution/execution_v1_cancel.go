package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
	adminjobcenterctrl "vogo/internal/controller/admin/jobcenter"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (*v1.CancelRes, error) {
	err := c.jobCenterSvc.ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: req.Id, Reason: req.Reason, OperatorId: adminjobcenterctrl.CurrentUserID(ctx)})
	return &v1.CancelRes{}, err
}
