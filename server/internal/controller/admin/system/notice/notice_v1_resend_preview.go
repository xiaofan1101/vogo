package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// ResendPreview 预览补发的发送量
func (c *ControllerV1) ResendPreview(ctx context.Context, req *v1.ResendPreviewReq) (res *v1.ResendPreviewRes, err error) {
	preview, err := c.noticeSvc.ResendPreview(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.ResendPreviewRes{SendPreview: mapNoticeSendPreview(preview)}, nil
}
