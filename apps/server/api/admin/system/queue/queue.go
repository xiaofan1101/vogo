// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package queue

import (
	"context"

	"vogo/api/admin/system/queue/v1"
)

type IQueueV1 interface {
	Cancel(ctx context.Context, req *v1.CancelReq) (res *v1.CancelRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Overview(ctx context.Context, req *v1.OverviewReq) (res *v1.OverviewRes, err error)
	Retry(ctx context.Context, req *v1.RetryReq) (res *v1.RetryRes, err error)
}
