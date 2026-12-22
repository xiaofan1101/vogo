package template

import (
	"context"

	"vogo/api/admin/sms/template/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.smsSvc.TemplateDelete(ctx, req.Ids)
}
