package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
	"vogo/internal/service/system/protection"
)

func (c *ControllerV1) Status(ctx context.Context, in *v1.StatusReq) (*v1.StatusRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, in.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	return &v1.StatusRes{}, c.identitySourceSvc.SetStatus(ctx, in.Id, in.Version, in.Status)
}
