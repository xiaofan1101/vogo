package platformapps

import (
	"context"

	memberapi "vogo/api/admin/member"
	"vogo/api/admin/member/platformapps/v1"
)

func (c *ControllerV1) Grant(ctx context.Context, req *v1.GrantReq) (*v1.GrantRes, error) {
	err := c.memberAuthSvc.GrantApp(ctx, req.AppID, req.TenantID, req.Enabled)
	return &memberapi.OAuthEmptyRes{}, err
}
