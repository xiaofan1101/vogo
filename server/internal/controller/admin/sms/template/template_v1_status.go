package template

import (
	"context"

	"vogo/api/admin/sms/template/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.smsSvc.TemplateStatus(ctx, req.Ids, req.Status)
}
