// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package connection

import (
	"context"

	"vogo/api/admin/agentmanager/connection/v1"
)

type IConnectionV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
