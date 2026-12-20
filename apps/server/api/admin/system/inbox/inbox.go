// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
)

type IInboxV1 interface {
	Clear(ctx context.Context, req *v1.ClearReq) (res *v1.ClearRes, err error)
	Dismiss(ctx context.Context, req *v1.DismissReq) (res *v1.DismissRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Read(ctx context.Context, req *v1.ReadReq) (res *v1.ReadRes, err error)
	ReadAll(ctx context.Context, req *v1.ReadAllReq) (res *v1.ReadAllRes, err error)
	ReadBatch(ctx context.Context, req *v1.ReadBatchReq) (res *v1.ReadBatchRes, err error)
	Stream(ctx context.Context, req *v1.StreamReq) (res *v1.StreamRes, err error)
}
