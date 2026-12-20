package openapi

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/openapi/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	var in model.OpenAPIRegistrationCreateInput
	if err := gconv.Scan(req, &in); err != nil {
		return nil, err
	}
	id, err := c.openAPIManagementSvc.CreateAPI(ctx, in)
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
