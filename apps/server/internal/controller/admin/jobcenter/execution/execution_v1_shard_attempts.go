package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) ShardAttempts(ctx context.Context, req *v1.ShardAttemptsReq) (*v1.ShardAttemptsRes, error) {
	data, err := c.jobCenterSvc.ExecutionShardAttempts(ctx, jobmodel.ExecutionShardAttemptsInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		ExecutionId: req.ExecutionId, ShardId: req.ShardId})
	if err != nil {
		return nil, err
	}
	return &v1.ShardAttemptsRes{Items: toAPIExecutionAttemptItems(data.Items), Total: data.Total}, nil
}
