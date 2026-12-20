// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

type ICronV1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Handlers(ctx context.Context, req *v1.HandlersReq) (res *v1.HandlersRes, err error)
	Preview(ctx context.Context, req *v1.PreviewReq) (res *v1.PreviewRes, err error)
	Run(ctx context.Context, req *v1.RunReq) (res *v1.RunRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
