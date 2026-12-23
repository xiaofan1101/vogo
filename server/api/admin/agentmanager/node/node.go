// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package node

import (
	"context"

	"vogo/api/admin/agentmanager/node/v1"
)

type INodeV1 interface {
	Approve(ctx context.Context, req *v1.ApproveReq) (res *v1.ApproveRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	Drain(ctx context.Context, req *v1.DrainReq) (res *v1.DrainRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Resources(ctx context.Context, req *v1.ResourcesReq) (res *v1.ResourcesRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
}
