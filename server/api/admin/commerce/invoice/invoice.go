// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package invoice

import (
	"context"

	"vogo/api/admin/commerce/invoice/v1"
)

type IInvoiceV1 interface {
	Apply(ctx context.Context, req *v1.ApplyReq) (res *v1.ApplyRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
}
