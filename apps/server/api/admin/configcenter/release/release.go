// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package release

import (
	"context"

	"vogo/api/admin/configcenter/release/v1"
)

type IReleaseV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error)
	Publish(ctx context.Context, req *v1.PublishReq) (res *v1.PublishRes, err error)
	Review(ctx context.Context, req *v1.ReviewReq) (res *v1.ReviewRes, err error)
	Rollback(ctx context.Context, req *v1.RollbackReq) (res *v1.RollbackRes, err error)
	StopGray(ctx context.Context, req *v1.StopGrayReq) (res *v1.StopGrayRes, err error)
}
