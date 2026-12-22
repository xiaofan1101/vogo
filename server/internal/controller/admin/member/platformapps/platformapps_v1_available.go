package platformapps

import (
	"context"

	memberapi "vogo/api/admin/member"
	"vogo/api/admin/member/platformapps/v1"
	adminmemberctrl "vogo/internal/controller/admin/member"
)

func (c *ControllerV1) Available(ctx context.Context, req *v1.AvailableReq) (*v1.AvailableRes, error) {
	items, err := c.memberAuthSvc.AvailableApps(ctx)
	return &memberapi.OAuthListRes{Items: adminmemberctrl.MapOAuthItems(items)}, err
}
