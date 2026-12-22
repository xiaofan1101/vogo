package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
)

func (c *ControllerV1) ShardResult(ctx context.Context, req *v1.ShardResultReq) (*v1.ShardResultRes, error) {
	data, err := c.jobCenterSvc.ExecutionShardResult(ctx, req.ExecutionId, req.ShardId)
	if err != nil {
		return nil, err
	}
	result, err := decodeJSONMap(data.Result)
	if err != nil {
		return nil, err
	}
	return &v1.ShardResultRes{ShardId: data.ShardId, ShardIndex: data.ShardIndex, Status: data.Status, Result: result}, nil
}
