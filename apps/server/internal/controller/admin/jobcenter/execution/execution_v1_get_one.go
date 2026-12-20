package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	data, err := c.jobCenterSvc.ExecutionDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	triggerParams, err := decodeJSONMap(data.TriggerParams)
	if err != nil {
		return nil, err
	}
	result, err := decodeJSONMap(data.Result)
	if err != nil {
		return nil, err
	}
	shards := make([]v1.ShardItem, 0, len(data.Shards))
	for _, item := range data.Shards {
		shards = append(shards, v1.ShardItem{Id: item.Id, ExecutionId: item.ExecutionId, ShardIndex: item.ShardIndex, ShardTotal: item.ShardTotal,
			Status: item.Status, CurrentAttempt: item.CurrentAttempt, AttemptCount: item.AttemptCount, AgentId: item.AgentId, AgentName: item.AgentName, StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt), Error: item.Error})
	}
	return &v1.GetOneRes{Item: toAPIExecutionItem(data.ExecutionItem), TriggerParams: triggerParams, Result: result, Shards: shards, Attempts: toAPIExecutionAttemptItems(data.Attempts)}, nil
}
