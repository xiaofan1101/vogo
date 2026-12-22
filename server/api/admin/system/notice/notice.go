// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

type INoticeV1 interface {
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	PublishPreview(ctx context.Context, req *v1.PublishPreviewReq) (res *v1.PublishPreviewRes, err error)
	Resend(ctx context.Context, req *v1.ResendReq) (res *v1.ResendRes, err error)
	ResendPreview(ctx context.Context, req *v1.ResendPreviewReq) (res *v1.ResendPreviewRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
