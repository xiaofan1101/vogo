// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
)

type IGenV1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	CreateTable(ctx context.Context, req *v1.CreateTableReq) (res *v1.CreateTableRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	Execute(ctx context.Context, req *v1.ExecuteReq) (res *v1.ExecuteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Preview(ctx context.Context, req *v1.PreviewReq) (res *v1.PreviewRes, err error)
	Selects(ctx context.Context, req *v1.SelectsReq) (res *v1.SelectsRes, err error)
	SyncColumns(ctx context.Context, req *v1.SyncColumnsReq) (res *v1.SyncColumnsRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
