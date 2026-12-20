package tokens

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/tokens/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	var in model.OpenAPITokenUpdateInput
	if err := gconv.Scan(req, &in); err != nil {
		return nil, err
	}
	id, token, err := c.openAPIManagementSvc.UpdateToken(ctx, in)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: id, Token: token}, nil
}
