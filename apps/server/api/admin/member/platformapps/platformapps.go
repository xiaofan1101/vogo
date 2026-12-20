// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package platformapps

import (
	"context"

	"vogo/api/admin/member/platformapps/v1"
)

type IPlatformappsV1 interface {
	Available(ctx context.Context, req *v1.AvailableReq) (res *v1.AvailableRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Grant(ctx context.Context, req *v1.GrantReq) (res *v1.GrantRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
