// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package order

import (
	"context"

	"vogo/api/admin/commerce/order/v1"
)

type IOrderV1 interface {
	BatchClose(ctx context.Context, req *v1.BatchCloseReq) (res *v1.BatchCloseRes, err error)
	Close(ctx context.Context, req *v1.CloseReq) (res *v1.CloseRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Pay(ctx context.Context, req *v1.PayReq) (res *v1.PayRes, err error)
}
