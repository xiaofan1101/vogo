package common

import (
	"context"

	v1 "vogo/api/admin/common"
	"vogo/internal/service"
)

var Attachment = cAttachment{}

type cAttachment struct{}

// List 获取附件列表
func (c *cAttachment) List(ctx context.Context, req *v1.AttachmentListReq) (res *v1.AttachmentListRes, err error) {
	return service.Attachment().List(ctx, req)
}

// SignUrl 获取附件临时访问地址
func (c *cAttachment) SignUrl(ctx context.Context, req *v1.AttachmentSignUrlReq) (res *v1.AttachmentSignUrlRes, err error) {
	return service.Attachment().SignUrl(ctx, req.Id)
}

// Delete 删除附件
func (c *cAttachment) Delete(ctx context.Context, req *v1.AttachmentDeleteReq) (res *v1.AttachmentDeleteRes, err error) {
	err = service.Attachment().Delete(ctx, req.Ids)
	return &v1.AttachmentDeleteRes{}, err
}

// Upload 上传附件
func (c *cAttachment) Upload(ctx context.Context, req *v1.AttachmentUploadReq) (res *v1.AttachmentUploadRes, err error) {
	id, err := service.Attachment().Upload(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentUploadRes{Id: id}, nil
}
