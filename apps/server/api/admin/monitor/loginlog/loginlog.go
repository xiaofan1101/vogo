// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package loginlog

import (
	"context"

	"vogo/api/admin/monitor/loginlog/v1"
)

type ILoginlogV1 interface {
	Alerts(ctx context.Context, req *v1.AlertsReq) (res *v1.AlertsRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
