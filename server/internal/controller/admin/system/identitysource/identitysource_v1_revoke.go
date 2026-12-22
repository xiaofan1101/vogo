package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
	"vogo/internal/service/system/protection"
)

func (c *ControllerV1) Revoke(ctx context.Context, in *v1.RevokeReq) (*v1.RevokeRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, in.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	return &v1.RevokeRes{}, c.identitySourceSvc.Revoke(ctx, in.Id)
}
