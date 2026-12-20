// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package deliveries

import (
	"context"

	"vogo/api/admin/system/deliveries/v1"
)

type IDeliveriesV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Retry(ctx context.Context, req *v1.RetryReq) (res *v1.RetryRes, err error)
}
