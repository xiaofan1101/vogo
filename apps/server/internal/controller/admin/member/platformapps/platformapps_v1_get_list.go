package platformapps

import (
	"context"

	memberapi "vogo/api/admin/member"
	"vogo/api/admin/member/platformapps/v1"
	adminmemberctrl "vogo/internal/controller/admin/member"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	items, err := c.memberAuthSvc.ConfigList(ctx, true)
	return &memberapi.OAuthListRes{Items: adminmemberctrl.MapOAuthItems(items)}, err
}
