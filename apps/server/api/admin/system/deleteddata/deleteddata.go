// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package deleteddata

import (
	"context"

	"vogo/api/admin/system/deleteddata/v1"
)

type IDeleteddataV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Preview(ctx context.Context, req *v1.PreviewReq) (res *v1.PreviewRes, err error)
	Purge(ctx context.Context, req *v1.PurgeReq) (res *v1.PurgeRes, err error)
	Restore(ctx context.Context, req *v1.RestoreReq) (res *v1.RestoreRes, err error)
}
