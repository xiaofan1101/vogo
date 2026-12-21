package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
)

func (c *ControllerV1) PreviewCron(ctx context.Context, req *v1.PreviewCronReq) (res *v1.PreviewCronRes, err error) {
	times, err := c.jobCenterSvc.PreviewCron(ctx, req.CronExpression, req.Timezone)
	if err != nil {
		return nil, err
	}
	return &v1.PreviewCronRes{Times: times}, nil
}
