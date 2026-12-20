package identitysource

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/identitysource/v1"
	"vogo/internal/model"
	"vogo/internal/service/system/protection"
)

func (c *ControllerV1) Create(ctx context.Context, in *v1.CreateReq) (*v1.CreateRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, in.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	var input model.IdentitySourceCreateInput
	if err := gconv.Struct(in.Fields, &input); err != nil {
		return nil, err
	}
	id, err := c.identitySourceSvc.Create(ctx, input)
	return &v1.CreateRes{Id: id}, err
}
