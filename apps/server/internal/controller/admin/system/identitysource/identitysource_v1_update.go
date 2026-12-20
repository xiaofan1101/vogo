package identitysource

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/identitysource/v1"
	"vogo/internal/model"
	"vogo/internal/service/system/protection"
)

func (c *ControllerV1) Update(ctx context.Context, in *v1.UpdateReq) (*v1.UpdateRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, in.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	var input model.IdentitySourceUpdateInput
	if err := gconv.Struct(in.Fields, &input); err != nil {
		return nil, err
	}
	input.Id = in.Id
	id, err := c.identitySourceSvc.Update(ctx, input)
	return &v1.UpdateRes{Id: id}, err
}
