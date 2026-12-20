// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package itemsynctarget

import (
	"context"

	"vogo/api/admin/configcenter/itemsynctarget/v1"
)

type IItemsynctargetV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
