package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Execution = cExecution{}

type cExecution struct{}

func (c *cExecution) AgentList(ctx context.Context, req *v1.ExecutionAgentListReq) (res *v1.ExecutionAgentListRes, err error) {
	data, err := service.DataIntegration().AgentList(ctx, &v1.DataIntegrationAgentListReq{})
	if err != nil {
		return nil, err
	}
	return &v1.ExecutionAgentListRes{Items: data.Items, Total: data.Total}, nil
}

func (c *cExecution) AgentFieldList(ctx context.Context, req *v1.ExecutionAgentFieldListReq) (res *v1.ExecutionAgentFieldListRes, err error) {
	data, err := service.DataIntegration().AgentFieldList(ctx, &v1.DataIntegrationAgentFieldListReq{
		TaskId: req.TaskId,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ExecutionAgentFieldListRes{Items: data.Items, Total: data.Total}, nil
}

func (c *cExecution) AgentTaskList(ctx context.Context, req *v1.ExecutionAgentTaskListReq) (res *v1.ExecutionAgentTaskListRes, err error) {
	data, err := service.DataIntegration().AgentTaskList(ctx, &v1.DataIntegrationAgentTaskListReq{
		AgentId: req.AgentId,
		TaskId:  req.TaskId,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ExecutionAgentTaskListRes{Items: data.Items, Total: data.Total}, nil
}

func (c *cExecution) AgentShardList(ctx context.Context, req *v1.ExecutionAgentShardListReq) (res *v1.ExecutionAgentShardListRes, err error) {
	data, err := service.DataIntegration().AgentShardList(ctx, &v1.DataIntegrationAgentShardListReq{
		AgentId: req.AgentId,
		TaskId:  req.TaskId,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ExecutionAgentShardListRes{Items: data.Items, Total: data.Total}, nil
}
