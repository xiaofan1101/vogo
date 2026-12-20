package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.jobCenterSvc.JobStatus(ctx, req.Ids, req.Enabled)
	return &v1.StatusRes{}, err
}
