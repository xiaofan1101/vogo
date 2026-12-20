package providers

import (
	"context"

	memberapi "vogo/api/admin/member"
	"vogo/api/admin/member/providers/v1"
)

func (c *ControllerV1) RetryRevoke(ctx context.Context, req *v1.RetryRevokeReq) (*v1.RetryRevokeRes, error) {
	err := c.memberAuthSvc.RetryRevoke(ctx, req.ID)
	return &memberapi.OAuthEmptyRes{}, err
}
