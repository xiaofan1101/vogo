package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// PublishPreview 预览发布的接收人数和发送量
func (c *ControllerV1) PublishPreview(ctx context.Context, req *v1.PublishPreviewReq) (res *v1.PublishPreviewRes, err error) {
	preview, err := c.noticeSvc.PublishPreview(ctx, mapNoticePublishPreviewInput(req))
	if err != nil {
		return nil, err
	}
	return &v1.PublishPreviewRes{SendPreview: mapNoticeSendPreview(preview)}, nil
}
