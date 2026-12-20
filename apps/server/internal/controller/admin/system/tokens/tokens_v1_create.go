package tokens

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/tokens/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	var in model.OpenAPITokenCreateInput
	if err := gconv.Scan(req, &in); err != nil {
		return nil, err
	}
	id, token, err := c.openAPIManagementSvc.CreateToken(ctx, in)
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id, Token: token}, nil
}
