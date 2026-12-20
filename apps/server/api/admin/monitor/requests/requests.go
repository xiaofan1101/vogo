// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package requests

import (
	"context"

	"vogo/api/admin/monitor/requests/v1"
)

type IRequestsV1 interface {
	Modules(ctx context.Context, req *v1.ModulesReq) (res *v1.ModulesRes, err error)
	SlowRoutes(ctx context.Context, req *v1.SlowRoutesReq) (res *v1.SlowRoutesRes, err error)
	Trend(ctx context.Context, req *v1.TrendReq) (res *v1.TrendRes, err error)
}
