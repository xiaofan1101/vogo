package templates

import (
	"context"

	"vogo/api/admin/system/templates/v1"
)

func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	title, content, err := c.notificationCenterSvc.PreviewTemplate(ctx, req.Title, req.Content, req.Variables)
	return &v1.PreviewRes{Title: title, Content: content}, err
}
