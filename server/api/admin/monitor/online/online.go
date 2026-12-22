// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package online

import (
	"context"

	"vogo/api/admin/monitor/online/v1"
)

type IOnlineV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Kick(ctx context.Context, req *v1.KickReq) (res *v1.KickRes, err error)
}
