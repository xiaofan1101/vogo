// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package cronlog

import (
	"context"

	"vogo/api/admin/monitor/cronlog/v1"
)

type ICronlogV1 interface {
	Confirm(ctx context.Context, req *v1.ConfirmReq) (res *v1.ConfirmRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Retry(ctx context.Context, req *v1.RetryReq) (res *v1.RetryRes, err error)
}
