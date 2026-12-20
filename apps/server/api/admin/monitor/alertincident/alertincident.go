// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package alertincident

import (
	"context"

	"vogo/api/admin/monitor/alertincident/v1"
)

type IAlertincidentV1 interface {
	Acknowledge(ctx context.Context, req *v1.AcknowledgeReq) (res *v1.AcknowledgeRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Resolve(ctx context.Context, req *v1.ResolveReq) (res *v1.ResolveRes, err error)
}
