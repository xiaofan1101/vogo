// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package changes

import (
	"context"

	"vogo/api/admin/system/changes/v1"
)

type IChangesV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	SecurityChanges(ctx context.Context, req *v1.SecurityChangesReq) (res *v1.SecurityChangesRes, err error)
}
