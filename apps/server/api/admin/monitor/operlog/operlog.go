// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package operlog

import (
	"context"

	"vogo/api/admin/monitor/operlog/v1"
)

type IOperlogV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Modules(ctx context.Context, req *v1.ModulesReq) (res *v1.ModulesRes, err error)
	TenantActivities(ctx context.Context, req *v1.TenantActivitiesReq) (res *v1.TenantActivitiesRes, err error)
}
