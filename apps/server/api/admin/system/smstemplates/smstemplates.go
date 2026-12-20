// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package smstemplates

import (
	"context"

	"vogo/api/admin/system/smstemplates/v1"
)

type ISmstemplatesV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
