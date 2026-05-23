package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Agent = cAgent{}

type cAgent struct{}

func (c *cAgent) List(ctx context.Context, req *v1.AgentListReq) (res *v1.AgentListRes, err error) {
	return service.Agent().List(ctx, req)
}

func (c *cAgent) Approve(ctx context.Context, req *v1.AgentApproveReq) (res *v1.AgentApproveRes, err error) {
	err = service.Agent().Approve(ctx, req)
	return &v1.AgentApproveRes{}, err
}

func (c *cAgent) Dispatch(ctx context.Context, req *v1.AgentDispatchReq) (res *v1.AgentDispatchRes, err error) {
	err = service.Agent().Dispatch(ctx, req)
	return &v1.AgentDispatchRes{}, err
}

func (c *cAgent) Reject(ctx context.Context, req *v1.AgentRejectReq) (res *v1.AgentRejectRes, err error) {
	err = service.Agent().Reject(ctx, req)
	return &v1.AgentRejectRes{}, err
}

func (c *cAgent) FieldList(ctx context.Context, req *v1.AgentFieldListReq) (res *v1.AgentFieldListRes, err error) {
	data, err := service.Agent().FieldList(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (c *cAgent) TaskList(ctx context.Context, req *v1.AgentTaskListReq) (res *v1.AgentTaskListRes, err error) {
	data, err := service.Agent().TaskList(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (c *cAgent) ShardList(ctx context.Context, req *v1.AgentShardListReq) (res *v1.AgentShardListRes, err error) {
	data, err := service.Agent().ShardList(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}
