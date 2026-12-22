package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
	"vogo/internal/model"
)

// Upload 上传附件
func (c *ControllerV1) Upload(ctx context.Context, req *v1.UploadReq) (res *v1.UploadRes, err error) {
	input := &model.AttachmentUploadInput{}
	if req.File != nil {
		input.File = req.File.FileHeader
	}
	id, err := c.attachmentSvc.Upload(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.UploadRes{Id: id}, nil
}
