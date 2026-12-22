// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
)

type ILogforwardV1 interface {
	Backlog(ctx context.Context, req *v1.BacklogReq) (res *v1.BacklogRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Notices(ctx context.Context, req *v1.NoticesReq) (res *v1.NoticesRes, err error)
	Resend(ctx context.Context, req *v1.ResendReq) (res *v1.ResendRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	TestConnection(ctx context.Context, req *v1.TestConnectionReq) (res *v1.TestConnectionRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
