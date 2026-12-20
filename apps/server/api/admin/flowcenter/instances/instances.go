// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package instances

import (
	"context"

	"vogo/api/admin/flowcenter/instances/v1"
)

type IInstancesV1 interface {
	Action(ctx context.Context, req *v1.ActionReq) (res *v1.ActionRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Start(ctx context.Context, req *v1.StartReq) (res *v1.StartRes, err error)
}
